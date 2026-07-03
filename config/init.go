package config

import (
	"crypto/aes"
	"crypto/cipher"
	"os"
	"webapp/logger"

	jsoniter "github.com/json-iterator/go"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Name     string   `yaml:"name"`
	Mode     string   `yaml:"mode"`
	Domain   string   `yaml:"domain"`
	Http     Http     `yaml:"http"`
	Grpc     Grpc     `yaml:"grpc"`
	Mqtt     Mqtt     `yaml:"mqtt"`
	Jwt      Jwt      `yaml:"jwt"`
	Api      Api      `yaml:"api"`
	Csrf     Csrf     `yaml:"csrf"`
	Cors     Cors     `yaml:"cors"`
	Temp     Temp     `yaml:"temp"`
	Mysql    Mysql    `yaml:"mysql"`
	ShenTong ShenTong `yaml:"shentong"`
	Sqlite   Sqlite   `yaml:"sqlite"`
	Logins   Logins   `yaml:"logins"`
	Redis    Redis    `yaml:"redis"`
}

type Jwt struct {
	Key  string
	Time float64
}

type Api struct {
	Secret bool
	Key    string
}

type Csrf struct {
	Secret bool
	Key    string
	Secure bool
	MaxAge int
}

type Cors struct {
	Level int
	Port  []string
	White []string
}

type Http struct {
	Service bool
	Ip      string
	Port    string
	Client  bool
	Ip2     string
	Port2   string
}

type Grpc struct {
	Service bool
	Ip      string
	Port    string
	Client  bool
	Ip2     string
	Port2   string
}

type Mqtt struct {
	Service bool
	Ip      string
	Port    string
}

type Temp struct {
	Sql  bool
	Host string
}

type Mysql struct {
	Host         string `yaml:"host"`
	Port         int    `yaml:"port"`
	Database     string `yaml:"database"`
	Username     string `yaml:"username"`
	Password     string `yaml:"password"`
	MaxIdleConns int    `yaml:"max_idle_conns"`
	MaxOpenConns int    `yaml:"max_open_conns"`
}

type ShenTong struct {
	Host         string `yaml:"host"`
	Port         int    `yaml:"port"`
	Database     string `yaml:"database"`
	Schema       string `yaml:"schema"`
	Username     string `yaml:"username"`
	Password     string `yaml:"password"`
	MaxIdleConns int    `yaml:"max_idle_conns"`
	MaxOpenConns int    `yaml:"max_open_conns"`
}

type Sqlite struct {
	Path        string `yaml:"path"`
	MaxOpenConn int    `yaml:"max_idle_conn"`
	MaxIdleConn int    `yaml:"max_open_conn"`
}

type Logins struct {
	Ip           string `yaml:"ip"`
	Port         int    `yaml:"port"`
	Scope        string `yaml:"scope"`
	RedirectUri  string `yaml:"redirect_uri"`
	ClientId     string `yaml:"client_id"`
	ClientSecret string `yaml:"client_secret"`
}

type Redis struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

var Conf Config
var JWT_KEY string
var SECRET_KEY string
var CSRF_KEY []byte
var JSON = jsoniter.ConfigCompatibleWithStandardLibrary

// 缓存Block对象
var Block cipher.Block

func Init() {
	configFile := "./config.yaml"
	yamlFile, err := os.ReadFile(configFile)
	if err != nil {
		logger.LogError(err)
		panic("读取yaml文件失败:" + err.Error())
	}
	err = yaml.Unmarshal(yamlFile, &Conf)
	if err != nil {
		logger.LogError(err)
		panic("解析yaml文件失败:" + err.Error())
	}
	setConfig()
	logger.LogInfo("配置文件初始化...", nil)
}

// 设置默认配置
func setConfig() {
	// 登录密钥
	if Conf.Jwt.Key != "" {
		JWT_KEY = Conf.Jwt.Key
	} else {
		JWT_KEY = "0382d3ddd516d4c790edad708001b5ec1f02c09470e8340d9ea1a057cd7f3d1f"
	}
	// 请求密钥
	if Conf.Api.Key != "" {
		SECRET_KEY = Conf.Api.Key
	} else {
		SECRET_KEY = "my_32_byte_long_secret_key_12345"
	}
	if Conf.Api.Secret {
		Block, _ = aes.NewCipher([]byte(SECRET_KEY))
	}
	// CSRF密钥
	if Conf.Csrf.Key != "" {
		CSRF_KEY = []byte(Conf.Csrf.Key)
	} else {
		CSRF_KEY = []byte("8b#2Fp9zXqL!6sDvmY4*KtR0wN7Gh5")
	}
}

// 32字节密钥
// func generateSecureKey() string {
// 	key := make([]byte, 32)
// 	if _, err := rand.Read(key); err != nil {
// 		panic(err)
// 	}
// 	return hex.EncodeToString(key)
// }

// 32字节密钥
// func generateSecureKey2() []byte {
// 	key := make([]byte, 32)
// 	if _, err := rand.Read(key); err != nil {
// 		panic(err)
// 	}
// 	return key
// }
