package redis

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"webapp/config"
	"webapp/logger"

	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

var RDB *redis.Client

func Init() {
	// 初始化Redis
	if config.Conf.Redis.Host != "" {
		RDB = redis.NewClient(&redis.Options{
			Addr:         fmt.Sprintf("%s:%d", config.Conf.Redis.Host, config.Conf.Redis.Port),
			Password:     config.Conf.Redis.Password,
			DB:           config.Conf.Redis.DB,
			PoolSize:     10,              // 连接池中的最大连接数
			MinIdleConns: 5,               // 连接池中的最小空闲连接数
			DialTimeout:  5 * time.Second, // 建立连接的超时时间
			ReadTimeout:  5 * time.Second, // 读取数据的超时时间
			WriteTimeout: 5 * time.Second, // 写入数据的超时时间
		})
		_, err := RDB.Ping(ctx).Result()
		if err != nil {
			logger.LogError(err)
		} else {
			version, errs := getRedisVersion(ctx, RDB)
			if errs != nil {
				logger.LogError(errs)
			}
			versions := fmt.Sprintf("Redis连接成功,开始运行... 版本: %v", version)
			logger.LogInfo(versions, nil)
		}
	}
}

// Ping 方法检查Redis服务器是否运行
func Ping() error {
	_, err := RDB.Ping(ctx).Result()
	if err != nil {
		return err
	}
	return nil
}

// 获取 Redis 版本
func getRedisVersion(ctx context.Context, client *redis.Client) (string, error) {
	info, err := client.Info(ctx, "server").Result()
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(info, "\r\n") {
		if strings.HasPrefix(line, "redis_version:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "redis_version:")), nil
		}
	}
	return "", fmt.Errorf("未找到 redis 版本信息")
}

// Get 获取值 自动判断类型并执行相应操作（支持多个）
func Get(key any) (any, error) {
	if typeKey, ok := key.(string); ok {
		// 单个
		if strings.Index(typeKey, ":") >= 0 {
			return GetHashAll(typeKey)
		} else {
			return GetString(typeKey)
		}
	} else if values, ok := key.([]any); ok {
		// 多个
		typeKey := values[0].(string)
		if strings.Index(typeKey, ":") >= 0 {
			return GetHashAlls(values)
		} else {
			return GetStrings(values)
		}
	} else {
		return "", errors.New("未设置类型")
	}
}

// GetSring 获取单个键的值（String 类型）
func GetString(key string) (string, error) {
	val, err := RDB.Get(ctx, key).Result()
	switch {
	case err == redis.Nil:
		return "", nil
	case err != nil:
		return "", err
	default:
		return val, nil
	}
}

// GetStrings 获取多个键的值（String 类型）
func GetStrings(keys []any) ([]string, error) {
	// 1. 类型安全转换
	strKeys := make([]string, len(keys))
	for i, key := range keys {
		s, ok := key.(string)
		if !ok {
			return nil, fmt.Errorf("invalid key type at index %d: %T", i, key)
		}
		strKeys[i] = s
	}
	// 2. 批量查询
	vals, err := RDB.MGet(ctx, strKeys...).Result()
	if err != nil {
		return nil, fmt.Errorf("redis MGet failed: %w", err)
	}
	// 3. 类型安全转换结果
	res := make([]string, len(vals))
	for i, val := range vals {
		switch v := val.(type) {
		case string:
			res[i] = v
		case nil:
			res[i] = ""
		default:
			return nil, fmt.Errorf("unexpected value type at index %d: %T", i, val)
		}
	}
	return res, nil
}

// HGet 获取键的单个字段值（Hash 类型）
func HGet(key, field string) (string, error) {
	val, err := RDB.HGet(ctx, key, field).Result()
	switch {
	case err == redis.Nil:
		return "", nil
	case err != nil:
		return "", err
	default:
		return val, nil
	}
}

// HGet 获取键的多个字段值（Hash 类型）
func HMGet(key string, fields ...string) (map[string]string, error) {
	value := make(map[string]string)
	pipe := RDB.Pipeline()
	getCmd := pipe.HMGet(ctx, key, fields...)
	_, err := pipe.Exec(ctx)
	if err != nil {
		return value, err
	}
	values, err := getCmd.Result()
	if err != nil {
		return value, err
	}
	for i, field := range fields {
		switch v := values[i].(type) {
		case string:
			value[field] = v
		case nil:
			value[field] = ""
		default:
			value[field] = fmt.Sprintf("%v", v)
		}
	}
	return value, nil
}

// HGetAll 获取单个键的所有字段值（Hash 类型）
func GetHashAll(key string) (map[string]string, error) {
	pipe := RDB.Pipeline()
	getCmd := pipe.HGetAll(ctx, key)
	_, err := pipe.Exec(ctx)
	if err != nil {
		return make(map[string]string), err
	}
	value, err := getCmd.Result()
	return value, err
}

// HGetAlls 获取多个键的所有字段值（Hash 类型）
func GetHashAlls(keys []any) (res []map[string]string, err error) {
	res = make([]map[string]string, len(keys))
	pipe := RDB.Pipeline()
	cmds := make([]*redis.MapStringStringCmd, len(keys))
	for i, key := range keys {
		cmds[i] = pipe.HGetAll(ctx, key.(string))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}
	for i, key := range keys {
		val, err := cmds[i].Result()
		if err != nil && err != redis.Nil {
			return nil, fmt.Errorf("key %s: %v", key, err)
		}
		res[i] = val
	}
	return res, err
}

// Set 设置值，自动判断类型并执行相应操作（支持单个）
func Set(key any, value any, expiration time.Duration) error {
	if typeKey, ok := key.(string); ok {
		// 单个
		if strings.Index(typeKey, ":") >= 0 {
			return HMSet(typeKey, value.(map[string]any), expiration)
		} else {
			return SetString(typeKey, value, expiration)
		}
	} else {
		return errors.New("未设置类型")
	}

}

// SetSring 设置单个键的值（String 类型）
func SetString(key string, value any, expiration time.Duration) error {
	pipe := RDB.Pipeline()
	getCmd := pipe.Set(ctx, key, value, expiration)
	_, err := pipe.Exec(ctx)
	if err != nil {
		return err
	}
	if err := getCmd.Err(); err != nil {
		return err
	}
	return nil
}

// HSet 设置键的单个字段值（Hash 类型）
func HSet(key string, value any, expiration time.Duration) error {
	pipe := RDB.TxPipeline()
	pipe.HSet(ctx, key, value)
	pipe.Expire(ctx, key, expiration)
	_, err := pipe.Exec(ctx)
	return err
}

// HMSet 设置键的多个字段值（Hash 类型，覆盖原来字段）
func HMSet(key string, value map[string]any, expiration time.Duration) error {
	pipe := RDB.TxPipeline()
	pipe.HMSet(ctx, key, value)
	if expiration > 0 {
		pipe.Expire(ctx, key, expiration)
	}
	_, err := pipe.Exec(ctx)
	return err
}

// SetHashAll 设置键的所有字段值（Hash 类型，更新整个哈希）
func SetHashAll(key string, value map[string]any, expiration time.Duration) error {
	// 删除旧数据并设置新数据
	pipe := RDB.TxPipeline()
	pipe.Del(ctx, key)
	pipe.HMSet(ctx, key, value)
	if expiration > 0 {
		pipe.Expire(ctx, key, expiration)
	}
	_, err := pipe.Exec(ctx)
	return err
}

func Pttl(key string) (time.Duration, error) {
	value, err := RDB.PTTL(ctx, key).Result()
	if err != nil {
		return value, err
	}
	return value, err
}

func Del(keys ...string) error {
	err := RDB.Del(ctx, keys...).Err()
	if err != nil {
		return err
	}
	return err
}

// 指定key的值+1
func Incr(key string) error {
	err := RDB.Incr(ctx, key).Err()
	if err != nil {
		return err
	}
	return err
}

// 指定key的值-1
func Decr(key string) error {
	err := RDB.Decr(ctx, key).Err()
	if err != nil {
		return err
	}
	return err
}

// 批量设置，没有过期时间
func MSet(values ...interface{}) error {
	err := RDB.MSet(ctx, values...).Err()
	return err
}

// 批量设置取数据
func MGet(keys ...string) ([]interface{}, error) {
	values, err := RDB.MGet(ctx, keys...).Result()
	return values, err
}

// 清空缓存
func FlushDB() error {
	err := RDB.FlushDB(ctx).Err()
	return err
}

// 发布
// 示例Publish("mychannel1", "payload").Err()
func Publish(channel string, msg string) error {
	err := RDB.Publish(ctx, channel, msg).Err()
	return err
}

// 订阅
func Subscribe(ctx context.Context, channel string, subscribe func(msg *redis.Message, err error)) {
	pubsub := RDB.Subscribe(ctx, channel)
	defer pubsub.Close()

	for {
		select {
		case <-ctx.Done():
			return
		default:
			msg, err := pubsub.ReceiveMessage(ctx)
			if err != nil {
				if err == context.Canceled {
					return
				}
				subscribe(msg, err)
			} else {
				subscribe(msg, nil)
			}
		}
	}
}

// 列表的头部（左边）,尾部（右边）
// 列表左边插入
func LPust(channel string, values ...interface{}) error {
	return RDB.LPush(ctx, channel, values...).Err()
}

// 列表从左边开始取出start至stop位置的数据
func LRange(key string, start, stop int64) error {
	return RDB.LRange(ctx, key, start, stop).Err()
}

// 列表左边取出
func LPop(key string) *redis.StringCmd {
	return RDB.LPop(ctx, key)
}

// 列表右边插入
func RPust(channel string, values ...interface{}) error {
	return RDB.RPush(ctx, channel, values...).Err()
}

// 列表右边取出
func RPop(key string) error {
	return RDB.RPop(ctx, key).Err()
}

// 列表无序集合插入
func SAdd(key string, members ...interface{}) error {
	return RDB.SAdd(ctx, key, members...).Err()
}

// 列表无序集合删除
func SRem(key string, members ...interface{}) error {
	return RDB.SRem(ctx, key, members...).Err()
}

// 列表无序集合，返回所有元素
func SMembers(key string) []string {
	return RDB.SMembers(ctx, key).Val()
}

// 列表无序集合，检查元素是否存在
func SIsMember(key string, member interface{}) bool {
	b, err := RDB.SIsMember(ctx, key, member).Result()
	if err != nil {
		panic(err)
	}
	return b
}
