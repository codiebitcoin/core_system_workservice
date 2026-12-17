package scheme

import (
	"testing"
	"time"
)

// TestRunGovernanceServiceBudget363 #363 预算分档是声明面能力：缺省 60m/120m、阈值与
// P75 推导窗全部可从 spec.runtime.runGovernance.service.budget 热读，env 仅兜底未声明字段。
func TestRunGovernanceServiceBudget363(t *testing.T) {
	d := RunGovernanceDefaults()
	if d.ServiceBudgetDefault != 60*time.Minute || d.ServiceBudgetLarge != 120*time.Minute ||
		d.ServiceBudgetLargeFiles != 8 || d.ServiceBudgetLargeMinutes != 60 || d.ServiceBudgetP75Window != 7*24*time.Hour {
		t.Fatalf("预算档缺省错误: %+v", d)
	}
	s := govScheme(t, `apiVersion: v1
kind: Scheme
metadata: {name: t, version: "1"}
spec:
  version: "1"
  kinds: [{kind: Scheme, storage: git}]
  runtime:
    runGovernance:
      service:
        budget: {default: 45m, large: 2h, largeFiles: 5, largeMinutes: 40, p75Window: 48h}
`)
	got := s.RunGovernance()
	if got.ServiceBudgetDefault != 45*time.Minute || got.ServiceBudgetLarge != 2*time.Hour ||
		got.ServiceBudgetLargeFiles != 5 || got.ServiceBudgetLargeMinutes != 40 || got.ServiceBudgetP75Window != 48*time.Hour {
		t.Fatalf("scheme 声明预算档未生效: %+v", got)
	}
	// 2026-12-17 用户令：env 形态作废——未声明段落纯缺省（#363 缺省 120m）。
	empty := govScheme(t, `apiVersion: v1
kind: Scheme
metadata: {name: t, version: "1"}
spec:
  version: "1"
  kinds: [{kind: Scheme, storage: git}]
  runtime: {}
`)
	if got3 := empty.RunGovernance().ServiceBudgetLarge; got3 != 120*time.Minute {
		t.Fatalf("未声明大件预算应落缺省 120m，得 %v", got3)
	}
	if got4 := empty.RunGovernance().ServiceBudgetDefault; got4 != 60*time.Minute {
		t.Fatalf("未声明缺省预算应 60m，得 %v", got4)
	}
}
