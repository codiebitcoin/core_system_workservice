package workflow

import "testing"

// judgeOnlyRunFixture proposal judge-run-visibility 的达标样本：事件父运行从 Analyzing
// 经 observe-only 直达 Reporting 并正常收敛，只有 judge 产物、未派发子任务。
func judgeOnlyRunFixture() RunRecord {
	return RunRecord{
		Run: 7, Workflow: "core-system-developer-loop", Phase: string(Reporting), Status: RunConverged,
		History: []HistoryRow{
			{From: string(Idle), To: string(Analyzing), On: EdgeAdvance},
			{From: string(Analyzing), To: string(Analyzing), On: "observe-only", Note: "采样未命中需要处置的影响规则"},
			{From: string(Analyzing), To: string(Reporting), On: "observe-only"},
			{From: string(Reporting), To: string(Reporting), On: "converged"},
		},
		NodeArtifacts: []NodeArtifact{{Node: "judge", Kind: "SessionLog", Role: "decision", Name: "decision-run7"}},
		NodeVerdicts:  []NodeVerdict{{Node: "judge", Word: "ignore"}},
	}
}

func TestIsJudgeOnlyRun(t *testing.T) {
	t.Run("达标样本=仅判定", func(t *testing.T) {
		if !IsJudgeOnlyRun(judgeOnlyRunFixture()) {
			t.Fatalf("达标样本应判仅判定")
		}
	})
	t.Run("close 形态直迁=仅判定", func(t *testing.T) {
		rec := judgeOnlyRunFixture()
		rec.History[2].On = "close"
		if !IsJudgeOnlyRun(rec) {
			t.Fatalf("close 形态应判仅判定")
		}
	})
	t.Run("直迁边词缺席但节点判定结论命中=仅判定", func(t *testing.T) {
		rec := judgeOnlyRunFixture()
		rec.History[2].On = EdgeAdvance
		rec.NodeVerdicts = []NodeVerdict{{Node: "judge", Word: "ignore"}}
		if !IsJudgeOnlyRun(rec) {
			t.Fatalf("节点判定结论兜底证据应判仅判定")
		}
	})
	t.Run("在途/失败/挂起=保留", func(t *testing.T) {
		for _, st := range []string{RunTriggered, RunRunning, RunSuspended, "failed"} {
			rec := judgeOnlyRunFixture()
			rec.Status = st
			if IsJudgeOnlyRun(rec) {
				t.Fatalf("status=%s 应保留不收起", st)
			}
		}
	})
	t.Run("子 run/重放=保留", func(t *testing.T) {
		rec := judgeOnlyRunFixture()
		rec.ParentRun = 3
		if IsJudgeOnlyRun(rec) {
			t.Fatalf("子 run 应保留")
		}
		rec = judgeOnlyRunFixture()
		rec.ReplayOf = 5
		if IsJudgeOnlyRun(rec) {
			t.Fatalf("重放 run 应保留")
		}
	})
	t.Run("已派子任务=保留", func(t *testing.T) {
		rec := judgeOnlyRunFixture()
		rec.SubRuns = []SubRunRef{{Run: 8, Status: "spawned"}}
		if IsJudgeOnlyRun(rec) {
			t.Fatalf("有子任务应保留")
		}
		rec = judgeOnlyRunFixture()
		rec.FanoutPlan = "plan-doc"
		if IsJudgeOnlyRun(rec) {
			t.Fatalf("有 fanout 计划应保留")
		}
	})
	t.Run("history 派发留痕=保留", func(t *testing.T) {
		rec := judgeOnlyRunFixture()
		rec.History = append(rec.History, HistoryRow{From: string(Analyzing), To: string(Analyzing), On: EdgeFanoutSpawn})
		if IsJudgeOnlyRun(rec) {
			t.Fatalf("fanout-spawn 留痕应保留")
		}
	})
	t.Run("进入执行域相位=保留", func(t *testing.T) {
		rec := judgeOnlyRunFixture()
		rec.History = []HistoryRow{
			{From: string(Idle), To: string(Analyzing), On: EdgeAdvance},
			{From: string(Analyzing), To: string(AwaitingApproval), On: "worth_fixing"},
			{From: string(AwaitingApproval), To: string(Reporting), On: EdgeAdvance},
		}
		if IsJudgeOnlyRun(rec) {
			t.Fatalf("经 AwaitingApproval 的运行应保留")
		}
	})
	t.Run("非 judge 产物=保留", func(t *testing.T) {
		rec := judgeOnlyRunFixture()
		rec.NodeArtifacts = append(rec.NodeArtifacts, NodeArtifact{Kind: "WorkflowPlan", Role: "plan", Name: "plan-run7"})
		if IsJudgeOnlyRun(rec) {
			t.Fatalf("执行面产物应保留")
		}
	})
	t.Run("人工介入/会话写入=保留", func(t *testing.T) {
		rec := judgeOnlyRunFixture()
		rec.Interventions = []HumanIntervention{{Kind: "approval"}}
		if IsJudgeOnlyRun(rec) {
			t.Fatalf("人工介入应保留")
		}
		rec = judgeOnlyRunFixture()
		rec.RawSessions = []RawSessionRef{{Node: "dev"}}
		if IsJudgeOnlyRun(rec) {
			t.Fatalf("会话写入应保留")
		}
	})
	t.Run("无直达轨迹/无判决证据=保留", func(t *testing.T) {
		rec := judgeOnlyRunFixture()
		rec.History = []HistoryRow{{From: string(Reporting), To: string(Reporting), On: "converged"}}
		if IsJudgeOnlyRun(rec) {
			t.Fatalf("无 Analyzing→Reporting 直达应保留")
		}
		rec = judgeOnlyRunFixture()
		rec.History[2].On = EdgeAdvance
		rec.NodeVerdicts = nil
		if IsJudgeOnlyRun(rec) {
			t.Fatalf("无判决形态证据应保留")
		}
	})
}
