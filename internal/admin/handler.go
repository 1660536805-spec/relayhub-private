package admin

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"relayhub/internal/crypto"
	"relayhub/internal/db"
	"relayhub/internal/models"
)

type Handler struct {
	DB            *db.DB
	MasterKey     []byte
	SessionSecret []byte
	CCSigningKey  []byte
	AdminUser     string
	AdminPassword string
	PublicBaseURL string
}

func New(database *db.DB, masterKey, sessionSecret, ccSigningKey []byte, adminUser, adminPassword, publicBaseURL string) *Handler {
	return &Handler{
		DB:             database,
		MasterKey:      masterKey,
		SessionSecret:  sessionSecret,
		CCSigningKey:   ccSigningKey,
		AdminUser:      adminUser,
		AdminPassword:  adminPassword,
		PublicBaseURL:  publicBaseURL,
	}
}

// Register 注册管理 API 路由
func (h *Handler) Register(r *gin.RouterGroup) {
	r.POST("/auth/setup", h.setup)
	r.POST("/auth/login", h.login)
	r.GET("/auth/me", h.me)

	// 渠道
	r.GET("/channels", h.listChannels)
	r.POST("/channels", h.createChannel)
	r.PUT("/channels/:id", h.updateChannel)
	r.DELETE("/channels/:id", h.deleteChannel)
	r.POST("/channels/:id/reset", h.resetChannel)

	// 令牌
	r.GET("/tokens", h.listTokens)
	r.POST("/tokens", h.createToken)
	r.PUT("/tokens/:id", h.updateToken)
	r.DELETE("/tokens/:id", h.deleteToken)

	// 所有可用模型（聚合所有渠道）
	r.GET("/all-models", h.allModels)

	// 日志与统计
	r.GET("/logs", h.listLogs)
	r.GET("/stats", h.stats)

	// cc-switch
	r.GET("/ccswitch/profiles", h.listCCProfiles)
	r.POST("/ccswitch/profiles", h.createCCProfile)

	// 健康
	r.GET("/healthz", h.healthz)
}

// ============ Auth ============

func (h *Handler) setup(c *gin.Context) {
	existing, _ := h.DB.GetAdmin(h.AdminUser)
	if existing != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "admin already initialized"})
		return
	}
	pwd := h.AdminPassword
	hashed, err := crypto.HashPassword(pwd)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if err := h.DB.UpsertAdmin(&models.AdminUser{Username: h.AdminUser, PasswordHash: hashed}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "admin initialized", "username": h.AdminUser, "password": pwd})
}

type loginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *Handler) login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	u, err := h.DB.GetAdmin(req.Username)
	if err != nil || u == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	if !crypto.VerifyPassword(u.PasswordHash, req.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	token, err := crypto.NewJWT(h.SessionSecret, u.Username, 24*time.Hour)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token, "username": u.Username})
}

func (h *Handler) me(c *gin.Context) {
	user, _ := c.Get("admin_user")
	c.JSON(http.StatusOK, gin.H{"username": user})
}

// ============ Channel ============

func (h *Handler) listChannels(c *gin.Context) {
	list, err := h.DB.ListChannels()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// 脱敏：不返回 api_key_enc
	for i := range list {
		list[i].APIKeyEnc = ""
	}
	c.JSON(http.StatusOK, gin.H{"data": list})
}

type channelReq struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	BaseURL      string `json:"base_url"`
	APIKey       string `json:"api_key"` // 明文，会加密
	Models       string `json:"models"`
	Weight       int    `json:"weight"`
	Priority     int    `json:"priority"`
	ModelMapping string `json:"model_mapping"`
}

func (h *Handler) createChannel(c *gin.Context) {
	var req channelReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Type == "" {
		req.Type = "openai-compatible"
	}
	if req.Weight <= 0 {
		req.Weight = 1
	}
	enc, err := crypto.Encrypt(h.MasterKey, []byte(req.APIKey))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ch := &models.Channel{
		Name: req.Name, Type: req.Type, BaseURL: req.BaseURL, APIKeyEnc: enc,
		Models: req.Models, Weight: req.Weight, Status: 1, Priority: req.Priority, ModelMapping: req.ModelMapping,
	}
	id, err := h.DB.CreateChannel(ch)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": id})
}

func (h *Handler) updateChannel(c *gin.Context) {
	id := parseInt64(c.Param("id"))
	ch, err := h.DB.GetChannel(id)
	if err != nil || ch == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "channel not found"})
		return
	}
	var req channelReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ch.Name = req.Name
	ch.Type = req.Type
	ch.BaseURL = req.BaseURL
	if req.APIKey != "" {
		enc, err := crypto.Encrypt(h.MasterKey, []byte(req.APIKey))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		ch.APIKeyEnc = enc
	}
	ch.Models = req.Models
	ch.Weight = req.Weight
	ch.Priority = req.Priority
	ch.ModelMapping = req.ModelMapping
	if err := h.DB.UpdateChannel(ch); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) deleteChannel(c *gin.Context) {
	id := parseInt64(c.Param("id"))
	if err := h.DB.DeleteChannel(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) resetChannel(c *gin.Context) {
	id := parseInt64(c.Param("id"))
	if err := h.DB.ResetChannel(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ============ Token ============

func (h *Handler) listTokens(c *gin.Context) {
	list, err := h.DB.ListTokens()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// 解密每个令牌的 key_enc，填入临时字段 Key 后返回（管理后台可见完整Key）
	for i := range list {
		if list[i].KeyEnc != "" {
			if b, derr := crypto.Decrypt(h.MasterKey, list[i].KeyEnc); derr == nil {
				list[i].Key = string(b)
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": list})
}

type tokenReq struct {
	Name          string  `json:"name"`
	Quota         int64   `json:"quota"` // 单位 0.001 USD
	ModelsAllowed string  `json:"models_allowed"`
	IPWhitelist   string  `json:"ip_whitelist"`
	ExpiresAt     *string `json:"expires_at"`
}

func (h *Handler) createToken(c *gin.Context) {
	var req tokenReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	key, err := crypto.NewTokenKey()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// 加密存明文，列表接口可随时解密显示
	keyEnc, err := crypto.Encrypt(h.MasterKey, []byte(key))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	var exp *time.Time
	if req.ExpiresAt != nil && *req.ExpiresAt != "" {
		t, err := time.Parse(time.RFC3339, *req.ExpiresAt)
		if err == nil {
			exp = &t
		}
	}
	t := &models.Token{
		Name: req.Name, KeyHash: crypto.HashKey(key), KeyEnc: keyEnc,
		Quota: req.Quota, ModelsAllowed: req.ModelsAllowed, IPWhitelist: req.IPWhitelist,
		ExpiresAt: exp, Status: 1,
	}
	id, err := h.DB.CreateToken(t)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": id, "key": key, "message": "key 已加密存储，可在列表中随时查看"})
}

func (h *Handler) updateToken(c *gin.Context) {
	id := parseInt64(c.Param("id"))
	t, err := h.DB.GetToken(id)
	if err != nil || t == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "token not found"})
		return
	}
	var req tokenReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	t.Name = req.Name
	t.Quota = req.Quota
	t.ModelsAllowed = req.ModelsAllowed
	t.IPWhitelist = req.IPWhitelist
	if req.ExpiresAt != nil && *req.ExpiresAt != "" {
		ex, err := time.Parse(time.RFC3339, *req.ExpiresAt)
		if err == nil {
			t.ExpiresAt = &ex
		}
	}
	if err := h.DB.UpdateToken(t); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) deleteToken(c *gin.Context) {
	id := parseInt64(c.Param("id"))
	if err := h.DB.DeleteToken(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ============ Logs / Stats ============

func (h *Handler) listLogs(c *gin.Context) {
	limit := parseIntQuery(c, "limit", 50)
	offset := parseIntQuery(c, "offset", 0)
	list, err := h.DB.ListLogs(limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": list})
}

func (h *Handler) stats(c *gin.Context) {
	s, err := h.DB.Stats24h()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, s)
}

// ============ cc-switch ============

type ccProfileReq struct {
	TokenID      int64  `json:"token_id"`
	Name         string `json:"name"`
	TargetApp    string `json:"target_app"`
	Models       string `json:"models"`
	DefaultModel string `json:"default_model"` // CC Switch 的 model 参数只接受单个模型
	TTLMinutes   int    `json:"ttl_minutes"`
	APIKey       string `json:"api_key"` // 明文令牌 key，由用户在创建令牌时保存；后端只校验 hash，不存储明文
}

func (h *Handler) createCCProfile(c *gin.Context) {
	var req ccProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.TTLMinutes <= 0 {
		req.TTLMinutes = 5
	}
	if !validApp(req.TargetApp) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid target_app"})
		return
	}
	if req.APIKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "api_key is required (paste the key shown when token was created)"})
		return
	}
	t, err := h.DB.GetToken(req.TokenID)
	if err != nil || t == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "token not found"})
		return
	}
	// 校验用户提供的明文 key 与数据库 hash 匹配
	if crypto.HashKey(req.APIKey) != t.KeyHash {
		c.JSON(http.StatusForbidden, gin.H{"error": "api_key does not match token"})
		return
	}
	// 如果没有指定默认模型，取 models 列表的第一个
	defaultModel := req.DefaultModel
	if defaultModel == "" && req.Models != "" {
		parts := strings.Split(req.Models, ",")
		defaultModel = strings.TrimSpace(parts[0])
	}

	exp := time.Now().Add(time.Duration(req.TTLMinutes) * time.Minute)
	profile := &models.CcSwitchProfile{
		TokenID: t.ID, Name: req.Name, TargetApp: req.TargetApp, Models: req.Models,
		ExpiresAt: exp,
	}
	// 生成签名（明文 key 仅用于签名，不持久化）
	payload := &crypto.CCSignedPayload{
		Name: req.Name, BaseURL: h.PublicBaseURL + "/v1", APIKey: req.APIKey,
		Models: req.Models, App: req.TargetApp, AutoActivate: true, ExpiresAt: exp,
	}
	sig, err := crypto.SignCCPayload(h.CCSigningKey, payload)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	profile.Signature = sig
	id, err := h.DB.CreateCcSwitchProfile(profile)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// 直接返回链接（含明文 key），因为这是用户主动生成的部署链接
	// model 参数只放单个默认模型（CC Switch V1 协议要求）
	link := buildCCSwitchLink(req.Name, h.PublicBaseURL+"/v1", req.APIKey, defaultModel, req.TargetApp, true, exp, sig)
	c.JSON(http.StatusOK, gin.H{"id": id, "link": link, "expires_at": exp, "default_model": defaultModel})
}

func (h *Handler) listCCProfiles(c *gin.Context) {
	list, err := h.DB.ListCcSwitchProfiles()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": list})
}

// getCCProfileLink 不再支持（安全设计：明文 key 不持久化，无法重新生成链接）
// 用户如需新链接，请重新调用 POST /api/ccswitch/profiles 并提供 api_key

func (h *Handler) healthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// allModels 返回所有渠道的模型聚合列表（供前端勾选用）
// 对于 model_mapping 中的 key（别名），标出 alias_of 和真实映射
func (h *Handler) allModels(c *gin.Context) {
	channels, err := h.DB.ListActiveChannels()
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
		// 解析模型映射（如果有）
		mapping := map[string]string{}
		if ch.ModelMapping != "" {
			_ = json.Unmarshal([]byte(ch.ModelMapping), &mapping)
		}
		for _, m := range strings.Split(ch.Models, ",") {
			m = strings.TrimSpace(m)
			if m != "" && !seen[m] {
				seen[m] = true
				entry := gin.H{
					"id":       m,
					"channel":  ch.Name,
					"is_alias": false,
				}
				if aliasTarget, ok := mapping[m]; ok && aliasTarget != m {
					entry["is_alias"] = true
					entry["alias_of"] = aliasTarget
				}
				data = append(data, entry)
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": data})
}

// ============ helpers ============

func parseInt64(s string) int64 {
	var n int64
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return 0
		}
		n = n*10 + int64(ch-'0')
	}
	return n
}

func parseIntQuery(c *gin.Context, key string, def int) int {
	v := c.Query(key)
	if v == "" {
		return def
	}
	return int(parseInt64(v))
}

func validApp(app string) bool {
	for _, a := range []string{"claude-code", "codex", "gemini-cli", "cursor", "opencode"} {
		if a == app {
			return true
		}
	}
	return false
}

// appMap 将 RelayHub 内部 app 名称映射为 cc-switch 协议的 app 值
var appMap = map[string]string{
	"claude-code":  "claude",
	"codex":        "codex",
	"gemini-cli":   "gemini",
	"cursor":       "opencode",
	"opencode":     "opencode",
}

// buildCCSwitchLink 按 cc-switch V1 深度链接协议生成链接
// 协议规范: https://github.com/farion1231/cc-switch/blob/main/docs/user-manual/en/5-faq/5.3-deeplink.md
// 格式: ccswitch://v1/import?resource=provider&app={app}&name={name}&endpoint={url}&apiKey={key}&model={model}
// 注意：model 参数只接受单个默认模型，不是逗号分隔列表
func buildCCSwitchLink(name, baseURL, apiKey, defaultModel, app string, autoActivate bool, expiresAt time.Time, sig string) string {
	ccApp := appMap[app]
	if ccApp == "" {
		ccApp = app
	}

	params := url.Values{}
	params.Set("resource", "provider")
	params.Set("app", ccApp)
	params.Set("name", name)
	params.Set("endpoint", baseURL)
	params.Set("apiKey", apiKey)

	// model 参数只放单个默认模型（CC Switch V1 协议规定 model 是单个值）
	if defaultModel != "" {
		params.Set("model", defaultModel)
	}

	if autoActivate {
		params.Set("enabled", "true")
	}

	// 附加签名与过期时间（cc-switch 未规定此参数，作为扩展透传）
	params.Set("sig", sig)
	params.Set("expires", expiresAt.Format(time.RFC3339))

	return "ccswitch://v1/import?" + params.Encode()
}
