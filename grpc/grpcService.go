package grpc

import (
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"
	"webapp/config"
	"webapp/logger"

	"github.com/hashicorp/consul/api"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

type GRPCService struct {
	server     *grpc.Server
	health     *health.Server
	consul     *api.Client
	serviceID  string
	listener   net.Listener
	shutdownWG sync.WaitGroup
}

// NewGRPCService 创建gRPC服务实例
func NewGRPCService() (*GRPCService, error) {
	// 1. 创建gRPC服务器
	grpcServer := grpc.NewServer(
		grpc.MaxConcurrentStreams(1000),
	)

	// 2. 初始化健康检查
	healthServer := health.NewServer()
	grpc_health_v1.RegisterHealthServer(grpcServer, healthServer)

	// 3. 创建Consul客户端
	consulConfig := api.DefaultConfig()
	consulClient, err := api.NewClient(consulConfig)
	if err != nil {
		return nil, fmt.Errorf("创建Consul客户端失败: %v", err)
	}

	return &GRPCService{
		server:    grpcServer,
		health:    healthServer,
		consul:    consulClient,
		serviceID: "grpc-service-" + config.Conf.Grpc.Ip + "-" + config.Conf.Grpc.Port,
	}, nil
}

// RegisterService 注册业务服务
func (s *GRPCService) RegisterService(desc *grpc.ServiceDesc, impl interface{}) {
	s.server.RegisterService(desc, impl)
	logger.LogInfo("注册业务服务成功...", nil)
}

// Start 启动gRPC服务
func (s *GRPCService) Start() error {
	port, _ := strconv.Atoi(config.Conf.Grpc.Port)

	// 1. 启动TCP监听
	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		logger.LogError(fmt.Errorf("启动GRPC监听服务失败: %v", err))
	}
	logger.LogInfo("启动GRPC监听服务...", nil)
	s.listener = listener

	// 2. 注册到Consul
	if err := s.registerToConsul(port); err != nil {
		return err
	}

	// 3. 设置健康状态
	s.health.SetServingStatus(s.serviceID, grpc_health_v1.HealthCheckResponse_SERVING)

	// 4. 注册反射服务（开发环境）
	reflection.Register(s.server)

	// 5. 启动服务
	s.shutdownWG.Add(1)
	go func() {
		defer s.shutdownWG.Done()
		// logger.LogInfo(fmt.Sprintf("GRPC服务启动于 :%d", port), nil)
		if err := s.server.Serve(listener); err != nil && err != grpc.ErrServerStopped {
			logger.LogError(fmt.Errorf("GRPC服务异常停止: %v", err))
		}
	}()

	// 6. 监听关闭信号
	go s.watchShutdownSignal()

	return nil
}

// registerToConsul 注册服务到Consul
func (s *GRPCService) registerToConsul(port int) error {
	ip := getLocalIP2()
	reg := &api.AgentServiceRegistration{
		ID:      s.serviceID,
		Name:    s.serviceID,
		Address: ip,
		Port:    port,
		Tags:    []string{"grpc"},
		Meta:    map[string]string{"version": "1.0"},
		Check: &api.AgentServiceCheck{
			GRPC:                           fmt.Sprintf("%s:%d", ip, port),
			Interval:                       "10s",
			Timeout:                        "5s",
			DeregisterCriticalServiceAfter: "30m",
		},
	}

	if err := s.consul.Agent().ServiceRegister(reg); err != nil {
		return fmt.Errorf("Consul注册失败: %v", err)
	}
	logger.LogInfo(fmt.Sprintf("服务注册到Consul成功: %s:%d", ip, port), nil)
	return nil
}

// watchShutdownSignal 监听关闭信号
func (s *GRPCService) watchShutdownSignal() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	logger.LogInfo("接收到关闭信号，开始优雅关闭...", nil)
	s.Stop()
}

// Stop 停止服务
func (s *GRPCService) Stop() {
	// 1. 更新健康状态
	s.health.SetServingStatus(s.serviceID, grpc_health_v1.HealthCheckResponse_NOT_SERVING)

	// 2. 从Consul注销
	if err := s.consul.Agent().ServiceDeregister(s.serviceID); err != nil {
		logger.LogError(fmt.Errorf("Consul注销失败: %v", err))
	}

	// 3. 停止gRPC服务器
	stopped := make(chan struct{})
	go func() {
		s.server.GracefulStop()
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		s.server.Stop()
	}

	// 4. 关闭监听器
	if s.listener != nil {
		s.listener.Close()
	}

	// 5. 等待所有goroutine结束
	s.shutdownWG.Wait()
	logger.LogInfo("GRPC服务已完全停止", nil)
	os.Exit(0)
}

func getLocalIP2() string {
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
