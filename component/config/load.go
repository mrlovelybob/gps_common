package config

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/fsnotify/fsnotify"
	"github.com/spf13/viper"
)

// loadOptions 是 Load 的可选参数集合。
type loadOptions struct {
	envPrefix     string
	defaultDriver string
	defaults      map[string]any
}

// Option 用于适配不同项目的配置差异（环境变量前缀、默认驱动、自有字段默认值）。
type Option func(*loadOptions)

// WithEnvPrefix 设置环境变量前缀，如 "JT808" 对应 JT808_REDIS_ADDRS。
func WithEnvPrefix(prefix string) Option {
	return func(o *loadOptions) { o.envPrefix = prefix }
}

// WithDefaultDriver 设置 storage.driver 为空时的默认存储驱动。
func WithDefaultDriver(driver string) Option {
	return func(o *loadOptions) { o.defaultDriver = driver }
}

// WithDefaults 追加/覆盖 viper 默认值，key 使用点分路径，如 "lbs.timeoutSeconds"。
func WithDefaults(defaults map[string]any) Option {
	return func(o *loadOptions) {
		for k, v := range defaults {
			o.defaults[k] = v
		}
	}
}

// WithDefault 追加/覆盖单个 viper 默认值。
func WithDefault(key string, value any) Option {
	return WithDefaults(map[string]any{key: value})
}

// baseNormalizer 由 Base（或嵌入 Base 的业务配置）自动实现，用于归一化加载结果。
type baseNormalizer interface {
	Normalize(defaultDriver string)
}

var defaultViper *viper.Viper
var defaultDriver string

// Load 读取 yaml 配置并反序列化到调用方的配置类型。
// T 通常是嵌入 config.Base 的结构，也可直接是 config.Base。
// 加载结果会经过 Normalize：逗号分隔的地址列表拆分、storage.driver 归一化。
func Load[T any](configFile string, opts ...Option) (T, error) {
	var cfg T

	o := newLoadOptions(opts...)
	v := viper.New()
	setDefaults(v)
	if o.defaultDriver != "" {
		v.SetDefault("storage.driver", o.defaultDriver)
	}
	for key, value := range o.defaults {
		v.SetDefault(key, value)
	}

	if configFile != "" {
		v.SetConfigFile(configFile)
	} else {
		v.SetConfigName("config")
		v.SetConfigType("yaml")
		v.AddConfigPath(".")
	}

	if o.envPrefix != "" {
		v.SetEnvPrefix(o.envPrefix)
	}
	v.AutomaticEnv()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			return cfg, fmt.Errorf("config file not found: %s", filepath.Clean(configFile))
		}
		return cfg, fmt.Errorf("read config: %w", err)
	}

	// yaml 里地址既可能写成列表，也可能写成逗号分隔的单个字符串，统一成列表再反序列化
	normalizeAddrs(v, "redis.addrs")
	normalizeAddrs(v, "clickhouse.addrs")

	if err := v.Unmarshal(&cfg); err != nil {
		return cfg, fmt.Errorf("unmarshal config: %w", err)
	}
	if n, ok := any(&cfg).(baseNormalizer); ok {
		n.Normalize(o.defaultDriver)
	}

	defaultViper = v
	defaultDriver = o.defaultDriver
	return cfg, nil
}

// WatchConfig 监听配置文件变化并回调最新配置。需在 Load 之后调用。
// 回调只会收到可成功反序列化的配置，解析失败时静默忽略，避免热更新打断服务。
func WatchConfig[T any](callback func(T)) {
	if defaultViper == nil {
		return
	}
	v := defaultViper
	v.WatchConfig()
	v.OnConfigChange(func(e fsnotify.Event) {
		normalizeAddrs(v, "redis.addrs")
		normalizeAddrs(v, "clickhouse.addrs")

		var cfg T
		if err := v.Unmarshal(&cfg); err != nil {
			return
		}
		if n, ok := any(&cfg).(baseNormalizer); ok {
			n.Normalize(defaultDriver)
		}
		callback(cfg)
	})
}

func newLoadOptions(opts ...Option) loadOptions {
	o := loadOptions{defaults: make(map[string]any)}
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

func normalizeAddrs(v *viper.Viper, key string) {
	raw := v.Get(key)
	values := make([]string, 0)
	switch x := raw.(type) {
	case string:
		values = append(values, x)
	case []string:
		values = append(values, x...)
	case []any:
		for _, item := range x {
			values = append(values, fmt.Sprint(item))
		}
	default:
		return
	}
	v.Set(key, normalizeStringSlice(values))
}

// setDefaults 只覆盖 Base 内各组件字段的默认值；业务自有字段请用 WithDefaults 追加。
func setDefaults(v *viper.Viper) {
	v.SetDefault("app.name", "mrlovelycbb")
	v.SetDefault("app.env", "dev")

	v.SetDefault("log.level", "info")
	v.SetDefault("log.encoding", "json")
	v.SetDefault("log.outputPaths", []string{"stdout"})
	v.SetDefault("log.errorOutputPaths", []string{"stderr"})
	v.SetDefault("log.maxAge", 7)
	v.SetDefault("log.maxSize", 100)
	v.SetDefault("log.maxBackups", 10)
	v.SetDefault("log.compress", true)

	v.SetDefault("log.metrics.level", "info")
	v.SetDefault("log.metrics.encoding", "json")
	v.SetDefault("log.metrics.outputPaths", []string{"logs/metrics.log"})
	v.SetDefault("log.metrics.maxAge", 7)
	v.SetDefault("log.metrics.maxSize", 50)
	v.SetDefault("log.metrics.maxBackups", 3)
	v.SetDefault("log.metrics.compress", true)
	v.SetDefault("log.metrics.reportIntervalMs", 600000)

	v.SetDefault("kafka.topics.kafka_raw_topic.groupId", "mrlovelycbb-v1")
	v.SetDefault("kafka.topics.kafka_raw_topic.minBytes", 1e3)
	v.SetDefault("kafka.topics.kafka_raw_topic.maxBytes", 10e6)
	v.SetDefault("kafka.topics.kafka_raw_topic.maxWaitMs", 500)
	v.SetDefault("kafka.topics.kafka_raw_topic.concurrency", 0)

	v.SetDefault("redis.dialTimeoutMs", 1000)
	v.SetDefault("redis.readTimeoutMs", 1000)
	v.SetDefault("redis.writeTimeoutMs", 1000)
	v.SetDefault("redis.poolSize", 20)

	v.SetDefault("mysql.maxOpenConns", 50)
	v.SetDefault("mysql.maxIdleConns", 10)
	v.SetDefault("mysql.connMaxLifetimeSeconds", 300)

	v.SetDefault("storage.driver", "mysql")

	v.SetDefault("clickhouse.database", "mrlovelycbb")
	v.SetDefault("clickhouse.table", "t_mrlovelycbb")
	v.SetDefault("clickhouse.compression", "lz4")
	v.SetDefault("clickhouse.dialTimeoutMs", 5000)
	v.SetDefault("clickhouse.maxOpenConns", 8)
	v.SetDefault("clickhouse.maxIdleConns", 4)
	v.SetDefault("clickhouse.connMaxLifetimeSeconds", 300)

	v.SetDefault("http.timeoutSeconds", 3)
	v.SetDefault("http.retryCount", 1)
	v.SetDefault("http.retryWaitMinMs", 200)
	v.SetDefault("http.retryWaitMaxMs", 800)

	v.SetDefault("batch.batchSize", 200)
	v.SetDefault("batch.flushIntervalMs", 200)
}
