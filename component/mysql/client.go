// Package mysql 提供 MySQL 连接池的初始化。
package mysql

import (
	"context"
	"fmt"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
)

type Options struct {
	DBName                 string
	User                   string
	Password               string
	Host                   string
	Port                   string
	DSNExt                 string
	MaxOpenConns           int
	MaxIdleConns           int
	ConnMaxLifetimeSeconds int
}

// DSN 拼接连接串，并确保开启 interpolateParams。
func (o Options) DSN() string {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/", o.User, o.Password, o.Host, o.Port) + o.DSNExt
	if !strings.Contains(dsn, "interpolateParams") {
		if strings.Contains(dsn, "?") {
			dsn += "&interpolateParams=true"
		} else {
			dsn += "?interpolateParams=true"
		}
	}
	return dsn
}

// New 创建连接池并做连通性检查，失败时关闭已创建的连接。
func New(ctx context.Context, opt Options) (*sqlx.DB, error) {
	db, err := sqlx.ConnectContext(ctx, "mysql", opt.DSN())
	if err != nil {
		return nil, fmt.Errorf("connect mysql: %w", err)
	}

	if opt.MaxOpenConns > 0 {
		db.SetMaxOpenConns(opt.MaxOpenConns)
	}
	if opt.MaxIdleConns > 0 {
		db.SetMaxIdleConns(opt.MaxIdleConns)
	}
	if opt.ConnMaxLifetimeSeconds > 0 {
		db.SetConnMaxLifetime(time.Duration(opt.ConnMaxLifetimeSeconds) * time.Second)
	}
	db.SetConnMaxIdleTime(5 * time.Minute)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping mysql: %w", err)
	}

	return db, nil
}
