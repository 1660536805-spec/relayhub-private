package gateway

// Responses API 适配层（完整双向协议转换）
// Codex CLI 使用 OpenAI Responses API（/v1/responses），而非 chat/completions
// 本模块负责双向完整转换：
//   1. 请求侧 (Responses → Chat)：
//      - input 消息数组中的 input_text → message.content
//      - tool_use content part → assistant message.tool_calls (嵌套格式)
//      - tool_result content part → role=tool 消息 (带 tool_call_id)
//      - instructions → system 消息
//      - tools 扁平 → 嵌套格式
//      - tool_choice 扁平 → 嵌套格式
//      - max_output_tokens → max_completion_tokens
//   2. 响应侧 (Chat → Responses)：
//      - 文本内容 → output_text delta 事件
//      - tool_calls → function_call output_item 事件
//      - 完整事件序列（否则 Codex 报 stream disconnected）

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"relayhub/internal/channel"
	"relayhub/internal/models"
)

// 调试日志开关（可通过 RELAYHUB_DEBUG_RESPONSES=1 打开）
var debugResponses = false

func init() {
	if getenvBool("RELAYHUB_DEBUG_RESPONSES") {
		debugResponses = true
	}
}

func getenvBool(k string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(k)))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

// ===== 请求侧：Responses → Chat =====

// responsesReq 原始请求结构
type responsesReq struct {
	Model        string      `json:"model"`
	Input        interface{} `json:"input"`
	Stream       bool        `json:"stream"`
	Instructions string      `json:"instructions"`
}

// handleResponses 处理 /v1/responses 请求
func (g *Gateway) handleResponses(c *gin.Context) {
	start := time.Now()

	// 读取请求体
	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	c.Request.Body.Close()

	var req responsesReq
	if err := json.Unmarshal(bodyBytes, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON"})
		return
	}
	if req.Model == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "model is required"})
		return
	}

	// 原始 JSON map（用于参数提取）
	var rawMap map[string]interface{}
	_ = json.Unmarshal(bodyBytes, &rawMap)

	if debugResponses {
		// 仅打印摘要，不打印 key/完整文本
		toolsCount := 0
		if t, ok := rawMap["tools"]; ok {
			if arr, ok := t.([]interface{}); ok {
				toolsCount = len(arr)
			}
		}
		inputLen := 0
		switch v := req.Input.(type) {
		case string:
			inputLen = len(v)
		case []interface{}:
			inputLen = len(v)
		}
		log.Printf("[DEBUG responses] model=%s stream=%v tools=%d input_items=%d",
			req.Model, req.Stream, toolsCount, inputLen)
	}

	// 校验令牌模型权限（兼容别名：勾了真实模型=允许其别名，反之亦然）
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

	// 【关键】完整转换 Responses input → Chat messages
	messages := convertInputToMessages(req.Input, req.Instructions)
	if debugResponses {
		log.Printf("[DEBUG responses] → chat messages count=%d", len(messages))
		for i, m := range messages {
			role, _ := m["role"].(string)
			cnt := 0
			if c, ok := m["content"]; ok && c != nil {
				if s, ok := c.(string); ok {
					cnt = len(s)
				} else {
					b, _ := json.Marshal(c)
					cnt = len(b)
				}
			}
			tc, _ := m["tool_calls"]
			tci, _ := m["tool_call_id"]
			log.Printf("[DEBUG responses]   msg[%d] role=%s content_len=%d has_tool_calls=%v tool_call_id=%v",
				i, role, cnt, tc != nil, tci)
		}
	}

	// 构造 chat/completions 请求
	chatReqBody := map[string]interface{}{
		"model":    req.Model,
		"messages": messages,
		"stream":   req.Stream,
	}

	// 参数映射与透传
	if rawMap != nil {
		// max_output_tokens (Responses) → max_completion_tokens (Chat)
		if maxOut, ok := rawMap["max_output_tokens"]; ok {
			chatReqBody["max_completion_tokens"] = maxOut
		}
		// 其他常用参数透传
		for _, k := range []string{"temperature", "top_p", "max_tokens", "max_completion_tokens", "reasoning"} {
			if v, ok := rawMap[k]; ok {
				chatReqBody[k] = v
			}
		}
		// tools 格式转换
		if tools, ok := rawMap["tools"]; ok {
			converted := convertToolsToChatFormat(tools)
			if len(converted) > 0 {
				chatReqBody["tools"] = converted
			}
		}
		// tool_choice 格式转换（与 tools 同理：扁平→嵌套）
		if tc, ok := rawMap["tool_choice"]; ok {
			chatReqBody["tool_choice"] = convertToolChoice(tc)
		}
	}

	chatBody, err := json.Marshal(chatReqBody)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "marshal failed: " + err.Error()})
		return
	}

	// 尝试多个渠道
	var lastErr error
	for attempt := 0; attempt <= g.Router.MaxRetry; attempt++ {
		ch, err := g.Router.Select(req.Model)
		if err != nil {
			lastErr = err
			break
		}

		decKey, err := g.Router.GetDecryptedKey(ch)
		if err != nil {
			lastErr = err
			continue
		}

		// 模型名映射
		upstreamModel := g.Router.MapModel(ch, req.Model)
		upstreamBody, err := replaceModel(chatBody, upstreamModel)
		if err != nil {
			lastErr = err
			continue
		}

		// 构造上游 chat/completions 请求
		url := strings.TrimRight(ch.BaseURL, "/") + "/chat/completions"
		httpReq, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, url, bytes.NewReader(upstreamBody))
		if err != nil {
			lastErr = err
			continue
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+decKey)
		if v := c.GetHeader("OpenAI-Beta"); v != "" {
			httpReq.Header.Set("OpenAI-Beta", v)
		}

		resp, err := g.Router.Client.Do(httpReq)
		if err != nil {
			lastErr = err
			g.Router.MarkFailure(ch)
			g.logCall(c, ch, req.Model, 0, 0, 0, time.Since(start), "network_error", err.Error())
			continue
		}

		if resp.StatusCode >= 500 {
			errBody, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			lastErr = fmt.Errorf("upstream %d: %s", resp.StatusCode, string(truncate(errBody, 200)))
			g.Router.MarkFailure(ch)
			g.logCall(c, ch, req.Model, 0, 0, 0, time.Since(start), "upstream_5xx", lastErr.Error())
			continue
		}

		if resp.StatusCode >= 400 {
			errBody, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			g.Router.MarkFailure(ch)
			g.logCall(c, ch, req.Model, 0, 0, 0, time.Since(start), "upstream_4xx", string(truncate(errBody, 300)))
			if debugResponses {
				log.Printf("[DEBUG responses] upstream 4xx: %s", string(truncate(errBody, 500)))
			}
			c.Data(resp.StatusCode, "application/json", errBody)
			return
		}

		// 2xx
		g.Router.MarkSuccess(ch)

		if req.Stream {
			g.streamChatToResponses(c, resp, ch, req.Model, start)
		} else {
			g.nonStreamChatToResponses(c, resp, ch, req.Model, start)
		}
		return
	}

	c.JSON(http.StatusBadGateway, gin.H{"error": fmt.Sprintf("all channels failed: %v", lastErr)})
}

func truncate(b []byte, n int) []byte {
	if len(b) <= n {
		return b
	}
	out := make([]byte, n+3)
	copy(out, b[:n])
	copy(out[n:], []byte("..."))
	return out
}

// convertInputToMessages 将 Responses input + instructions 转为 chat messages
//
// 完整映射：
//   - instructions → 前置 system 消息
//   - {role:"system"|"developer"|"user", content: string | [{type:"input_text",text:..}]} → role 对应的 chat message (content 字符串)
//   - {role:"assistant", content: [{type:"output_text",text:..}, {type:"tool_use",id,name,input:..}]} →
//       assistant message with {content, tool_calls:[{id,type:"function",function:{name,arguments}}]}
//   - {role:"user", content: [{type:"tool_result",call_id,output:..}]} →
//       role:"tool" message with {tool_call_id, content(output)}
func convertInputToMessages(input interface{}, instructions string) []map[string]interface{} {
	var messages []map[string]interface{}

	if instructions != "" {
		messages = append(messages, map[string]interface{}{
			"role":    "system",
			"content": instructions,
		})
	}

	switch v := input.(type) {
	case string:
		messages = append(messages, map[string]interface{}{
			"role":    "user",
			"content": v,
		})
		return messages
	case []interface{}:
		for _, item := range v {
			m, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			role, _ := m["role"].(string)
			if role == "" {
				role = "user"
			}
			if role == "developer" {
				role = "system"
			}

			content := m["content"]
			parts, isParts := content.([]interface{})

			if !isParts {
				// 纯字符串或空 — 直接作为文本消息
				messages = append(messages, map[string]interface{}{
					"role":    role,
					"content": asString(content),
				})
				continue
			}

			// content 是 parts 数组 — 根据 role 与 part type 拆分
			switch role {
			case "assistant":
				chatMsg := map[string]interface{}{
					"role": "assistant",
				}
				var textBuf strings.Builder
				var toolCalls []map[string]interface{}
				for _, p := range parts {
					pm, ok := p.(map[string]interface{})
					if !ok {
						continue
					}
					ptype, _ := pm["type"].(string)
					switch ptype {
					case "output_text", "text":
						if s, ok := pm["text"].(string); ok {
							textBuf.WriteString(s)
						}
					case "tool_use":
						id, _ := pm["id"].(string)
						name, _ := pm["name"].(string)
						// input 可能是字符串或对象 → 一律转 JSON 字符串作为 arguments
						argsBytes, _ := json.Marshal(pm["input"])
						var argsStr string
						if pm["input"] != nil {
							if s, ok := pm["input"].(string); ok {
								argsStr = s
							} else {
								argsStr = string(argsBytes)
							}
						} else {
							argsStr = "{}"
						}
						if id == "" {
							id = "call_" + fmt.Sprintf("%d", time.Now().UnixNano())
						}
						toolCalls = append(toolCalls, map[string]interface{}{
							"id":   id,
							"type": "function",
							"function": map[string]interface{}{
								"name":      name,
								"arguments": argsStr,
							},
						})
					}
				}
				if textBuf.Len() > 0 {
					chatMsg["content"] = textBuf.String()
				} else {
					chatMsg["content"] = nil
				}
				if len(toolCalls) > 0 {
					chatMsg["tool_calls"] = toolCalls
				}
				messages = append(messages, chatMsg)

			case "user":
				// user 的 parts 里可能混有 input_text 与 tool_result
				// - input_text 合并为一条 user 消息
				// - tool_result 每条拆为一条 role=tool 消息
				var textBuf strings.Builder
				for _, p := range parts {
					pm, ok := p.(map[string]interface{})
					if !ok {
						continue
					}
					ptype, _ := pm["type"].(string)
					switch ptype {
					case "input_text", "text":
						if s, ok := pm["text"].(string); ok {
							textBuf.WriteString(s)
						}
					case "output_text":
						if s, ok := pm["text"].(string); ok {
							textBuf.WriteString(s)
						}
					case "tool_result":
						callID, _ := pm["call_id"].(string)
						output := pm["output"]
						var outputStr string
						if output != nil {
							if s, ok := output.(string); ok {
								outputStr = s
							} else {
								b, _ := json.Marshal(output)
								outputStr = string(b)
							}
						}
						if callID != "" {
							messages = append(messages, map[string]interface{}{
								"role":         "tool",
								"tool_call_id": callID,
								"content":      outputStr,
							})
						}
					}
				}
				if textBuf.Len() > 0 {
					messages = append(messages, map[string]interface{}{
						"role":    "user",
						"content": textBuf.String(),
					})
				}

			default: // system/developer(已转system)/其他
				var sb strings.Builder
				for _, p := range parts {
					pm, ok := p.(map[string]interface{})
					if !ok {
						continue
					}
					ptype, _ := pm["type"].(string)
					if ptype == "input_text" || ptype == "text" {
						if s, ok := pm["text"].(string); ok {
							sb.WriteString(s)
						}
					}
				}
				messages = append(messages, map[string]interface{}{
					"role":    role,
					"content": sb.String(),
				})
			}
		}
	}

	return messages
}

func asString(v interface{}) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

// convertToolsToChatFormat Responses tools → Chat tools
// 规则：
//   - 仅保留 type=function 或 type=namespace（含子工具），其余（mcp/file_search/等）直接丢弃（上游 DeepSeek 不支持）
//   - 对 Responses 扁平函数工具：{type:"function",name,description,parameters,strict} → {type:"function",function:{name,description,parameters,strict}}
//   - 对 namespace 类型（cc-switch 分组容器）：展开其 namespaces / tools，递归提取所有 function 类型子工具
//   - 已经是 chat/completions 嵌套格式（含 function 字段）的原样保留
func convertToolsToChatFormat(tools interface{}) []map[string]interface{} {
	arr, ok := tools.([]interface{})
	if !ok {
		return nil
	}
	var out []map[string]interface{}
	for _, item := range arr {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		t, _ := m["type"].(string)

		// namespace 类型（cc-switch v0.121+）：展开其工具数组
		if t == "namespace" {
			// namespace 通常内含 namespaces map 或 tools 数组
			if nss, ok := m["namespaces"].(map[string]interface{}); ok {
				for _, nsVal := range nss {
					if nsMap, ok := nsVal.(map[string]interface{}); ok {
						if nsTools, ok := nsMap["tools"]; ok {
							out = append(out, convertToolsToChatFormat(nsTools)...)
						}
					}
				}
			}
			if subTools, ok := m["tools"]; ok {
				out = append(out, convertToolsToChatFormat(subTools)...)
			}
			continue
		}

		if t == "" {
			t = "function"
		}
		if t != "function" {
			// 上游不支持的类型（file_search/mcp/...）丢弃
			continue
		}

		// 已是嵌套格式 → 保留
		if _, hasFn := m["function"]; hasFn {
			out = append(out, m)
			continue
		}

		// 扁平 → 嵌套
		fn := map[string]interface{}{}
		for _, k := range []string{"name", "description", "parameters", "strict"} {
			if v, ok := m[k]; ok {
				fn[k] = v
			}
		}
		out = append(out, map[string]interface{}{
			"type":     "function",
			"function": fn,
		})
	}
	return out
}

// convertToolChoice Responses tool_choice → Chat tool_choice
//   "none"/"required"/"auto" → 原样
//   {type:"function", name:"x"} → {type:"function", function:{name:"x"}}
//   {type:"file_search"} 等上游不支持类型 → 降级为 "auto"
func convertToolChoice(tc interface{}) interface{} {
	if s, ok := tc.(string); ok {
		return s
	}
	m, ok := tc.(map[string]interface{})
	if !ok {
		return "auto"
	}
	t, _ := m["type"].(string)
	if t == "function" {
		name, _ := m["name"].(string)
		return map[string]interface{}{
			"type": "function",
			"function": map[string]interface{}{
				"name": name,
			},
		}
	}
	// 其他类型降级为 auto
	return "auto"
}

// ===== 响应侧：Chat → Responses =====

// nonStreamChatToResponses 非流式转换
func (g *Gateway) nonStreamChatToResponses(c *gin.Context, resp *http.Response, ch *models.Channel, model string, start time.Time) {
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "read upstream body: " + err.Error()})
		return
	}
	if debugResponses {
		log.Printf("[DEBUG responses] upstream non-stream body len=%d", len(body))
	}

	var chatResp struct {
		ID      string `json:"id"`
		Model   string `json:"model"`
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Role      string `json:"role"`
				Content   string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Type     string `json:"type"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage *channel.Usage `json:"usage"`
	}
	_ = json.Unmarshal(body, &chatResp)

	if len(chatResp.Choices) == 0 {
		c.JSON(http.StatusBadGateway, gin.H{"error": "empty choices from upstream"})
		return
	}
	choice := chatResp.Choices[0]

	// 构造 Responses output items
	outputs := []gin.H{}
	itemID := "msg_" + fmt.Sprintf("%d", time.Now().UnixNano())

	msgContent := []gin.H{}
	if choice.Message.Content != "" {
		msgContent = append(msgContent, gin.H{
			"type": "output_text",
			"text": choice.Message.Content,
			"id":   "cp_" + fmt.Sprintf("%d", time.Now().UnixNano()),
		})
	}
	// tool_calls → function_call content parts
	for i, tc := range choice.Message.ToolCalls {
		_ = i
		var inputMap interface{}
		if tc.Function.Arguments != "" {
			_ = json.Unmarshal([]byte(tc.Function.Arguments), &inputMap)
		}
		if inputMap == nil {
			inputMap = map[string]interface{}{}
		}
		msgContent = append(msgContent, gin.H{
			"type": "function_call",
			"id":   tc.ID,
			"name": tc.Function.Name,
			"call_id": tc.ID,
			"input":  inputMap,
		})
	}
	outputs = append(outputs, gin.H{
		"id":      itemID,
		"type":    "message",
		"role":    "assistant",
		"status":  "completed",
		"content": msgContent,
	})

	respID := chatResp.ID
	if respID == "" {
		respID = "resp_" + fmt.Sprintf("%d", time.Now().UnixNano())
	}
	createdAt := time.Now().Unix()
	completedResp := gin.H{
		"id":         respID,
		"object":     "response",
		"model":      model,
		"created_at": createdAt,
		"status":     "completed",
		"output":     outputs,
	}
	if chatResp.Usage != nil {
		completedResp["usage"] = gin.H{
			"input_tokens":  chatResp.Usage.PromptTokens,
			"output_tokens": chatResp.Usage.CompletionTokens,
			"total_tokens":  chatResp.Usage.PromptTokens + chatResp.Usage.CompletionTokens,
		}
	}

	// 计费
	var pt, ct int
	var cost float64
	if chatResp.Usage != nil {
		pt = chatResp.Usage.PromptTokens
		ct = chatResp.Usage.CompletionTokens
		cost = estimateCost(model, pt, ct)
	}
	g.logCall(c, ch, model, pt, ct, cost, time.Since(start), "", "")

	c.JSON(http.StatusOK, completedResp)
}

// streamChatToResponses 流式转换（完整事件序列 + tool_calls 映射）
func (g *Gateway) streamChatToResponses(c *gin.Context, resp *http.Response, ch *models.Channel, model string, start time.Time) {
	defer resp.Body.Close()

	// SSE 头
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)
	flusher, _ := c.Writer.(http.Flusher)

	respID := "resp_" + fmt.Sprintf("%d", time.Now().UnixNano())
	itemID := "msg_" + fmt.Sprintf("%d", time.Now().UnixNano()+1)
	createdAt := time.Now().Unix()

	// ---- 事件 1: response.created ----
	writeSSE(c.Writer, "response.created", gin.H{
		"type": "response.created",
		"response": gin.H{
			"id":         respID,
			"object":     "response",
			"model":      model,
			"created_at": createdAt,
			"status":     "in_progress",
			"output":     []interface{}{},
		},
	})
	if flusher != nil {
		flusher.Flush()
	}

	// ---- 事件 2: response.in_progress ----
	writeSSE(c.Writer, "response.in_progress", gin.H{
		"type": "response.in_progress",
		"response": gin.H{
			"id":     respID,
			"status": "in_progress",
		},
	})
	if flusher != nil {
		flusher.Flush()
	}

	// ---- 事件 3: output_item.added ----
	writeSSE(c.Writer, "response.output_item.added", gin.H{
		"type":         "response.output_item.added",
		"output_index": 0,
		"item": gin.H{
			"id":      itemID,
			"type":    "message",
			"role":    "assistant",
			"status":  "in_progress",
			"content": []interface{}{},
		},
	})
	if flusher != nil {
		flusher.Flush()
	}

	// ---- 内容输出占位 + tool_calls 跟踪 ----
	type textPart struct {
		partID string
		index  int
	}
	type callPart struct {
		partID    string
		index     int
		id        string
		name      string
		callID    string
		arguments strings.Builder
	}

	var firstText *textPart
	var toolCalls []*callPart
	// 按 chat choice 的 tool_calls.index 映射
	callByIndex := map[int]*callPart{}

	contentIndex := 0

	// 读取上游 SSE
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 1024*1024), 10*1024*1024)

	var fullText strings.Builder
	var pt, ct int

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}

		// 解析 chunk — 通用 JSON
		var chunk map[string]interface{}
		if json.Unmarshal([]byte(data), &chunk) != nil {
			continue
		}
		choicesArr, _ := chunk["choices"].([]interface{})
		if len(choicesArr) == 0 {
			// 可能是 usage chunk
			if usage, ok := chunk["usage"]; ok && usage != nil {
				if u, ok := usage.(map[string]interface{}); ok {
					if v, ok := u["prompt_tokens"].(float64); ok {
						pt = int(v)
					}
					if v, ok := u["completion_tokens"].(float64); ok {
						ct = int(v)
					}
				}
			}
			continue
		}
		ch0, _ := choicesArr[0].(map[string]interface{})
		delta, _ := ch0["delta"].(map[string]interface{})

		// 文本增量
		if delta != nil {
			if content, ok := delta["content"].(string); ok && content != "" {
				if firstText == nil {
					// 首次出现文本 → 添加 output_text content part
					partID := "cp_" + fmt.Sprintf("%d", time.Now().UnixNano())
					firstText = &textPart{partID: partID, index: contentIndex}
					writeSSE(c.Writer, "response.content_part.added", gin.H{
						"type":          "response.content_part.added",
						"item_id":       itemID,
						"output_index":  0,
						"content_index": contentIndex,
						"part": gin.H{
							"type": "output_text",
							"text": "",
							"id":   partID,
						},
					})
					if flusher != nil {
						flusher.Flush()
					}
					contentIndex++
				}
				fullText.WriteString(content)
				writeSSE(c.Writer, "response.output_text.delta", gin.H{
					"type":          "response.output_text.delta",
					"item_id":       itemID,
					"output_index":  0,
					"content_index": firstText.index,
					"delta":         content,
				})
				if flusher != nil {
					flusher.Flush()
				}
			}

			// tool_calls delta
			if tcArr, ok := delta["tool_calls"].([]interface{}); ok {
				for _, tci := range tcArr {
					tcm, _ := tci.(map[string]interface{})
					var idxFloat float64
					if f, ok := tcm["index"].(float64); ok {
						idxFloat = f
					}
					idx := int(idxFloat)

					cp, exists := callByIndex[idx]
					if !exists {
						id, _ := tcm["id"].(string)
						callID := id
						if id == "" {
							id = "call_" + fmt.Sprintf("%d", time.Now().UnixNano())
							callID = id
						}
						fnMap, _ := tcm["function"].(map[string]interface{})
						name := ""
						if fnMap != nil {
							name, _ = fnMap["name"].(string)
						}
						partID := "fc_" + fmt.Sprintf("%d", time.Now().UnixNano())
						cp = &callPart{
							partID: partID,
							index:  contentIndex,
							id:     id,
							callID: callID,
							name:   name,
						}
						callByIndex[idx] = cp
						toolCalls = append(toolCalls, cp)
						writeSSE(c.Writer, "response.content_part.added", gin.H{
							"type":          "response.content_part.added",
							"item_id":       itemID,
							"output_index":  0,
							"content_index": contentIndex,
							"part": gin.H{
								"type":    "function_call",
								"id":      id,
								"call_id": callID,
								"name":    name,
								"input":   map[string]interface{}{},
							},
						})
						if flusher != nil {
							flusher.Flush()
						}
						contentIndex++
					}
					// arguments 增量累积
					fnMap, _ := tcm["function"].(map[string]interface{})
					if fnMap != nil {
						if argDelta, ok := fnMap["arguments"].(string); ok && argDelta != "" {
							cp.arguments.WriteString(argDelta)
						}
					}
				}
			}
		}
	}

	// ---- content_part.done ----
	if firstText != nil {
		writeSSE(c.Writer, "response.content_part.done", gin.H{
			"type":          "response.content_part.done",
			"item_id":       itemID,
			"output_index":  0,
			"content_index": firstText.index,
			"part": gin.H{
				"type": "output_text",
				"text": fullText.String(),
				"id":   firstText.partID,
			},
		})
		if flusher != nil {
			flusher.Flush()
		}
	}
	for _, cp := range toolCalls {
		var inputObj interface{}
		if cp.arguments.Len() > 0 {
			raw := cp.arguments.String()
			if err := json.Unmarshal([]byte(raw), &inputObj); err != nil {
				// arguments 不是合法 JSON，可能是尚未拼完的字符串，保留原文
				inputObj = raw
			}
		}
		if inputObj == nil {
			inputObj = map[string]interface{}{}
		}
		writeSSE(c.Writer, "response.content_part.done", gin.H{
			"type":          "response.content_part.done",
			"item_id":       itemID,
			"output_index":  0,
			"content_index": cp.index,
			"part": gin.H{
				"type":    "function_call",
				"id":      cp.id,
				"call_id": cp.callID,
				"name":    cp.name,
				"input":   inputObj,
			},
		})
		if flusher != nil {
			flusher.Flush()
		}
	}

	// ---- output_item.done ----
	doneContent := []gin.H{}
	if firstText != nil {
		doneContent = append(doneContent, gin.H{
			"type": "output_text",
			"text": fullText.String(),
			"id":   firstText.partID,
		})
	}
	for _, cp := range toolCalls {
		var inputObj interface{}
		if cp.arguments.Len() > 0 {
			_ = json.Unmarshal([]byte(cp.arguments.String()), &inputObj)
		}
		if inputObj == nil {
			inputObj = map[string]interface{}{}
		}
		doneContent = append(doneContent, gin.H{
			"type":    "function_call",
			"id":      cp.id,
			"call_id": cp.callID,
			"name":    cp.name,
			"input":   inputObj,
		})
	}
	writeSSE(c.Writer, "response.output_item.done", gin.H{
		"type":         "response.output_item.done",
		"output_index": 0,
		"item": gin.H{
			"id":      itemID,
			"type":    "message",
			"role":    "assistant",
			"status":  "completed",
			"content": doneContent,
		},
	})
	if flusher != nil {
		flusher.Flush()
	}

	// ---- response.completed（关键事件） ----
	completedResp := gin.H{
		"id":         respID,
		"object":     "response",
		"model":      model,
		"created_at": createdAt,
		"status":     "completed",
		"output": []gin.H{
			{
				"id":      itemID,
				"type":    "message",
				"role":    "assistant",
				"status":  "completed",
				"content": doneContent,
			},
		},
	}
	if pt > 0 || ct > 0 {
		completedResp["usage"] = gin.H{
			"input_tokens":  pt,
			"output_tokens": ct,
			"total_tokens":  pt + ct,
		}
	}
	writeSSE(c.Writer, "response.completed", gin.H{
		"type":     "response.completed",
		"response": completedResp,
	})
	if flusher != nil {
		flusher.Flush()
	}

	// 计费
	cost := estimateCost(model, pt, ct)
	g.logCall(c, ch, model, pt, ct, cost, time.Since(start), "", "")
}

// writeSSE 写入 SSE 事件
func writeSSE(w io.Writer, eventType string, data interface{}) {
	jsonBytes, err := json.Marshal(data)
	if err != nil {
		log.Printf("marshal SSE event failed: %v", err)
		return
	}
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", eventType, string(jsonBytes))
}
