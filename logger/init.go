package logger

import (
	"os"
	"sync"

	"github.com/sirupsen/logrus"
	"gopkg.in/natefinch/lumberjack.v2"
)

// 支持多种日志级别（如 Debug, Info, Warn, Error, Fatal, 和 Panic）

var (
	log              *logrus.Logger
	logInitOnce      sync.Once
	lumberjackLogger *lumberjack.Logger
)

func Init() {
	log = logrus.New()

	os.MkdirAll("log", os.ModePerm)

	lumberjackLogger = &lumberjack.Logger{
		Filename:   "log/log",
		MaxSize:    30, // MB
		MaxBackups: 10,
		MaxAge:     30,   // days
		Compress:   true, // 压缩
	}
	log.SetOutput(lumberjackLogger)

	log.SetFormatter(&logrus.TextFormatter{
		DisableColors:   false,
		TimestampFormat: "2006-01-02 15:04:05",
	})
}

// Log 是对外提供的全局日志记录接口
func Log() *logrus.Logger {
	logInitOnce.Do(Init)
	return log
}

// LogError 记录错误
func LogError(err error) {
	if err != nil {
		log.Error(err)
	}
}

// LogInfo 记录信息和错误
func LogInfo(message string, err error) {
	if err != nil {
		log.Infof("%s: %v", message, err)
	} else {
		log.Info(message)
	}
}

// Close 关闭 logger，确保所有日志都被写入
func Close() error {
	if lumberjackLogger != nil {
		return lumberjackLogger.Close()
	}
	return nil
}
