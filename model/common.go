package model

import (
	"fmt"
	"sync"
	"webapp/logger"
)

var globalMux sync.Mutex

// 更新全局变量
func UpdateGlobal(model string) {
	// 先检查是否需要更新，避免不必要的锁
	needUpdate := model == "-1" || model == "t_table" || model == "t_role" || model == "t_auth" || model == "t_route" || model == "t_role_auth" || model == "t_role_route"
	if !needUpdate {
		return
	}
	// 加互斥锁 保护共享资源，确保在并发（多线程）环境中只有一个 goroutine 能够访问特定的代码区块或数据
	globalMux.Lock()
	defer globalMux.Unlock()
	// 初始化全局中台表
	if model == "-1" || model == "t_table" {
		fmt.Printf("更新全局中台表 model: %s\n", model)
		queryModelData("t_table", &TableList, "TableList")
	}
	// 初始化全局角色
	if model == "-1" || model == "t_role" {
		fmt.Printf("更新全局角色 model: %s\n", model)
		queryModelData("t_role", &RoleList, "RoleList")
	}
	// 初始化全局角色
	if model == "-1" || model == "t_role" {
		fmt.Printf("更新全局角色 model: %s\n", model)
		queryModelData("t_role", &RoleList, "RoleList")
	}
	// 初始化全局权限
	if model == "-1" || model == "t_auth" {
		fmt.Printf("更新全局权限 model: %s: \n", model)
		queryModelData("t_auth", &AuthList, "AuthList")
	}
	// 初始化全局路由
	if model == "-1" || model == "t_route" {
		fmt.Printf("更新全局路由 model: %s: \n", model)
		queryModelData("t_route", &RouteList, "RouteList")
	}
	// 初始化角色权限
	if model == "-1" || model == "t_role_auth" {
		fmt.Printf("更新全局角色权限 model: %s: \n", model)
		queryModelData("t_role_auth", &RoleAuthList, "RoleAuthList")
	}
	// 初始化角色路由
	if model == "-1" || model == "t_role_route" {
		fmt.Printf("更新全局角色路由 model: %s: \n", model)
		queryModelData("t_role_route", &RoleRouteList, "RoleRouteList")
	}
	// 初始化角色-权限-路由
	SetAuthRoute(model)
}

// 通用查询函数
func queryModelData(modelName string, target *[]map[string]any, logName string) {
	query := map[string]any{"model": modelName}
	result, err := Query(query)
	if err != nil {
		logger.LogError(err)
		return
	}
	*target = result
	logger.LogInfo("全局"+logName+"设置成功...", nil)
}

func SetAuthRoute(model string) {
	if model == "-1" || model == "t_role" || model == "t_auth" || model == "t_route" || model == "t_role_auth" || model == "t_role_route" {
		fmt.Printf("更新全局角色-权限-路由 model: %s: \n", model)
		ctx := make(map[string]any)
		for _, role := range RoleList {
			id := role["id"].(string)
			ctx[id] = map[string]any{"routes": getRoutes(id), "auths": getAuths(id)}
		}
		AuthRoute = ctx
	}
}

func getRoutes(role_id string) *[]map[string]any {
	// 判断特殊
	if role_id == "1" {
		return &RouteList
	}

	// 预分配容量，减少内存分配
	var ids []string
	for _, item := range RoleRouteList {
		if item["role_id"] == role_id {
			ids = append(ids, item["route_id"].(string))
		}
	}

	// 使用map优化查找性能
	routeMap := make(map[string]bool)
	for _, id := range ids {
		routeMap[id] = true
	}

	// 获取路由
	var routes []map[string]any
	for _, item := range RouteList {
		if routeMap[item["id"].(string)] {
			routes = append(routes, item)
		}
	}
	return &routes
}

func getAuths(role_id string) *[]map[string]any {
	// 判断特殊
	if role_id == "1" {
		return &AuthList
	}

	// 预分配容量，减少内存分配
	var ids []string
	for _, item := range RoleAuthList {
		if item["role_id"] == role_id {
			ids = append(ids, item["auth_id"].(string))
		}
	}

	// 使用map优化查找性能
	authMap := make(map[string]bool)
	for _, id := range ids {
		authMap[id] = true
	}

	// 获取权限
	var auths []map[string]any
	for _, item := range AuthList {
		if authMap[item["id"].(string)] {
			auths = append(auths, item)
		}
	}
	return &auths
}
