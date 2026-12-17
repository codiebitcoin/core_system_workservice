// notifyfaces_test.go —— runtime.notify / faces 覆盖面（#270 B3+B5）。
package scheme

import (
	"testing"
	"time"
)

func TestNotifyOverSchemeAndEnv(t *testing.T) {
	t.Setenv("CORE_SYSTEM_NOTIFY_PUSH_EVENTS", "Escalate")
	t.Setenv("CORE_SYSTEM_WAKE_COOLDOWN", "2m")
	t.Setenv("CORE_SYSTEM_WAKE_TYPES", "LoopRequested")
	s := govScheme(t, `apiVersion: v1
kind: Scheme
metadata: {name: t, version: "1"}
spec:
  version: "1"
  kinds: [{kind: Scheme, storage: git}]
  runtime:
    notify:
      dedupWindow: 5m
      minLevel: warn
      pushEvents: "ApprovalNeeded,Escalate"
      wake: {cooldown: 90s, types: "LoopRequested"}
`)
	got := s.NotifyOver(NotifyConfig{DedupWindow: 10 * time.Minute, MinLevel: "", WakeCooldown: time.Minute})
	if got.DedupWindow != 5*time.Minute || got.MinLevel != "warn" {
		t.Errorf("声明覆盖不符：%+v", got)
	}
	// scheme 声明在册=env 不覆盖。
	if got.PushEvents != "ApprovalNeeded,Escalate" || got.WakeCooldown != 90*time.Second || got.WakeTypes != "LoopRequested" {
		t.Errorf("env 越权覆盖声明：%+v", got)
	}
}

func TestNotifyOverNilSchemePureBaseline(t *testing.T) {
	// 2026-12-17 用户令「没有 env 不读 env」：nil scheme=flag 基线原样（env 词形作废）。
	var s *Scheme
	got := s.NotifyOver(NotifyConfig{DedupWindow: 10 * time.Minute})
	if got.PushEvents != "" {
		t.Errorf("env 词形应作废（PushEvents 应落基线空）：%+v", got)
	}
	if got.DedupWindow != 10*time.Minute {
		t.Errorf("flag 基线被错误覆盖：%+v", got)
	}
}

func TestFacesOverSchemeAndEnv(t *testing.T) {
	s := govScheme(t, `apiVersion: v1
kind: Scheme
metadata: {name: t, version: "1"}
spec:
  version: "1"
  kinds: [{kind: Scheme, storage: git}]
  runtime:
    metrics: {source: true, window: 1m}
    ghIssueWatch: {watchSource: true, perPage: 100}
    outbound: {timeout: 90s}
    pageAudit: {evidenceDir: /var/evidence}
    connectops: {run: "off"}
`)
	got := s.FacesOver(FacesConfig{
		MetricsWindow: 30 * time.Second, OutboundTimeout: 60 * time.Second,
		ConnectOpsRun: "on",
	})
	if !got.MetricsSource || got.MetricsWindow != time.Minute {
		t.Errorf("metrics 投影不符：%+v", got)
	}
	if !got.WatchSource || got.IssueScanPerPage != 100 {
		t.Errorf("ghIssueWatch 投影不符：%+v", got)
	}
	if got.OutboundTimeout != 90*time.Second {
		t.Errorf("outbound 投影不符：%+v", got)
	}
	// scheme 声明在册逐字段覆盖（pageAudit/connectops 均声明——env 词形已作废）。
	if got.PageAuditDir != "/var/evidence" {
		t.Errorf("pageAudit.evidenceDir 声明未生效：%q", got.PageAuditDir)
	}
	if got.ConnectOpsRun != "off" {
		t.Errorf("connectops.run 声明未生效：%q", got.ConnectOpsRun)
	}
}

func TestFacesOverNilSchemePureBaseline(t *testing.T) {
	// 2026-12-17 用户令：nil scheme=基线原样（connectops/nodeExecute env 词形作废）。
	var s *Scheme
	got := s.FacesOver(FacesConfig{})
	if got.ConnectOpsRun != "" || got.NodeExecuteRun != "" {
		t.Errorf("env 词形应作废（应落基线空）：%+v", got)
	}
}
