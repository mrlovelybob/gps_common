// Package component 提供 clickhouse、http_client、kafka、logger、mysql、redis 的统一初始化入口。
//
// 业务项目的配置通过 `mapstructure:",squash"` 嵌入 config.Base，加载后把 cfg.Base 传给 Init：
//
//	cfg, err := config.Load[Config]("config.yaml")
//	bundle, err := component.Init(ctx, cfg.Base, component.Options{
//	    Enabled: []component.Component{component.ComponentLogger, component.ComponentMySQL},
//	})
//	defer bundle.Close()
package component

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/go-resty/resty/v2"
	"github.com/jmoiron/sqlx"
	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/mrlovelybob/gps-common/component/clickhouse"
	"github.com/mrlovelybob/gps-common/component/config"
	"github.com/mrlovelybob/gps-common/component/httpclient"
	kafkacomponent "github.com/mrlovelybob/gps-common/component/kafka"
	"github.com/mrlovelybob/gps-common/component/logger"
	"github.com/mrlovelybob/gps-common/component/mysql"
	"github.com/mrlovelybob/gps-common/component/redis"
)

// Component 标识一个可初始化的组件。
type Component string

const (
	ComponentLogger     Component = "logger"
	ComponentMySQL      Component = "mysql"
	ComponentClickHouse Component = "clickhouse"
	ComponentRedis      Component = "redis"
	ComponentHTTPClient Component = "httpClient"
	ComponentKafka      Component = "kafka"
)

// AllComponents 返回全部组件，顺序即 Init 的初始化顺序、Close 的逆序关闭顺序。
func AllComponents() []Component {
	return []Component{
		ComponentLogger,
		ComponentMySQL,
		ComponentClickHouse,
		ComponentRedis,
		ComponentHTTPClient,
		ComponentKafka,
	}
}

// Options 统一初始化选项。
type Options struct {
	// Enabled 指定需要启用的组件；nil 或空切片表示启用全部。
	// 显式指定后，未列入的组件一律不初始化（Bundle 中对应字段为 nil）。
	Enabled []Component
}

// isEnabled 判断组件是否应被初始化。
func (o Options) isEnabled(c Component) bool {
	if len(o.Enabled) == 0 {
		return true
	}
	for _, enabled := range o.Enabled {
		if enabled == c {
			return true
		}
	}
	return false
}

// Bundle 聚合初始化后的组件客户端。未启用的组件字段为 nil，
// 但 Log 始终非 nil（未启用 logger 时为 zap.NewNop()），便于调用方无条件打日志。
type Bundle struct {
	Log         *zap.Logger
	SetLogLevel func(string)

	MySQL      *sqlx.DB
	ClickHouse driver.Conn
	Redis      *goredis.Client
	HTTPClient *resty.Client
	Kafka      *kafkacomponent.Consumer

	// closers 按注册顺序记录释放函数，Close 时后进先出执行。
	closers []func() error
}

const defaultRedisDB = 0

// Init 按 Options.Enabled 初始化组件，并收敛 config → 各组件 Options 的映射。
//
// 各组件的启用还受配置可用性约束，与两个业务项目原有启动逻辑一致：
//   - logger：始终最先初始化，供后续组件记录日志；
//   - mysql：初始化失败即返回错误（强依赖）；
//   - clickhouse：仅 storage.driver 为 clickhouse/both 时初始化；
//   - redis：addrs 为空则跳过，连接失败仅记日志并降级为 nil；
//   - httpClient：纯内存构造，总是成功；
//   - kafka：brokers 或 topics 为空则跳过，消费循环需另调 StartKafka。
//
// 任一步失败会先释放已创建的资源再返回错误。
func Init(ctx context.Context, cfg config.Base, opt Options) (*Bundle, error) {
	b := &Bundle{}

	if opt.isEnabled(ComponentLogger) {
		log, setLogLevel, err := logger.New(cfg.Log)
		if err != nil {
			return nil, fmt.Errorf("init logger: %w", err)
		}
		b.Log, b.SetLogLevel = log, setLogLevel
		b.closers = append(b.closers, log.Sync)
	} else {
		b.Log = zap.NewNop()
		b.SetLogLevel = func(string) {}
	}

	if opt.isEnabled(ComponentMySQL) {
		db, err := mysql.New(ctx, mysqlOptions(cfg.MySQL))
		if err != nil {
			_ = b.Close()
			return nil, fmt.Errorf("init mysql: %w", err)
		}
		b.MySQL = db
		b.closers = append(b.closers, db.Close)
		b.Log.Info("初始化 mysql ok")
	}

	if opt.isEnabled(ComponentClickHouse) && isClickHouseStorageEnabled(cfg.Storage.Driver) {
		if len(cfg.ClickHouse.Addrs) == 0 {
			_ = b.Close()
			return nil, fmt.Errorf("storage.driver=%s 但 clickhouse.addrs 为空", cfg.Storage.Driver)
		}
		conn, err := clickhouse.New(ctx, clickHouseOptions(cfg.ClickHouse))
		if err != nil {
			_ = b.Close()
			return nil, fmt.Errorf("init clickhouse: %w", err)
		}
		b.ClickHouse = conn
		b.closers = append(b.closers, conn.Close)
		b.Log.Info("初始化 clickhouse ok",
			zap.Strings("addrs", cfg.ClickHouse.Addrs),
			zap.String("database", cfg.ClickHouse.Database),
			zap.String("table", cfg.ClickHouse.Table),
		)
	}

	if opt.isEnabled(ComponentRedis) {
		if len(cfg.Redis.Addrs) == 0 {
			b.Log.Warn("redis disabled (redis.addrs is empty)")
		} else {
			rdb, err := redis.NewClient(ctx, redisOptions(cfg.Redis))
			if err != nil {
				// 与原启动逻辑一致：redis 不可用只降级，不阻断服务启动
				b.Log.Error("redis init failed, redis disabled", zap.Error(err))
			} else {
				b.Redis = rdb
				b.closers = append(b.closers, rdb.Close)
				b.Log.Info("redis 初始化 ok")
			}
		}
	}

	if opt.isEnabled(ComponentHTTPClient) {
		b.HTTPClient = httpclient.New(cfg.HTTP)
	}

	if opt.isEnabled(ComponentKafka) {
		if len(cfg.Kafka.Brokers) == 0 || len(cfg.Kafka.Topics) == 0 {
			b.Log.Warn("kafka disabled (kafka.brokers or kafka.topics is empty)")
		} else {
			consumer, err := kafkacomponent.NewConsumer(b.Log, cfg.Kafka.Brokers)
			if err != nil {
				_ = b.Close()
				return nil, fmt.Errorf("init kafka: %w", err)
			}
			b.Kafka = consumer
			b.Log.Info("kafka 消费者已就绪")
		}
	}

	return b, nil
}

// StartKafka 按 topics 配置启动消费循环，并把关闭函数纳入 Bundle.Close。
// 需先构造好业务 MessageHandler 再调用，因此不放在 Init 内。
func (b *Bundle) StartKafka(ctx context.Context, topics map[string]config.TopicConfig, handler kafkacomponent.MessageHandler) error {
	if b.Kafka == nil {
		return errors.New("kafka component is not enabled or configured")
	}
	closeFn, err := b.Kafka.StartTopics(ctx, topics, handler)
	if err != nil {
		return fmt.Errorf("start kafka topics: %w", err)
	}
	b.closers = append(b.closers, closeFn)
	return nil
}

// Close 按初始化逆序释放全部资源，可重复调用。
func (b *Bundle) Close() error {
	var errs []error
	for i := len(b.closers) - 1; i >= 0; i-- {
		if err := b.closers[i](); err != nil {
			errs = append(errs, err)
		}
	}
	b.closers = nil
	return errors.Join(errs...)
}

func isClickHouseStorageEnabled(driver string) bool {
	return driver == config.StorageDriverClickHouse || driver == config.StorageDriverBoth
}

// 以下映射函数是本模块唯一一份 config → Options 样板，业务项目无需再写。

func mysqlOptions(c config.MySQLConfig) mysql.Options {
	return mysql.Options{
		DBName:                 c.DBName,
		User:                   c.User,
		Password:               c.Password,
		Host:                   c.Host,
		Port:                   c.Port,
		DSNExt:                 c.DSNExt,
		MaxOpenConns:           c.MaxOpenConns,
		MaxIdleConns:           c.MaxIdleConns,
		ConnMaxLifetimeSeconds: c.ConnMaxLifetimeSeconds,
	}
}

func clickHouseOptions(c config.ClickHouseConfig) clickhouse.Options {
	return clickhouse.Options{
		Addrs:           c.Addrs,
		Username:        c.Username,
		Password:        c.Password,
		Database:        c.Database,
		Compression:     c.Compression,
		DialTimeout:     time.Duration(c.DialTimeoutMs) * time.Millisecond,
		MaxOpenConns:    c.MaxOpenConns,
		MaxIdleConns:    c.MaxIdleConns,
		ConnMaxLifetime: time.Duration(c.ConnMaxLifetimeSeconds) * time.Second,
	}
}

func redisOptions(c config.RedisConfig) redis.Options {
	// 与原启动逻辑一致：只使用 addrs 的第一项，多地址由调用方自行扩展
	addr := ""
	if len(c.Addrs) > 0 {
		addr = c.Addrs[0]
	}
	return redis.Options{
		Addr:         addr,
		Username:     c.Username,
		Password:     c.Password,
		DialTimeout:  c.DialTimeout,
		ReadTimeout:  c.ReadTimeout,
		WriteTimeout: c.WriteTimeout,
		PoolSize:     c.PoolSize,
		DB:           defaultRedisDB,
	}
}
