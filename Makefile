.PHONY: all web go build run clean docker

FRONTEND_DIR := web
DIST_DIR := $(FRONTEND_DIR)/dist
BIN := relayhub

all: build

# 构建前端
web:
	cd $(FRONTEND_DIR) && npm ci || npm install
	cd $(FRONTEND_DIR) && npm run build

# 下载 Go 依赖
go:
	go mod download

# 构建单二进制（含前端 embed）
build: web
	CGO_ENABLED=1 go build -ldflags="-s -w" -o $(BIN) .

# 开发模式：后端 + 前端独立热更新
dev:
	@echo "启动前端： cd web && npm run dev"
	@echo "启动后端： go run ."
	@cd $(FRONTEND_DIR) && npm run dev & \
	go run .

# 运行
run: build
	./$(BIN)

# Docker 构建
docker:
	docker compose build
	docker compose up -d

clean:
	rm -rf $(BIN) $(DIST_DIR)
