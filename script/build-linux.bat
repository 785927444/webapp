@echo off
rem 设置 GOOS 和 GOARCH 环境变量
set GOOS=linux
set GOARCH=amd64
set CGO_ENABLED=1
set CC=gcc

rem 编译 Go 程序
go build -o cyg-main-amd64 ../main.go

rem 检查编译结果
if %errorlevel% neq 0 (
    echo fail linux build
    exit /b %errorlevel%
)

echo success linux build
pause
