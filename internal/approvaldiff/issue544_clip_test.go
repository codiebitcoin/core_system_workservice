package approvaldiff

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// issue544_clip_test.go —— clip 字节截断 UTF-8 破损回归（run 2117 实证：子流程 note 含
// 中文经 clip(note,160) 字节中段截断 → invalid trailing UTF-8 octet → merge 写入被
// repository yaml 闸拒绝 → 父 run 永卡 Reporting，#461 单波门全批 defer）。
func TestClipRuneSafeTruncation(t *testing.T) {
	s := strings.Repeat("审", 100) // 每个「审」3 字节，160 字节切在第 53 个字符中间
	got := clip(s, 160)
	if !utf8.ValidString(got) {
		t.Fatalf("clip 产出非法 UTF-8（%d 字节，ValidString=false）", len(got))
	}
	if !strings.HasSuffix(got, "…（截断）") {
		t.Fatalf("clip 截断标记缺席: %q", got[len(got)-20:])
	}
	// 非 ASCII 边界：正好 160 字节处是字符起点时不丢字符。
	s2 := strings.Repeat("ab", 40) + strings.Repeat("审", 27) // 80 + 81 = 161 字节
	got2 := clip(s2, 160)
	if !utf8.ValidString(got2) || strings.HasSuffix(got2, "审") && len(got2) > 160 {
		t.Fatalf("clip 边界形态异常: valid=%v len=%d", utf8.ValidString(got2), len(got2))
	}
	// 短输入原样返回。
	if got3 := clip("short", 160); got3 != "short" {
		t.Fatalf("clip 短输入应原样: %q", got3)
	}
}
