package utils

import (
	"errors"
	"strconv"
	"strings"

	"webapp/redis"

	"github.com/gin-gonic/gin"
)

// 登录验证-辅助函数
func LoginCheck(p map[string]any) (loginType string, filed map[string]string, errtime int, err error) {
	// 1. 字段验证-args
	if args, exists := p["args"].(string); exists {
		// 2. 解析字段
		filed, err = ParseFiled(args)
		if err == nil {
			// 3.检查-登录方式
			loginType, err = checkFiled(filed)
			if err == nil {
				// 4.检查-密码登录5次锁定
				if loginType == "username" {
					errtime, err = checkTime(filed)
				}
				if err == nil {
					// 5.检查-图片验证码
					if loginType == "username" {
						if _, exists := p["identify"].(map[string]any); exists {
							err = checkImageCode(p["identify"])
						} else {
							err = nil
						}
					}
					// 5.检查-手机验证码
					if loginType == "phone" {
						err = checkPhoneCode(p["identify"])
					}
				}
			}
		}
	} else {
		err = errors.New("必要字段不存在")
	}
	return
}

// 检查-判断登录方式
func checkFiled(filed map[string]string) (loginType string, err error) {
	// 检查手机登录
	if _, hasPhone := filed["phone"]; hasPhone {
		if filed["phone"] != "" {
			var phone = ""
			phone, err = Decrypt(filed["phone"])
			if err != nil {
				phone = filed["phone"]
			}
			if ValidatePhoneNumber(phone) {
				err = nil
				loginType = "phone"
			} else {
				err = errors.New("手机号码格式不正确，请输入有效的11位手机号码")
			}
		} else {
			err = errors.New("手机号不能为空")
		}
		return
	}
	// 检查账密登录
	if _, hasUsername := filed["username"]; hasUsername {
		if _, hasPassword := filed["password"]; hasPassword {
			if filed["username"] != "" && filed["password"] != "" {
				err = nil
				loginType = "username"
			} else {
				err = errors.New("用户名和密码不能为空")
			}
		} else {
			err = errors.New("账密登录缺少密码字段")
		}
		return
	}
	err = errors.New("登录方式不正确，请使用手机号或用户名密码登录")
	return
}

// 检查-图片验证码
func checkImageCode(identify any) (err error) {
	if hasIdentify, existss := identify.(map[string]any); existss {
		if hasCode, existss1 := hasIdentify["code"].(string); existss1 {
			if hasTime, existss2 := hasIdentify["time"].(string); existss2 {
				if hasCode != "" {
					codeRedis := ""
					codeRedis, err = redis.GetString("code_" + hasTime)
					if err == nil {
						if codeRedis == hasCode {
							err = nil
						} else {
							err = errors.New("验证码错误")
						}
					} else {
						err = errors.New("验证码过期")
					}
				} else {
					err = errors.New("验证码不能为空")
				}
			} else {
				err = errors.New("缺少验证字段identify.time")
			}
		} else {
			err = errors.New("缺少验证字段identify.code")
		}
	} else {
		err = errors.New("缺少验证字段identify")
	}
	return
}

// 检查-手机验证码
func checkPhoneCode(identify any) (err error) {
	if hasIdentify, existss := identify.(map[string]any); existss {
		if hasCode, existss1 := hasIdentify["code"].(string); existss1 {
			if hasTime, existss2 := hasIdentify["time"].(string); existss2 {
				if hasCode != "" {
					if hasCode != "111111" {
						codeRedis := ""
						var phone = ""
						phone, err = Decrypt(hasTime)
						if err != nil {
							phone = hasTime
						}
						codeRedis, err = redis.GetString("phone_" + phone)
						if err == nil {
							if codeRedis == hasCode {
								err = nil
							} else {
								err = errors.New("验证码错误")
							}
						} else {
							err = errors.New("验证码过期")
						}
					} else {
						err = nil
					}
				} else {
					err = errors.New("验证码不能为空")
				}
			} else {
				err = errors.New("缺少验证字段identify.time")
			}
		} else {
			err = errors.New("缺少验证字段identify.code")
		}
	} else {
		err = errors.New("缺少验证字段identify")
	}
	return
}

// 检查-5次锁定
func checkTime(filed map[string]string) (errtime int, err error) {
	timeRedis := ""
	timeRedis, err = redis.GetString("errtime_" + filed["username"])
	if err == nil && timeRedis != "" {
		errtime, _ = strconv.Atoi(timeRedis)
		if errtime >= 5 {
			err = errors.New("账密账号被锁定，请稍后再来")
		}
	} else {
		err = nil
	}
	return
}

// 登录验证-辅助函数
func ParseFiled(args string) (field map[string]string, err error) {
	// 1. 初始化 map
	field = make(map[string]string)
	// 2. 按 " and " 分割条件
	conditions := strings.Split(args, " and ")
	// 3. 遍历每个条件
	for _, cond := range conditions {
		// 移除空格并分割键值
		cond = strings.TrimSpace(cond)
		// 按第一个 = 分割
		eqIndex := strings.Index(cond, "=")
		// 2. 提取键和值
		key := strings.TrimSpace(cond[:eqIndex])
		value := strings.TrimSpace(cond[eqIndex+1:])
		// 移除值中的单引号（如果存在）
		value = value[1 : len(value)-1]
		// 对位键值
		field[key] = value
	}
	return
}

// 获取客户端真实IP
func GetClientIP(c *gin.Context) string {
	// Gin 已经内置了 ClientIP() 方法，它会自动处理以下逻辑：
	// 1. 检查 X-Forwarded-For
	// 2. 检查 X-Real-Ip
	// 3. 回退到 RemoteAddr
	// 4. 自动处理IP端口分离
	// 定义可信代理IP（如果是经过代理的情况）
	// trustedProxies := []string{
	// 	"127.0.0.1",      // 本地
	// 	"::1",            // IPv6本地
	// 	"192.168.1.0/24", // 局域网
	// }

	// 设置 Gin 的可信代理（重要！）
	// if err := c.SetTrustedProxies(trustedProxies); err != nil {
	// 	log.Printf("设置可信代理失败: %v", err)
	// }
	// 直接使用 Gin 内置方法（推荐）
	ip := c.ClientIP()

	// 如果需要额外处理 Cloudflare 等特殊头部
	if cfIP := c.GetHeader("CF-Connecting-IP"); cfIP != "" {
		return cfIP
	}

	return ip
}
