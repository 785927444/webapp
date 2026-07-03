#!/bin/bash

# 设置环境变量
export GOOS=linux
export GOARCH=amd64
export CGO_ENABLED=1
export CC=gcc

# 编译 Go 程序
go build -o cyg-main-amd64 ../main.go

# 检查编译结果
if [ $? -ne 0 ]; then
    echo "fail linux build"
    exit $?
fi

echo "success linux build"
read -p "Press Enter to continue..."
