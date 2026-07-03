package mqtt

import (
	"context"
	"crypto/tls"
	"fmt"
	"sync"
	"time"
	"webapp/config"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

type Service struct {
	client                 mqtt.Client
	config                 MqConfig
	reconnectSubscriptions map[string]func(payload []byte)
	subscriptionMutex      sync.RWMutex
	metrics                *Metrics
}

// 创建服务
func NewMqttService(cfg MqConfig, metrics *Metrics) (*Service, error) {
	opts := mqtt.NewClientOptions()
	opts.AddBroker(cfg.BrokerURL)
	opts.SetClientID(cfg.ClientID)
	opts.SetUsername(cfg.Username)
	opts.SetPassword(cfg.Password)
	opts.SetCleanSession(cfg.CleanSession)
	opts.SetMaxReconnectInterval(cfg.MaxReconnectInterval)
	opts.SetConnectTimeout(cfg.ConnectTimeout)
	opts.SetKeepAlive(cfg.KeepAlive)
	opts.SetAutoReconnect(true)
	// TLS 配置
	if cfg.TLSCertPath != "" && cfg.TLSKeyPath != "" {
		cert, err := tls.LoadX509KeyPair(cfg.TLSCertPath, cfg.TLSKeyPath)
		if err != nil {
			return nil, fmt.Errorf("failed to load TLS keys: %w", err)
		}
		opts.SetTLSConfig(&tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
		})
	}
	s := &Service{
		config:                 cfg,
		metrics:                metrics,
		reconnectSubscriptions: make(map[string]func(payload []byte)), // 初始化 map
	}

	opts.OnConnect = func(c mqtt.Client) {
		fmt.Println("MQTT connected successfully")
		if s.metrics != nil {
			s.metrics.ConnectionStatus.Set(1)
		}
		// 重连后重新订阅
		s.resubscribe()
	}
	opts.OnConnectionLost = func(c mqtt.Client, err error) {
		fmt.Println("MQTT connection lost: ", err)
		if s.metrics != nil {
			s.metrics.ConnectionStatus.Set(0)
		}
	}
	client := mqtt.NewClient(opts)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		return nil, fmt.Errorf("failed to connect to MQTT broker: %w", token.Error())
	}

	s.client = client
	return s, nil
}

func (s *Service) resubscribe() {
	s.subscriptionMutex.RLock()
	defer s.subscriptionMutex.RUnlock()

	if s.reconnectSubscriptions != nil {
		for topic, callback := range s.reconnectSubscriptions {
			if err := s.subscribeInternal(topic, callback); err != nil {
				fmt.Println("Failed to resubscribe to topic", topic, ":", err)
			}
		}
	}
}

func (s *Service) subscribeInternal(topic string, callback func(payload []byte)) error {
	token := s.client.Subscribe(topic, s.config.QoS, func(client mqtt.Client, msg mqtt.Message) {
		callback(msg.Payload())
	})

	if !token.WaitTimeout(5 * time.Second) {
		return fmt.Errorf("subscribe timeout")
	}
	return token.Error()
}

// 订阅主题
func (s *Service) Subscribe(topic string, callback func(payload []byte)) error {
	s.subscriptionMutex.Lock()
	defer s.subscriptionMutex.Unlock()

	if s.reconnectSubscriptions == nil {
		s.reconnectSubscriptions = make(map[string]func(payload []byte))
	}
	s.reconnectSubscriptions[topic] = callback

	if err := s.subscribeInternal(topic, callback); err != nil {
		return err
	}

	if s.metrics != nil {
		s.metrics.SubscribeSuccess.Inc()
	}
	return nil
}

func (s *Service) Unsubscribe(topics ...string) error {
	s.subscriptionMutex.Lock()
	defer s.subscriptionMutex.Unlock()

	for _, topic := range topics {
		delete(s.reconnectSubscriptions, topic)
	}

	token := s.client.Unsubscribe(topics...)
	if !token.WaitTimeout(5 * time.Second) {
		return fmt.Errorf("unsubscribe timeout")
	}
	return token.Error()
}

// 消息发布
func (s *Service) Publish(topic string, payload interface{}) error {
	return s.PublishWithContext(context.Background(), topic, payload)
}

func (s *Service) PublishWithContext(ctx context.Context, topic string, payload interface{}) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	jsonPayload, err := config.JSON.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	done := make(chan error, 1)
	token := s.client.Publish(topic, s.config.QoS, s.config.Retain, jsonPayload)

	go func() {
		select {
		case <-ctx.Done():
			done <- ctx.Err()
		case <-token.Done():
			done <- token.Error()
		}
	}()

	err = <-done
	if err != nil {
		if s.metrics != nil {
			s.metrics.PublishFailure.Inc()
		}
		return err
	}

	if s.metrics != nil {
		s.metrics.PublishSuccess.Inc()
	}
	return nil
}

func (s *Service) HealthCheck() bool {
	return s.client.IsConnected()
}

func (s *Service) HealthCheckWithRetry(retries int, interval time.Duration) bool {
	for i := 0; i < retries; i++ {
		if s.client.IsConnected() {
			return true
		}
		time.Sleep(interval)
	}
	return false
}

// 关闭服务
func (s *Service) Close() {
	s.client.Disconnect(250)
	if s.metrics != nil {
		s.metrics.ConnectionStatus.Set(0)
	}
}
