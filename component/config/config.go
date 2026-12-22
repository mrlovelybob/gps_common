// Package config 定义各业务项目共用的组件配置结构，并提供 yml/yaml 配置加载能力。
//
// 业务项目若存在自有配置（如 lbs、opendb），用嵌入方式扩展 Base：
//
//	type Config struct {
//	    config.Base `mapstructure:",squash"`
//	    LBS         LBSConfig `mapstructure:"lbs"`
//	}
//
//	cfg, err := config.Load[Config]("config.yaml")
package config

import (
	"strings"

	"github.com/mrlovelybob/gps-common/constant"
)

// 存储驱动类型，转发 constant 包常量，避免多处定义出现漂移。
const (
	StorageDriverMySQL      = constant.StorageDriverMySQL
	StorageDriverRedis      = constant.StorageDriverRedis
	StorageDriverClickHouse = constant.StorageDriverClickHouse
	StorageDriverBoth       = constant.StorageDriverBoth
	StorageDriverLocal      = constant.StorageDriverLocal
	StorageDriverNone       = constant.StorageDriverNone
)

// Base 公共配置：包含 logger、mysql、clickhouse、redis、kafka、http、batch 所需字段。
// 业务项目通过 `mapstructure:",squash"` 嵌入后，即可直接访问 cfg.Log、cfg.MySQL 等。
type Base struct {
	App        AppConfig        `mapstructure:"app"`
	Log        LogConfig        `mapstructure:"log"`
	Kafka      KafkaConfig      `mapstructure:"kafka"`
	Redis      RedisConfig      `mapstructure:"redis"`
	MySQL      MySQLConfig      `mapstructure:"mysql"`
	ClickHouse ClickHouseConfig `mapstructure:"clickhouse"`
	Storage    StorageConfig    `mapstructure:"storage"`
	HTTP       HTTPConfig       `mapstructure:"http"`
	Batch      BatchConfig      `mapstructure:"batch"`
}

// StorageConfig GPS 轨迹数据存储驱动选择: mysql / clickhouse / both(双写)
type StorageConfig struct {
	Driver string `mapstructure:"driver"`
}

type AppConfig struct {
	Name   string `mapstructure:"name"`
	Env    string `mapstructure:"env"`
	Author string `mapstructure:"author"`
}

type LogConfig struct {
	Level            string           `mapstructure:"level"`
	Encoding         string           `mapstructure:"encoding"`
	OutputPaths      []string         `mapstructure:"outputPaths"`
	ErrorOutputPaths []string         `mapstructure:"errorOutputPaths"`
	DisableCaller    bool             `mapstructure:"disableCaller"`
	DisableStack     bool             `mapstructure:"disableStack"`
	MaxAge           int              `mapstructure:"maxAge"`
	MaxSize          int              `mapstructure:"maxSize"`
	MaxBackups       int              `mapstructure:"maxBackups"`
	Compress         bool             `mapstructure:"compress"`
	Metrics          MetricsLogConfig `mapstructure:"metrics"`
}

// MetricsLogConfig 指标日志独立输出配置（不带采样）
type MetricsLogConfig struct {
	Level            string   `mapstructure:"level"`
	Encoding         string   `mapstructure:"encoding"`
	OutputPaths      []string `mapstructure:"outputPaths"`
	MaxAge           int      `mapstructure:"maxAge"`
	MaxSize          int      `mapstructure:"maxSize"`
	MaxBackups       int      `mapstructure:"maxBackups"`
	Compress         bool     `mapstructure:"compress"`
	ReportIntervalMs int      `mapstructure:"reportIntervalMs"`
}

type KafkaConfig struct {
	Brokers []string               `mapstructure:"brokers"`
	Topics  map[string]TopicConfig `mapstructure:"topics"`
}

type TopicConfig struct {
	Topic       string `mapstructure:"topic"`
	GroupID     string `mapstructure:"groupId"`
	MinBytes    int    `mapstructure:"minBytes"`
	MaxBytes    int    `mapstructure:"maxBytes"`
	MaxWaitMs   int    `mapstructure:"maxWaitMs"`
	Concurrency int    `mapstructure:"concurrency"` // 消费并发数，0 表示自动 NumCPU*4
}

type RedisConfig struct {
	Addrs        []string `mapstructure:"addrs"`
	Username     string   `mapstructure:"username"`
	Password     string   `mapstructure:"password"`
	DialTimeout  int      `mapstructure:"dialTimeoutMs"`
	ReadTimeout  int      `mapstructure:"readTimeoutMs"`
	WriteTimeout int      `mapstructure:"writeTimeoutMs"`
	PoolSize     int      `mapstructure:"poolSize"`
}

type MySQLConfig struct {
	User                   string `mapstructure:"username"`
	Password               string `mapstructure:"password"`
	Host                   string `mapstructure:"host"`
	Port                   string `mapstructure:"port"`
	DBName                 string `mapstructure:"dbName"`
	DSNExt                 string `mapstructure:"dsnExt"`
	MaxOpenConns           int    `mapstructure:"maxOpenConns"`
	MaxIdleConns           int    `mapstructure:"maxIdleConns"`
	ConnMaxLifetimeSeconds int    `mapstructure:"connMaxLifetimeSeconds"`
}

// ClickHouseConfig GPS 轨迹数据 ClickHouse 存储配置
type ClickHouseConfig struct {
	Addrs                  []string `mapstructure:"addrs"`
	Username               string   `mapstructure:"username"`
	Password               string   `mapstructure:"password"`
	Database               string   `mapstructure:"database"`
	Table                  string   `mapstructure:"table"`
	Compression            string   `mapstructure:"compression"` // 传输压缩: none / lz4 / zstd
	DialTimeoutMs          int      `mapstructure:"dialTimeoutMs"`
	MaxOpenConns           int      `mapstructure:"maxOpenConns"`
	MaxIdleConns           int      `mapstructure:"maxIdleConns"`
	ConnMaxLifetimeSeconds int      `mapstructure:"connMaxLifetimeSeconds"`
}

type HTTPConfig struct {
	TimeoutSeconds int `mapstructure:"timeoutSeconds"`
	RetryCount     int `mapstructure:"retryCount"`
	RetryWaitMinMs int `mapstructure:"retryWaitMinMs"`
	RetryWaitMaxMs int `mapstructure:"retryWaitMaxMs"`
}

type BatchConfig struct {
	BatchSize     int `mapstructure:"batchSize"`       // 批量写入大小，默认 200
	FlushInterval int `mapstructure:"flushIntervalMs"` // flush 间隔(ms)，默认 200
}

// Normalize 归一化配置中的字符串切片与默认值，Load 与 WatchConfig 均会调用。
func (b *Base) Normalize(defaultDriver string) {
	b.Redis.Addrs = normalizeStringSlice(b.Redis.Addrs)
	b.ClickHouse.Addrs = normalizeStringSlice(b.ClickHouse.Addrs)
	b.Storage.Driver = normalizeStorageDriver(b.Storage.Driver, defaultDriver)
}

func normalizeStorageDriver(driver, defaultDriver string) string {
	driver = strings.ToLower(strings.TrimSpace(driver))
	if driver == "" {
		if defaultDriver == "" {
			return StorageDriverMySQL
		}
		return defaultDriver
	}
	return driver
}

func normalizeStringSlice(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		for _, p := range strings.Split(v, ",") {
			p = strings.TrimSpace(p)
			if p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}
