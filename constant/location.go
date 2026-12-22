package constant

// 定位类型（对应 gps_type 字段）：设备上报的定位来源。
const (
	LocationTypeSatellite = 1 // 卫星定位
	LocationTypeWifi      = 2 // WiFi 定位
	LocationTypeCell      = 3 // 基站定位
	LocationTypeFusion    = 4 // 多源融合定位（Multi-source Fusion Localization）
	LocationTypeOther     = 5 // 其他
)

// LocationTypeDesc 返回定位类型的展示描述；未知类型返回 "UNKNOWN"。
func LocationTypeDesc(locationType int) string {
	switch locationType {
	case LocationTypeSatellite:
		return "GPS"
	case LocationTypeWifi:
		return "WIFI定位"
	case LocationTypeCell:
		return "基站定位"
	case LocationTypeFusion:
		return "GPS+WIFI融合定位"
	default:
		return "UNKNOWN"
	}
}
