package router

import (
	"errors"
	"net/http"
	"webapp/config"
	"webapp/logger"
	"webapp/utils"

	"github.com/gin-gonic/gin"
)

type ResponseData struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data any    `json:"data"`
}

// ErrorResponse是一个辅助函数，用于创建错误响应
func ErrorResponse(c *gin.Context, status int, code int, message string, err error) {
	logger.LogError(err)
	c.JSON(status, &ResponseData{
		Code: code,
		Msg:  message,
		Data: nil,
	})
}

// SuccessResponse是一个辅助函数，用于创建成功响应
func SuccessResponse(c *gin.Context, status int, code int, data any, message string) {
	if config.Conf.Api.Secret && c.GetHeader("Content-Type") == "text/plain" {
		secret_key := c.GetString("secret_key")
		if secret_key != "" {
			// 返回: (encryptedResp, new_secret_key, err)
			Response, new_secret_key, err := utils.EncryptData(&utils.ResponseDatas{
				Code: code,
				Msg:  message,
				Data: data,
			}, secret_key)
			if err != nil {
				c.JSON(status, &ResponseData{
					Code: 500,
					Msg:  "响应加密失败: " + err.Error(),
					Data: nil,
				})
				return
			}
			if new_secret_key != "" {
				c.Header("Secret", new_secret_key)
			}
			c.String(status, Response)
		} else {
			c.JSON(status, &ResponseData{
				Code: code,
				Msg:  message,
				Data: "响应缺失secret_key",
			})
		}
	} else {
		c.JSON(status, &ResponseData{
			Code: code,
			Msg:  message,
			Data: data,
		})
	}
}

// responseMiddleware是处理统一HTTP响应格式的中间件
func responseMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		// 检查是否在处理请求时发生了错误
		if len(c.Errors) > 0 {
			err := c.Errors.Last()
			status := http.StatusInternalServerError
			ErrorResponse(c, status, http.StatusInternalServerError, err.Error(), err)
			return
		}
		// 检查是否设置了响应状态码
		res, exist := c.Get("res")
		if exist {
			err := res.(map[string]any)["err"]
			data := res.(map[string]any)["data"]
			code := res.(map[string]any)["code"]
			msg := res.(map[string]any)["msg"]
			status := http.StatusOK
			if value, ok := res.(map[string]any)["status"]; ok {
				status = value.(int)
			}
			if err != nil {
				if code != nil {
					ErrorResponse(c, status, code.(int), err.(error).Error(), err.(error))
				} else {
					ErrorResponse(c, status, http.StatusBadRequest, err.(error).Error(), err.(error))
				}
				return
			} else {
				if msg == nil {
					msg = "成功"
				}
				SuccessResponse(c, status, http.StatusOK, data, msg.(string))
				return
			}
		} else {
			status := http.StatusBadRequest
			ErrorResponse(c, status, http.StatusBadRequest, "响应异常", errors.New("响应异常"))
			return
		}
	}
}
