# RelayHub 构建阶段
FROM node:20-alpine AS web-builder
WORKDIR /app/web
COPY web/package.json web/package-lock.json* ./
RUN npm ci || npm install
COPY web/ .
RUN npm run build

# 后端构建
FROM golang:1.21-alpine AS go-builder
RUN apk add --no-cache gcc musl-dev
WORKDIR /app
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
# 把前端构建产物复制到 web/dist 供 embed
COPY --from=web-builder /app/web/dist ./web/dist
RUN CGO_ENABLED=1 GOOS=linux go build -ldflags="-s -w" -o /relayhub .

# 运行阶段
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata sqlite-libs
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=go-builder /relayhub /app/relayhub
VOLUME ["/data"]
ENV RELAYHUB_DATA_DIR=/data
# 默认端口 3000；PaaS 平台（Render / Railway / Fly.io / Koyeb）会注入 $PORT，config 已做兼容
ENV RELAYHUB_PORT=3000
ENV PORT=3000
EXPOSE 3000
CMD ["/app/relayhub"]
