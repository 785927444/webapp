# 使用官方 Go 镜像
FROM golang:1.23-alpine

# 设置工作目录
WORKDIR /app

# 复制 go.mod 和 go.sum（如果存在）
COPY go.* ./
RUN go mod download 2>/dev/null || true

# 复制所有 Go 代码
COPY *.go ./

# 编译
RUN go build -o webapp .

# 暴露端口（根据你的程序修改，常见的是 8080）
EXPOSE 8080

# 运行
CMD ["./webapp"]