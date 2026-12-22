package clickhouse

import (
	"context"
	"fmt"
	"strings"
	"time"

	ch "github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// Options ClickHouse连接配置
type Options struct {
	Addrs           []string
	Username        string
	Password        string
	Database        string
	Compression     string // 传输压缩: none / lz4 / zstd
	DialTimeout     time.Duration
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

// New 创建ClickHouse连接，包含连接池配置与连通性检查
func New(ctx context.Context, opt Options) (driver.Conn, error) {
	if len(opt.Addrs) == 0 {
		return nil, fmt.Errorf("clickhouse addrs is empty")
	}

	compression, err := parseCompression(opt.Compression)
	if err != nil {
		return nil, err
	}

	dialTimeout := opt.DialTimeout
	if dialTimeout <= 0 {
		dialTimeout = 5 * time.Second
	}

	conn, err := ch.Open(&ch.Options{
		Addr: opt.Addrs,
		Auth: ch.Auth{
			Database: opt.Database,
			Username: opt.Username,
			Password: opt.Password,
		},
		Compression:     compression,
		DialTimeout:     dialTimeout,
		MaxOpenConns:    opt.MaxOpenConns,
		MaxIdleConns:    opt.MaxIdleConns,
		ConnMaxLifetime: opt.ConnMaxLifetime,
	})
	if err != nil {
		return nil, fmt.Errorf("connect clickhouse: %w", err)
	}

	if err := conn.Ping(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ping clickhouse: %w", err)
	}

	return conn, nil
}

// parseCompression 解析传输压缩方式，空串默认lz4，none表示不压缩
func parseCompression(name string) (*ch.Compression, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "lz4":
		return &ch.Compression{Method: ch.CompressionLZ4}, nil
	case "none":
		return nil, nil
	case "zstd":
		return &ch.Compression{Method: ch.CompressionZSTD}, nil
	case "lz4hc":
		return &ch.Compression{Method: ch.CompressionLZ4HC}, nil
	default:
		return nil, fmt.Errorf("unsupported clickhouse compression: %s", name)
	}
}
