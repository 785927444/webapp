package router

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
	"webapp/config"
	"webapp/logger"

	"github.com/hashicorp/consul/api"
	"golang.org/x/sync/singleflight"
)

const (
	defaultMaxRetries      = 3
	defaultRetryDelay      = 100 * time.Millisecond
	defaultRequestTimeout  = 10 * time.Second
	defaultMaxIdleConns    = 100
	defaultIdleConnTimeout = 90 * time.Second
)

var (
	HttpClient     *ServiceClient
	httpClientOnce sync.Once
	requestGroup   singleflight.Group
)

// InitHttpClient初始化全局HTTP客户端
func InitHttpClient() {
	httpClientOnce.Do(func() {
		clientID := "http-service-" + config.Conf.Http.Ip2 + "-" + config.Conf.Http.Port2
		HttpClient = NewServiceClient(clientID, "http")

		// 测试连接
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if _, err := HttpClient.HealthCheck(ctx); err != nil {
			logger.LogError(fmt.Errorf("HTTP客户端初始化失败: %w", err))
		} else {
			logger.LogInfo(fmt.Sprintf("HTTP客户端初始化成功: %s", clientID), nil)
		}
	})
}

// ServiceClient 封装了基于Consul发现的服务调用
type ServiceClient struct {
	serviceName string
	tag         string
	client      *http.Client
	consul      *api.Client
}

// NewServiceClient 创建新的服务客户端
func NewServiceClient(serviceName, tag string) *ServiceClient {
	// 创建自定义Transport
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:          defaultMaxIdleConns,
		IdleConnTimeout:       defaultIdleConnTimeout,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true}, // 生产环境应配置正确证书
	}

	// 创建Consul客户端
	consulConfig := api.DefaultConfig()
	consulClient, err := api.NewClient(consulConfig)
	if err != nil {
		logger.LogError(fmt.Errorf("创建Consul客户端失败: %w", err))
	}

	return &ServiceClient{
		serviceName: serviceName,
		tag:         tag,
		client: &http.Client{
			Transport: transport,
			Timeout:   defaultRequestTimeout,
		},
		consul: consulClient,
	}
}

// Request 发送HTTP请求
func (c *ServiceClient) Request(ctx context.Context, method, path string, body interface{}) ([]byte, error) {
	var result []byte
	var err error

	// 使用singleflight防止缓存击穿
	key := fmt.Sprintf("%s:%s:%s", method, path, c.serviceName)
	res, err, _ := requestGroup.Do(key, func() (interface{}, error) {
		return c.doRequestWithRetry(ctx, method, path, body, defaultMaxRetries)
	})

	if err != nil {
		return nil, err
	}

	if res != nil {
		result = res.([]byte)
	}

	return result, nil
}

// HealthCheck 健康检查
func (c *ServiceClient) HealthCheck(ctx context.Context) (bool, error) {
	_, err := c.Request(ctx, "GET", "/health", nil)
	if err != nil {
		return false, fmt.Errorf("健康检查失败: %w", err)
	}
	return true, nil
}

// GetServiceURL 从Consul获取服务地址
func (c *ServiceClient) GetServiceURL() (string, error) {
	services, _, err := c.consul.Health().Service(c.serviceName, c.tag, true, nil)
	if err != nil {
		return "", fmt.Errorf("查询服务失败: %w", err)
	}

	if len(services) == 0 {
		return "", fmt.Errorf("服务 %s (tag: %s) 不存在", c.serviceName, c.tag)
	}

	// 使用加权随机选择
	selected := services[time.Now().UnixNano()%int64(len(services))]
	return fmt.Sprintf("http://%s:%d", selected.Service.Address, selected.Service.Port), nil
}

// doRequestWithRetry 带重试的请求执行
func (c *ServiceClient) doRequestWithRetry(ctx context.Context, method, path string, body interface{}, maxRetries int) ([]byte, error) {
	var lastErr error

	for i := 0; i < maxRetries; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(defaultRetryDelay * time.Duration(i)):
			}
		}

		result, err := c.doRequestOnce(ctx, method, path, body)
		if err == nil {
			return result, nil
		}

		lastErr = err
		logger.LogError(fmt.Errorf("请求失败(尝试 %d/%d): %v", i+1, maxRetries, err))
	}

	return nil, fmt.Errorf("请求失败(重试 %d 次后): %w", maxRetries, lastErr)
}

// doRequestOnce 执行单次请求
func (c *ServiceClient) doRequestOnce(ctx context.Context, method, path string, body interface{}) ([]byte, error) {
	// 获取服务地址
	baseURL, err := c.GetServiceURL()
	if err != nil {
		return nil, fmt.Errorf("获取服务地址失败: %w", err)
	}

	// 准备请求体
	var buf bytes.Buffer
	if body != nil {
		if err := config.JSON.NewEncoder(&buf).Encode(body); err != nil {
			return nil, fmt.Errorf("编码请求体失败: %w", err)
		}
	}

	// 创建请求
	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, &buf)
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-ID", getRequestID(ctx))

	// 发送请求
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求发送失败: %w", err)
	}
	defer resp.Body.Close()

	// 处理响应
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应体失败: %w", err)
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("请求失败: 状态码=%d, 响应=%s", resp.StatusCode, string(responseBody))
	}

	return responseBody, nil
}

// getRequestID 从上下文中获取请求ID
func getRequestID(ctx context.Context) string {
	if id, ok := ctx.Value("X-Request-ID").(string); ok {
		return id
	}
	return ""
}

// Close 关闭客户端
func (c *ServiceClient) Close() {
	c.client.CloseIdleConnections()
}
