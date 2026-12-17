// judgevisibility.go —— 仅判定 run 证据判定（proposal judge-run-visibility）。
//
// 用户裁定（2026-12-17 提案批准）：按 Judge 的实际执行结果控制 Run 列表默认可见性——
// 同一种 Event 可能触发开发、运维或仅观察（observe-only / close），仅判定的事件父运行
// 在工作流运行列表与工作流详情运行列表中默认收起（judgeOnlyVisibility=default-hidden
// 或未配置）；管理员声明 default-visible 恢复完整列表。
//
// 证据口径（全部满足才判 true——证据不全时保留记录，不猜）：
//
//	① 事件父运行：ParentRun==0（子 run 始终保留）∧ ReplayOf==0（重放始终保留）；
//	② 正常收敛：status=converged ∧ phase=Reporting（失败/挂起/在途/等待审批一律保留）；
//	③ 迁移轨迹：history 里存在 Analyzing→Reporting 的直迁行，且全程未进入
//	   AwaitingApproval/Planning/Executing/Verifying/Deploying（从 Analyzing 直达 Reporting）；
//	④ 判决证据：直迁边词或节点判定结论命中仅观察形态（observe-only/close/ignore）——
//	   纯 advance 走完序列而无任何判决留痕的 run 不判（证据不全=保留）；
//	⑤ 只派判决：SubRuns 空 ∧ FanoutPlan 空 ∧ history 无 fanout-spawn/plan-spawn/inner
//	   派发行 ∧ 无人工介入（Interventions 空）∧ 无开发者会话写入（RawSessions 空）；
//	   NodeArtifacts 只允许 decision/verdict 角色行（judge 产物），出现 plan/summary/
//	   acceptance/raw-session/DocumentDiff 等执行面产物即不判。
package workflow

// judgeOnlyEdges 仅观察判决的迁移边词/判形态（observe-only=内运维 judge 决议词、
// close=关单形态、ignore=issue 三分判定结论——judge 判「不动手」的三种在册形态）。
var judgeOnlyEdges = map[string]bool{
	"observe-only": true,
	"close":        true,
	"ignore":       true,
}

// judgeOnlyExecPhases 执行域相位集合——轨迹一旦触及即非仅判定（进入执行阶段始终保留）。
var judgeOnlyExecPhases = map[string]bool{
	string(AwaitingApproval): true,
	string(Planning):         true,
	string(Executing):        true,
	string(Verifying):        true,
	string(Deploying):        true,
}

// IsJudgeOnlyRun 该 run 是否「仅判定」（见文件头证据口径五条）。零值/在途 run 恒 false——
// 本判定只对已收敛的终态投影有意义，读面（runs 列表投影）按行现算不入库。
func IsJudgeOnlyRun(rec RunRecord) bool {
	// ① 事件父运行 + ② 正常收敛
	if rec.ParentRun != 0 || rec.ReplayOf != 0 {
		return false
	}
	if rec.Status != RunConverged || rec.Phase != string(Reporting) {
		return false
	}
	// ⑤ 派发/介入/会话面（先查便宜的）
	if len(rec.SubRuns) > 0 || rec.FanoutPlan != "" {
		return false
	}
	if len(rec.Interventions) > 0 || len(rec.RawSessions) > 0 {
		return false
	}
	for _, a := range rec.NodeArtifacts {
		if a.Role != "decision" && a.Role != "verdict" {
			return false // 出现任何执行面产物=不止判定
		}
	}
	// ③+④ 迁移轨迹与判决证据
	direct, judged := false, false
	for _, h := range rec.History {
		if judgeOnlyExecPhases[h.From] || judgeOnlyExecPhases[h.To] {
			return false // 进入执行域相位=始终保留
		}
		switch {
		case h.On == EdgeFanoutSpawn, h.On == EdgePlanSpawn:
			return false // 派发留痕=始终保留
		case h.From == string(Analyzing) && h.To == string(Reporting):
			direct = true
			if judgeOnlyEdges[h.On] {
				judged = true
			}
		}
	}
	if !direct {
		return false // 无 Analyzing→Reporting 直达轨迹=证据不全，保留记录
	}
	// ④' 判决证据：直迁边词优先；直迁行边词缺席时节点判定结论兜底（两处皆无=不判）
	if !judged {
		for _, nv := range rec.NodeVerdicts {
			if judgeOnlyEdges[nv.Word] {
				judged = true
				break
			}
		}
		if !judged {
			return false
		}
	}
	return true
}
