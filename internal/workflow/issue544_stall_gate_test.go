package workflow

import (
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

// issue544_stall_gate_test.go —— #544 两收口回归：
// ① agent-cli 形态不进停滞兜底闸（分型闸在册——advance.go 超时闸收口；兜底闸把正常在跑的
//    长 Codex 会话父 join 收尸，run 2287 实证：子链 dev 15m+verify 37m InSync 收敛前父被 30m stall 杀）；
// ② 停滞阈值走 scheme runGovernance.stall.timeout 热读（RunOptions 显式值 > scheme > 缺省 30m）。
func TestStallGateExcludesAgentCLI(t *testing.T) {
	run := RunRecord{Run: 1, Status: RunSuspended, Phase: string(Executing), SuspendWhy: SuspendAgentCLI}
	if suspendedStallGateApplies(&run) {
		t.Fatal("agent-cli 挂起应不进停滞兜底闸（分型闸在册）")
	}
	run.SuspendWhy = SuspendFanout
	if !suspendedStallGateApplies(&run) {
		t.Fatal("fanout join 挂起应进停滞兜底闸（无主形态）")
	}
	run.SuspendWhy = SuspendInner
	if !suspendedStallGateApplies(&run) {
		t.Fatal("inner 挂起应进停滞兜底闸")
	}
}

func TestStallTimeoutSchemeDeclaration(t *testing.T) {
	sch, err := scheme.Load([]byte(`apiVersion: core/v1
kind: Scheme
metadata: {name: t}
spec:
  version: t
  kinds: [{kind: Scheme, builtin: true, storage: core/scheme.yaml}]
  runtime:
    runGovernance:
      stall: {timeout: 2h}
`))
	if err != nil {
		t.Fatalf("scheme: %v", err)
	}
	r := NewRunLog(&RunOptions{Scheme: sch})
	if d := r.suspendedStallTimeoutOf(); d != 2*time.Hour {
		t.Fatalf("stall.timeout 声明应生效 2h，得到 %v", d)
	}
	// 显式 RunOptions 值优先于 scheme。
	r2 := NewRunLog(&RunOptions{Scheme: sch, SuspendedStallTimeout: 45 * time.Minute})
	if d := r2.suspendedStallTimeoutOf(); d != 45*time.Minute {
		t.Fatalf("RunOptions 显式值应优先，得到 %v", d)
	}
	// nil scheme=缺省 30m。
	r3 := NewRunLog(nil)
	if d := r3.suspendedStallTimeoutOf(); d != DefaultSuspendedStallTimeout {
		t.Fatalf("缺省应 30m，得到 %v", d)
	}
}
