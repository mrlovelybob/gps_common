package component

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mrlovelybob/gps-common/component/config"
)

func TestOptionsIsEnabled(t *testing.T) {
	all := Options{}
	for _, c := range AllComponents() {
		if !all.isEnabled(c) {
			t.Fatalf("空 Enabled 应启用全部，实际 %s 被关闭", c)
		}
	}

	only := Options{Enabled: []Component{ComponentHTTPClient, ComponentKafka}}
	if !only.isEnabled(ComponentHTTPClient) || !only.isEnabled(ComponentKafka) {
		t.Fatal("指定的组件未启用")
	}
	for _, c := range []Component{ComponentLogger, ComponentMySQL, ComponentClickHouse, ComponentRedis} {
		if only.isEnabled(c) {
			t.Fatalf("未列入的组件 %s 不应启用", c)
		}
	}

	if len(AllComponents()) != 6 {
		t.Fatalf("组件数量不符: %d", len(AllComponents()))
	}
}

func TestOptionsMapping(t *testing.T) {
	mysqlOpt := mysqlOptions(config.MySQLConfig{
		User: "u", Password: "p", Host: "h", Port: "3306", DBName: "db",
		DSNExt: "?charset=utf8mb4", MaxOpenConns: 50, MaxIdleConns: 10,
		ConnMaxLifetimeSeconds: 300,
	})
	if mysqlOpt.User != "u" || mysqlOpt.DBName != "db" || mysqlOpt.MaxOpenConns != 50 {
		t.Fatalf("mysql 映射丢失字段: %+v", mysqlOpt)
	}
	if !strings.Contains(mysqlOpt.DSN(), "interpolateParams=true") {
		t.Fatalf("DSN 未带上 interpolateParams: %s", mysqlOpt.DSN())
	}

	chOpt := clickHouseOptions(config.ClickHouseConfig{
		Addrs: []string{"ch1:9000"}, Database: "gps_db", Compression: "lz4",
		DialTimeoutMs: 5000, MaxOpenConns: 8, MaxIdleConns: 4, ConnMaxLifetimeSeconds: 300,
	})
	if chOpt.DialTimeout != 5*time.Second || chOpt.ConnMaxLifetime != 300*time.Second {
		t.Fatalf("clickhouse 超时单位换算错误: %+v", chOpt)
	}
	if len(chOpt.Addrs) != 1 || chOpt.Database != "gps_db" {
		t.Fatalf("clickhouse 映射丢失字段: %+v", chOpt)
	}

	redisOpt := redisOptions(config.RedisConfig{
		Addrs: []string{"r1:6379", "r2:6379"}, Username: "u", Password: "p",
		DialTimeout: 1000, ReadTimeout: 2000, WriteTimeout: 3000, PoolSize: 64,
	})
	if redisOpt.Addr != "r1:6379" || redisOpt.DB != defaultRedisDB {
		t.Fatalf("redis 地址/DB 错误: %+v", redisOpt)
	}
	if redisOpt.DialTimeout != 1000 || redisOpt.ReadTimeout != 2000 || redisOpt.PoolSize != 64 {
		t.Fatalf("redis 映射丢失字段: %+v", redisOpt)
	}
	if redisOptions(config.RedisConfig{}).Addr != "" {
		t.Fatal("空 addrs 时不应产生地址")
	}
}

func TestIsClickHouseStorageEnabled(t *testing.T) {
	cases := map[string]bool{
		config.StorageDriverClickHouse: true,
		config.StorageDriverBoth:       true,
		config.StorageDriverMySQL:      false,
		config.StorageDriverNone:       false,
		"":                             false,
	}
	for driver, want := range cases {
		if got := isClickHouseStorageEnabled(driver); got != want {
			t.Fatalf("driver=%q 期望 %v，实际 %v", driver, want, got)
		}
	}
}

// offlineBase 只填写不会触发外部连接的字段。
func offlineBase() config.Base {
	return config.Base{
		Log: config.LogConfig{Level: "info", Encoding: "json", OutputPaths: []string{"stdout"}},
	}
}

func TestInitOnlyHTTPClient(t *testing.T) {
	b, err := Init(context.Background(), offlineBase(), Options{Enabled: []Component{ComponentHTTPClient}})
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if b.HTTPClient == nil {
		t.Fatal("httpClient 未初始化")
	}
	if b.Log == nil || b.SetLogLevel == nil {
		t.Fatal("未启用 logger 时应返回 no-op logger 与 no-op setLogLevel")
	}
	if b.MySQL != nil || b.ClickHouse != nil || b.Redis != nil || b.Kafka != nil {
		t.Fatal("未启用的组件不应被初始化")
	}
	// no-op setLogLevel 调用不应 panic
	b.SetLogLevel("debug")

	if err := b.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := b.Close(); err != nil {
		t.Fatalf("Close 应幂等: %v", err)
	}
	if b.closers != nil {
		t.Fatal("Close 后 closers 应清空")
	}
}

func TestInitSkipUnconfiguredComponents(t *testing.T) {
	cfg := offlineBase() // redis.addrs 与 kafka.brokers/topics 均为空

	b, err := Init(context.Background(), cfg, Options{
		Enabled: []Component{ComponentRedis, ComponentKafka, ComponentClickHouse},
	})
	if err != nil {
		t.Fatalf("配置缺失时应跳过而非报错, 实际: %v", err)
	}
	if b.Redis != nil || b.Kafka != nil || b.ClickHouse != nil {
		t.Fatal("空配置下不应创建组件")
	}
	if err := b.StartKafka(context.Background(), nil, nil); err == nil {
		t.Fatal("未启用 kafka 时 StartKafka 应报错")
	}
	_ = b.Close()
}

func TestInitClickHouseWithoutAddrs(t *testing.T) {
	cfg := offlineBase()
	cfg.Storage.Driver = config.StorageDriverClickHouse

	_, err := Init(context.Background(), cfg, Options{
		Enabled: []Component{ComponentClickHouse},
	})
	if err == nil || !strings.Contains(err.Error(), "clickhouse.addrs 为空") {
		t.Fatalf("期望 addrs 为空的明确报错，实际: %v", err)
	}
}

func TestInitCloseOrder(t *testing.T) {
	// 通过注入释放函数验证 Close 的后进先出顺序
	b := &Bundle{}
	order := make([]int, 0, 3)
	for i := 1; i <= 3; i++ {
		i := i
		b.closers = append(b.closers, func() error { order = append(order, i); return nil })
	}
	if err := b.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if len(order) != 3 || order[0] != 3 || order[1] != 2 || order[2] != 1 {
		t.Fatalf("关闭顺序应为逆序，实际: %v", order)
	}
}
