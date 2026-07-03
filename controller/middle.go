package controller

import (
	"errors"
	"webapp/config"
	"webapp/model"
	"webapp/utils"

	"github.com/gin-gonic/gin"
)

func Table(c *gin.Context) {
	ctx := c.Request.Context()
	data, err := model.GetTables()
	select {
	case <-ctx.Done():
		c.Set("res", map[string]any{"err": errors.New("请求被取消或超时"), "data": ""})
	default:
		c.Set("res", map[string]any{"err": err, "data": data})
	}
}

func Query(c *gin.Context) {
	// 获取请求参数
	params, _ := c.Get("params")
	// 格式请求参数
	p := params.(map[string]any)
	// 获取请求上下文
	ctx := c.Request.Context()
	// 获取路由权限
	if p["model"].(string) == "role_route_auth" {
		claims, exist := c.Get("claims")
		if !exist {
			c.Set("res", map[string]any{"err": errors.New("缺少参数"), "data": ""})
		} else {
			u := *claims.(*utils.MyClaims)
			data := model.AuthRoute[u.Roleid]
			select {
			case <-ctx.Done():
				c.Set("res", map[string]any{"err": errors.New("请求被取消或超时"), "data": ""})
			default:
				c.Set("res", map[string]any{"err": nil, "data": data})
			}
		}
	} else {
		data, err := model.Query(p)
		select {
		case <-ctx.Done():
			c.Set("res", map[string]any{"err": errors.New("请求被取消或超时"), "data": ""})
		default:
			c.Set("res", map[string]any{"err": err, "data": data})
		}
	}
}

func Add(c *gin.Context) {
	params, _ := c.Get("params")
	if config.Conf.Temp.Sql {
		data, err := model.AddTemp(params.(map[string]any))
		c.Set("res", map[string]any{"err": err, "data": data})
	} else {
		data, err := model.Add(params.(map[string]any))
		c.Set("res", map[string]any{"err": err, "data": data})
	}
}

func Upd(c *gin.Context) {
	params, _ := c.Get("params")
	if config.Conf.Temp.Sql {
		err := model.UpdTemp(params.(map[string]any))
		c.Set("res", map[string]any{"err": err, "data": nil})
	} else {
		err := model.Upd(params.(map[string]any))
		c.Set("res", map[string]any{"err": err, "data": nil})
	}
}

func Del(c *gin.Context) {
	params, _ := c.Get("params")
	if config.Conf.Temp.Sql {
		err := model.DelTemp(params.(map[string]any))
		c.Set("res", map[string]any{"err": err, "data": nil})
	} else {
		err := model.Del(params.(map[string]any))
		c.Set("res", map[string]any{"err": err, "data": nil})
	}
}
