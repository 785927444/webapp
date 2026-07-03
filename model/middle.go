package model

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"webapp/config"
	"webapp/utils"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
)

// 定义结构体-存储字段信息
type Field struct {
	Name      string // 数据库字段名
	Type      string // 数据库类型：INT, VARCHAR, TEXT 等
	ColumnKey string // 主键标识：PRI, UNI, MUL
	Required  bool   // 是否必填（NOT NULL）
}

// 获取数据库表列表
func GetTables() ([]string, error) {
	var sqlStr string
	switch DBTYPE {
	case "MYSQL":
		sqlStr = "SHOW TABLES"
	case "SQLITE":
		sqlStr = "SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'"
	case "SHENTONG":
		sqlStr = fmt.Sprintf("SELECT TABLE_NAME FROM ALL_TABLES WHERE OWNER = '%s'", config.Conf.ShenTong.Schema)
	default:
		return nil, fmt.Errorf("unsupported database type: %s", DBTYPE)
	}

	rows, err := DB.Query(sqlStr)
	if err != nil {
		return nil, fmt.Errorf("GetTables query failed: %v", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("GetTables scan failed: %v", err)
		}
		tables = append(tables, name)
	}
	return tables, rows.Err()
}

// 查询列表
func Query(params map[string]any) (res []map[string]any, err error) {
	var sql string
	var args []any
	var capacity uint64
	if _, ok := params["number"]; ok {
		sql, args, capacity, err = getTableSql(params)
	} else {
		sql, args, capacity, err = getQuerySql(params)
	}
	// fmt.Printf("sql---%+v \n", sql)
	// fmt.Printf("args---%+v \n", args)
	if err != nil {
		return nil, fmt.Errorf("【Query】failed to build SQL: %v", err)
	}
	// 执行查询（使用参数化查询）
	rows, err := DB.Query(sql, args...)
	if err != nil {
		return nil, fmt.Errorf("【Query】query failed: %v sql: %v args: %v", err, sql, args)
	}
	defer rows.Close()
	// 预分配结果切片容量
	if capacity == 0 {
		capacity = 200
	}
	res = make([]map[string]any, 0, capacity)
	// 优化：使用固定大小的扫描数组，避免切片开销
	columns, _ := rows.Columns()
	colCount := len(columns)
	values := make([]any, colCount)
	valuePtrs := make([]any, colCount)
	// 重置指针
	for i := range columns {
		valuePtrs[i] = &values[i]
	}

	// 简化的缓冲区策略：只对小数据进行优化
	const smallDataThreshold = 128
	var smallBuffer [smallDataThreshold]byte

	for rows.Next() {

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("【Query】scan failed: %v", err)
		}

		row := make(map[string]any, colCount)

		for i, col := range columns {
			val := values[i]
			colName := col
			if DBTYPE == "SHENTONG" {
				colName = strings.ToLower(col)
			}
			switch v := val.(type) {
			case []byte:
				if len(v) <= smallDataThreshold {
					// 小数据：使用栈上数组，零分配
					copy(smallBuffer[:], v)
					row[colName] = string(smallBuffer[:len(v)])
				} else {
					// 大数据：go内置已优化，直接转换
					row[colName] = string(v)
				}
			case string:
				row[colName] = v
			case nil:
				row[colName] = nil
			default:
				row[colName] = val
			}
		}
		// 数据行插入
		res = append(res, row)

		// 重置值为nil，避免内存泄漏
		for i := range values {
			values[i] = nil
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("Query / rows error: %v", err)
	}

	return res, nil
}

// SQL 构建器-中台表（预编译SQL）
func getTableSql(params map[string]any) (sql string, args []any, limitVal uint64, err error) {
	model, _ := params["model"].(string)
	number, _ := params["number"].(string)

	var record map[string]any
	for _, item := range TableList {
		if item["model"] == model && fmt.Sprintf("%v", item["number"]) == number {
			record = item
			break
		}
	}
	if record == nil {
		return "", nil, 0, fmt.Errorf("【getTableSql】未找到预编译模板 model: %s number: %s", model, number)
	}

	sql, _ = record["sql"].(string)
	if sql == "" {
		return "", nil, 0, fmt.Errorf("【getTableSql】预编译模板SQL为空")
	}

	if p, ok := params["param"].([]any); ok {
		args = p
	}

	return sql, args, limitVal, nil
}

// SQL 构建器
func getQuerySql(params map[string]any) (sql string, args []any, limitVal uint64, err error) {
	// 默认 SELECT *
	query := sq.Select("*")

	// 1. 处理字段（自定义sql）
	if fields, ok := params["field"].(string); ok && fields != "" {
		query = sq.Select(fields)
	}

	// 2. 处理表名
	if model, ok := params["model"].(string); ok && model != "" {
		query = query.From(model)
	} else {
		return "", nil, limitVal, fmt.Errorf("【getQuerySql】missing model/table name")
	}

	// 3. 处理 JOIN
	if join, ok := params["join"].(string); ok && join != "" {
		query = query.LeftJoin(join)
	}

	// 4. 处理 WHERE 条件（防止 SQL 注入）
	if args, ok := params["args"].(string); ok && args != "" {
		query = query.Where(args)
	}

	// 5. 处理 ORDER BY
	if order, ok := params["order"].(string); ok && order != "" {
		query = query.OrderBy(order)
	}

	// 6. 处理 GROUP BY
	if group, ok := params["group"].(string); ok && group != "" {
		query = query.GroupBy(group)
	}

	// 7. 处理 LIMIT 和 OFFSET（分页）
	if limit, ok := params["limit"]; ok {
		switch v := limit.(type) {
		case string:
			limitVal, _ = strconv.ParseUint(v, 10, 64)
		case float64:
			limitVal = uint64(v)
		case int:
			limitVal = uint64(v)
		default:
			return "", nil, limitVal, fmt.Errorf("【getQuerySql】invalid limit type")
		}
		query = query.Limit(limitVal)

		// 处理分页 OFFSET
		if page, ok := params["page"]; ok {
			var pageVal uint64
			switch v := page.(type) {
			case string:
				pageVal, _ = strconv.ParseUint(v, 10, 64)
			case float64:
				pageVal = uint64(v)
			case int:
				pageVal = uint64(v)
			default:
				return "", nil, limitVal, fmt.Errorf("【getQuerySql】invalid page type")
			}
			offset := (pageVal - 1) * limitVal
			query = query.Offset(offset)
		}
	}

	// 生成 SQL 和参数（自动处理占位符，防止 SQL 注入）
	sql, args, err = query.ToSql()
	if err != nil {
		return "", nil, limitVal, fmt.Errorf("【getQuerySql】failed to build SQL: %v", err)
	}
	return sql, args, limitVal, nil
}

// 添加数据
func Add(params map[string]any) (insertId int64, err error) {
	if _, exist := params["list"]; exist {
		if slice, ok := params["list"].([]any); ok {
			if len(slice) != 0 {
				if _, exist := params["model"]; exist {
					var fields []Field
					var keys []string
					fields, keys, err = getFields(params["model"].(string))
					if err == nil {
						sqlStatement, allArgs := getAddSql(params["model"].(string), fields, keys, slice)
						if sqlStatement != "" {
							if len(slice) > 1 {
								var tx *sql.Tx
								tx, err = DB.Begin()
								if err != nil {
									fmt.Printf("开启事务失败: %v \n", err)
									return insertId, err
								}
								_, err = tx.Exec(sqlStatement, allArgs...)
								if err != nil {
									fmt.Printf("插入记录失败: %v \n", err)
									if err := tx.Rollback(); err != nil {
										fmt.Printf("回滚失败: %v \n", err)
										return insertId, err
									}
									return insertId, err
								}
								err = tx.Commit()
								if err != nil {
									fmt.Printf("提交事务失败: %v \n", err)
									return insertId, err
								}
							} else {
								_, err = DB.Exec(sqlStatement, allArgs...)
								if err != nil {
									fmt.Printf("插入记录失败: %v \n", err)
									return insertId, err
								}
							}
						}
						go UpdateGlobal(params["model"].(string))
					}
				} else {
					err = errors.New("no exists m")
				}
			} else {
				err = errors.New("slice is empty")
			}
		} else {
			err = errors.New("no slice")
		}
	} else {
		err = errors.New("no exists d")
	}
	return insertId, err
}

// 修改数据
func Upd(params map[string]any) (err error) {
	if _, exist := params["list"]; exist {
		if slice, ok := params["list"].([]any); ok {
			if len(slice) != 0 {
				if _, exist := params["model"]; exist {
					var fields []Field
					var keys []string
					fields, keys, err = getFields(params["model"].(string))
					if err == nil {
						// 如果 keys 包含 "id"，则只保留 "id"
						if slices.Contains(keys, "id") {
							keys = []string{"id"}
						}
						// 匹配主键
						if len(keys) == 0 {
							for _, field := range fields {
								if field.Name == "id" {
									keys = []string{"id"}
								}
							}
						}
						// 开始事务
						var tx *sql.Tx
						if len(slice) > 1 {
							tx, err = DB.Begin()
							if err != nil {
								fmt.Printf("开启事务失败: %v \n", err)
								return err
							}
						}
						for _, record := range slice {
							// 遍历所有字段，只加入有值的字段
							sqlStatement := "UPDATE " + params["model"].(string) + " SET "
							var where string
							var fargs []any
							var wargs []any
							for _, field := range fields {
								fieldName := field.Name
								if DBTYPE == "SHENTONG" {
									fieldName = strings.ToLower(field.Name)
								}
								if value, exists := record.(map[string]any)[fieldName]; exists {
									if DBTYPE == "SHENTONG" {
										switch v := value.(type) {
										case string:
											sqlStatement += fieldName + " = '" + strings.ReplaceAll(v, "'", "''") + "',"
										case nil:
											sqlStatement += fieldName + " = NULL,"
										default:
											sqlStatement += fieldName + " = '" + fmt.Sprintf("%v", v) + "',"
										}
									} else {
										sqlStatement += "`" + fieldName + "`" + " = " + "?" + ","
										fargs = append(fargs, value)
									}
									for _, key := range keys {
										if key == fieldName {
											if where == "" {
												if DBTYPE == "SHENTONG" {
													switch v := value.(type) {
													case string:
														where = " WHERE " + key + " = '" + strings.ReplaceAll(v, "'", "''") + "'"
													case nil:
														where = " WHERE " + key + " IS NULL"
													default:
														where = " WHERE " + key + " = '" + fmt.Sprintf("%v", v) + "'"
													}
												} else {
													where = " WHERE " + key + " = ?"
													wargs = append(wargs, value)
												}
											} else {
												if DBTYPE == "SHENTONG" {
													switch v := value.(type) {
													case string:
														where += " AND " + key + " = '" + strings.ReplaceAll(v, "'", "''") + "'"
													case nil:
														where += " AND " + key + " IS NULL"
													default:
														where += " AND " + key + " = '" + fmt.Sprintf("%v", v) + "'"
													}
												} else {
													where += " AND " + key + " = ?"
													wargs = append(wargs, value)
												}
											}
										}
									}
								}
							}
							sqlStatement = sqlStatement[:len(sqlStatement)-1]
							sqlStatement += where
							args := append(fargs, wargs...)
							// fmt.Printf("sqlStatement----------- %+v \n", sqlStatement)
							// fmt.Printf("args----------- %+v \n", args)
							if sqlStatement != "" {
								if len(slice) > 1 {
									if DBTYPE == "SHENTONG" {
										_, err = tx.Exec(sqlStatement)
									} else {
										_, err = tx.Exec(sqlStatement, args...)
									}
									if err != nil {
										fmt.Printf("修改记录失败: %v \n", err)
										// 事务回滚
										if err := tx.Rollback(); err != nil {
											fmt.Printf("回滚失败: %v \n", err)
											return err
										}
										return err
									}
								} else {
									if DBTYPE == "SHENTONG" {
										_, err = DB.Exec(sqlStatement)
									} else {
										_, err = DB.Exec(sqlStatement, args...)
									}
									if err != nil {
										fmt.Printf("修改记录失败: %v \n", err)
										return err
									}
								}
							}
						}
						// 提交事务
						if len(slice) > 1 {
							err = tx.Commit()
							if err != nil {
								fmt.Printf("提交事务失败: %v \n", err)
								return err
							}
						}
						go UpdateGlobal(params["model"].(string))
						// fmt.Println("所有数据修改成功")
					}
				} else {
					err = errors.New("no exists m")
				}
			} else {
				err = errors.New("slice is empty")
			}
		} else {
			err = errors.New("no slice")
		}
	} else {
		err = errors.New("no exists d")
	}
	return err
}

// 删除数据
func Del(params map[string]any) (err error) {
	if _, exist := params["list"]; exist {
		if slice, ok := params["list"].([]any); ok {
			if len(slice) != 0 {
				if _, exist := params["model"]; exist {
					var fields []Field
					var keys []string
					fields, keys, err = getFields(params["model"].(string))
					if err == nil {
						// 如果 keys 包含 "id"，则只保留 "id"
						if slices.Contains(keys, "id") {
							keys = []string{"id"}
						}
						// 匹配主键
						if len(keys) == 0 {
							for _, field := range fields {
								if field.Name == "id" {
									keys = []string{"id"}
								}
							}
						}
						// 开始事务
						var tx *sql.Tx
						if len(slice) > 1 {
							tx, err = DB.Begin()
							if err != nil {
								fmt.Printf("开启事务失败: %v \n", err)
								return err
							}
						}
						for _, record := range slice {
							// 遍历所有字段，只加入有值的字段
							sqlStatement := "DELETE FROM " + params["model"].(string)
							var where string
							var args []any
							for _, key := range keys {
								fieldName := key
								if DBTYPE == "SHENTONG" {
									fieldName = strings.ToLower(key)
								}
								if value, exists := record.(map[string]any)[fieldName]; exists {
									if where == "" {
										if DBTYPE == "SHENTONG" {
											switch v := value.(type) {
											case string:
												where = " WHERE " + key + " = '" + strings.ReplaceAll(v, "'", "''") + "'"
											case nil:
												where = " WHERE " + key + " IS NULL"
											default:
												where = " WHERE " + key + " = '" + fmt.Sprintf("%v", v) + "'"
											}
										} else {
											where = " WHERE " + key + " = ?"
											args = append(args, value)
										}
									} else {
										if DBTYPE == "SHENTONG" {
											switch v := value.(type) {
											case string:
												where += " AND " + key + " = '" + strings.ReplaceAll(v, "'", "''") + "'"
											case nil:
												where += " AND " + key + " IS NULL"
											default:
												where += " AND " + key + " = '" + fmt.Sprintf("%v", v) + "'"
											}
										} else {
											where += " AND " + key + " = ?"
											args = append(args, value)
										}
									}
								}
							}
							sqlStatement += where
							// fmt.Printf("sqlStatement----------- %+v \n", sqlStatement)
							// fmt.Printf("args----------- %+v \n", args)
							var res sql.Result
							if sqlStatement != "" {
								if len(slice) > 1 {
									if DBTYPE == "SHENTONG" {
										res, err = tx.Exec(sqlStatement)
									} else {
										res, err = tx.Exec(sqlStatement, args...)
									}
								} else {
									if DBTYPE == "SHENTONG" {
										res, err = DB.Exec(sqlStatement)
									} else {
										res, err = DB.Exec(sqlStatement, args...)
									}
								}
								if err == nil {
									//获取受影响的行数
									rowsAffected, err2 := res.RowsAffected()
									if err2 == nil {
										if rowsAffected == 0 {
											err = errors.New("没有找到对应的记录，未执行任何删除操作")
										}
									} else {
										err = err2
									}
								}
								if err != nil {
									fmt.Printf("删除记录失败: %v \n", err)
									// 事务回滚
									if len(slice) > 1 {
										if err := tx.Rollback(); err != nil {
											fmt.Printf("回滚失败: %v \n", err)
											return err
										}
									}
									return err
								}
							}
						}
						// 提交事务
						if len(slice) > 1 {
							err = tx.Commit()
							if err != nil {
								fmt.Printf("提交事务失败: %v \n", err)
								return err
							}
						}
						go UpdateGlobal(params["model"].(string))
						// fmt.Println("所有数据删除成功")
					}
				} else {
					err = errors.New("no exists m")
				}
			} else {
				err = errors.New("slice is empty")
			}
		} else {
			err = errors.New("no slice")
		}
	} else {
		err = errors.New("no exists d")
	}
	return err
}

func getAddSql(m string, fields []Field, keys []string, slice []any) (sqlStatement string, allArgs []any) {
	var key string
	if len(keys) == 0 {
		for _, field := range fields {
			if field.Name == "id" {
				key = field.Name
			}
		}
	} else {
		key = keys[0]
		if key != "id" {
			for _, k := range keys {
				if k == "id" {
					key = "id"
				}
			}
		}
	}
	shentong := DBTYPE == "SHENTONG"
	var insertFields []string
	var placeholders []string
	for index, record := range slice {
		var args []any
		var currentInsertFields []string
		var currentPlaceholders []string
		for _, field := range fields {
			fieldName := field.Name
			if shentong {
				fieldName = strings.ToLower(field.Name)
			}
			if value, exists := record.(map[string]any)[fieldName]; exists {
				if shentong {
					currentInsertFields = append(currentInsertFields, fieldName)
				} else {
					currentInsertFields = append(currentInsertFields, "`"+field.Name+"`")
				}
				if key != "" && field.Name == key && value == "" {
					id, err := uuid.NewV7()
					if err == nil {
						if shentong {
							currentPlaceholders = append(currentPlaceholders, "'"+id.String()+"'")
						} else {
							currentPlaceholders = append(currentPlaceholders, "?")
							args = append(args, id)
						}
					}
				} else {
					if shentong {
						switch v := value.(type) {
						case string:
							currentPlaceholders = append(currentPlaceholders, "'"+strings.ReplaceAll(v, "'", "''")+"'")
						case nil:
							currentPlaceholders = append(currentPlaceholders, "NULL")
						default:
							currentPlaceholders = append(currentPlaceholders, "'"+fmt.Sprintf("%v", v)+"'")
						}
					} else {
						currentPlaceholders = append(currentPlaceholders, "?")
						args = append(args, value)
					}
				}
			} else {
				if key != "" && field.Name == key {
					if shentong {
						currentInsertFields = append(currentInsertFields, fieldName)
					} else {
						currentInsertFields = append(currentInsertFields, "`"+field.Name+"`")
					}
					id, err := uuid.NewV7()
					if err == nil {
						if shentong {
							currentPlaceholders = append(currentPlaceholders, "'"+id.String()+"'")
						} else {
							currentPlaceholders = append(currentPlaceholders, "?")
							args = append(args, id)
						}
					}
				}
			}
		}
		if len(currentInsertFields) > 0 {
			if index == 0 {
				insertFields = append(insertFields, utils.Join(currentInsertFields, ", "))
			}
			placeholders = append(placeholders, utils.Join(currentPlaceholders, ", "))
			allArgs = append(allArgs, args...)
		}
	}
	if len(insertFields) > 0 {
		sqlStatement = fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", m, utils.Join(insertFields, "), ("), utils.Join(placeholders, "), ("))
	}
	return sqlStatement, allArgs
}

// 获取表的所有字段信息
func getFields(tableName string) (fields []Field, keys []string, err error) {
	if DBTYPE == "MYSQL" {
		var rows *sql.Rows
		var nullable string
		query := `SELECT COLUMN_NAME, DATA_TYPE, COLUMN_KEY, IS_NULLABLE FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?`
		rows, err = DB.Query(query, tableName)

		if err != nil {
			return nil, keys, err
		}

		defer rows.Close()

		for rows.Next() {
			var field Field
			if err := rows.Scan(&field.Name, &field.Type, &field.ColumnKey, &nullable); err != nil {
				return nil, keys, err
			}
			field.Required = (nullable == "NO")
			fields = append(fields, field)
		}

		if err := rows.Err(); err != nil {
			return nil, keys, err
		}

		for _, field := range fields {
			if field.ColumnKey == "PRI" {
				keys = append(keys, field.Name)
			}
		}
	}
	if DBTYPE == "SQLite" {
		query := fmt.Sprintf("PRAGMA table_info('%s')", strings.ReplaceAll(tableName, "'", "''"))
		rows, err := DB.Query(query)
		if err != nil {
			return nil, nil, err
		}

		defer rows.Close()

		for rows.Next() {
			var cid int
			var name, colType string
			var notNull, pk int
			var dfltValue interface{}
			if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &pk); err != nil {
				return nil, nil, err
			}
			fields = append(fields, Field{Name: name, Type: colType, Required: notNull == 1})
			if pk > 0 {
				keys = append(keys, name)
			}
		}
	}
	if DBTYPE == "SHENTONG" {
		var rows *sql.Rows
		var nullable sql.NullString
		query := fmt.Sprintf(`SELECT COLUMN_NAME, DATA_TYPE, IS_NULLABLE FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = '%s' AND TABLE_NAME = '%s'`,
			config.Conf.ShenTong.Schema, tableName)
		rows, err = DB.Query(query)

		if err != nil {
			return nil, keys, err
		}

		defer rows.Close()

		for rows.Next() {
			var field Field
			if err := rows.Scan(&field.Name, &field.Type, &nullable); err != nil {
				return nil, keys, err
			}
			field.Name = strings.ToLower(field.Name)
			field.Required = (nullable.String == "NO")
			fields = append(fields, field)
		}

		if err := rows.Err(); err != nil {
			return nil, keys, err
		}

		pkQuery := fmt.Sprintf(`SELECT COLS.COLUMN_NAME FROM USER_CONSTRAINTS CONS, USER_CONS_COLUMNS COLS
			WHERE CONS.CONSTRAINT_TYPE = 'P' AND CONS.CONSTRAINT_NAME = COLS.CONSTRAINT_NAME
			AND COLS.TABLE_NAME = UPPER('%s')`, tableName)
		pkRows, pkErr := DB.Query(pkQuery)
		if pkErr == nil {
			defer pkRows.Close()
			for pkRows.Next() {
				var pkCol string
				if err := pkRows.Scan(&pkCol); err == nil {
					keys = append(keys, strings.ToLower(pkCol))
				}
			}
		}

		if len(keys) == 0 {
			for _, field := range fields {
				if field.Name == "id" {
					keys = []string{"id"}
					break
				}
			}
		}
	}

	return fields, keys, nil
}

// 添加数据
func AddTemp(params map[string]any) (insertId int64, err error) {
	if _, exist := params["list"]; exist {
		if slice, ok := params["list"].([]any); ok {
			if len(slice) != 0 {
				if _, exist := params["model"]; exist {
					var fields []Field
					var keys []string
					fields, keys, err = getFields(params["model"].(string))
					if err == nil {
						sqlStatement := getAddSqlTemp(params["model"].(string), fields, keys, slice)
						ip := "127.0.0.1"
						if config.Conf.Temp.Sql && config.Conf.Temp.Host != "" {
							ip = config.Conf.Temp.Host
						}
						p := map[string]any{
							"ip":    ip,
							"port":  "30001",
							"url":   "/api/1.0/db_server/muti_noselect",
							"query": sqlStatement,
						}
						// 远程调用
						response, err := utils.Http(p)
						if err != nil {
							return insertId, err
						}
						if response["status_code"] != 200 {
							bodyStr := fmt.Sprintf("%v", response["body"])
							err = errors.New(bodyStr)
							return insertId, err
						}
						go UpdateGlobal(params["model"].(string))
						// fmt.Println("所有数据插入成功")
					}
				} else {
					err = errors.New("no exists m")
				}
			} else {
				err = errors.New("slice is empty")
			}
		} else {
			err = errors.New("no slice")
		}
	} else {
		err = errors.New("no exists d")
	}
	return insertId, err
}

func getAddSqlTemp(m string, fields []Field, keys []string, slice []any) (sqlStatement []any) {
	// 获取key
	var key string
	if len(keys) == 0 {
		for _, field := range fields {
			if field.Name == "id" {
				key = field.Name
			}
		}
	} else {
		key = keys[0]
		if key != "id" {
			for _, k := range keys {
				if k == "id" {
					key = "id"
				}
			}
		}
	}

	// 循环每条记录
	for _, record := range slice {
		var insertFields []string
		var values []string
		// 遍历所有字段，只加入有值的字段
		for _, field := range fields {
			if value, exists := record.(map[string]any)[field.Name]; exists {
				insertFields = append(insertFields, "`"+field.Name+"`")
				// 字段设置，主键为空(自动生成)
				if key != "" && field.Name == key && value == "" {
					id, err := uuid.NewV7()
					if err == nil {
						values = append(values, fmt.Sprintf("'%v'", id))
					}
				} else {
					// 根据类型格式化值
					switch v := value.(type) {
					case string:
						values = append(values, fmt.Sprintf("'%s'", strings.ReplaceAll(v, "'", "''")))
					case nil:
						values = append(values, "NULL")
					default:
						values = append(values, fmt.Sprintf("'%v'", v))
					}
				}
			} else {
				// 主键缺少(自动生成)
				if key != "" && field.Name == key {
					insertFields = append(insertFields, "`"+field.Name+"`")
					id, err := uuid.NewV7()
					if err == nil {
						values = append(values, fmt.Sprintf("'%v'", id))
					}
				}
			}
		}
		// 生成单条完整的 SQL 语句
		if len(insertFields) > 0 {
			sql := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
				m,
				strings.Join(insertFields, ","),
				strings.Join(values, ","))
			sqlStatement = append(sqlStatement, sql)
		}
	}

	return sqlStatement
}

// 修改数据
func UpdTemp(params map[string]any) (err error) {
	if _, exist := params["list"]; exist {
		if slice, ok := params["list"].([]any); ok {
			if len(slice) != 0 {
				if _, exist := params["model"]; exist {
					var fields []Field
					var keys []string
					fields, keys, err = getFields(params["model"].(string))
					if err == nil {
						sqlStatement := getUpdSqlTemp(params["model"].(string), fields, keys, slice)
						ip := "127.0.0.1"
						if config.Conf.Temp.Sql && config.Conf.Temp.Host != "" {
							ip = config.Conf.Temp.Host
						}
						p := map[string]any{
							"ip":    ip,
							"port":  "30001",
							"url":   "/api/1.0/db_server/muti_noselect",
							"query": sqlStatement,
						}
						// 远程调用
						response, err := utils.Http(p)
						if err != nil {
							return err
						}
						if response["status_code"] != 200 {
							bodyStr := fmt.Sprintf("%v", response["body"])
							err = errors.New(bodyStr)
							return err
						}
						go UpdateGlobal(params["model"].(string))
						// fmt.Println("所有数据插入成功")
					}
				} else {
					err = errors.New("no exists m")
				}
			} else {
				err = errors.New("slice is empty")
			}
		} else {
			err = errors.New("no slice")
		}
	} else {
		err = errors.New("no exists d")
	}
	return err
}

func getUpdSqlTemp(m string, fields []Field, keys []string, slice []any) (sqlStatement []any) {
	// 获取key
	var key string
	if len(keys) == 0 {
		for _, field := range fields {
			if field.Name == "id" {
				key = field.Name
			}
		}
	} else {
		key = keys[0]
		if key != "id" {
			for _, k := range keys {
				if k == "id" {
					key = "id"
				}
			}
		}
	}

	// 循环每条记录
	for _, record := range slice {
		var setParts []string
		var whereParts []string
		// 遍历所有字段，只加入有值的字段
		for _, field := range fields {
			if value, exists := record.(map[string]any)[field.Name]; exists {
				// 跳过主键字段，主键用于 WHERE 条件
				if key != "" && field.Name == key {
					// 根据类型格式化值
					switch v := value.(type) {
					case string:
						whereParts = append(whereParts, fmt.Sprintf("`%s` = '%s'", field.Name, strings.ReplaceAll(v, "'", "''")))
					case nil:
						whereParts = append(whereParts, fmt.Sprintf("`%s` IS NULL", field.Name))
					default:
						whereParts = append(whereParts, fmt.Sprintf("`%s` = '%v'", field.Name, v))
					}
				} else {
					// SET 子句
					switch v := value.(type) {
					case string:
						setParts = append(setParts, fmt.Sprintf("`%s` = '%s'", field.Name, strings.ReplaceAll(v, "'", "''")))
					case nil:
						setParts = append(setParts, fmt.Sprintf("`%s` = NULL", field.Name))
					default:
						setParts = append(setParts, fmt.Sprintf("`%s` = '%v'", field.Name, v))
					}
				}
			}
		}
		// 生成单条完整的 UPDATE SQL 语句
		if len(setParts) > 0 && len(whereParts) > 0 {
			sql := fmt.Sprintf("UPDATE %s SET %s WHERE %s",
				m,
				strings.Join(setParts, ", "),
				strings.Join(whereParts, " AND "))
			sqlStatement = append(sqlStatement, sql)
		}
	}

	return sqlStatement
}

// 删除数据
func DelTemp(params map[string]any) (err error) {
	if _, exist := params["list"]; exist {
		if slice, ok := params["list"].([]any); ok {
			if len(slice) != 0 {
				if _, exist := params["model"]; exist {
					var fields []Field
					var keys []string
					fields, keys, err = getFields(params["model"].(string))
					if err == nil {
						sqlStatement := getDelSqlTemp(params["model"].(string), fields, keys, slice)
						ip := "127.0.0.1"
						if config.Conf.Temp.Sql && config.Conf.Temp.Host != "" {
							ip = config.Conf.Temp.Host
						}
						p := map[string]any{
							"ip":    ip,
							"port":  "30001",
							"url":   "/api/1.0/db_server/muti_noselect",
							"query": sqlStatement,
						}
						// 远程调用
						response, err := utils.Http(p)
						if err != nil {
							return err
						}
						if response["status_code"] != 200 {
							bodyStr := fmt.Sprintf("%v", response["body"])
							err = errors.New(bodyStr)
							return err
						}
						go UpdateGlobal(params["model"].(string))
						// fmt.Println("所有数据插入成功")
					}
				} else {
					err = errors.New("no exists m")
				}
			} else {
				err = errors.New("slice is empty")
			}
		} else {
			err = errors.New("no slice")
		}
	} else {
		err = errors.New("no exists d")
	}
	return err
}

func getDelSqlTemp(m string, fields []Field, keys []string, slice []any) (sqlStatement []any) {
	// 获取key
	var key string
	if len(keys) == 0 {
		for _, field := range fields {
			if field.Name == "id" {
				key = field.Name
			}
		}
	} else {
		key = keys[0]
		if key != "id" {
			for _, k := range keys {
				if k == "id" {
					key = "id"
				}
			}
		}
	}

	// 如果 keys 包含 "id"，则只保留 "id"
	if slices.Contains(keys, "id") {
		keys = []string{"id"}
	}
	// 匹配主键
	if len(keys) == 0 {
		for _, field := range fields {
			if field.Name == "id" {
				keys = []string{"id"}
			}
		}
	}

	// 循环每条记录
	for _, record := range slice {
		var whereParts []string
		// 遍历主键字段生成 WHERE 条件
		for _, key := range keys {
			if value, exists := record.(map[string]any)[key]; exists {
				// 根据类型格式化值
				switch v := value.(type) {
				case string:
					whereParts = append(whereParts, fmt.Sprintf("`%s` = '%s'", key, strings.ReplaceAll(v, "'", "''")))
				case nil:
					whereParts = append(whereParts, fmt.Sprintf("`%s` IS NULL", key))
				default:
					whereParts = append(whereParts, fmt.Sprintf("`%s` = '%v'", key, v))
				}
			}
		}
		// 生成单条完整的 DELETE SQL 语句
		if len(whereParts) > 0 {
			sql := fmt.Sprintf("DELETE FROM %s WHERE %s",
				m,
				strings.Join(whereParts, " AND "))
			sqlStatement = append(sqlStatement, sql)
		}
	}

	return sqlStatement
}
