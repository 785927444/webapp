package main

import (
	"time"
	"webapp/config"
	"webapp/grpc"
	"webapp/logger"
	"webapp/model"
	"webapp/mqtt"
	"webapp/redis"
	"webapp/router"
)

func main() {
	// 延时初始化
	time.Sleep(500 * time.Millisecond)
	// 日志初始化
	logger.Log().Info("日志初始化")
	// 配置初始化
	config.Init()
	// 实时库初始化
	redis.Init()
	// 数据库初始化
	model.Init()
	// mqtt初始化
	mqtt.Init()
	// grpc初始化
	grpc.Init()
	// http初始化
	router.Init()
	// 保持运行
	select {}
}
