package middleware

import "testing"

func TestIsLoopback(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "::1"} {
		if !IsLoopback(ip) {
			t.Errorf("%s 应判定为回环（豁免白名单）", ip)
		}
	}
	for _, ip := range []string{"127.0.0.2", "127.0.0.3", "192.168.1.1", "10.0.0.5", ""} {
		if IsLoopback(ip) {
			t.Errorf("%s 不应判定为豁免回环", ip)
		}
	}
}

func TestIPAllowedForAuthPages(t *testing.T) {
	// 回环地址不走数据库，始终放行（防锁死保险）
	for _, ip := range []string{"127.0.0.1", "::1"} {
		if !IPAllowedForAuthPages(ip) {
			t.Errorf("%s 应被允许访问登录/注册页（回环豁免）", ip)
		}
	}
}
