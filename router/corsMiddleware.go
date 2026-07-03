package router

import (
	"fmt"
	"net"
	"net/url"
	"time"
	"webapp/config"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func corsMiddleware() gin.HandlerFunc {
	// 内置主机
	AllowHost := map[string]bool{
		"localhost": true,
		"127.0.0.1": true,
	}
	// 服务主机
	if localIPs, err := getLocalIPs(); err == nil {
		for _, ip := range localIPs {
			AllowHost[ip] = true
		}
	}
	for _, host := range config.Conf.Cors.White {
		AllowHost[host] = true
	}
	// 内置端口
	AllowPort := map[string]bool{
		"8808": true,
		"8888": true,
	}
	for _, port := range config.Conf.Cors.Port {
		AllowPort[port] = true
	}
	return cors.New(cors.Config{
		AllowOriginFunc: func(origin string) bool {
			// 开发模式=允许所有
			// if config.Conf.Mode != "release" {
			// 	return true
			// }

			// 等级为0=允许所有
			if config.Conf.Cors.Level == 0 {
				return true
			}

			// 解析origin URL
			parsed, err := url.Parse(origin)
			if err != nil {
				return false
			}

			// 允许的端口列表
			if config.Conf.Cors.Level == 1 {
				port := parsed.Port()
				if AllowPort[port] {
					return true
				} else {
					return false
				}
			}

			// 允许的主机列表
			if config.Conf.Cors.Level == 2 {
				hostname := parsed.Hostname()
				if AllowHost[hostname] {
					return true
				} else {
					return false
				}
			}

			// 其他情况不允许
			return false
		},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "X-CSRF-Token", "X-Requested-With", "AuthToken", "X-Forwarded-For", "X-Real-Ip"},
		ExposeHeaders:    []string{"Content-Length", "X-CSRF-Token"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	})
}

// 获取本机非回环IP地址
func getLocalIPs() ([]string, error) {
	var ips []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if ok && !ipNet.IP.IsLoopback() {
			if ipNet.IP.To4() != nil {
				ips = append(ips, ipNet.IP.String())
			}
		}
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no valid local IP found")
	}
	return ips, nil
}
