// singlegate461.go —— issue 波次串行门（#461，2026-12-10 用户裁定原话：「等这一波
// issue 全关闭了才到下一个 issue」）：
//
//	判定层硬闸（先于 #111 在途滤重）：
//	  ① 全局有在途 fix 子流程（fanout:* 非终态）→ 本批所有 fix 项 defer（单波门：
//	     上一波在途——串行纪律）；
//	  ② 无在途链 → 本批只放行**第一个** fix 项，其余 fix 项 defer（波内并发=
//	     runtime.ghIssueWatch.waveConcurrency，缺省 1=逐条串行）。
//	defer 理由固化「单波门」形态（plan 文档与审批 judge 可见可追溯）。defer 项不丢：
//	链终态后下一轮 judge 重判自然续上（既有重判语义）。
//
// 取值：Scheme.GhIssueWatchWaveConcurrency（scheme 直配单通路，R-ENG-24）；<=0=1。
package approvaldiff

import (
	"strings"
)

// singleWaveGate 判定（#461）：返回被收敛为 defer 的项数。
// allInFlight=全局存在在途 fix 子流程（真值时整个批次 fix 全 defer）；allowed=波内并发额度。
func singleWaveGate(items []planItem, allInFlight bool, allowed int) int {
	if allowed < 1 {
		allowed = 1
	}
	n := 0
	if allInFlight {
		for i := range items {
			if items[i].Action == "fix" {
				items[i].Action = "defer"
				items[i].Reason = "单波门：上一波修复子流程仍在途——串行纪律（全关闭才开下一波，#461）"
				n++
			}
		}
		return n
	}
	for i := range items {
		if items[i].Action != "fix" {
			continue
		}
		if allowed > 0 {
			allowed--
			continue
		}
		items[i].Action = "defer"
		items[i].Reason = "单波门：波内并发额度已用满（waveConcurrency）——本项排队，链终态后下一轮重判（#461）"
		n++
	}
	return n
}

// anyInFlightFixChain 全局是否存在在途 fix 子流程（fanout:* 非终态——修复波在途的唯一判据）。
// selfRun=#544 本波父 run 序号：judging 的波次 run 自身不计在途（manual 直触发把
// Repository/<repo>#<n> 挂在父 run involved 上、involved 恰好落 issue 锚——不排除=judge
// 把自己当在途链，本波主题恒 defer 的自指死锁，run 2175→2176 实证）。
func anyInFlightFixChain(runs ChildRunReader, selfRun int64) bool {
	if !runsReadable(runs) {
		return false
	}
	for _, c := range runsBoundedOrEmpty(runs).Runs {
		if !inFlightStatus(c.Status) {
			continue
		}
		if selfRun > 0 && c.Run == selfRun {
			continue
		}
		if strings.HasPrefix(c.DedupKey, "fanout:") || c.ParentRun > 0 {
			return true
		}
	}
	return false
}

// guardSingleWave461 装配面入口：allowed=scheme 直配波内并发（Runner.WaveConcurrency，
// 装配期 scheme.GhIssueWatchWaveConcurrency 注入一次）→ 扫在途链 → 机械收敛。
// selfRun=#544 本波父 run（>0 生效；0=旧口径零翻转）。
func guardSingleWave461(items []planItem, runs ChildRunReader, allowed int, selfRun int64) int {
	return singleWaveGate(items, anyInFlightFixChain(runs, selfRun), allowed)
}
