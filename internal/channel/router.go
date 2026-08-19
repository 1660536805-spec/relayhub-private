package channel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strings"
	"time"

	"relayhub/internal/crypto"
	"relayhub/internal/db"
	"relayhub/internal/models"
)

// Router 渠道路由器
type Router struct {
	DB        *db.DB
	MasterKey []byte
	Client    *http.Client
	MaxRetry  int
	FailThreshold int
}

func NewRouter(database *db.DB, masterKey []byte, timeout time.Duration, maxRetry, failThreshold int) *Router {
	return &Router{
		DB:             database,
		MasterKey:      masterKey,
		Client:         &http.Client{Timeout: timeout},
		MaxRetry:       maxRetry,
		FailThreshold:  failThreshold,
	}
}

// Select 选择一个支持指定模型的启用渠道（加权随机 + 优先级）
func (r *Router) Select(model string) (*models.Channel, error) {
	channels, err := r.DB.ListActiveChannels()
	if err != nil {
		return nil, err
	}
	if len(channels) == 0 {
		return nil, errors.New("no active channel")
	}

	// 过滤支持该模型的渠道
	var candidates []models.Channel
	for _, c := range channels {
		if c.Models == "" {
			candidates = append(candidates, c)
			continue
		}
		for _, m := range strings.Split(c.Models, ",") {
			if strings.TrimSpace(m) == model {
				candidates = append(candidates, c)
				break
			}
		}
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("no channel supports model: %s", model)
	}

	// 按优先级分组，取最高优先级组
	maxPriority := candidates[0].Priority
	for _, c := range candidates {
		if c.Priority > maxPriority {
			maxPriority = c.Priority
		}
	}
	var top []models.Channel
	for _, c := range candidates {
		if c.Priority == maxPriority {
			top = append(top, c)
		}
	}

	// 加权随机
	totalWeight := 0
	for _, c := range top {
		w := c.Weight
		if w <= 0 {
			w = 1
		}
		totalWeight += w
	}
	rn := rand.Intn(totalWeight)
	for _, c := range top {
		w := c.Weight
		if w <= 0 {
			w = 1
		}
		rn -= w
		if rn < 0 {
			return &c, nil
		}
	}
	return &top[0], nil
}

// GetDecryptedKey 解密渠道的原始 API Key
func (r *Router) GetDecryptedKey(c *models.Channel) (string, error) {
	b, err := crypto.Decrypt(r.MasterKey, c.APIKeyEnc)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// MapModel 将对外模型名映射到上游真实模型名
func (r *Router) MapModel(c *models.Channel, model string) string {
	if c.ModelMapping == "" {
		return model
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(c.ModelMapping), &m); err != nil {
		return model
	}
	if v, ok := m[model]; ok && v != "" {
		return v
	}
	return model
}

// MarkFailure 标记渠道失败
func (r *Router) MarkFailure(c *models.Channel) {
	_ = r.DB.IncrementFail(c.ID, r.FailThreshold)
}

// MarkSuccess 重置失败计数
func (r *Router) MarkSuccess(c *models.Channel) {
	if c.FailCount > 0 {
		_ = r.DB.ResetChannel(c.ID)
	}
}

// ForwardResult 转发结果
type ForwardResult struct {
	StatusCode      int
	Header          http.Header
	Body            io.ReadCloser
	Usage           *Usage
	PromptTokens    int
	CompletionTokens int
}
