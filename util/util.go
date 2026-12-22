package util

import (
	"math"

	"github.com/spf13/cast"
)

// Keep6Decimals 保留浮点数小数点后 6 位（四舍五入）
func Keep6Decimals(val float64) float64 {
	return math.Round(val*1e6) / 1e6
}

// ParseStringToKeep6Decimals 将字符串解析为 float64 并保留 6 位小数，解析失败返回 0
func ParseStringToKeep6Decimals(val string) float64 {
	parsed, err := cast.ToFloat64E(val)
	if err != nil {
		return 0
	}
	return Keep6Decimals(parsed)
}
