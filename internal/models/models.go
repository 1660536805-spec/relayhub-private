package models

import "time"

// Channel 上游渠道（一个上游供应商的一组配置）
type Channel struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Type        string    `json:"type"` // openai-compatible | anthropic | gemini
	BaseURL     string    `json:"base_url"`
	APIKeyEnc   string    `json:"-"`    // AES-256-GCM 加密后的密文
	Models      string    `json:"models"` // 逗号分隔
	Weight      int       `json:"weight"`
	Status      int       `json:"status"` // 0=禁用 1=启用 2=熔断
	FailCount   int       `json:"fail_count"`
	Priority    int       `json:"priority"`
	ModelMapping string   `json:"model_mapping,omitempty"` // JSON: {"对外名":"上游名"}
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Channel) TableName() string { return "channels" }

// Token 下游令牌（对外分发的子密钥）
// 安全设计：KeyHash 存 SHA-256 用于校验；KeyEnc 存 AES-256-GCM 加密明文，
// 管理后台列表可解密显示完整 Key，方便用户复制使用。
type Token struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	KeyHash       string     `json:"-"`    // SHA-256 hash，用于校验
	KeyEnc        string     `json:"-"`    // AES-256-GCM 加密后的明文
	Key           string     `json:"key,omitempty"` // 仅在列表返回时临时填充（解密后），不存库
	Quota         int64      `json:"quota"` // 单位：0.001 USD，即毫
	UsedQuota     int64      `json:"used_quota"`
	ModelsAllowed string     `json:"models_allowed"` // 逗号分隔，空表示全部
	IPWhitelist   string     `json:"ip_whitelist,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	Status        int        `json:"status"` // 0=禁用 1=启用
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (Token) TableName() string { return "tokens" }

// Log 调用日志
type Log struct {
	ID              int64     `json:"id"`
	TokenID         int64     `json:"token_id"`
	TokenName       string    `json:"token_name"`
	ChannelID       int64     `json:"channel_id"`
	ChannelName     string    `json:"channel_name"`
	Model           string    `json:"model"`
	PromptTokens    int       `json:"prompt_tokens"`
	CompletionTokens int      `json:"completion_tokens"`
	TotalTokens     int       `json:"total_tokens"`
	Cost            float64   `json:"cost"` // 单位 USD
	LatencyMs       int64     `json:"latency_ms"`
	Status          int       `json:"status"` // 0=失败 1=成功
	ErrorCode       string    `json:"error_code,omitempty"`
	ErrorMessage    string    `json:"error_message,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

func (Log) TableName() string { return "logs" }

// CcSwitchProfile cc-switch 一键部署配置
type CcSwitchProfile struct {
	ID           int64      `json:"id"`
	TokenID      int64      `json:"token_id"`
	TokenKey     string     `json:"-"` // 不返回原始 key，只在生成链接时用
	Name         string     `json:"name"`
	TargetApp    string     `json:"target_app"` // claude-code | codex | gemini-cli | cursor | opencode
	Models       string     `json:"models"`
	Signature    string     `json:"signature"`
	ExpiresAt    time.Time  `json:"expires_at"`
	Activated    bool       `json:"activated"`
	CreatedAt    time.Time  `json:"created_at"`
}

func (CcSwitchProfile) TableName() string { return "ccswitch_profiles" }

// AdminUser 管理员账号
type AdminUser struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

func (AdminUser) TableName() string { return "admin_users" }
