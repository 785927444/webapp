package controller

import (
	"errors"
	"time"
	"webapp/redis"

	"github.com/gin-gonic/gin"
)

func Get(c *gin.Context) {
	// 获取请求上下文
	ctx := c.Request.Context()
	// 获取请求参数
	params, _ := c.Get("params")
	// 格式请求参数
	p := params.(map[string]any)
	// 返回值
	var err error
	var data any
	// 获取实时库数据
	if p["model"].(string) == "redis" {
		data, err = getRedis(p)
	}
	select {
	case <-ctx.Done():
		c.Set("res", map[string]any{"err": errors.New("请求被取消或超时"), "data": data})
	default:
		c.Set("res", map[string]any{"err": err, "data": data})
	}
}

func Set(c *gin.Context) {
	// 获取请求上下文
	ctx := c.Request.Context()
	// 获取请求参数
	params, _ := c.Get("params")
	// 格式请求参数
	p := params.(map[string]any)
	// 返回值
	var err error
	var data any
	// 设置实时库数据
	if p["model"].(string) == "redis" {
		data, err = setRedis(p)
	}
	select {
	case <-ctx.Done():
		c.Set("res", map[string]any{"err": errors.New("请求被取消或超时"), "data": data})
	default:
		c.Set("res", map[string]any{"err": err, "data": data})
	}
}

// 获取实时库数据(model: redis（权限）, key: 键值（字符串、哈希 \ 字符串切片、哈希切片）)
func getRedis(p map[string]any) (data any, err error) {
	if key, exist := p["key"]; exist {
		data, err = redis.Get(key)
	}
	return data, err
}

// 获取实时库数据(model: redis（权限）, key: 键值（字符串、哈希）, value：值（字符串、映射）, time：过期时间（0、不设置不过期）)
func setRedis(p map[string]any) (data any, err error) {
	key, exist := p["key"]
	value, exist2 := p["value"]
	if exist && exist2 {
		if ptime, existTime := p["time"]; existTime {
			err = redis.Set(key, value, time.Duration(ptime.(float64))*time.Second)
		} else {
			err = redis.Set(key, value, 0)
		}
	}
	return data, err
}
