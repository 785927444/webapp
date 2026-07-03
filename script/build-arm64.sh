#!/bin/bash

# 设置环境变量
export GOOS=linux
export GOARCH=arm64
export CGO_ENABLED=1
export CC=aarch64-linux-gnu-gcc

# 编译 Go 程序
go build -o cyg-main-arm64 ../main.go

# 检查编译结果
if [ $? -ne 0 ]; then
    echo "fail linux-arm64 build"
    exit $?
fi

echo "success linux-arm64 build"
read -p "Press Enter to continue..."
