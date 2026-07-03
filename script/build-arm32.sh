#!/bin/bash

# 设置环境变量
export GOOS=linux
export GOARCH=arm          # ARM32位，不是arm64
export GOARM=7             # 指定ARMv7架构
export CGO_ENABLED=1
export CC=arm-linux-gnueabihf-gcc  # ARM32位交叉编译器

# 编译 Go 程序
go build -o cyg-main-arm32 ../main.go

# 检查编译结果
if [ $? -ne 0 ]; then
    echo "fail linux-arm32 build"
    exit $?
fi

echo "success linux-arm32 build"
read -p "Press Enter to continue..."
