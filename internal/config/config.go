package config

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Config 全局配置
type Config struct {
	// 服务器
	HTTPPort string
	DataDir  string

	// 数据库
	DBPath string

	// 安全
	// MasterKey 用于加密上游渠道的原始 API Key（AES-256-GCM）
	// 首次启动若未设置，会随机生成并持久化到 data_dir/.master_key
	MasterKey []byte
	// SessionSecret 用于 JWT 签名
	SessionSecret []byte
	// CCSigningKey 用于 ccswitch:// 深度链接的 HMAC 签名
	CCSigningKey []byte

	// 默认管理员
	AdminUser     string
	AdminPassword string

	// 网关
	RequestTimeout time.Duration
	MaxRetry       int

	// 外部访问地址（用于生成 ccswitch:// 链接里的 base_url）
	PublicBaseURL string
}

func Load() (*Config, error) {
	dataDir := envOr("RELAYHUB_DATA_DIR", filepath.Join(os.Getenv("HOME"), ".relayhub"))
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}

	cfg := &Config{
		HTTPPort:       envOr("RELAYHUB_PORT", envOr("PORT", "3000")),
		DataDir:        dataDir,
		DBPath:         filepath.Join(dataDir, "relayhub.db"),
		AdminUser:      envOr("RELAYHUB_ADMIN_USER", "admin"),
		AdminPassword:  envOr("RELAYHUB_ADMIN_PASSWORD", ""),
		RequestTimeout: 120 * time.Second,
		MaxRetry:       2,
		PublicBaseURL:  envOr("RELAYHUB_PUBLIC_URL", ""),
	}

	// MasterKey
	mkPath := filepath.Join(dataDir, ".master_key")
	if mk, err := os.ReadFile(mkPath); err == nil && len(mk) == 32 {
		cfg.MasterKey = mk
	} else {
		mk := make([]byte, 32)
		if _, err := rand.Read(mk); err != nil {
			return nil, err
		}
		if err := os.WriteFile(mkPath, mk, 0o600); err != nil {
			return nil, err
		}
		cfg.MasterKey = mk
	}

	// SessionSecret
	ssPath := filepath.Join(dataDir, ".session_secret")
	if ss, err := os.ReadFile(ssPath); err == nil && len(ss) >= 32 {
		cfg.SessionSecret = ss[:32]
	} else {
		ss := make([]byte, 32)
		if _, err := rand.Read(ss); err != nil {
			return nil, err
		}
		if err := os.WriteFile(ssPath, ss, 0o600); err != nil {
			return nil, err
		}
		cfg.SessionSecret = ss
	}

	// CCSigningKey
	ccPath := filepath.Join(dataDir, ".cc_signing_key")
	if ck, err := os.ReadFile(ccPath); err == nil && len(ck) >= 32 {
		cfg.CCSigningKey = ck[:32]
	} else {
		ck := make([]byte, 32)
		if _, err := rand.Read(ck); err != nil {
			return nil, err
		}
		if err := os.WriteFile(ccPath, ck, 0o600); err != nil {
			return nil, err
		}
		cfg.CCSigningKey = ck
	}

	// 默认管理员密码：首次启动随机生成并打印
	if cfg.AdminPassword == "" {
		buf := make([]byte, 8)
		if _, err := rand.Read(buf); err != nil {
			return nil, err
		}
		cfg.AdminPassword = hex.EncodeToString(buf)
	}

	return cfg, nil
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func envIntOr(k string, d int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return d
}
