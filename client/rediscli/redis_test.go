package rediscli

import (
	"errors"
	"testing"
)

// TestNormalizeKeyPrefix 校验前缀规范化与强制校验逻辑
func TestNormalizeKeyPrefix(t *testing.T) {
	tests := []struct {
		name    string
		prefix  string
		want    string
		wantErr bool
	}{
		{name: "普通前缀", prefix: "user-svc", want: "user-svc"},
		{name: "去除首尾空白", prefix: "  user-svc  ", want: "user-svc"},
		{name: "去除尾部冒号", prefix: "user-svc:", want: "user-svc"},
		{name: "去除首尾冒号", prefix: ":user-svc:", want: "user-svc"},
		{name: "保留嵌套前缀", prefix: "svc:sub", want: "svc:sub"},
		{name: "空前缀报错", prefix: "", wantErr: true},
		{name: "纯空白报错", prefix: "   ", wantErr: true},
		{name: "纯冒号报错", prefix: "::", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeKeyPrefix(tt.prefix)
			if tt.wantErr {
				if !errors.Is(err, ErrKeyPrefixRequired) {
					t.Fatalf("期望返回 ErrKeyPrefixRequired，实际 err=%v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("未期望错误，实际 err=%v", err)
			}
			if got != tt.want {
				t.Fatalf("前缀规范化结果不符，期望 %q，实际 %q", tt.want, got)
			}
		})
	}
}

// TestBuildKey 校验前缀与业务 key 的拼接、幂等以及通知频道处理
func TestBuildKey(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		key    string
		want   string
	}{
		{name: "普通业务key", prefix: "user-svc", key: "token:1", want: "user-svc:token:1"},
		{name: "业务key自身含冒号", prefix: "user-svc", key: "user:profile:1", want: "user-svc:user:profile:1"},
		{name: "嵌套前缀", prefix: "svc:sub", key: "a", want: "svc:sub:a"},
		{name: "已带相同前缀不重复拼接", prefix: "user-svc", key: "user-svc:token:1", want: "user-svc:token:1"},
		{name: "key等于前缀不重复拼接", prefix: "user-svc", key: "user-svc", want: "user-svc"},
		{name: "相似前缀仍需拼接", prefix: "user-svc", key: "user-svc2:token", want: "user-svc:user-svc2:token"},
		{name: "keyevent频道保持原样", prefix: "user-svc", key: "__keyevent@0__:expired", want: "__keyevent@0__:expired"},
		{name: "keyspace频道内嵌key加前缀", prefix: "user-svc", key: "__keyspace@0__:token:1", want: "__keyspace@0__:user-svc:token:1"},
		{name: "keyspace频道幂等", prefix: "user-svc", key: "__keyspace@0__:user-svc:token:1", want: "__keyspace@0__:user-svc:token:1"},
		{name: "普通频道加前缀", prefix: "user-svc", key: "order-created", want: "user-svc:order-created"},
		{name: "空前缀原样返回", prefix: "", key: "token:1", want: "token:1"},
		{name: "空前缀带冒号key原样返回", prefix: "", key: ":token:1", want: ":token:1"},
		{name: "空前缀keyspace频道原样返回", prefix: "", key: "__keyspace@0__:token:1", want: "__keyspace@0__:token:1"},
		{name: "空前缀keyevent频道原样返回", prefix: "", key: "__keyevent@0__:expired", want: "__keyevent@0__:expired"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := buildKey(tt.prefix, tt.key); got != tt.want {
				t.Fatalf("拼接结果不符，期望 %q，实际 %q", tt.want, got)
			}
		})
	}
}

// TestKeyWithPrefix 校验全局前缀绑定后 API 内部拼接行为
func TestKeyWithPrefix(t *testing.T) {
	original := keyPrefix
	t.Cleanup(func() { keyPrefix = original })

	keyPrefix = "order-svc"
	if got := keyWithPrefix("stock:1"); got != "order-svc:stock:1" {
		t.Fatalf("期望 %q，实际 %q", "order-svc:stock:1", got)
	}
}

// TestKeyWithPrefixWhenNoPrefix 校验历史无前缀模式下业务 key 原样返回，不追加任何字符
func TestKeyWithPrefixWhenNoPrefix(t *testing.T) {
	original := keyPrefix
	t.Cleanup(func() { keyPrefix = original })

	keyPrefix = ""
	if got := keyWithPrefix("token:1"); got != "token:1" {
		t.Fatalf("期望 %q，实际 %q", "token:1", got)
	}
	if got := keyWithPrefix("user:profile:1"); got != "user:profile:1" {
		t.Fatalf("期望 %q，实际 %q", "user:profile:1", got)
	}
}

// TestConnectRejectsEmptyPrefix 校验未提供前缀时不会建立连接
func TestConnectRejectsEmptyPrefix(t *testing.T) {
	// 使用不可达地址，确保返回的是前缀校验错误而不是连接错误
	err := Connect("", []string{"127.0.0.1:1"})
	if !errors.Is(err, ErrKeyPrefixRequired) {
		t.Fatalf("期望返回 ErrKeyPrefixRequired，实际 err=%v", err)
	}

	err = Connect("   ", []string{"127.0.0.1:1"})
	if !errors.Is(err, ErrKeyPrefixRequired) {
		t.Fatalf("期望空白前缀返回 ErrKeyPrefixRequired，实际 err=%v", err)
	}
}

// TestConnectWithNoKeyPrefixConflict 校验同时传前缀与 WithNoKeyPrefix 时返回冲突错误
func TestConnectWithNoKeyPrefixConflict(t *testing.T) {
	err := Connect("user-svc", []string{"127.0.0.1:1"}, WithNoKeyPrefix())
	if !errors.Is(err, ErrKeyPrefixConflict) {
		t.Fatalf("期望返回 ErrKeyPrefixConflict，实际 err=%v", err)
	}
}

// TestConnectWithNoKeyPrefixAllowsEmptyPrefix 校验历史无前缀模式可以通过前缀校验，进入连接阶段
func TestConnectWithNoKeyPrefixAllowsEmptyPrefix(t *testing.T) {
	err := Connect("", []string{"127.0.0.1:1"}, WithNoKeyPrefix())
	if err == nil {
		t.Fatal("期望返回连接错误，实际 err=nil")
	}
	if errors.Is(err, ErrKeyPrefixRequired) || errors.Is(err, ErrKeyPrefixConflict) {
		t.Fatalf("期望跳过前缀校验进入连接阶段，实际 err=%v", err)
	}
}
