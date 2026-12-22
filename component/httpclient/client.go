// Package httpclient 提供 resty HTTP 客户端的初始化。
package httpclient

import (
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/mrlovelybob/gps-common/component/config"
)

// New 按配置构造带超时与重试策略的 HTTP 客户端。
func New(cfg config.HTTPConfig) *resty.Client {
	c := resty.New()
	if cfg.TimeoutSeconds > 0 {
		c.SetTimeout(time.Duration(cfg.TimeoutSeconds) * time.Second)
	}
	if cfg.RetryCount > 0 {
		c.SetRetryCount(cfg.RetryCount)
	}
	if cfg.RetryWaitMinMs > 0 {
		c.SetRetryWaitTime(time.Duration(cfg.RetryWaitMinMs) * time.Millisecond)
	}
	if cfg.RetryWaitMaxMs > 0 {
		c.SetRetryMaxWaitTime(time.Duration(cfg.RetryWaitMaxMs) * time.Millisecond)
	}
	return c
}

// NewLBS 构造 LBS 专用客户端：沿用超时配置但关闭自动重试。
//
// LBS 采用「失败/超时立即降级下一个服务商」策略，单次请求重试只会放大延迟、
// 挤占超时预算并让降级链失去意义，因此这里强制 RetryCount=0。
func NewLBS(cfg config.HTTPConfig) *resty.Client {
	c := New(cfg)
	c.SetRetryCount(0)
	return c
}
