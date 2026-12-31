package rediscli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/chenparty/gog/zlog"
	"github.com/redis/go-redis/v9"
)

// keySeparator 是 key 前缀与业务 key 之间的分隔符
const keySeparator = ":"

// channelSeparator 是 Redis 通知频道中频道名与 key 的分隔符（如 __keyspace@0__:mykey）
const channelSeparator = "__:"

// ErrKeyPrefixRequired 表示未提供有效的 key 前缀，此时不允许建立连接
var ErrKeyPrefixRequired = errors.New("rediscli: redis key prefix is required")

// ErrKeyPrefixConflict 表示同时指定了前缀和 WithNoKeyPrefix 选项，属于配置冲突
var ErrKeyPrefixConflict = errors.New("rediscli: prefix must be empty when WithNoKeyPrefix is set")

var (
	redisClient redis.UniversalClient
	// keyPrefix 保存当前服务在连接时绑定的 key 前缀，业务 key 统一在此拼接
	keyPrefix string
)

type Options struct {
	Username string
	Password string
	DB       int

	MasterName       string
	SentinelUsername string
	SentinelPassword string

	// NoKeyPrefix 为 true 时不拼接任何 key 前缀，仅用于兼容历史无前缀服务
	NoKeyPrefix bool
}

type Option func(*Options)

// MustConnect 连接 Redis（Must 版本，适合服务启动阶段，失败直接 panic）
// prefix 为当前服务的 key 前缀，必填；为空时会 panic（历史无前缀服务可传空前缀 + WithNoKeyPrefix）
func MustConnect(prefix string, addrs []string, options ...Option) {
	if err := Connect(prefix, addrs, options...); err != nil {
		zlog.Error().Str("addr", strings.Join(addrs, ",")).Str("prefix", prefix).Err(err).Msg("Redis 连接失败")
		panic(err)
	}
}

// Connect 连接 redis，并绑定当前服务的 key 前缀
// prefix 为当前服务的 key 前缀，必填且不能为空白；校验失败时不会发起网络连接
// 兼容历史无前缀服务时，可传入空前缀并附加 WithNoKeyPrefix 选项
func Connect(prefix string, addrs []string, options ...Option) error {
	opts := Options{}
	for _, opt := range options {
		if opt != nil {
			opt(&opts)
		}
	}

	var normalizedPrefix string
	var err error
	if opts.NoKeyPrefix {
		// 兼容历史服务：明确声明不使用前缀，此时不允许再传前缀，避免配置语义不清
		if strings.TrimSpace(prefix) != "" {
			return fmt.Errorf("%w: prefix=%q", ErrKeyPrefixConflict, prefix)
		}
	} else {
		normalizedPrefix, err = normalizeKeyPrefix(prefix)
		if err != nil {
			return err
		}
	}

	uniOpt := &redis.UniversalOptions{
		Addrs:            addrs,
		Username:         opts.Username,
		Password:         opts.Password,
		DB:               opts.DB,
		MasterName:       opts.MasterName,
		SentinelUsername: opts.SentinelUsername,
		SentinelPassword: opts.SentinelPassword,
		IsClusterMode:    len(addrs) > 1,
	}

	// 先用局部变量接收，不要污染全局变量
	client := redis.NewUniversalClient(uniOpt)

	// 检测是否连接成功
	_, err = client.Ping(context.Background()).Result()
	if err != nil {
		// 失败时直接返回 error，不记录 Error 日志（由调用方决定如何记录）
		return fmt.Errorf("redis连接失败 [%s]: %w", strings.Join(addrs, ","), err)
	}

	// 只有彻底连接成功，才赋值给全局变量
	redisClient = client
	keyPrefix = normalizedPrefix
	zlog.Info().Str("addr", strings.Join(addrs, ",")).Str("prefix", normalizedPrefix).Msg("redis连接成功")
	return nil
}

// WithUserAndPass 设置用户名和密码
func WithUserAndPass(user, pwd string) Option {
	return func(options *Options) {
		options.Username = user
		options.Password = pwd
	}
}

// WithDB 设置数据库
func WithDB(db int) Option {
	return func(options *Options) {
		options.DB = db
	}
}

// WithSentinel 设置哨兵模式
func WithSentinel(masterName, user, pwd string) Option {
	return func(options *Options) {
		options.MasterName = masterName
		options.SentinelUsername = user
		options.SentinelPassword = pwd
	}
}

// WithNoKeyPrefix 兼容历史无前缀服务：关闭 key 前缀拼接，业务 key 原样访问
// 启用后 Connect 的 prefix 参数必须为空，否则返回 ErrKeyPrefixConflict
func WithNoKeyPrefix() Option {
	return func(options *Options) {
		options.NoKeyPrefix = true
	}
}

// Close 关闭 Redis 连接
func Close() {
	if redisClient != nil {
		_ = redisClient.Close()
		zlog.Info().Msg("Redis 连接已关闭")
	}
}

// normalizeKeyPrefix 校验并规范化 key 前缀：去除首尾空白与多余的分隔符，空前缀直接报错
func normalizeKeyPrefix(prefix string) (string, error) {
	normalized := strings.Trim(strings.TrimSpace(prefix), keySeparator)
	if normalized == "" {
		return "", ErrKeyPrefixRequired
	}
	return normalized, nil
}

// keyWithPrefix 使用当前连接绑定的前缀拼接业务 key（供各 API 内部统一调用）
func keyWithPrefix(key string) string {
	return buildKey(keyPrefix, key)
}

// buildKey 在封装层统一为业务 key 拼接前缀
// 已带相同前缀的 key 不会重复拼接；Redis 内部事件通知频道不参与前缀拼接
func buildKey(prefix, key string) string {
	// __keyevent@<db>__:<event> 频道不含业务 key，属于 Redis 内部频道，保持原样
	if strings.HasPrefix(key, "__keyevent@") {
		return key
	}
	// __keyspace@<db>__:<key> 频道内嵌业务 key，只给内嵌的 key 部分加前缀
	if strings.HasPrefix(key, "__keyspace@") {
		if idx := strings.Index(key, channelSeparator); idx >= 0 {
			head := key[:idx+len(channelSeparator)]
			return head + buildKey(prefix, key[idx+len(channelSeparator):])
		}
		return key
	}
	// 幂等：调用方误传了已加前缀的 key 时不再重复拼接
	if key == prefix || strings.HasPrefix(key, prefix+keySeparator) {
		return key
	}
	if prefix == "" {
		return key
	}
	return prefix + keySeparator + key
}
