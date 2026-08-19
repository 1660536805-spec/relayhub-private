package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"relayhub/internal/admin"
	"relayhub/internal/ccswitch"
	"relayhub/internal/channel"
	"relayhub/internal/config"
	"relayhub/internal/crypto"
	"relayhub/internal/db"
	"relayhub/internal/gateway"
	"relayhub/internal/middleware"
	"relayhub/internal/models"
)

//go:embed all:web/dist
var webFS embed.FS

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	database, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer database.Close()

	// 首次初始化管理员
	adminUser, _ := database.GetAdmin(cfg.AdminUser)
	if adminUser == nil {
		hashed, err := crypto.HashPassword(cfg.AdminPassword)
		if err != nil {
			log.Fatalf("hash admin password: %v", err)
		}
		if err := database.UpsertAdmin(&models.AdminUser{
			Username:     cfg.AdminUser,
			PasswordHash: hashed,
		}); err != nil {
			log.Fatalf("init admin: %v", err)
		}
		fmt.Println("==================================================")
		fmt.Println("RelayHub 私用版已初始化")
		fmt.Printf("管理员账号：%s\n", cfg.AdminUser)
		fmt.Printf("初始密码：%s\n", cfg.AdminPassword)
		fmt.Println("请妥善保存，登录后建议立即修改。")
		fmt.Println("==================================================")
	}

	// 初始化路由器
	router := channel.NewRouter(database, cfg.MasterKey, cfg.RequestTimeout, cfg.MaxRetry, 5)

	// 初始化网关与处理器
	gw := gateway.New(database, router, cfg.PublicBaseURL)
	adminH := admin.New(database, cfg.MasterKey, cfg.SessionSecret, cfg.CCSigningKey,
		cfg.AdminUser, cfg.AdminPassword, cfg.PublicBaseURL)

	// Gin 设置
	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowOriginFunc:  func(origin string) bool { return true },
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"*"},
		ExposeHeaders:    []string{"Content-Length", "Content-Type"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	// 健康检查端点（对标主流中转站）
	r.GET("/healthz", gw.Healthz)       // 兼容旧端点
	r.GET("/health", gw.Healthz)        // 通用健康检查
	r.GET("/health/live", gw.HealthLive)    // 存活检查
	r.GET("/health/ready", gw.HealthReady) // 就绪检查（含渠道数）

	// 管理后台 API（JWT 鉴权）
	api := r.Group("/api", middleware.AdminAuth(cfg.SessionSecret))
	adminH.Register(api)

	// cc-switch 适配器列表（公开）
	r.GET("/api/ccswitch/adapters", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"data": ccswitch.ListAdapters()})
	})

	// 下游 API（令牌鉴权）
	v1 := r.Group("/v1", middleware.APIAuth(database))
	gw.Register(v1)

	// 前端 SPA（从 embed 读取）
	sub, err := fs.Sub(webFS, "web/dist")
	if err == nil {
		r.NoRoute(func(c *gin.Context) {
			p := c.Request.URL.Path
			if p == "/" {
				p = "/index.html"
			}
			rel := strings.TrimPrefix(p, "/")
			if b, err := fs.ReadFile(sub, rel); err == nil {
				c.Data(http.StatusOK, contentType(p), b)
				return
			}
			// SPA fallback
			if idx, err := fs.ReadFile(sub, "index.html"); err == nil {
				c.Data(http.StatusOK, "text/html; charset=utf-8", idx)
				return
			}
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		})
	} else {
		log.Printf("web/dist not embedded: %v (前端将不可用，API 仍可调用)", err)
	}

	// 启动
	addr := ":" + cfg.HTTPPort
	fmt.Printf("RelayHub 私用版启动中：http://0.0.0.0%s\n", addr)
	fmt.Printf("数据目录：%s\n", cfg.DataDir)
	if cfg.PublicBaseURL != "" {
		fmt.Printf("对外访问地址：%s\n", cfg.PublicBaseURL)
	}

	// 优雅退出
	go func() {
		if err := r.Run(addr); err != nil {
			log.Fatalf("server: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down...")
}

func contentType(p string) string {
	switch {
	case strings.HasSuffix(p, ".html"):
		return "text/html; charset=utf-8"
	case strings.HasSuffix(p, ".js"):
		return "application/javascript; charset=utf-8"
	case strings.HasSuffix(p, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(p, ".json"):
		return "application/json; charset=utf-8"
	case strings.HasSuffix(p, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(p, ".png"):
		return "image/png"
	case strings.HasSuffix(p, ".ico"):
		return "image/x-icon"
	default:
		return "application/octet-stream"
	}
}
