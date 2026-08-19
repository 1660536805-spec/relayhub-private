package gateway

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"relayhub/internal/channel"
	"relayhub/internal/crypto"
	"relayhub/internal/db"
	"relayhub/internal/models"
)

// Gateway API 网关
type Gateway struct {
	DB            *db.DB
	Router        *channel.Router
	PublicBaseURL string
}

func New(database *db.DB, router *channel.Router, publicBaseURL string) *Gateway {
	return &Gateway{DB: database, Router: router, PublicBaseURL: publicBaseURL}
}

// Register 注册 /v1/* 路由
func (g *Gateway) Register(r *gin.RouterGroup) {
	r.POST("/chat/completions", g.chatCompletions)
	r.POST("/completions", g.chatCompletions) // 兼容
	r.POST("/responses", g.handleResponses)  // Codex CLI 使用 Responses API
	r.GET("/models", g.listModels)
	r.POST("/embeddings", g.embeddings)
}

// buildAliasMap 从所有渠道收集模型别名映射：
//   aliasOf[别名] = 目标真实模型名
//   aliasesOf[目标模型名] = 该模型的所有别名列表
func buildAliasMap(chs []models.Channel) (aliasOf map[string]string, aliasesOf map[string][]string) {
	aliasOf = make(map[string]string)
	aliasesOf = make(map[string][]string)
	for _, ch := range chs {
		if ch.ModelMapping == "" {
			continue
		}
		var m map[string]string
		if err := json.Unmarshal([]byte(ch.ModelMapping), &m); err != nil {
			continue
		}
		for alias, target := range m {
			if alias == "" || target == "" || alias == target {
				continue
			}
			if _, ok := aliasOf[alias]; !ok {
				aliasOf[alias] = target
			}
			aliasesOf[target] = append(aliasesOf[target], alias)
		}
	}
	return
}

// modelAllowed 检查令牌是否允许使用请求模型：
// 规则：(真实名匹配) OR (别名匹配且目标被允许) OR (目标匹配且任意别名被允许)
func modelAllowed(modelsAllowed string, requestedModel string, aliasOf map[string]string, aliasesOf map[string][]string) bool {
	if modelsAllowed == "" || requestedModel == "" {
		return true
	}
	allowed := make(map[string]bool)
	for _, m := range strings.Split(modelsAllowed, ",") {
		m = strings.TrimSpace(m)
		if m != "" {
			allowed[m] = true
		}
	}
	// 1. 直接匹配
	if allowed[requestedModel] {
		return true
	}
	// 2. 请求的是别名，目标被允许
	if target, ok := aliasOf[requestedModel]; ok && allowed[target] {
		return true
	}
	// 3. 请求的是目标模型，它的任意别名被允许
	for _, alias := range aliasesOf[requestedModel] {
		if allowed[alias] {
			return true
		}
	}
	return false
}

type chatReq struct {
	Model    string      `json:"model"`
	Messages interface{} `json:"messages"`
	Stream   bool        `json:"stream"`
	// 其他 OpenAI 字段透传
}

func (g *Gateway) listModels(c *gin.Context) {
	channels, err := g.DB.ListActiveChannels()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	seen := map[string]bool{}
	var data []gin.H
	for _, ch := range channels {
		if ch.Models == "" {
			continue
		}
		for _, m := range strings.Split(ch.Models, ",") {
			m = strings.TrimSpace(m)
			if m != "" && !seen[m] {
				seen[m] = true
				data = append(data, gin.H{"id": m, "object": "model", "owned_by": ch.Name})
			}
		}
	}

	// 按令牌权限过滤：真实模型名被勾 → 该模型所有别名也出现在列表中
	tObj, _ := c.Get("token_obj")
	t, _ := tObj.(*models.Token)
	if t != nil && t.ModelsAllowed != "" {
		aliasOf, aliasesOf := buildAliasMap(channels)
		var filtered []gin.H
		for _, m := range data {
			id, _ := m["id"].(string)
			if modelAllowed(t.ModelsAllowed, id, aliasOf, aliasesOf) {
				filtered = append(filtered, m)
			}
		}
		data = filtered
	}

	// 同时返回 data（OpenAI 标准）和 models（Codex 期望）
	c.JSON(http.StatusOK, gin.H{
		"object": "list",
		"data":   data,
		"models": data,
	})
}

func (g *Gateway) embeddings(c *gin.Context) {
	// MVP：暂未实现 embeddings 转发，预留接口
	c.JSON(http.StatusNotImplemented, gin.H{"error": "embeddings not implemented in MVP"})
}

func (g *Gateway) chatCompletions(c *gin.Context) {
	start := time.Now()

	// 读取请求体
	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	c.Request.Body.Close()

	var req chatReq
	if err := json.Unmarshal(bodyBytes, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON"})
		return
	}
	if req.Model == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "model is required"})
		return
	}

	// 校验令牌模型权限（兼容别名）
	tObj, _ := c.Get("token_obj")
	t, _ := tObj.(*models.Token)
	if t != nil && t.ModelsAllowed != "" {
		chs, _ := g.DB.ListActiveChannels()
		aliasOf, aliasesOf := buildAliasMap(chs)
		if !modelAllowed(t.ModelsAllowed, req.Model, aliasOf, aliasesOf) {
			c.JSON(http.StatusForbidden, gin.H{"error": "model not allowed for this token"})
			return
		}
	}

	// 尝试多个渠道
	var lastErr error
	for attempt := 0; attempt <= g.Router.MaxRetry; attempt++ {
		ch, err := g.Router.Select(req.Model)
		if err != nil {
			lastErr = err
			break
		}

		// 解密 Key
		decKey, err := g.Router.GetDecryptedKey(ch)
		if err != nil {
			lastErr = err
			continue
		}

		// 模型名映射
		upstreamModel := g.Router.MapModel(ch, req.Model)
		upstreamBody, err := replaceModel(bodyBytes, upstreamModel)
		if err != nil {
			lastErr = err
			continue
		}

		// 构造上游请求
		url := strings.TrimRight(ch.BaseURL, "/") + "/chat/completions"
		httpReq, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, url, bytes.NewReader(upstreamBody))
		if err != nil {
			lastErr = err
			continue
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+decKey)
		// 透传 OpenAI 标准 header
		if v := c.GetHeader("OpenAI-Beta"); v != "" {
			httpReq.Header.Set("OpenAI-Beta", v)
		}

		client := g.Router.Client
		resp, err := client.Do(httpReq)
		if err != nil {
			lastErr = err
			g.Router.MarkFailure(ch)
			g.logCall(c, ch, req.Model, 0, 0, 0, time.Since(start), "network_error", err.Error())
			continue
		}

		// 4xx 错误：不重试，直接返回；5xx：标记失败并重试
		if resp.StatusCode >= 500 {
			resp.Body.Close()
			lastErr = fmt.Errorf("upstream %d", resp.StatusCode)
			g.Router.MarkFailure(ch)
			g.logCall(c, ch, req.Model, 0, 0, 0, time.Since(start), "upstream_5xx", lastErr.Error())
			continue
		}

		// 4xx
		if resp.StatusCode >= 400 {
			errBody, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			g.Router.MarkFailure(ch)
			g.logCall(c, ch, req.Model, 0, 0, 0, time.Since(start), "upstream_4xx", string(errBody))
			c.Data(resp.StatusCode, "application/json", errBody)
			return
		}

		// 2xx
		g.Router.MarkSuccess(ch)

		if req.Stream {
			g.streamResponse(c, resp, ch, req.Model, start)
		} else {
			g.nonStreamResponse(c, resp, ch, req.Model, start)
		}
		return
	}

	// 全部渠道失败
	status := http.StatusBadGateway
	c.JSON(status, gin.H{"error": fmt.Sprintf("all channels failed: %v", lastErr)})
}

// nonStreamResponse 非流式响应
func (g *Gateway) nonStreamResponse(c *gin.Context, resp *http.Response, ch *models.Channel, model string, start time.Time) {
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "read upstream body: " + err.Error()})
		return
	}

	// 解析 usage 计费
	var ur struct {
		Usage *channel.Usage `json:"usage"`
	}
	_ = json.Unmarshal(body, &ur)
	var pt, ct int
	var cost float64
	if ur.Usage != nil {
		pt = ur.Usage.PromptTokens
		ct = ur.Usage.CompletionTokens
		cost = estimateCost(model, pt, ct)
	}

	g.logCall(c, ch, model, pt, ct, cost, time.Since(start), "", "")

	for k, v := range resp.Header {
		if k == "Content-Length" || k == "Transfer-Encoding" {
			continue
		}
		c.Header(k, v[0])
	}
	c.Data(resp.StatusCode, "application/json", body)
}

// streamResponse 流式响应（SSE 透传 + 用量采集）
func (g *Gateway) streamResponse(c *gin.Context, resp *http.Response, ch *models.Channel, model string, start time.Time) {
	defer resp.Body.Close()
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)

	flusher, _ := c.Writer.(http.Flusher)
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 1024*1024), 10*1024*1024)

	var pt, ct int
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		// 写入到客户端
		_, err := fmt.Fprintf(c.Writer, "%s\n\n", line)
		if err != nil {
			break
		}
		if flusher != nil {
			flusher.Flush()
		}
		// 从 SSE data 行提取 usage
		if strings.HasPrefix(line, "data: ") {
			data := strings.TrimPrefix(line, "data: ")
			if data == "[DONE]" {
				continue
			}
			var chunk struct {
				Usage *channel.Usage `json:"usage"`
			}
			if json.Unmarshal([]byte(data), &chunk) == nil && chunk.Usage != nil {
				pt = chunk.Usage.PromptTokens
				ct = chunk.Usage.CompletionTokens
			}
		}
	}

	cost := estimateCost(model, pt, ct)
	g.logCall(c, ch, model, pt, ct, cost, time.Since(start), "", "")
}

// logCall 写调用日志
func (g *Gateway) logCall(c *gin.Context, ch *models.Channel, model string, pt, ct int, cost float64, dur time.Duration, code, msg string) {
	tokenID, _ := c.Get("token_id")
	tokenName, _ := c.Get("token_name")
	status := 1
	if code != "" {
		status = 0
	}
	l := &models.Log{
		TokenID:          tokenID.(int64),
		TokenName:        tokenName.(string),
		ChannelID:        ch.ID,
		ChannelName:      ch.Name,
		Model:            model,
		PromptTokens:     pt,
		CompletionTokens: ct,
		TotalTokens:      pt + ct,
		Cost:             cost,
		LatencyMs:        dur.Milliseconds(),
		Status:           status,
		ErrorCode:        code,
		ErrorMessage:     msg,
	}
	if err := g.DB.CreateLog(l); err != nil {
		log.Printf("write log failed: %v", err)
	}
	// 累加令牌用量
	quotaDelta := int64(cost * 1000) // 0.001 USD = 1 毫
	if quotaDelta > 0 {
		if err := g.DB.AddUsedQuota(tokenID.(int64), quotaDelta); err != nil {
			log.Printf("add used quota failed: %v", err)
		}
	}
}

// replaceModel 替换请求体中的 model 字段
func replaceModel(body []byte, model string) ([]byte, error) {
	var m map[string]interface{}
	if err := json.Unmarshal(body, &m); err != nil {
		return body, err
	}
	m["model"] = model
	return json.Marshal(m)
}

// estimateCost 简单成本估算（USD）
// 私用版仅做粗略估算，可后续接渠道真实费率
func estimateCost(model string, pt, ct int) float64 {
	// 简单费率表（USD / 1K tokens）
	inputRate, outputRate := modelPrice(model)
	cost := float64(pt)/1000*inputRate + float64(ct)/1000*outputRate
	return cost
}

func modelPrice(model string) (input, output float64) {
	switch {
	case strings.HasPrefix(model, "gpt-4o"):
		return 2.5, 10
	case strings.HasPrefix(model, "gpt-4"):
		return 30, 60
	case strings.HasPrefix(model, "gpt-3.5"):
		return 0.5, 1.5
	case strings.HasPrefix(model, "claude-opus"):
		return 15, 75
	case strings.HasPrefix(model, "claude-sonnet"):
		return 3, 15
	case strings.HasPrefix(model, "claude-haiku"):
		return 0.25, 1.25
	case strings.HasPrefix(model, "deepseek"):
		return 0.14, 0.28
	case strings.HasPrefix(model, "gemini"):
		return 1.25, 5
	default:
		return 1, 2
	}
}

// 健康检查
func (g *Gateway) Healthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "relayhub", "time": time.Now().Unix()})
}

// HealthLive 存活检查（轻量级，不查依赖）
func (g *Gateway) HealthLive(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "alive"})
}

// HealthReady 就绪检查（检查数据库与渠道是否可用）
func (g *Gateway) HealthReady(c *gin.Context) {
	channels, err := g.DB.ListActiveChannels()
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not ready", "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":          "ready",
		"channels":        len(channels),
		"service":         "relayhub",
		"time":            time.Now().Unix(),
	})
}

// MarshalKey 内部工具
func MarshalKey(v interface{}) []byte {
	b, _ := json.Marshal(v)
	return b
}

// hashKey 辅助
func hashKey(s string) string {
	return crypto.HashKey(s)
}
