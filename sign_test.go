package main

import "testing"

// 已知向量:用 HMAC-SHA256(key=secret, msg="毫秒时间戳\nsecret")后 base64
// 独立算出,与实现交叉验证(而不是只测两次调用结果相同)。
func TestSignDingKnownVector(t *testing.T) {
	cases := []struct {
		secret string
		ts     int64
		want   string
	}{
		{"SECtest", 1700000000000, "aZLLrriXgn05YbwaGR7knYsLeJADjr9NwLaNNKpxh4g="},
		{"", 0, "Q9tEPDPpqPnAbOT2fNJuW8fHBSbcKNHJA/iXNesb6iA="},
		{"abc", 1, "GA/94TCpSxNuSZWz0MPUSYGV67zebAfVmG3RvmrlYfg="},
	}
	for _, c := range cases {
		if got := signDing(c.secret, c.ts); got != c.want {
			t.Errorf("signDing(%q, %d) = %q, want %q", c.secret, c.ts, got, c.want)
		}
	}
	// 密钥不同结果也不同
	if a, b := signDing("SECtest", 1700000000000), signDing("SECother", 1700000000000); a == b {
		t.Error("signDing should change with secret")
	}
}
