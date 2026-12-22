// Package redis 提供 go-redis 客户端的初始化。
package redis

import (
	"context"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// Options 中的超时字段单位为毫秒，与 yaml 配置的 xxxMs 命名对应。
type Options struct {
	Addr         string
	Username     string
	Password     string
	DialTimeout  int
	ReadTimeout  int
	WriteTimeout int
	PoolSize     int
	DB           int
}

// NewClient 创建客户端并做 Ping 连通性检查，失败时关闭客户端。
func NewClient(ctx context.Context, opt Options) (*goredis.Client, error) {
	client := goredis.NewClient(&goredis.Options{
		Addr:         opt.Addr,
		Username:     opt.Username,
		Password:     opt.Password,
		DialTimeout:  time.Duration(opt.DialTimeout) * time.Millisecond,
		ReadTimeout:  time.Duration(opt.ReadTimeout) * time.Millisecond,
		WriteTimeout: time.Duration(opt.WriteTimeout) * time.Millisecond,
		PoolSize:     opt.PoolSize,
		DB:           opt.DB,
	})

	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis (addr=%s): %w", opt.Addr, err)
	}

	return client, nil
}
