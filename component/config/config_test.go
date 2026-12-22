package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const sampleYAML = `
app:
  name: gps-service
  env: prod
log:
  level: warn
  outputPaths: [stdout]
  metrics:
    reportIntervalMs: 1234
redis:
  addrs: "10.0.0.1:6379, 10.0.0.2:6379"
  poolSize: 64
clickhouse:
  addrs:
    - "127.0.0.1:9000,127.0.0.2:9000"
  database: gps_db
kafka:
  brokers: [kafka1:9092]
  topics:
    kafka_raw_topic:
      topic: device_raw_data
      groupId: device_raw_data-v1
mysql:
  username: app
  host: 127.0.0.1
  port: "3306"
http:
  timeoutSeconds: 5
lbs:
  timeoutSeconds: 8
`

// projectConfig 模拟业务项目通过嵌入 Base 扩展自有配置（如 lbs）。
type projectConfig struct {
	Base `mapstructure:",squash"`
	LBS  struct {
		TimeoutSeconds int `mapstructure:"timeoutSeconds"`
	} `mapstructure:"lbs"`
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestLoadSquashedConfig(t *testing.T) {
	cfg, err := Load[projectConfig](writeConfig(t, sampleYAML))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.App.Name != "gps-service" || cfg.App.Env != "prod" {
		t.Fatalf("app 字段未按 squash 解析: %+v", cfg.App)
	}
	if cfg.Log.Level != "warn" || cfg.Log.Metrics.ReportIntervalMs != 1234 {
		t.Fatalf("log 字段未按 squash 解析: %+v", cfg.Log)
	}
	if cfg.LBS.TimeoutSeconds != 8 {
		t.Fatalf("业务自有 lbs 字段解析失败: %+v", cfg.LBS)
	}
}

func TestLoadDefaultsAndNormalize(t *testing.T) {
	cfg, err := Load[Base](writeConfig(t, sampleYAML))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// 未在 yaml 中出现的字段应取公共默认值
	if cfg.HTTP.RetryWaitMinMs != 200 || cfg.Batch.BatchSize != 200 {
		t.Fatalf("公共默认值缺失: http=%+v batch=%+v", cfg.HTTP, cfg.Batch)
	}
	if cfg.Redis.DialTimeout != 1000 || cfg.ClickHouse.Compression != "lz4" {
		t.Fatalf("公共默认值缺失: redis=%+v clickhouse=%+v", cfg.Redis, cfg.ClickHouse)
	}

	// 逗号分隔的地址列表（字符串与列表两种写法）都应拆开
	if len(cfg.Redis.Addrs) != 2 || cfg.Redis.Addrs[0] != "10.0.0.1:6379" {
		t.Fatalf("redis.addrs 归一化失败: %v", cfg.Redis.Addrs)
	}
	if len(cfg.ClickHouse.Addrs) != 2 || cfg.ClickHouse.Addrs[1] != "127.0.0.2:9000" {
		t.Fatalf("clickhouse.addrs 归一化失败: %v", cfg.ClickHouse.Addrs)
	}

	// storage.driver 未配置时取默认 mysql，且大小写/空格被归一化
	if cfg.Storage.Driver != StorageDriverMySQL {
		t.Fatalf("storage.driver 归一化失败: %q", cfg.Storage.Driver)
	}
}

func TestLoadOptions(t *testing.T) {
	path := writeConfig(t, "storage:\n  driver: CLICKHOUSE\nlog:\n  level: info\n")

	cfg, err := Load[Base](path,
		WithEnvPrefix("GPSCOMMON"),
		WithDefaultDriver(StorageDriverClickHouse),
		WithDefault("clickhouse.table", "custom_table"),
		WithDefaults(map[string]any{"lbs.enableBreaker": true}),
	)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Storage.Driver != StorageDriverClickHouse {
		t.Fatalf("driver 大小写归一化失败: %q", cfg.Storage.Driver)
	}
	if cfg.ClickHouse.Table != "custom_table" {
		t.Fatalf("WithDefault 未生效: %q", cfg.ClickHouse.Table)
	}

	// WithDefaultDriver 应覆盖公共默认（storage.driver 缺省时）
	empty, err := Load[Base](writeConfig(t, "app:\n  name: x\n"), WithDefaultDriver(StorageDriverClickHouse))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if empty.Storage.Driver != StorageDriverClickHouse {
		t.Fatalf("WithDefaultDriver 未生效: %q", empty.Storage.Driver)
	}
}

func TestLoadEnvOverride(t *testing.T) {
	t.Setenv("GPSCOMMON_HTTP_TIMEOUTSECONDS", "9")
	t.Setenv("GPSCOMMON_REDIS_ADDRS", "9.9.9.9:6379,8.8.8.8:6379")
	cfg, err := Load[Base](writeConfig(t, sampleYAML), WithEnvPrefix("GPSCOMMON"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTP.TimeoutSeconds != 9 {
		t.Fatalf("环境变量覆盖失败: %d", cfg.HTTP.TimeoutSeconds)
	}
	// 地址归一化与环境变量覆盖同时生效
	if len(cfg.Redis.Addrs) != 2 || cfg.Redis.Addrs[0] != "9.9.9.9:6379" {
		t.Fatalf("环境变量覆盖地址列表失败: %v", cfg.Redis.Addrs)
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load[Base](filepath.Join(t.TempDir(), "not-exist.yaml"))
	if err == nil || !strings.Contains(err.Error(), "read config") {
		t.Fatalf("期望读取配置报错，实际: %v", err)
	}
}

func TestWatchConfig(t *testing.T) {
	path := writeConfig(t, "log:\n  level: info\n")
	if _, err := Load[Base](path); err != nil {
		t.Fatalf("Load: %v", err)
	}

	changed := make(chan string, 1)
	WatchConfig(func(cfg Base) { changed <- cfg.Log.Level })

	if err := os.WriteFile(path, []byte("log:\n  level: debug\n"), 0o600); err != nil {
		t.Fatalf("rewrite config: %v", err)
	}
	select {
	case level := <-changed:
		if level != "debug" {
			t.Fatalf("热更新回调收到错误级别: %q", level)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("热更新回调超时")
	}
}
