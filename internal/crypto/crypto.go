package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// ============ AES-256-GCM ============
// 用于加密上游渠道的原始 API Key

func Encrypt(key, plaintext []byte) (string, error) {
	if len(key) != 32 {
		return "", errors.New("key must be 32 bytes (AES-256)")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, plaintext, nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func Decrypt(key []byte, ciphertext string) ([]byte, error) {
	if len(key) != 32 {
		return nil, errors.New("key must be 32 bytes (AES-256)")
	}
	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(data) < gcm.NonceSize() {
		return nil, errors.New("ciphertext too short")
	}
	nonce, sealed := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	return gcm.Open(nil, nonce, sealed, nil)
}

// ============ SHA-256 ============
// 用于令牌 key 的 hash 存储

func HashKey(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// ============ Bcrypt ============
// 用于管理员密码

func HashPassword(p string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(p), 12)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func VerifyPassword(hashed, p string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hashed), []byte(p)) == nil
}

// ============ HMAC-SHA256 ============
// 用于 ccswitch:// 深度链接签名

type CCSignedPayload struct {
	Name        string    `json:"name"`
	BaseURL     string    `json:"base_url"`
	APIKey      string    `json:"api_key"`
	Models      string    `json:"models"`
	App         string    `json:"app"`
	AutoActivate bool      `json:"auto_activate"`
	ExpiresAt   time.Time `json:"expires_at"`
}

func SignCCPayload(key []byte, p *CCSignedPayload) (string, error) {
	body, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	m := hmac.New(sha256.New, key)
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil)), nil
}

// VerifyCCSignature 校验签名（不校验过期）
func VerifyCCSignature(key []byte, p *CCSignedPayload, sigHex string) (bool, error) {
	want, err := SignCCPayload(key, p)
	if err != nil {
		return false, err
	}
	return hmac.Equal([]byte(want), []byte(sigHex)), nil
}

// ============ 令牌生成 ============

// NewTokenKey 生成下游令牌 sk-relayhub-xxxx（含32字节熵）
func NewTokenKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "sk-relayhub-" + hex.EncodeToString(b), nil
}

// ============ JWT ============
// 管理后台会话 token

type Claims struct {
	Username string `json:"username"`
	Exp      int64  `json:"exp"`
}

// NewJWT 用 HMAC-SHA256 生成简单 JWT
func NewJWT(secret []byte, username string, ttl time.Duration) (string, error) {
	header := `{"alg":"HS256","typ":"JWT"}`
	claims := Claims{Username: username, Exp: time.Now().Add(ttl).Unix()}
	cj, _ := json.Marshal(claims)
	body := fmt.Sprintf("%s.%s",
		base64.RawURLEncoding.EncodeToString([]byte(header)),
		base64.RawURLEncoding.EncodeToString(cj))
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(body))
	sig := base64.RawURLEncoding.EncodeToString(m.Sum(nil))
	return body + "." + sig, nil
}

func ParseJWT(secret []byte, token string) (*Claims, error) {
	if token == "" {
		return nil, errors.New("empty token")
	}
	// 校验格式：a.b.c
	parts := splitJWT(token)
	if len(parts) != 3 {
		return nil, errors.New("invalid token format")
	}
	body := parts[0] + "." + parts[1]
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(body))
	want := base64.RawURLEncoding.EncodeToString(m.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(parts[2])) {
		return nil, errors.New("invalid signature")
	}
	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var c Claims
	if err := json.Unmarshal(claimsBytes, &c); err != nil {
		return nil, err
	}
	if c.Exp < time.Now().Unix() {
		return nil, errors.New("token expired")
	}
	return &c, nil
}

func splitJWT(s string) []string {
	var parts []string
	start := 0
	for i, c := range s {
		if c == '.' {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	parts = append(parts, s[start:])
	return parts
}
