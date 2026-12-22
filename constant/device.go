package constant

// 设备音频模式。
const (
	AudioModeOff        = iota // 关闭
	AudioModeContinuous        // 持续
	AudioModeVoice             // 声控
	AudioModeManual            // 手动
)

// 设备上报状态（对应 device_state 字段）。
const (
	DeviceStateInactive = 0  // 未激活
	DeviceStateOnline   = 1  // 在线
	DeviceStateRegister = 2  // 注册
	DeviceStateOffline  = 3  // 离线
	DeviceStateStandby  = 4  // 待机（离线心跳）
	DeviceStateAuth     = 99 // 鉴权
)

// 心跳模式。
const (
	HeartbeatTypeOnline  = 1 // 在线模式
	HeartbeatTypeStandby = 2 // 待机模式
)

// ActivationExpiredDays 激活过期天数。
const ActivationExpiredDays = 365

// 业务设备状态（对应 state 字段的值）。
const (
	DeviceStatusOnline  = 1 // 在线 -> heartbeat
	DeviceStatusOffline = 2 // 离线 -> offline
	DeviceStatusStandby = 3 // 待机 -> offline_heartbeat
)

// DeviceStateDesc 返回设备上报状态的展示描述；未知状态返回 "未知"。
func DeviceStateDesc(state int) string {
	switch state {
	case DeviceStateOnline:
		return "在线"
	case DeviceStateOffline:
		return "离线"
	case DeviceStateStandby:
		return "待机"
	case DeviceStateRegister:
		return "注册"
	case DeviceStateAuth:
		return "鉴权"
	default:
		return "未知"
	}
}
