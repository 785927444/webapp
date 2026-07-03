package router

import (
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	"webapp/config"
	"webapp/logger"

	"github.com/hashicorp/consul/api"
)

type ServiceRegistration struct {
	ID      string
	Name    string
	Address string
	Port    int
	Tags    []string
	Meta    map[string]string
}

// HTTP服务注册
func InitHttpService() {
	serviceID := "http-service-" + config.Conf.Http.Ip + "-" + config.Conf.Http.Port
	port, _ := strconv.Atoi(config.Conf.Http.Port)
	err := registerService(ServiceRegistration{
		ID:      serviceID,
		Name:    serviceID,
		Address: "", // 自动获取
		Port:    port,
		Tags:    []string{"http"},
		Meta: map[string]string{
			"version": "1.0",
			"env":     "dev",
		},
	})
	if err != nil {
		logger.LogError(err)
	} else {
		logger.LogInfo(fmt.Sprintf("HTTP服务注册成功... %s", serviceID), nil)
	}
}

// HTTP服务注销
func CloseHttpService() {
	serviceID := "http-service-" + config.Conf.Http.Ip + "-" + config.Conf.Http.Port
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	if err := deregisterHttpService(serviceID); err != nil {
		logger.LogError(err)
	}
	time.Sleep(1 * time.Second)
	logger.LogInfo(fmt.Sprintf("HTTP服务注销成功... %s", serviceID), nil)
	os.Exit(0)
}

func registerService(registration ServiceRegistration) error {
	// 创建 Consul 客户端
	config := api.DefaultConfig()
	client, err := api.NewClient(config)
	if err != nil {
		return fmt.Errorf("创建 Consul 客户端失败: %v", err)
	}

	// 获取本机 IP
	if registration.Address == "" {
		registration.Address = getLocalIP1()
	}

	// 构建注册对象
	reg := &api.AgentServiceRegistration{
		ID:      registration.ID,
		Name:    registration.Name,
		Address: registration.Address,
		Port:    registration.Port,
		Tags:    registration.Tags,
		Meta:    registration.Meta,
		Check: &api.AgentServiceCheck{
			HTTP:                           fmt.Sprintf("http://%s:%d/health", registration.Address, registration.Port),
			Interval:                       "10s",
			Timeout:                        "5s",
			DeregisterCriticalServiceAfter: "30m",
		},
	}

	// 注册服务
	if err := client.Agent().ServiceRegister(reg); err != nil {
		return fmt.Errorf("服务注册失败: %v", err)
	}

	log.Printf("服务 %s 注册成功", registration.Name)
	return nil
}

func deregisterHttpService(serviceID string) error {
	config := api.DefaultConfig()
	client, err := api.NewClient(config)
	if err != nil {
		return fmt.Errorf("创建 Consul 客户端失败: %v", err)
	}

	if err := client.Agent().ServiceDeregister(serviceID); err != nil {
		return fmt.Errorf("服务注销失败: %v", err)
	}

	log.Printf("服务 %s 注销成功", serviceID)
	return nil
}

func getLocalIP1() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}
	for _, address := range addrs {
		if ipnet, ok := address.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil {
				return ipnet.IP.String()
			}
		}
	}
	return "127.0.0.1"
}
