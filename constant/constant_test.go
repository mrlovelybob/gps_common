package constant

import "testing"

// TestEnumValues 锁定全部枚举值：这些值会落库、进 Kafka 载荷与路由 method，
// 重命名时数值必须逐字不变，用例用于防止合并常量包造成契约漂移。
func TestEnumValues(t *testing.T) {
	cases := []struct {
		name string
		got  int
		want int
	}{
		{"AlarmTypeSpeed", AlarmTypeSpeed, 1},
		{"AlarmTypeLowBattery", AlarmTypeLowBattery, 2},
		{"AlarmTypeVibrate", AlarmTypeVibrate, 3},
		{"AlarmTypeDismantle", AlarmTypeDismantle, 4},
		{"LocationTypeSatellite", LocationTypeSatellite, 1},
		{"LocationTypeWifi", LocationTypeWifi, 2},
		{"LocationTypeCell", LocationTypeCell, 3},
		{"LocationTypeFusion", LocationTypeFusion, 4},
		{"LocationTypeOther", LocationTypeOther, 5},
		{"AudioModeOff", AudioModeOff, 0},
		{"AudioModeContinuous", AudioModeContinuous, 1},
		{"AudioModeVoice", AudioModeVoice, 2},
		{"AudioModeManual", AudioModeManual, 3},
		{"DeviceStateInactive", DeviceStateInactive, 0},
		{"DeviceStateOnline", DeviceStateOnline, 1},
		{"DeviceStateRegister", DeviceStateRegister, 2},
		{"DeviceStateOffline", DeviceStateOffline, 3},
		{"DeviceStateStandby", DeviceStateStandby, 4},
		{"DeviceStateAuth", DeviceStateAuth, 99},
		{"HeartbeatTypeOnline", HeartbeatTypeOnline, 1},
		{"HeartbeatTypeStandby", HeartbeatTypeStandby, 2},
		{"ActivationExpiredDays", ActivationExpiredDays, 365},
		{"DeviceStatusOnline", DeviceStatusOnline, 1},
		{"DeviceStatusOffline", DeviceStatusOffline, 2},
		{"DeviceStatusStandby", DeviceStatusStandby, 3},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.name, c.got, c.want)
		}
	}
}

func TestStringConstants(t *testing.T) {
	cases := []struct {
		got  string
		want string
	}{
		{MethodGPS, "gps"},
		{MethodAlarm, "alarm"},
		{MethodCallApp, "call_app"},
		{MethodVoice, "voice"},
		{MethodHeartbeat, "heartbeat"},
		{MethodRegister, "register"},
		{MethodAuth, "auth"},
		{MethodOffline, "offline"},
		{MethodOfflineHeartbeat, "offline_heartbeat"},
		{StorageDriverMySQL, "mysql"},
		{StorageDriverRedis, "redis"},
		{StorageDriverClickHouse, "clickhouse"},
		{StorageDriverBoth, "both"},
		{StorageDriverLocal, "local"},
		{StorageDriverNone, "none"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("= %q, want %q", c.got, c.want)
		}
	}
}

func TestLocationTypeDesc(t *testing.T) {
	cases := map[int]string{
		LocationTypeSatellite: "GPS",
		LocationTypeWifi:      "WIFI定位",
		LocationTypeCell:      "基站定位",
		LocationTypeFusion:    "GPS+WIFI融合定位",
		LocationTypeOther:     "UNKNOWN",
		999:                   "UNKNOWN",
	}
	for locationType, want := range cases {
		if got := LocationTypeDesc(locationType); got != want {
			t.Errorf("LocationTypeDesc(%d) = %q, want %q", locationType, got, want)
		}
	}
}

func TestDeviceStateDesc(t *testing.T) {
	cases := map[int]string{
		DeviceStateOnline:   "在线",
		DeviceStateOffline:  "离线",
		DeviceStateStandby:  "待机",
		DeviceStateRegister: "注册",
		DeviceStateAuth:     "鉴权",
		DeviceStateInactive: "未知",
		999:                 "未知",
	}
	for state, want := range cases {
		if got := DeviceStateDesc(state); got != want {
			t.Errorf("DeviceStateDesc(%d) = %q, want %q", state, got, want)
		}
	}
}
