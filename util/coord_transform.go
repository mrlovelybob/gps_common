package util

import "math"

// 坐标系说明：
//   WGS84：地球坐标系，国际通用，GPS 设备原始输出。
//   GCJ02：火星坐标系，WGS84 经国测局加密后的坐标系，高德、腾讯、Google 中国在用。
//   BD09： 百度坐标系，GCJ02 经百度二次加密后的坐标系。

const (
	// xPi BD09 与 GCJ02 互转时使用的角度补偿系数。
	xPi = math.Pi * 3000.0 / 180.0
	// ee 克拉索夫斯基椭球偏心率平方。
	ee = 0.00669342162296594323
	// earthAxis 克拉索夫斯基椭球长半轴，单位：米。
	earthAxis = 6378245.0

	// BD09 与 GCJ02 互转时的固定经纬度偏移量。
	bd09LonOffset = 0.0065
	bd09LatOffset = 0.0060
	// BD09 加密在极坐标半径与角度上的扰动系数。
	bd09RadiusCoef = 0.00002
	bd09AngleCoef  = 0.000003
)

// BD09toGCJ02 百度坐标系->火星坐标系
func BD09toGCJ02(lon, lat float64) (float64, float64) {
	x := lon - bd09LonOffset
	y := lat - bd09LatOffset

	radius := math.Sqrt(x*x+y*y) - bd09RadiusCoef*math.Sin(y*xPi)
	theta := math.Atan2(y, x) - bd09AngleCoef*math.Cos(x*xPi)

	return radius * math.Cos(theta), radius * math.Sin(theta)
}

// GCJ02toBD09 火星坐标系->百度坐标系
func GCJ02toBD09(lon, lat float64) (float64, float64) {
	radius := math.Sqrt(lon*lon+lat*lat) + bd09RadiusCoef*math.Sin(lat*xPi)
	theta := math.Atan2(lat, lon) + bd09AngleCoef*math.Cos(lon*xPi)

	return radius*math.Cos(theta) + bd09LonOffset, radius*math.Sin(theta) + bd09LatOffset
}

// WGS84toGCJ02 WGS84坐标系->火星坐标系
func WGS84toGCJ02(lon, lat float64) (float64, float64) {
	if isOutOfChina(lon, lat) {
		return lon, lat
	}

	return wgs84ToGcj02(lon, lat)
}

// GCJ02toWGS84 火星坐标系->WGS84坐标系
func GCJ02toWGS84(lon, lat float64) (float64, float64) {
	if isOutOfChina(lon, lat) {
		return lon, lat
	}

	mgLon, mgLat := wgs84ToGcj02(lon, lat)

	// 偏移量近似可逆：以加密结果与原坐标的偏移反推原始坐标。
	return lon*2 - mgLon, lat*2 - mgLat
}

// BD09toWGS84 百度坐标系->WGS84坐标系
func BD09toWGS84(lon, lat float64) (float64, float64) {
	lon, lat = BD09toGCJ02(lon, lat)
	return GCJ02toWGS84(lon, lat)
}

// WGS84toBD09 WGS84坐标系->百度坐标系
func WGS84toBD09(lon, lat float64) (float64, float64) {
	lon, lat = WGS84toGCJ02(lon, lat)
	return GCJ02toBD09(lon, lat)
}

// wgs84ToGcj02 计算 WGS84 坐标对应的 GCJ02 加密坐标。
// GCJ02toWGS84 复用同一结果做反向近似。
func wgs84ToGcj02(lon, lat float64) (float64, float64) {
	// 偏移量与相对基准点(105°E, 35°N)的经纬度差值相关。
	dLat, dLon := latLonOffset(lon-105.0, lat-35.0)

	radLat := lat / 180.0 * math.Pi
	sinLat := math.Sin(radLat)
	// 曲率因子 1 - e²·sin²φ 及其平方根，用于把偏移量从米换算成经纬度。
	curvature := 1 - ee*sinLat*sinLat
	sqrtCurvature := math.Sqrt(curvature)

	dLat = (dLat * 180.0) / ((earthAxis * (1 - ee)) / (curvature * sqrtCurvature) * math.Pi)
	dLon = (dLon * 180.0) / (earthAxis / sqrtCurvature * math.Cos(radLat) * math.Pi)

	return lon + dLon, lat + dLat
}

// latLonOffset 计算 GCJ02 加密的偏移量，入参为相对基准点(105°E, 35°N)的经纬度差值。
// 返回纬度偏移 dLat、经度偏移 dLon，单位：度。
func latLonOffset(x, y float64) (dLat, dLon float64) {
	xy := x * y
	absX := math.Sqrt(math.Abs(x))
	lonPi, latPi := x*math.Pi, y*math.Pi

	d := 20.0*math.Sin(6.0*lonPi) + 20.0*math.Sin(2.0*lonPi)
	dLat, dLon = d, d

	dLat += 20.0*math.Sin(latPi) + 40.0*math.Sin(latPi/3.0)
	dLon += 20.0*math.Sin(lonPi) + 40.0*math.Sin(lonPi/3.0)
	dLat += 160.0*math.Sin(latPi/12.0) + 320.0*math.Sin(latPi/30.0)
	dLon += 150.0*math.Sin(lonPi/12.0) + 300.0*math.Sin(lonPi/30.0)

	dLat *= 2.0 / 3.0
	dLon *= 2.0 / 3.0
	dLat += -100.0 + 2.0*x + 3.0*y + 0.2*y*y + 0.1*xy + 0.2*absX
	dLon += 300.0 + x + 2.0*y + 0.1*x*x + 0.1*xy + 0.1*absX

	return dLat, dLon
}

// isOutOfChina 判断坐标是否落在中国大陆范围之外。
func isOutOfChina(lon, lat float64) bool {
	return !(lon > 72.004 && lon < 135.05 && lat > 3.86 && lat < 53.55)
}
