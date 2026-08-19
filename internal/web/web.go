package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed dist/*
var distFS embed.FS

// FS 返回前端静态资源（dist 子目录）
func FS() (fs.FS, error) {
	return fs.Sub(distFS, "dist")
}

// SPAHandler 返回 SPA 入口（fallback 到 index.html）
func SPAHandler() http.HandlerFunc {
	sub, err := FS()
	if err != nil {
		// 如果 dist 不存在（开发模式），返回提示
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`<!doctype html><meta charset=utf-8><title>RelayHub</title>
<body style="font-family:sans-serif;padding:2rem">
<h1>RelayHub</h1>
<p>前端未构建。请执行 <code>npm run build</code> 后重启。</p>
<p>API 仍可用：<code>/api/*</code>、<code>/v1/*</code>。</p>
</body>`))
		}
	}
	fileServer := http.FileServer(http.FS(sub))
	return func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		// 尝试打开静态文件，不存在则 fallback 到 index.html
		if _, err := fs.Stat(sub, path); err != nil {
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	}
}
