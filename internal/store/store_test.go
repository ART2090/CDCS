package store

import "testing"

func TestCIDRContainsIP(t *testing.T) {
	cases := []struct {
		cidr string
		ip   string
		want bool
	}{
		{"192.168.1.0/24", "192.168.1.1", true},
		{"192.168.1.0/24", "192.168.1.254", true},
		{"192.168.2.0/24", "192.168.2.5", true},
		{"10.0.0.0/24", "10.0.0.100", true},
		{"192.168.1.0/24", "192.168.2.1", false}, // 相邻网段
		{"10.0.1.0/24", "10.0.0.1", false},
		{"192.168.1.0/24", "10.0.0.5", false},
		{"127.0.0.1/32", "127.0.0.1", true},
		{"127.0.0.1/32", "127.0.0.2", false},
		// 裸 IP（无掩码）按精确匹配
		{"192.168.1.5", "192.168.1.5", true},
		{"192.168.1.5", "192.168.1.6", false},
		// 非法输入
		{"bad-cidr", "192.168.1.5", false},
		{"192.168.1.0/24", "not-an-ip", false},
	}
	for _, c := range cases {
		if got := CIDRContainsIP(c.cidr, c.ip); got != c.want {
			t.Errorf("CIDRContainsIP(%q, %q) = %v, want %v", c.cidr, c.ip, got, c.want)
		}
	}
}
