package mqtt

import (
	"fmt"
	"log"
	"time"
	"webapp/config"
	"webapp/logger"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
)

var MqttService *Service
var Topic = "example/topic"

// 连接配置
type MqConfig struct {
	BrokerURL            string // 公共测试服务器(tcp 转 mqtt)
	ClientID             string // 客户端ID(唯一)
	Username             string // 客户端账户名称
	Password             string // 客户端密码
	TLSCertPath          string // 如果需要 TLS
	TLSKeyPath           string // 如果需要 TLS
	QoS                  byte   // 服务质量等级 0, 1 或 2
	Retain               bool   // 是否保留消息
	CleanSession         bool   // 是否清除会话
	MaxReconnectInterval time.Duration
	ConnectTimeout       time.Duration
	KeepAlive            time.Duration
}

type Metrics struct {
	PublishSuccess   prometheus.Counter
	PublishFailure   prometheus.Counter
	SubscribeSuccess prometheus.Counter
	SubscribeFailure prometheus.Counter
	ConnectionStatus prometheus.Gauge
}

func Init() {
	// Mosquitto 支持 MQTT 3.1.1 和 5.0 协议
	// 端口 Mqtt: 1883 \ WebSocket: 9001
	// GO Mqtt客户端负责订阅主题、定时分布信息
	if config.Conf.Mqtt.Service {
		InitMqttService()
	}
}

func InitMqttService() {
	// 1. 配置 MQTT 服务
	mqttConfig := MqConfig{
		BrokerURL:            fmt.Sprintf("tcp://%s:%s", config.Conf.Mqtt.Ip, config.Conf.Mqtt.Port),
		ClientID:             "go-client-" + uuid.New().String(),
		Username:             "",
		Password:             "",
		TLSCertPath:          "",
		TLSKeyPath:           "",
		QoS:                  0,
		Retain:               false,
		CleanSession:         true,
		MaxReconnectInterval: 10 * time.Second,
		ConnectTimeout:       5 * time.Second,
		KeepAlive:            30 * time.Second,
	}

	// 2. 初始化指标（可选）
	metrics := &Metrics{
		PublishSuccess: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "mqtt_publish_success_total",
			Help: "Total successful publishes",
		}),
		PublishFailure: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "mqtt_publish_failure_total",
			Help: "Total failed publishes",
		}),
		SubscribeSuccess: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "mqtt_subscribe_success_total",
			Help: "Total successful subscribes",
		}),
		SubscribeFailure: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "mqtt_subscribe_failure_total",
			Help: "Total failed subscribes",
		}),
		ConnectionStatus: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "mqtt_connection_status",
			Help: "Current connection status (1 for connected, 0 for disconnected)",
		}),
		// 其他指标...
	}

	// 3. 创建服务
	var err error
	MqttService, err = NewMqttService(mqttConfig, metrics)
	if err != nil {
		logger.LogError(err)
	}
	logger.LogInfo("启动MQTT监听服务...", nil)
	defer MqttService.Close()

	// 4. 订阅主题
	if err := MqttService.Subscribe(Topic, func(payload []byte) {
		var data map[string]interface{}
		if err := config.JSON.Unmarshal(payload, &data); err != nil {
			log.Printf("Failed to unmarshal: %v", err)
			return
		}
		log.Printf("Received: %+v", data)
	}); err != nil {
		log.Fatalf("Subscribe failed: %v", err)
	}

	// 5. 发布消息
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		go Publish()
	}
	select {}
}

func Publish() {
	msg := map[string]interface{}{
		"timestamp": time.Now().Unix(),
		"data":      "Hello from Go!",
	}
	if err := MqttService.Publish(Topic, msg); err != nil {
		fmt.Printf("Failed to publish: %v\n", err)
	} else {
		fmt.Println("Message published successfully")
	}
}
