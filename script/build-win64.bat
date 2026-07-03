@echo off
rem 设置 GOOS 和 GOARCH 环境变量
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=1
set CC=gcc

rem 编译 Go 程序（现在当前目录是 weapp/，直接指定 main.go）
go build -o cyg-main.exe ../main.go

rem 检查编译结果
if %errorlevel% neq 0 (
    echo fail win64 build
    exit /b %errorlevel%
)

echo success win64 build
pause
