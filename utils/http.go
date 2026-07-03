package utils

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"webapp/config"
)

// 内置http请求
func Http(p map[string]any) (response map[string]any, err error) {
	// 准备请求体
	var body io.Reader
	// 准备请求URL
	url := "127.0.0.1"
	// 准备请求方式
	method := "POST"
	// 请求参数
	var contentType string
	if val, exists := p["query"].(any); exists {
		// 判断 query 的类型
		switch v := val.(type) {
		case string:
			// 如果是字符串类型，如 "id=1&name=test"
			contentType = "application/x-www-form-urlencoded"
			body = strings.NewReader(v)

		case map[string]any:
			// 如果是 map 类型，保持原来的 JSON 方式
			contentType = "application/json"
			jsonData, err := config.JSON.Marshal(v)
			if err != nil {
				return response, err
			}
			body = bytes.NewBuffer(jsonData)
		default:
			// 其他类型尝试转换为 JSON
			contentType = "application/json"
			jsonData, err := config.JSON.Marshal(val)
			if err != nil {
				return response, err
			}
			body = bytes.NewBuffer(jsonData)
		}
	}
	// 组装 ip
	if val, exists := p["ip"].(string); exists {
		url = val
	}
	// 组装 port
	if val, exists := p["port"].(string); exists {
		url = url + ":" + val
	}
	// 组装 url
	if val, exists := p["url"].(string); exists {
		url = url + val
	}
	// 组装 "http://"
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		url = "http://" + url
	}
	// 请求方式
	if val, exists := p["method"].(string); exists {
		method = strings.ToUpper(val)
	}
	// 创建HTTP请求
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return response, err
	}
	// 设置请求头
	req.Header.Set("Content-Type", contentType)
	if val, exists := p["header"].(map[string]any); exists {
		for k, v := range val {
			if s, ok := v.(string); ok {
				req.Header.Set(k, s)
			}
		}
	}
	// 7. 发送请求并获取响应
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return response, err
	}
	defer resp.Body.Close()
	// 8. 读取响应内容
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return response, err
	}
	//9. 尝试解析JSON响应
	response = map[string]any{
		"status_code": resp.StatusCode,
		"headers":     resp.Header,
	}
	var jsonData any
	if err := config.JSON.Unmarshal(respBody, &jsonData); err == nil {
		response["body"] = jsonData
	} else {
		response["body"] = string(respBody)
	}
	return response, err
}

// 获取token
func GetAccessToken(p map[string]any) (response map[string]any, err error) {
	code := p["code"].(string)
	state := p["state"].(string)
	ip := config.Conf.Logins.Ip
	port := fmt.Sprintf("%d", config.Conf.Logins.Port)
	redirect_uri := config.Conf.Logins.RedirectUri
	// scope := config.Conf.Logins.Scope
	client_id := config.Conf.Logins.ClientId
	client_secret := config.Conf.Logins.ClientSecret
	client := base64.StdEncoding.EncodeToString([]byte(client_id + ":" + client_secret))
	url := "/admin-api/system/oauth2/token"
	// 开始改写
	query := fmt.Sprintf("grant_type=authorization_code&code=%s&state=%s&redirect_uri=%s", code, state, redirect_uri)
	params := map[string]any{
		"ip":    ip,
		"port":  port,
		"url":   url,
		"query": query,
		"header": map[string]any{
			"Authorization": "Basic " + client,
			"Content-Type":  "application/x-www-form-urlencoded",
		},
	}
	return Http(params)
}

// 获取用户信息
func GetUserInfo(access_token string) (response map[string]any, err error) {
	ip := config.Conf.Logins.Ip
	port := fmt.Sprintf("%d", config.Conf.Logins.Port)
	// url := "/admin-api/system/oauth2/user/get"
	url := "/admin-api/system/user/profile/get"
	method := "GET"
	// 开始改写
	params := map[string]any{
		"ip":     ip,
		"port":   port,
		"url":    url,
		"method": method,
		"query":  "",
		"header": map[string]any{
			"Authorization": "Bearer " + access_token,
			"Content-Type":  "application/x-www-form-urlencoded",
		},
	}
	return Http(params)
}

// 获取用户列表
func GetUserList(access_token string) (response map[string]any, err error) {
	ip := config.Conf.Logins.Ip
	port := fmt.Sprintf("%d", config.Conf.Logins.Port)
	// url := "/admin-api/system/oauth2/user/get"
	url := "/admin-api/system/user/profile/get"
	method := "GET"
	// 开始改写
	params := map[string]any{
		"ip":     ip,
		"port":   port,
		"url":    url,
		"method": method,
		"query":  "",
		"header": map[string]any{
			"Authorization": "Bearer " + access_token,
			"Content-Type":  "application/x-www-form-urlencoded",
		},
	}
	return Http(params)
}

// 检查access_token是否有效
func CheckAccessToken(access_token string) (response map[string]any, err error) {
	ip := config.Conf.Logins.Ip
	port := fmt.Sprintf("%d", config.Conf.Logins.Port)
	client_id := config.Conf.Logins.ClientId
	client_secret := config.Conf.Logins.ClientSecret
	client := base64.StdEncoding.EncodeToString([]byte(client_id + ":" + client_secret))
	url := "/admin-api/system/oauth2/check-token"
	method := "POST"
	// 开始改写
	params := map[string]any{
		"ip":     ip,
		"port":   port,
		"url":    url,
		"method": method,
		"query":  fmt.Sprintf("token=%s", access_token),
		"header": map[string]any{
			"Authorization": "Basic " + client,
			"Content-Type":  "application/x-www-form-urlencoded",
		},
	}
	return Http(params)
}

// 刷新access_token
func RefreshAccessToken(refresh_token string) (response map[string]any, err error) {
	ip := config.Conf.Logins.Ip
	port := fmt.Sprintf("%d", config.Conf.Logins.Port)
	client_id := config.Conf.Logins.ClientId
	client_secret := config.Conf.Logins.ClientSecret
	client := base64.StdEncoding.EncodeToString([]byte(client_id + ":" + client_secret))
	url := "/admin-api/system/oauth2/token"
	method := "POST"
	// 开始改写
	params := map[string]any{
		"ip":     ip,
		"port":   port,
		"url":    url,
		"method": method,
		"query":  fmt.Sprintf("grant_type=refresh_token&refresh_token=%s", refresh_token),
		"header": map[string]any{
			"Authorization": "Basic " + client,
			"Content-Type":  "application/x-www-form-urlencoded",
		},
	}
	return Http(params)
}
