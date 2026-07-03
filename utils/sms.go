package utils

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
	"webapp/redis"
)

// SMSConfig 短信配置结构
type SMSConfig struct {
	BaseURL      string
	AccountSid   string
	AccountToken string
	AppId        string
}

var smsConfig = SMSConfig{
	BaseURL:      "https://app.cloopen.com:8883",
	AccountSid:   "2c94811c9860a9c4019a99f7a32351af",
	AccountToken: "5d53e504e5ae4ad5b7f7eda68aa936ce",
	AppId:        "2c94811c9860a9c4019a99f7a3d451b6",
}

// YunTongXin 容联云通讯短信服务
type YunTongXin struct {
	BaseURL      string
	AccountSid   string
	AccountToken string
	AppId        string
	TemplateId   string
}

// SMSService 短信服务单例
type SMSService struct {
	instance *YunTongXin
}

var (
	smsService *SMSService
	once       sync.Once
	httpClient *http.Client
)

// GetSMSService 获取短信服务单例
func GetSMSService(templateId string) *SMSService {
	once.Do(func() {
		// 创建HTTP客户端
		httpClient = &http.Client{
			Timeout: 30 * time.Second, // 总超时控制：从请求开始到响应体完全读取的总时间
			Transport: &http.Transport{
				MaxIdleConns:        20,               // 全局最大空闲连接数，避免频繁创建和关闭TCP连接，提高性能（即最多同时20个HTTP连接））
				MaxIdleConnsPerHost: 10,               // 每个目标主机最大空闲连接数，默认是2，这里提高到10以支持并发请求
				IdleConnTimeout:     90 * time.Second, // 空闲连接超时时间，超过90秒未使用的连接会被关闭，防止使用陈旧的连接，释放系统资源
			},
		}

		smsService = &SMSService{
			instance: &YunTongXin{BaseURL: smsConfig.BaseURL, AccountSid: smsConfig.AccountSid, AccountToken: smsConfig.AccountToken, AppId: smsConfig.AppId, TemplateId: templateId},
		}
		log.Println("短信服务初始化完成")
	})

	// 如果模板ID不同，更新实例
	if smsService.instance.TemplateId != templateId {
		smsService.instance.TemplateId = templateId
		log.Printf("短信模板ID更新为: %s", templateId)
	}

	return smsService
}

// CheckRedisKey 检查Redis中验证码状态和发送频率限制
// 返回：是否有有效验证码，验证码内容，是否可以重新发送，错误信息
func (s *SMSService) CheckRedisKey(phone string) (bool, bool, error) {
	redisKey := "phone_" + phone
	code, err := redis.GetString(redisKey)
	if err != nil {
		return false, true, err
	}
	if code != "" {
		// 有验证码，检查剩余有效期
		ttl, err := redis.Pttl(redisKey)
		if err != nil {
			return false, true, err
		}
		if ttl > 0 {
			ttlSeconds := int(ttl.Seconds())
			// 5分钟 = 300秒
			// 如果剩余时间 > 240秒（4分钟），说明刚发送不久，60秒内不能重发
			// 如果剩余时间 <= 240秒，说明距离上次发送已经超过60秒，可以重发
			canResend := ttlSeconds <= 240
			return true, canResend, nil
		}
	}

	// 验证码已过期，可以发送
	return false, true, nil
}

// GetTimestamp 获取时间戳 格式：yyyyMMddHHmmss
func (y *YunTongXin) GetTimestamp() string {
	return time.Now().Format("20060102150405")
}

// GetSig 生成签名
func (y *YunTongXin) GetSig(timestamp string) string {
	s := y.AccountSid + y.AccountToken + timestamp
	hash := md5.Sum([]byte(s))
	return strings.ToUpper(fmt.Sprintf("%x", hash))
}

// GetURL 生成请求URL
func (y *YunTongXin) GetURL(sig string) string {
	return fmt.Sprintf("%s/2013-12-26/Accounts/%s/SMS/TemplateSMS?sig=%s", y.BaseURL, y.AccountSid, sig)
}

// GetHeader 生成请求头
func (y *YunTongXin) GetHeader(timestamp string) map[string]string {
	s := fmt.Sprintf("%s:%s", y.AccountSid, timestamp)
	auth := base64.StdEncoding.EncodeToString([]byte(s))
	return map[string]string{
		"Accept":        "application/json",
		"Content-Type":  "application/json;charset=utf-8",
		"Authorization": auth,
	}
}

// RequestBody 请求体结构
type RequestBody struct {
	AppId      string   `json:"appId"`
	TemplateId string   `json:"templateId"`
	To         string   `json:"to"`
	Datas      []string `json:"datas"`
}

// GetBody 生成请求体
func (y *YunTongXin) GetBody(phone, code string) RequestBody {
	return RequestBody{
		AppId:      y.AppId,
		TemplateId: y.TemplateId,
		To:         phone,
		Datas:      []string{code, "5"}, // code: 验证码, "5": 有效期5分钟
	}
}

// SendSMS 发送短信
func (y *YunTongXin) SendSMS(phone, code string) (string, error) {
	if phone == "" || code == "" {
		return "", fmt.Errorf("phone number or code is empty")
	}

	timestamp := y.GetTimestamp()
	sig := y.GetSig(timestamp)
	url := y.GetURL(sig)
	header := y.GetHeader(timestamp)
	body := y.GetBody(phone, code)

	return y.post(url, header, body)
}

// post 发送HTTP POST请求
func (y *YunTongXin) post(url string, header map[string]string, body RequestBody) (string, error) {
	// 序列化请求体
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("error marshaling request body: %v", err)
	}

	// 创建请求
	req, err := http.NewRequestWithContext(context.Background(), "POST", url, bytes.NewBuffer(jsonBody))
	if err != nil {
		return "", fmt.Errorf("error creating request: %v", err)
	}

	// 设置请求头
	for key, value := range header {
		req.Header.Set(key, value)
	}

	// 发送请求
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("error sending request: %v", err)
	}
	defer resp.Body.Close()

	// 读取响应
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("error reading response: %v", err)
	}

	// 检查HTTP状态码
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP error: %d, Response: %s", resp.StatusCode, string(respBody))
	}

	return string(respBody), nil
}

// SendCodeWithChecks 发送验证码（同步返回结果）
func (s *SMSService) SendCodeWithChecks(phone string) (string, error) {
	// 1. 验证手机号格式
	if !ValidatePhoneNumber(phone) {
		return "", fmt.Errorf("手机号码格式不正确")
	}

	// 2. 检查Redis中验证码状态和发送频率限制
	hasCode, canResend, err := s.CheckRedisKey(phone)
	if err != nil {
		return "", fmt.Errorf("检查Redis失败: %v", err)
	}

	// 如果有有效的验证码，（60秒内不能重发）
	if hasCode && !canResend {
		return "", fmt.Errorf("发送过于频繁，请60秒后再试")
	}

	// 3. 生成新的验证码
	newCode := fmt.Sprintf("%04d", time.Now().Unix()%10000)
	if newCode == "0000" {
		newCode = "1234" // 避免生成0000
	}

	// 4. 设置Redis验证码（5分钟有效期）
	redisKey := "phone_" + phone
	err = redis.SetString(redisKey, newCode, 5*60*time.Second)
	if err != nil {
		return "", fmt.Errorf("设置Redis失败: %v", err)
	}

	// 6. 同步发送短信（等待结果）
	res, err := s.instance.SendSMS(phone, newCode)
	if err != nil {
		// 发送失败，删除Redis中的验证码
		redis.Del(redisKey)
		return "", fmt.Errorf("短信发送失败: %v", err)
	} else {
		var data map[string]any
		err := json.Unmarshal([]byte(res), &data)
		if err == nil && data["statusCode"].(string) != "000000" {
			// 发送成功，转发失败，删除Redis中的验证码
			redis.Del(redisKey)
			return "", fmt.Errorf(data["statusMsg"].(string))
		}
	}

	return newCode, nil
}

// 全局发送验证码方法（供user.go调用）
func SendVerificationCode(phone string) (string, error) {
	service := GetSMSService("1") // 使用模板ID "1"
	return service.SendCodeWithChecks(phone)
}
