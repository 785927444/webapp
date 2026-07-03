package router

import (
	"errors"
	"io"
	"webapp/config"
	"webapp/utils"

	"github.com/gin-gonic/gin"
)

// requestMiddleware是处理统一HTTP请求格式的中间件
func requestMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		params := make(map[string]any)
		// 全局验证
		Authorizations := c.Request.Header.Get("AuthToken")
		if Authorizations != "" {
			Auth := Authorizations[3:]
			if Auth != "" && config.Conf.Api.Secret {
				Check, _ := utils.Decrypt(Auth)
				if config.SECRET_KEY != Check[3:] {
					c.Set("res", map[string]any{"err": errors.New("全局验证错误"), "data": nil, "code": 500})
					c.Abort()
					return
				}
			}
		} else {
			c.Set("res", map[string]any{"err": errors.New("全局验证缺少"), "data": nil, "code": 500})
			c.Abort()
			return
		}
		// 需密钥
		contentType := c.ContentType()
		if config.Conf.Api.Secret && contentType == "text/plain" {
			// 全局验证
			secret := c.Request.Header.Get("Secret")
			if secret != "" {
				// 读取body
				body, err := io.ReadAll(c.Request.Body)
				c.Request.Body.Close()
				data := string(body)
				if err != nil {
					c.Set("res", map[string]any{"err": errors.New("数据错误"), "data": nil, "code": 500})
					c.Abort()
					return
				} else {
					// 开始解密 支持get请求body为空
					var encryption = map[string]string{
						"secret": secret,
						"data":   data,
					}
					var secret_key string
					params, secret_key, err = utils.DecryptData(encryption)
					if err != nil {
						c.Set("res", map[string]any{"err": err, "data": nil, "code": 500})
						c.Abort()
						return
					}
					c.Set("secret_key", secret_key)
				}
			} else {
				c.Set("res", map[string]any{"err": errors.New("密钥验证缺少"), "data": nil, "code": 500})
				c.Abort()
				return
			}
		} else if len(contentType) >= 19 && contentType[:19] == "multipart/form-data" {
			params["upload"] = true
		} else {
			// 读取JSON
			if c.Request.Method == "GET" {
				for k, v := range c.Request.URL.Query() {
					if len(v) == 1 {
						params[k] = v[0]
					} else {
						params[k] = v
					}
				}
			} else {
				c.BindJSON(&params)
			}
		}
		c.Set("params", params)
		c.Next()
	}
}
