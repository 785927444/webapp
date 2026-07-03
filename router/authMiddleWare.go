package router

import (
	"errors"
	"fmt"
	"strconv"
	"time"
	"webapp/config"
	"webapp/controller"
	"webapp/model"
	"webapp/redis"
	"webapp/utils"

	"github.com/gin-gonic/gin"
)

func authMiddleWare() gin.HandlerFunc {
	// log.Println("权限验证中间件...")
	return func(c *gin.Context) {
		// 是否权限
		auth, err, code := IsAuth(c)
		if err == nil && auth != nil {
			// 登录验证
			err, code = loginAuth(c)
			if err == nil {
				// 角色验证
				err, code = roleAuth(c, auth)
			}
		} else {
			// 刷新token时间(需登录)
			refreshTokenTime(c)
		}
		if err != nil {
			c.Set("res", map[string]any{"err": err, "data": nil, "code": code})
			c.Abort()
			return
		}
		c.Next()
	}
}

func IsAuth(c *gin.Context) (auth map[string]any, err error, code int) {
	params, _ := c.Get("params")
	p := params.(map[string]any)
	if _, exists := p["model"]; exists {
		if p["model"].(string) == "role_route_auth" {
			auth = map[string]any{"path": c.Request.URL.Path, "model": p["model"]}
		} else {
			if err = utils.ValidateSqlParams(p); err != nil {
				return auth, err, 710
			}
			conditions := map[string]any{"path": c.Request.URL.Path, "model": p["model"]}
			auth = utils.Find(model.AuthList, conditions)
		}
	} else {
		err = errors.New("no exists model")
	}
	return auth, err, 700
}

func loginAuth(c *gin.Context) (err error, code int) {
	accessToken := ""
	refreshToken := ""
	errCode := 600
	tokenHeader := c.Request.Header.Get("Authorization")
	if tokenHeader == "" {
		err = errors.New("no token")
	} else {
		var claims *utils.MyClaims
		claims, err = utils.CheckToken(tokenHeader)
		if err == nil {
			tokenRedis := ""
			key := (*claims).Id
			tokenRedis, err = redis.GetString(key)
			if err != nil || tokenHeader != tokenRedis {
				errorMsg := fmt.Sprintf("token is expire, tokenHeader: %s, tokenRedis: %s", tokenHeader, tokenRedis)
				err = errors.New(errorMsg)
			} else {
				// 判断用户是否过期
				if (*claims).AccessToken != "" && (*claims).RefreshToken != "" {
					accessToken = (*claims).AccessToken
					refreshToken = (*claims).RefreshToken
					// 检查access_token是否有效
					access_response, err2 := utils.CheckAccessToken(accessToken)
					if err2 != nil {
						err = err2
						errCode = 550
					} else {
						access_body := access_response["body"].(map[string]any)
						// fmt.Printf("access_body---%+v \n", access_body)
						// code = 401 即过期 需要刷新token
						if _, ok := access_body["code"].(float64); ok && code == 401 {
							// refreshToken 换新的 accessToken
							refresh_response, err3 := utils.RefreshAccessToken(refreshToken)
							if err3 != nil {
								err = err3
								errCode = 551
							} else {
								refresh_body := refresh_response["body"].(map[string]any)
								// fmt.Printf("refresh_body---%+v \n", refresh_body)
								// code = 401 即过期 refreshToken 也过期了
								if _, ok := refresh_body["code"].(float64); ok && code == 401 {
									err = errors.New("refresh_token is expire")
									errCode = 555
								} else {
									// fmt.Printf("*claims---%+v \n", *claims)
									if data, ok := refresh_body["data"].(map[string]any); ok {
										accessToken = data["access_token"].(string)
										user := map[string]any{
											"id":            (*claims).Id,
											"username":      (*claims).Username,
											"role_id":       (*claims).Roleid,
											"expire":        (*claims).Expire,
											"refresh_token": (*claims).RefreshToken,
											"access_token":  data["access_token"].(string),
										}
										token, err := controller.TokenUser(user, "username")
										if err == nil {
											// 响应头返回新的token
											c.Header("Authorization", token)
										}
									}
								}
							}
						}
					}
				}
				if err == nil {
					c.Set("claims", claims)
				}
			}
		}
	}
	return err, errCode
}

func roleAuth(c *gin.Context, auth map[string]any) (err error, code int) {
	claims, exist := c.Get("claims")
	if !exist {
		err = errors.New("claims is exist")
	} else {
		u := *claims.(*utils.MyClaims)
		params, exist := c.Get("params")
		if !exist {
			err = errors.New("params is exist")
		} else {
			p := params.(map[string]any)
			if u.Roleid != "1" {
				if err == nil && u.Expire != "" {
					var Expire int64
					Expire, err = strconv.ParseInt(u.Expire, 10, 64)
					if err == nil && time.Now().After(time.UnixMilli(Expire)) {
						err = errors.New("用户已过期")
					}
				}
				if err == nil && p["model"].(string) != "role_route_auth" {
					args := fmt.Sprintf("role_id = '%s' AND auth_id = '%s'", u.Roleid, auth["id"].(string))
					query := map[string]any{"model": "t_role_auth", "args": args}
					var list []map[string]any
					list, err = model.Query(query)
					if err == nil {
						if len(list) == 0 {
							err = errors.New("无权限")
						}
					}
				}
			}
		}
	}
	return err, 800
}

// 刷新token时间
func refreshTokenTime(c *gin.Context) {
	tokenHeader := c.Request.Header.Get("Authorization")
	if tokenHeader == "" || c.Request.Header.Get("Refresh") != "true" {
		return
	}
	go func() {
		claims, err := utils.CheckToken(tokenHeader)
		if err != nil {
			return
		}
		key := (*claims).Id
		tokenRedis, err := redis.GetString(key)
		if err != nil {
			return
		}
		if tokenHeader == tokenRedis {
			jwtTime := 2.0
			if config.Conf.Jwt.Time != 0 {
				jwtTime = config.Conf.Jwt.Time
			}
			redis.SetString(key, tokenHeader, time.Duration(jwtTime*3600)*time.Second)
		}
	}()
}
