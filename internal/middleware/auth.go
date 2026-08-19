package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"relayhub/internal/crypto"
	"relayhub/internal/db"
)

// AdminAuth 管理后台 JWT 鉴权
func AdminAuth(secret []byte) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 登录接口放行
		if c.Request.URL.Path == "/api/auth/login" || c.Request.URL.Path == "/api/auth/setup" || c.Request.URL.Path == "/api/ccswitch/adapters" {
			c.Next()
			return
		}
		token := c.GetHeader("Authorization")
		token = strings.TrimPrefix(token, "Bearer ")
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing token"})
			return
		}
		claims, err := crypto.ParseJWT(secret, token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token: " + err.Error()})
			return
		}
		c.Set("admin_user", claims.Username)
		c.Next()
	}
}

// APIAuth 下游令牌鉴权（用于 /v1/* 端点）
// 流程：从 Authorization 头取令牌 → SHA-256 hash → 查库 → 校验状态/额度/模型/IP/过期
func APIAuth(database *db.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		auth := c.GetHeader("Authorization")
		auth = strings.TrimPrefix(auth, "Bearer ")
		if auth == "" || !strings.HasPrefix(auth, "sk-relayhub-") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing or invalid API key"})
			return
		}
		hash := crypto.HashKey(auth)
		t, err := database.GetTokenByKeyHash(hash)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "db error"})
			return
		}
		if t == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "token not found"})
			return
		}
		if t.Status != 1 {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "token disabled"})
			return
		}
		if t.ExpiresAt != nil && t.ExpiresAt.Before(time.Now()) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "token expired"})
			return
		}
		// 额度校验
		if t.Quota > 0 && t.UsedQuota >= t.Quota {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "quota exceeded"})
			return
		}
		// IP 白名单
		if t.IPWhitelist != "" {
			clientIP := c.ClientIP()
			if !ipAllowed(clientIP, t.IPWhitelist) {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "ip not allowed"})
				return
			}
		}
		c.Set("token_id", t.ID)
		c.Set("token_name", t.Name)
		c.Set("token_obj", t)
		c.Set("token_key", auth) // 用于 cc-switch 集成场景
		c.Next()
	}
}

func ipAllowed(ip, whitelist string) bool {
	// 简单逗号分隔匹配，支持 CIDR 扩展可后续加
	for _, w := range strings.Split(whitelist, ",") {
		w = strings.TrimSpace(w)
		if w == ip || w == "" {
			return true
		}
	}
	return false
}
