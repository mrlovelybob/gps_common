// Package constant 收敛各业务项目共用的领域枚举与常量。
//
// 所有值都是对外契约（落库字段、Kafka 载荷、路由 method），只增不改；
// 命名统一 PascalCase，按职责分文件：
//
//	alarm.go    告警类型
//	location.go 定位类型及其描述
//	device.go   设备状态、音频模式、心跳模式等业务状态
//	method.go   数据路由 method
//	storage.go  存储驱动
//
// 历史包 alarm / gps / route / storage 已合并至此，业务项目只需 import 本包。
package constant
