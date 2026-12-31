package rediscli

import (
	"context"
	"errors"
	"fmt"
	"github.com/redis/go-redis/v9"
	"time"
)

type RedisValueTypes interface {
	int | int64 | string | bool | []byte
}

// Get 获取 key 的值，业务 key 会自动拼上当前服务的前缀
func Get[T RedisValueTypes](ctx context.Context, key string) (val T, isNotExist bool, err error) {
	key = keyWithPrefix(key)
	var result any
	switch any(val).(type) {
	case string:
		result, err = redisClient.Get(ctx, key).Result()
	case int:
		result, err = redisClient.Get(ctx, key).Int()
	case int64:
		result, err = redisClient.Get(ctx, key).Int64()
	case bool:
		result, err = redisClient.Get(ctx, key).Bool()
	case []byte:
		result, err = redisClient.Get(ctx, key).Bytes()
	default:
		err = errors.New("redis get with unsupported type")
		return
	}
	if err != nil && errors.Is(err, redis.Nil) {
		isNotExist = true
		err = nil
		return
	}
	if err != nil {
		return
	}
	// 类型断言，如果失败则返回明确的错误信息
	var ok bool
	val, ok = result.(T)
	if !ok {
		err = fmt.Errorf("failed to cast result to type %T, got %T", val, result)
	}
	return
}

// SetEx 设置key和值，并设置过期时间，业务 key 会自动拼上当前服务的前缀
func SetEx(ctx context.Context, key string, val any, exp time.Duration) (err error) {
	err = redisClient.Set(ctx, keyWithPrefix(key), val, exp).Err()
	return
}

// Del 删除key，业务 key 会自动拼上当前服务的前缀
func Del(ctx context.Context, key string) (err error) {
	err = redisClient.Del(ctx, keyWithPrefix(key)).Err()
	return
}

// HashSet 设置Hash，业务 key 会自动拼上当前服务的前缀
func HashSet(ctx context.Context, key string, val map[string]any, expiration time.Duration) (err error) {
	key = keyWithPrefix(key)
	// 使用 HSet 命令设置 Hash 值
	err = redisClient.HMSet(ctx, key, val).Err()
	if err != nil {
		return
	}
	// 设置过期时间
	if expiration > 0 {
		err = redisClient.Expire(ctx, key, expiration).Err()
	}
	return
}

// HashUpdate 更新Hash字段，业务 key 会自动拼上当前服务的前缀
func HashUpdate(ctx context.Context, key string, val ...any) (err error) {
	err = redisClient.HSet(ctx, keyWithPrefix(key), val).Err()
	return
}

// HashDel 删除Hash字段，业务 key 会自动拼上当前服务的前缀
func HashDel(ctx context.Context, key string, val string) (err error) {
	err = redisClient.HDel(ctx, keyWithPrefix(key), val).Err()
	return
}

// HashGetString 获取Hash字段的值，业务 key 会自动拼上当前服务的前缀
func HashGetString(ctx context.Context, key, field string) (result string, isNotExist bool, err error) {
	result, err = redisClient.HGet(ctx, keyWithPrefix(key), field).Result()
	if err != nil && errors.Is(err, redis.Nil) {
		isNotExist = true
		err = nil
	}
	return
}

// HashGetAll 获取Hash的所有字段和值，业务 key 会自动拼上当前服务的前缀
func HashGetAll(ctx context.Context, key string) (result map[string]string, isNotExist bool, err error) {
	// 使用 HGetAll 命令获取 Hash 的所有字段和值
	result, err = redisClient.HGetAll(ctx, keyWithPrefix(key)).Result()
	if err != nil && errors.Is(err, redis.Nil) {
		isNotExist = true
		err = nil
	}
	return
}

// Subscribe 订阅一个频道，业务频道名会自动拼上当前服务的前缀
// Redis 内部事件频道（__keyevent@ / __keyspace@）按原有规则处理，见 buildKey
func Subscribe(ctx context.Context, key string) (subscribe *redis.PubSub) {
	subscribe = redisClient.Subscribe(ctx, keyWithPrefix(key))
	return
}

// GetKeyEventExpired 需要修改redis.conf配置项，启用notify-keyspace-events = "EX"
// 返回的是 Redis 内部事件频道，不参与 key 前缀拼接
func GetKeyEventExpired(db int) string {
	return fmt.Sprintf("__keyevent@%d__:expired", db)
}

// IsRedisNilErr 判断是否为redis.Nil
func IsRedisNilErr(err error) bool {
	return errors.Is(err, redis.Nil)
}
