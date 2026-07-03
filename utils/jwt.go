package utils

import (
	"time"
	"webapp/config"

	"github.com/golang-jwt/jwt/v5"
)

type MyClaims struct {
	Id           string `json:"id"`
	Username     string `json:"username"`
	Roleid       string `json:"roleid"`
	Expire       string `json:"expire"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	jwt.RegisteredClaims
}

// 生成token
func SetToken(id string, username string, roleid string, expire string, access_token string, refresh_token string) (token string, err error) {
	SetClaims := MyClaims{
		Id:           id,
		Username:     username,
		Roleid:       roleid,
		Expire:       expire,
		AccessToken:  access_token,
		RefreshToken: refresh_token,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(3 * 365 * 24 * time.Hour)), //有效时间
			IssuedAt:  jwt.NewNumericDate(time.Now()),                               //签发时间
			NotBefore: jwt.NewNumericDate(time.Now()),                               //生效时间
			Issuer:    "myself",                                                     //签发人
			Subject:   "somebody",                                                   //主题
			Audience:  []string{"somebody_else"},                                    //用户
			ID:        "",                                                           //JWT ID用于标识该JWT
		},
	}
	// 使用指定的加密方式和声明类型创建新令牌
	tokenStruct := jwt.NewWithClaims(jwt.SigningMethodHS256, SetClaims)
	//获得完整的、签名的令牌
	token, err = tokenStruct.SignedString([]byte(config.JWT_KEY))
	if err != nil {
		return "", err
	}
	return "eye" + token, nil
}

// 验证token
func CheckToken(token string) (*MyClaims, error) {
	var claims *MyClaims
	check := token[3:]
	tokenObj, err := jwt.ParseWithClaims(check, &MyClaims{}, func(check *jwt.Token) (any, error) {
		return []byte(config.JWT_KEY), nil
	})
	if err == nil && tokenObj.Valid {
		claims = tokenObj.Claims.(*MyClaims)
	}
	return claims, err
}
