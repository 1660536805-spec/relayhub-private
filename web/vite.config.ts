import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import path from "node:path";

// RelayHub 私用版前端构建配置
// 产物输出到 web/dist，由 Go 通过 go:embed all:web/dist 嵌入二进制
export default defineConfig({
  plugins: [react()],
  // 生产环境由 Go 在根路径提供静态资源，base 保持默认 "/"
  base: "/",
  build: {
    // 构建产物绝对路径：/Users/leo/Desktop/demo-yin/relayhub/web/dist
    outDir: path.resolve(__dirname, "dist"),
    assetsDir: "assets",
    sourcemap: false,
    // 关闭 chunk 大小警告（管理后台体量可控）
    chunkSizeWarningLimit: 1500,
  },
  server: {
    port: 5173,
    // 开发环境将 API 请求代理到本地 Go 后端（默认 8080，可用 env 覆盖）
    proxy: {
      "/api": {
        target: process.env.VITE_API_TARGET || "http://localhost:8080",
        changeOrigin: true,
      },
      "/healthz": {
        target: process.env.VITE_API_TARGET || "http://localhost:8080",
        changeOrigin: true,
      },
      "/v1": {
        target: process.env.VITE_API_TARGET || "http://localhost:8080",
        changeOrigin: true,
      },
    },
  },
});
