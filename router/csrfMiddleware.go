package router

import (
	"net/http"
	"webapp/config"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/csrf"
	adapter "github.com/gwatts/gin-adapter"
)

// 定义需要跳过 CSRF 的路径
var skipPaths = map[string]bool{
	"/api/v1/terminal/base/csrfToken":  true,
	"/api/v1/terminal/base/uploadFile": true,
}

func csrfMiddleware() gin.HandlerFunc {
	Secure := false
	if config.Conf.Mode == "release" && config.Conf.Csrf.Secure {
		Secure = true
	}
	csrfProtect := csrf.Protect(
		config.CSRF_KEY,     // 密钥（用于生成/验证 Token）
		csrf.Secure(Secure), // 是否仅限 HTTPS（开发设为 false，生产设为 true）
		csrf.HttpOnly(true), // 防止XSS读取
		// csrf.SameSite(csrf.SameSiteLaxMode), // Cookie 的 严格SameSiteStrictMode、放宽SameSiteLaxMode 策略
		csrf.CookieName("_gorilla_csrf"),     // Cookie 名称（后端自动设置的 Cookie）
		csrf.RequestHeader("X-CSRF-Token"),   // 请求头名称（前端可通过 Header 提交 Token）
		csrf.MaxAge(config.Conf.Csrf.MaxAge), // 从配置文件读取，0表示永不过期
		csrf.Path("/"),                       // Cookie作用路径
		// csrf.Domain("localhost"),            // 允许子端口共享
		csrf.ErrorHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"code":403,"msg":"CSRF token invalid"}`))
		})),
	)
	// 使用适配器转换为Gin中间件
	return adapter.Wrap(csrfProtect)
}

func tokenMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-CSRF-Token", csrf.Token(c.Request))
		c.Next()
	}
}
