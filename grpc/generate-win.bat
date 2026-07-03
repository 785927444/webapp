@echo off
setlocal EnableDelayedExpansion

REM 设置 CMD 编码为 UTF-8
chcp 65001 >nul

REM 检查是否已安装 buf
where buf >nul 2>&1
if %ERRORLEVEL% neq 0 (
    echo 错误: 未找到 buf 工具。请先安装 buf。
    echo 安装命令: go install github.com/bufbuild/buf/cmd/buf@latest
    pause
    exit /b 1
)

REM 检查是否提供配置文件路径（可选）
if "%1"=="" (
    REM 如果未提供参数，默认使用 buf.yaml 或 buf.work.yaml
    echo 使用默认配置文件（buf.yaml 或 buf.work.yaml）生成代码...
    buf generate
) else (
    REM 如果提供了配置文件路径，使用指定的配置文件
    echo 使用配置文件 %1 生成代码...
    buf generate --config %1
)

REM 检查生成命令是否成功
if %ERRORLEVEL% neq 0 (
    echo 错误: buf generate 命令执行失败。
    pause
    exit /b 1
)

echo 代码生成成功！
pause
exit /b 0
