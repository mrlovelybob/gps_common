package constant

// 存储驱动（对应 storage.driver 配置项）。
const (
	StorageDriverMySQL      = "mysql"
	StorageDriverRedis      = "redis"
	StorageDriverClickHouse = "clickhouse"
	StorageDriverBoth       = "both" // mysql 与 clickhouse 双写
	StorageDriverLocal      = "local"
	StorageDriverNone       = "none"
)
