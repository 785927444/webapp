package model

import (
	"database/sql"
	"fmt"
	"time"
	"webapp/config"
	"webapp/logger"

	// shentong "github.com/Mystery00/go-shentong"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/mattn/go-sqlite3"
)

var (
	// 选择类型
	DBTYPE = "MYSQL"
	// 全局数据库
	DB *sql.DB
	// 全局中台表
	TableList []map[string]any
	// 全局角色
	RoleList []map[string]any
	// 全局权限
	AuthList []map[string]any
	// 全局路由
	RouteList []map[string]any
	// 全局角色权限
	RoleAuthList []map[string]any
	// 全局角色路由
	RoleRouteList []map[string]any
	// 全局角色-权限-路由
	AuthRoute map[string]any
)

func Init() {
	// 选择初始化数据库
	if config.Conf.Mysql.Host != "" {
		DBTYPE = "MYSQL"
	} else if config.Conf.ShenTong.Host != "" {
		DBTYPE = "SHENTONG"
	} else {
		DBTYPE = "SQLITE"
	}
	// 初始化MySQL
	if DBTYPE == "MYSQL" {
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
			config.Conf.Mysql.Username,
			config.Conf.Mysql.Password,
			config.Conf.Mysql.Host,
			config.Conf.Mysql.Port,
			config.Conf.Mysql.Database)
		// 打开数据库连接
		var err error
		DB, err = sql.Open("mysql", dsn)
		if err != nil {
			logger.LogError(err)
		}
		// 设置最大打开连接数
		if config.Conf.Mysql.MaxOpenConns > 0 {
			DB.SetMaxOpenConns(config.Conf.Mysql.MaxOpenConns)
		}
		// 设置最大空闲连接数
		if config.Conf.Mysql.MaxIdleConns > 0 {
			DB.SetMaxIdleConns(config.Conf.Mysql.MaxIdleConns)
		}
		// 连接最大存活时长
		DB.SetConnMaxLifetime(2 * time.Hour)
		// 空闲连接最大存活时长
		DB.SetConnMaxIdleTime(30 * time.Minute)
		// 测试数据库连接
		if err := DB.Ping(); err != nil {
			logger.LogError(err)
		}
		// 获取 Mysql 版本
		version, errs := getMysqlVersion(DB)
		if errs != nil {
			logger.LogError(errs)
		}
		versions := fmt.Sprintf("mysql连接成功,开始运行... 版本: %v", version)
		logger.LogInfo(versions, nil)
		// 初始化全局权限
		UpdateGlobal("-1")
	}

	// 初始化神通数据库
	if DBTYPE == "SHENTONG" {
		// shentong.Init()
		// dsn := fmt.Sprintf("%s/%s@%s:%d/%s?schema=%s&questionph=true",
		// 	config.Conf.ShenTong.Username,
		// 	config.Conf.ShenTong.Password,
		// 	config.Conf.ShenTong.Host,
		// 	config.Conf.ShenTong.Port,
		// 	config.Conf.ShenTong.Database,
		// 	config.Conf.ShenTong.Schema)

		// var err error
		// DB, err = sql.Open("aci", dsn)
		// if err != nil {
		// 	logger.LogError(err)
		// }

		// DB.SetConnMaxLifetime(2 * time.Hour)
		// DB.SetConnMaxIdleTime(30 * time.Minute)

		// if err := DB.Ping(); err != nil {
		// 	logger.LogError(err)
		// }

		// version, errs := getShenTongVersion(DB)
		// if errs != nil {
		// 	logger.LogError(errs)
		// }
		// versions := fmt.Sprintf("神通数据库连接成功,开始运行... 版本: %v", version)
		// logger.LogInfo(versions, nil)

		// UpdateGlobal("-1")
		// return
	}

	// 初始化SQLite
	if DBTYPE == "SQLITE" {
		dsn := config.Conf.Sqlite.Path + "?_foreign_keys=1"
		var err error
		DB, err = sql.Open("sqlite3", dsn)
		if err != nil {
			logger.LogError(err)
		}
		// 设置最大打开连接数
		if config.Conf.Sqlite.MaxOpenConn > 0 {
			DB.SetMaxOpenConns(config.Conf.Sqlite.MaxOpenConn)
		}
		// 设置最大空闲连接数
		if config.Conf.Sqlite.MaxIdleConn > 0 {
			DB.SetMaxIdleConns(config.Conf.Sqlite.MaxIdleConn)
		}
		// 连接最大存活时长
		DB.SetConnMaxLifetime(2 * time.Hour)
		// 空闲连接最大存活时长
		DB.SetConnMaxIdleTime(30 * time.Minute)
		// 测试数据库连接
		if err := DB.Ping(); err != nil {
			logger.LogError(err)
		}
		// 启用外键约束
		// _, err = DB.Exec("PRAGMA foreign_keys = on")
		// if err != nil {
		// 	logger.LogError(err)
		// }
		// 获取 SQLite 版本
		version, errs := getSqliteVersion(DB)
		if errs != nil {
			logger.LogError(errs)
		}
		versions := fmt.Sprintf("SQLite 连接成功，开始运行... 版本: %v", version)
		logger.LogInfo(versions, nil)

		// 初始化全局权限
		UpdateGlobal("-1")
	}
}

// 获取 Mysql 版本
func getMysqlVersion(DB *sql.DB) (string, error) {
	var version string
	row := DB.QueryRow("SELECT VERSION()")
	err := row.Scan(&version)
	return version, err
}

// 获取神通数据库版本
func getShenTongVersion(DB *sql.DB) (string, error) {
	var version string
	row := DB.QueryRow("SELECT VERSION()")
	err := row.Scan(&version)
	return version, err
}

// 获取 SQLite 版本的函数（示例）
func getSqliteVersion(DB *sql.DB) (string, error) {
	var version string
	err := DB.QueryRow("SELECT SQLITE_VERSION()").Scan(&version)
	return version, err
}
