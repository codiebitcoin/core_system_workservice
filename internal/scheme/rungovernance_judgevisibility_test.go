package scheme

import (
	"testing"
	"time"
)

// TestJudgeOnlyVisibility proposal judge-run-visibility：spec.runtime.runGovernance.
// judgeOnlyVisibility 形态解析与收起语义单点（JudgeOnlyCollapse）。
func TestJudgeOnlyVisibility(t *testing.T) {
	mk := func(rt map[string]any) *Scheme {
		s := &Scheme{}
		s.Spec.Runtime = rt
		return s
	}
	t.Run("未配置=默认收起", func(t *testing.T) {
		c := mk(nil).RunGovernance()
		if !c.JudgeOnlyCollapse() || c.JudgeOnlyVisibility != "" {
			t.Fatalf("未配置应收起：collapse=%v vis=%q", c.JudgeOnlyCollapse(), c.JudgeOnlyVisibility)
		}
	})
	t.Run("default-hidden=收起", func(t *testing.T) {
		c := mk(map[string]any{"runGovernance": map[string]any{"judgeOnlyVisibility": "default-hidden"}}).RunGovernance()
		if !c.JudgeOnlyCollapse() || c.JudgeOnlyVisibility != "default-hidden" {
			t.Fatalf("default-hidden 应收起：collapse=%v vis=%q", c.JudgeOnlyCollapse(), c.JudgeOnlyVisibility)
		}
	})
	t.Run("default-visible=完整列表", func(t *testing.T) {
		c := mk(map[string]any{"runGovernance": map[string]any{"judgeOnlyVisibility": "default-visible"}}).RunGovernance()
		if c.JudgeOnlyCollapse() {
			t.Fatalf("default-visible 不应收起")
		}
	})
	t.Run("残缺形态=fail-open 保留记录", func(t *testing.T) {
		c := mk(map[string]any{"runGovernance": map[string]any{"judgeOnlyVisibility": "banana"}}).RunGovernance()
		if c.JudgeOnlyCollapse() {
			t.Fatalf("残缺形态应 fail-open 不收起")
		}
		if c.JudgeOnlyVisibility != "banana" {
			t.Fatalf("声明原词应原样随行（读面判语义）：vis=%q", c.JudgeOnlyVisibility)
		}
	})
	t.Run("非字符串残形=fail-open 保留记录", func(t *testing.T) {
		c := mk(map[string]any{"runGovernance": map[string]any{"judgeOnlyVisibility": 42}}).RunGovernance()
		if c.JudgeOnlyCollapse() || c.JudgeOnlyVisibility != "invalid" {
			t.Fatalf("非字符串应 fail-open：collapse=%v vis=%q", c.JudgeOnlyCollapse(), c.JudgeOnlyVisibility)
		}
	})
	t.Run("零翻转：与既有 runGovernance 段同段共存互不牵连", func(t *testing.T) {
		c := mk(map[string]any{"runGovernance": map[string]any{
			"judgeOnlyVisibility": "default-visible",
			"sweep":               map[string]any{"apply": true, "archiveDays": 3, "stuckTTL": "2h"},
		}}).RunGovernance()
		if c.JudgeOnlyCollapse() || !c.SweepApply || c.SweepArchiveDays != 3 || c.SweepStuckTTL != 2*time.Hour {
			t.Fatalf("同段共存应互不牵连：%+v", c)
		}
	})
	t.Run("nil scheme=env 兜底缺省照旧（本字段无 env 形态）", func(t *testing.T) {
		var s *Scheme
		c := s.RunGovernance()
		if !c.JudgeOnlyCollapse() {
			t.Fatalf("nil scheme 应收起缺省")
		}
	})
}
