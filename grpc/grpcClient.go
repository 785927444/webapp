package grpc

import (
	"context"
	"fmt"
	"sync"
	"time"

	"webapp/config"
	"webapp/logger"

	"github.com/hashicorp/consul/api"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

const (
	defaultGRPCMaxRetries       = 3
	defaultGRPCRetryDelay       = 100 * time.Millisecond
	defaultGRPCDialTimeout      = 5 * time.Second
	defaultGRPCMaxConnIdle      = 30 * time.Minute
	defaultGRPCMaxConnAge       = time.Hour
	defaultGRPCMaxConnPerHost   = 100
	defaultGRPCKeepAliveTime    = 30 * time.Second
	defaultGRPCKeepAliveTimeout = 10 * time.Second
)

var (
	GRPCClient     *GRPCServiceClient
	grpcClientOnce sync.Once
)

// InitGRPCClient 初始化全局gRPC客户端
func InitGrpcClient() {
	grpcClientOnce.Do(func() {
		clientID := "grpc-service-" + config.Conf.Grpc.Ip2 + "-" + config.Conf.Grpc.Port2
		GRPCClient = NewGRPCServiceClient(clientID, "grpc")
		// 测试连接
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := GRPCClient.HealthCheck(ctx); err != nil {
			logger.LogError(fmt.Errorf("gRPC客户端初始化失败: %w", err))
		} else {
			logger.LogInfo(fmt.Sprintf("gRPC客户端初始化成功: %s", clientID), nil)
		}
	})
}

// GRPCServiceClient 封装了基于Consul发现的gRPC服务调用
type GRPCServiceClient struct {
	serviceName string
	tag         string
	consul      *api.Client
	connPool    *GRPCConnPool
	mu          sync.RWMutex
}

// NewGRPCServiceClient 创建新的gRPC服务客户端
func NewGRPCServiceClient(serviceName, tag string) *GRPCServiceClient {
	// 创建Consul客户端
	consulConfig := api.DefaultConfig()
	consulClient, err := api.NewClient(consulConfig)
	if err != nil {
		logger.LogError(fmt.Errorf("创建Consul客户端失败: %w", err))
	}

	// 创建连接池
	pool := NewGRPCConnPool(consulClient, serviceName, tag, defaultGRPCMaxConnPerHost)

	return &GRPCServiceClient{
		serviceName: serviceName,
		tag:         tag,
		consul:      consulClient,
		connPool:    pool,
	}
}

// GRPCConnPool gRPC连接池
type GRPCConnPool struct {
	consul      *api.Client
	serviceName string
	tag         string
	maxConns    int
	conns       chan *grpc.ClientConn
	mu          sync.Mutex
}

// NewGRPCConnPool 创建gRPC连接池
func NewGRPCConnPool(consul *api.Client, serviceName, tag string, maxConns int) *GRPCConnPool {
	return &GRPCConnPool{
		consul:      consul,
		serviceName: serviceName,
		tag:         tag,
		maxConns:    maxConns,
		conns:       make(chan *grpc.ClientConn, maxConns),
	}
}

// Get 从连接池获取连接
func (p *GRPCConnPool) Get(ctx context.Context) (*grpc.ClientConn, error) {
	select {
	case conn := <-p.conns:
		// 检查连接是否仍然有效
		if conn.GetState() == connectivity.Ready {
			return conn, nil
		}
		conn.Close()
	default:
	}

	// 没有可用连接，创建新连接
	return p.createNewConnection(ctx)
}

// Put 将连接放回连接池
func (p *GRPCConnPool) Put(conn *grpc.ClientConn) {
	// 检查连接是否仍然有效
	if conn.GetState() != connectivity.Ready {
		conn.Close()
		return
	}

	select {
	case p.conns <- conn:
		// 连接放回池中
	default:
		// 连接池已满，关闭连接
		conn.Close()
	}
}

// Close 关闭连接池
func (p *GRPCConnPool) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()

	close(p.conns)
	for conn := range p.conns {
		conn.Close()
	}
}

// createNewConnection 创建新连接
func (p *GRPCConnPool) createNewConnection(ctx context.Context) (*grpc.ClientConn, error) {
	// 从Consul获取服务地址
	services, _, err := p.consul.Health().Service(p.serviceName, p.tag, true, nil)
	if err != nil {
		return nil, fmt.Errorf("查询服务失败: %w", err)
	}

	if len(services) == 0 {
		return nil, fmt.Errorf("服务 %s (tag: %s) 不存在", p.serviceName, p.tag)
	}

	// 使用加权随机选择
	selected := services[time.Now().UnixNano()%int64(len(services))]
	address := fmt.Sprintf("%s:%d", selected.Service.Address, selected.Service.Port)

	// 创建gRPC连接
	ctx, cancel := context.WithTimeout(ctx, defaultGRPCDialTimeout)
	defer cancel()

	// 配置客户端的 keepalive 参数
	kaParams := keepalive.ClientParameters{
		Time:                defaultGRPCKeepAliveTime,    // 发送 keepalive ping 的间隔
		Timeout:             defaultGRPCKeepAliveTimeout, // 等待 keepalive ping 响应的超时时间
		PermitWithoutStream: true,                        // 即使没有活跃的流，也允许发送 keepalive ping
	}

	// 创建gRPC连接选项
	dialOpts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(kaParams),
	}

	// 使用 grpc.NewClient 创建连接
	conn, err := grpc.NewClient(address, dialOpts...)
	if err != nil {
		return nil, fmt.Errorf("创建gRPC连接失败: %w", err)
	}

	return conn, nil
}

// GetConnection 获取gRPC连接
func (c *GRPCServiceClient) GetConnection(ctx context.Context) (*grpc.ClientConn, error) {
	return c.connPool.Get(ctx)
}

// HealthCheck 健康检查
func (c *GRPCServiceClient) HealthCheck(ctx context.Context) error {
	conn, err := c.GetConnection(ctx)
	if err != nil {
		return fmt.Errorf("获取连接失败: %w", err)
	}
	defer c.connPool.Put(conn)

	// 简单检查连接状态
	state := conn.GetState()
	if state != connectivity.Ready && state != connectivity.Idle {
		return fmt.Errorf("连接状态不可用: %s", state.String())
	}

	return nil
}

// Invoke 调用gRPC服务
func (c *GRPCServiceClient) Invoke(ctx context.Context, method string, args, reply interface{}, opts ...grpc.CallOption) error {
	var lastErr error

	for i := 0; i < defaultGRPCMaxRetries; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(defaultGRPCRetryDelay * time.Duration(i)):
			}
		}

		err := c.doInvoke(ctx, method, args, reply, opts...)
		if err == nil {
			return nil
		}

		lastErr = err
		logger.LogError(fmt.Errorf("gRPC调用失败(尝试 %d/%d): %v", i+1, defaultGRPCMaxRetries, err))
	}

	return fmt.Errorf("gRPC调用失败(重试 %d 次后): %w", defaultGRPCMaxRetries, lastErr)
}

// doInvoke 执行单次gRPC调用
func (c *GRPCServiceClient) doInvoke(ctx context.Context, method string, args, reply interface{}, opts ...grpc.CallOption) error {
	conn, err := c.GetConnection(ctx)
	if err != nil {
		return fmt.Errorf("获取连接失败: %w", err)
	}
	defer c.connPool.Put(conn)

	// 执行调用
	err = conn.Invoke(ctx, method, args, reply, opts...)
	if err != nil {
		return fmt.Errorf("gRPC调用失败: %w", err)
	}

	return nil
}

// Close 关闭客户端
func (c *GRPCServiceClient) Close() {
	if c.connPool != nil {
		c.connPool.Close()
	}
}
