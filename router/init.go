package router

import (
	"context"
	"fmt"
	"mime"
	"net/http"
	"path"
	"time"
	"webapp/config"
	"webapp/controller"
	"webapp/grpc"
	"webapp/logger"
	"webapp/model"

	pb "webapp/grpc/gen/go"

	"github.com/gin-contrib/pprof"
	"github.com/gin-gonic/gin"
)

func Init() *gin.Engine {
	gin.SetMode(config.Conf.Mode)
	r := gin.New()
	// GIN 配置
	if config.Conf.Mode == "debug" {
		// 启动分析
		pprof.Register(r)
		r.Use(gin.Logger())
	}
	r.Use(gin.Recovery())
	// r.ForwardedByClientIP = true
	// r.SetTrustedProxies([]string{"127.0.0.1"})
	// CORS 配置
	r.Use(corsMiddleware())
	// CSRF 策略
	if config.Conf.Csrf.Secret {
		r.Use(csrfMiddleware())
		r.Use(tokenMiddleware())
	}
	// 路由 配置
	if config.Conf.Http.Port != "" {
		// 静态资源目录
		r.Static("/static", "./static")
		// 健康检查
		r.GET("/health", func(c *gin.Context) {
			c.JSON(200, gin.H{
				"status": "UP",
			})
		})
		// 数据库检查
		r.GET("/ping", func(c *gin.Context) {
			stats := model.DB.Stats()
			response := map[string]any{
				"OpenConnections":    stats.OpenConnections,
				"InUse":              stats.InUse,
				"Idle":               stats.Idle,
				"WaitCount":          stats.WaitCount,
				"MaxOpenConnections": stats.MaxOpenConnections,
				"MaxIdleClosed":      stats.MaxIdleClosed,
				"WaitDuration":       stats.WaitDuration,
			}
			c.JSON(200, response)
		})
		// 测试http服务
		r.GET("/httpTest", func(c *gin.Context) {
			var params map[string]any
			c.BindJSON(&params)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			body, err := HttpClient.Request(ctx, "POST", "/api/v1/terminal/base/http", params)
			if err != nil {
				c.JSON(400, "错误1")
			} else {
				var res any
				if err := config.JSON.Unmarshal(body, &res); err != nil {
					c.JSON(400, "错误2")
				} else {
					c.JSON(200, res)
				}
			}
		})
		// 测试grpc服务
		r.GET("/grpcTest", func(c *gin.Context) {
			var params map[string]any
			c.BindJSON(&params)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var res pb.HelloResponse
			method := "/grpc.MyService/SayHello"
			req := pb.HelloRequest{Name: params["name"].(string)}
			defer cancel()
			err := grpc.GRPCClient.Invoke(ctx, method, &req, &res)
			if err != nil {
				c.JSON(400, "错误1")
			}
			c.JSON(200, res.Message)
		})
		// 下载
		r.GET("/api/v1/terminal/download/*filepath", controller.DownFile)
		// 预览
		r.GET("/preview/*filepath", func(c *gin.Context) {
			// 获取完整路径（例如：/static/plan/plan_text/plan_text1/2_plan_text1.xlsx）
			filePath := "." + c.Param("filepath")
			fmt.Println("filePath", filePath)
			// 1. 自动识别 MIME 类型 (核心：根据文件后缀动态生成 Header)
			contentType := mime.TypeByExtension(path.Ext(filePath))
			if contentType == "" {
				contentType = "application/octet-stream"
			}
			// 2. 设置 Header
			c.Header("Content-Type", contentType)
			c.Header("Content-Disposition", "inline") // 强制内联
			// 3. 高性能文件传输
			c.File(filePath)
		})
		apiGroup := r.Group("/api/v1/terminal", responseMiddleware(), requestMiddleware())
		{
			// 基础api
			baseGroup := apiGroup.Group("/base")
			{
				baseGroup.POST("/getUser", controller.GetUser)
				baseGroup.POST("/handleHttp", controller.HandleHttp)
				baseGroup.GET("/csrfToken", controller.GetCsrfToken)
				baseGroup.POST("/uploadFile", controller.UploadFile)
				baseGroup.POST("/changeFile", controller.ChangeFile)
				baseGroup.POST("/deleteFile", controller.DeleteFile)
				baseGroup.POST("/http", controller.Http)
				baseGroup.POST("/system", controller.GetSystemInfo)
				baseGroup.POST("/errlog", controller.GetErrLog)
				baseGroup.POST("/table", controller.Table)
			}
			// 用户api
			userGroup := apiGroup.Group("/user")
			{
				userGroup.POST("/code", controller.Code)
				userGroup.POST("/sendCode", controller.SendCode)
				userGroup.POST("/login", controller.Login)
			}
			// 中台api
			middleGroup := apiGroup.Group("/middle", authMiddleWare())
			// middleGroup := apiGroup.Group("/middle")
			{
				middleGroup.POST("/query", controller.Query)
				middleGroup.POST("/add", controller.Add)
				middleGroup.POST("/upd", controller.Upd)
				middleGroup.POST("/del", controller.Del)
				middleGroup.POST("/log", controller.Add)
			}
			// 实时api
			highGroup := apiGroup.Group("/high", authMiddleWare())
			// highGroup := apiGroup.Group("/high")
			{
				highGroup.POST("/get", controller.Get)
				highGroup.POST("/set", controller.Set)
			}
		}
		r.NoRoute(func(c *gin.Context) {
			c.JSON(http.StatusBadRequest, gin.H{"status": http.StatusNotFound, "msg": "not found", "data": ""})
		})
		// HTTP服务注册
		if config.Conf.Http.Service {
			InitHttpService()
			go CloseHttpService()
		}
		// HTTP服务发现
		if config.Conf.Http.Client {
			InitHttpClient()
		}
		logger.LogInfo("启动HTTP监听服务...", nil)
		r.Run(fmt.Sprintf(":%s", config.Conf.Http.Port))
	}
	return r
}
