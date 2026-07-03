package controller

import (
	"errors"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"time"
	"webapp/config"
	"webapp/model"
	"webapp/redis"
	"webapp/utils"

	"github.com/gin-gonic/gin"
)

var admin = map[string]any{
	"id":          "1",
	"name":        "JTNG",
	"username":    "JTNG",
	"password":    "791D1D9348606965B2D829DB16693FC2",
	"phone":       "MTg4ODg4ODg4ODg=",
	"role_id":     "1",
	"status":      "0",
	"expire":      "",
	"station_num": "",
}

var surnames = "李王张刘陈杨赵黄周吴徐孙胡朱高林文何郭马罗梁宋郑谢韩唐冯于董萧程曹龚袁邓许傅沈曾彭吕苏卢蒋蔡贾丁魏薛贺叶阎余潘杜戴夏钟汪田任姜范方石姚赖谭廖邹熊金陆郝孔白崔康毛邱秦江史乔顾侯邵孟龙万段雷钱汤尹黎易常武"
var nameChars = "伟勇军磊静丽强艳杰涛明超秀兰霞平刚华文英辉玲娜芳丹洁红亮琳飞剑博凯健俊帆阳帅鑫鹏斌蕊睿智敏慧翔宇晨璐萌玮琦旭昕尧舜禹星辰宸翰安邦宝保彬斌波昌成城诚川达德栋发风峰光海浩和宏鸿华辉杰金锦靖君科乐立良龙宁培启荣山生胜盛世泰文武熙祥新雄扬洋毅渊泽展哲振正志智忠柱安宝本宾才长常晨辰承川春德东凡丰风刚纲歌格谷关光国果海汉航浩和河恒宏华吉季佳建江杰靖俊朗乐磊力良林龙孟明楠宁鹏平齐琦琪强荣瑞山杉生圣石实士书帅松涛田万旺伟武西希喜夏相祥晓新华轩阳扬尧宜易毅逸英永勇友宇玉元源远云泽展昭哲振正志中舟洲柱卓子宗祖佐作"

// 生成验证
func Code(c *gin.Context) {
	params, _ := c.Get("params")
	p := params.(map[string]any)
	if ptime, exists := p["time"].(string); exists {
		code := "code_" + ptime
		data := fmt.Sprintf("%04d", rand.Intn(10000))
		err := redis.SetString(code, data, 5*60*time.Second)
		if err == nil {
			c.Set("res", map[string]any{"err": nil, "data": data})
		} else {
			c.Set("res", map[string]any{"err": err, "data": ""})
		}
	} else {
		c.Set("res", map[string]any{"err": errors.New("获取code失败"), "data": ""})
	}
}

// 发送短信验证
func SendCode(c *gin.Context) {
	params, _ := c.Get("params")
	p := params.(map[string]any)
	if phone, exists := p["time"].(string); exists {
		// 使用优化的短信服务（单例、异步、Redis预检查）
		_, err := utils.SendVerificationCode(phone)
		if err != nil {
			// 根据错误类型返回不同的消息
			if err.Error() == "发送过于频繁，请60秒后再试" {
				c.Set("res", map[string]any{"err": err, "data": "", "msg": "发送过于频繁，请稍后再试"})
			} else if err.Error() == "手机号码格式不正确" {
				c.Set("res", map[string]any{"err": err, "data": "", "msg": "请填写正确的电话号码"})
			} else {
				c.Set("res", map[string]any{"err": err, "data": "", "msg": "发送失败，请稍后重试"})
			}
			return
		}
		c.Set("res", map[string]any{"err": nil, "data": map[string]string{"code": ""}, "msg": "短信验证码已发送，请注意查收"})
	} else {
		c.Set("res", map[string]any{"err": errors.New("请填写电话号码"), "data": "", "msg": "请填写电话号码"})
	}
}

// 登录
func Login(c *gin.Context) {
	var token string
	var user map[string]any
	params, _ := c.Get("params")
	p := params.(map[string]any)
	// 检查必要字段-登录方式
	loginType, filed, errtime, err := utils.LoginCheck(p)
	if err == nil {
		// 获取登录信息
		var res []map[string]any
		res, err = getUser(p, filed, loginType)
		if err == nil {
			// 数据存在
			if len(res) != 0 {
				// 用户处理
				user, err = dealUser(c, res, loginType)
				// 重新生成token
				if err == nil {
					token, err = TokenUser(user, loginType)
					// 更新登录时间
					if err == nil && user["id"] != "1" {
						err = UpdataLoginTime(p, user["id"], loginType)
					}
				}
			} else {
				// 数据不存在
				// username:查询错误处理
				if loginType == "username" {
					if errtime <= 5 {
						err = redis.SetString("errtime_"+filed["username"], strconv.Itoa(errtime+1), 1*3600*time.Second)
						if err == nil {
							err = errors.New("用户不存在或密码错误 (尝试剩余次数: " + strconv.Itoa(5-(errtime+1)) + ")")
						}
					} else {
						err = errors.New("用户不存在或密码错误")
					}
				}
				// phone:查询错误处理
				if loginType == "phone" {
					// 新增手机用户
					err = addNewUser(p, filed)
					if err == nil {
						res, err = getUser(p, filed, loginType)
						if err == nil && len(res) != 0 {
							// 用户处理
							user, err = dealUser(c, res, loginType)
							// 重新生成token
							if err == nil {
								token, err = TokenUser(user, loginType)
							}
						}
					}
				}
			}
		}
	}
	data := map[string]any{"user": user, "token": token}
	c.Set("res", map[string]any{"err": err, "data": data})
}

// 获取用户
func getUser(p map[string]any, filed map[string]string, loginType string) (res []map[string]any, err error) {
	// 手机登录
	if loginType == "phone" {
		// 特殊处理 免验证
		if filed["phone"] == "18888888888" || filed["phone"] == "MTg4ODg4ODg4ODg=" {
			res = append(res, admin)
		} else {
			res, err = model.Query(p)
		}
	}
	// 账密登录
	if loginType == "username" {
		// 特殊处理 免验证
		if filed["username"] == "?" || filed["username"] == "JTNG" {
			if filed["password"][5:len(filed["password"])-5] == "791D1D9348606965B2D829DB16693FC2" {
				res = append(res, admin)
			} else {
				err = errors.New("密码错误")
			}
		} else {
			// 账号判断
			if args, ok := p["args"].(string); ok {
				if index := strings.Index(args, " and password="); index != -1 {
					p["args"] = args[:index]
				}
			}
			res, err = model.Query(p)
			// 密码判断
			if err == nil && len(res) != 0 {
				if password, ok := res[0]["password"].(string); ok {
					// 密码错误
					if password[5:len(password)-5] != filed["password"][5:len(filed["password"])-5] {
						res = res[:0]
					}
				}
			}
		}
	}
	return
}

// 用户处理
func dealUser(c *gin.Context, res []map[string]any, loginType string) (user map[string]any, err error) {
	user = res[0]
	user["ip"] = utils.GetClientIP(c)
	delete(user, "password")
	// 判断是否过期
	expireStr, _ := user["expire"].(string)
	if expireStr != "" {
		var Expire int64
		Expire, err = strconv.ParseInt(expireStr, 10, 64)
		if err == nil && time.Now().After(time.UnixMilli(Expire)) {
			err = errors.New("用户已过期")
		}
	}
	// 判断是否禁用
	if err == nil {
		statusStr, _ := user["status"].(string)
		if statusStr != "" && statusStr != "0" {
			err = errors.New("用户已禁用")
		}
	}
	return
}

// 重新生成token
func TokenUser(user map[string]any, loginType string) (token string, err error) {
	id := fmt.Sprint(user["id"])
	username := fmt.Sprint(user["username"])
	roleid := fmt.Sprint(user["role_id"])
	expire, _ := user["expire"].(string)
	// 判断是否有access_token
	access_token := ""
	if value, exists := user["access_token"]; exists {
		if val, ok := value.(string); ok {
			access_token = val
		}
	}
	// 判断是否有refresh_token
	refresh_token := ""
	if value, exists := user["refresh_token"]; exists {
		if val, ok := value.(string); ok {
			refresh_token = val
		}
	}
	token, err = utils.SetToken(id, username, roleid, expire, access_token, refresh_token)
	if err == nil {
		// token重新存redis
		jwtTime := 2.0
		if config.Conf.Jwt.Time != 0 {
			jwtTime = config.Conf.Jwt.Time
		}
		err = redis.SetString(id, token, time.Duration(jwtTime*3600)*time.Second)
		// 删除临时
		if loginType == "username" {
			err = redis.Del("errtime_" + username)
		}
	}
	return
}

// 更新登录时间
func UpdataLoginTime(p map[string]any, id any, loginType string) (err error) {
	data := map[string]any{
		"model": p["model"],
		"list": []any{
			map[string]any{
				"id":         id,
				"login_time": time.Now().UnixMilli(),
			},
		},
	}
	err = model.Upd(data)
	return
}

// 新增手机用户
func addNewUser(p map[string]any, filed map[string]string) (err error) {
	// 1. 获取最低角色
	roleParams := map[string]any{"args": "CAST(id AS SIGNED)>1", "order": "CAST(id AS SIGNED) DESC", "limit": 1, "model": "t_role"}
	role, err := model.Query(roleParams)
	if err == nil && len(role) > 0 {
		if role_id, exists := role[0]["id"].(string); exists {
			// 2. 新增用户
			name := func() string {
				surnameChars := []rune(surnames)
				surname := string(surnameChars[rand.Intn(len(surnameChars))])
				givenName := ""
				chars := []rune(nameChars)
				for i := 0; i < 2; i++ {
					givenName += string(chars[rand.Intn(len(chars))])
				}
				return surname + givenName
			}()
			newUser := map[string]any{
				"model": p["model"],
				"list": []any{
					map[string]any{
						"id":         "",
						"role_id":    role_id,
						"phone":      filed["phone"],
						"name":       utils.Encrypt(name),
						"login_time": time.Now().UnixMilli(),
					},
				},
			}
			_, err = model.Add(newUser)
		}
	}
	return
}
