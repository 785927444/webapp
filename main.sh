#!/bin/bash

LOG_FILE="./go.log"

# 启动 go 程序
# nohup ./main &
exec ./main >> "$LOG_FILE" 2>&1