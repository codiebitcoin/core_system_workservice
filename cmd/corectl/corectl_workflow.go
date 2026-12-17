// corectl_workflow.go —— workflow-cli 子命令组（2026-12-17 用户令）：
//
//	「提供 workflow-cli 或者命令。可以让这个 agent 获得自身 workflow 上游的其他 workflow
//	 run 信息和 workflow 本身信息。」
//
// 用法（会话内 agent 直接跑——cored API 同源读面，零新写路径）：
//
//	corectl workflow info  [-wf <name>]                     # workflow 本身信息（定义/相位/执行面/生效态）
//	corectl workflow run   -run <N>                         # 单条 run 全记录（相位/预算/发现/子链）
//	corectl workflow upstream -run <N>                      # 沿 parentRun 逐级上溯本 run 的上游链
//	                                                        #   （fanout 父 run→…→gh-issue-trigger 批父），
//	                                                        #   每级打印 run/相位/involved/状态——会话由此知道
//	                                                        #   自己在为哪条 issue/计划项打工、上游兄弟链进展。
//	corectl workflow self                                   # 从 env（CORED_RUN/CORED_WORKFLOW，派发侧注入）
//	                                                        #   解析自身 run/workflow，等价 info+run+upstream 一把出。
//
// 读面端点：GET /v1/workflows/runs?run=N（瘦投影+预算/发现）与 GET /v1/workflows（face 缓存投影）——
// 与控制台同源（R-UX-8 命令行与桌面同源）。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
		"os"
	"strings"
)

// workflowRun 瘦投影（与控制台 wfApiRows 同源字段子集——cli 只读所需词形）。
type workflowRun struct {
	Run       int64           `json:"run"`
	Workflow  string          `json:"workflow"`
	Status    string          `json:"status"`
	Phase     string          `json:"phase"`
	Involved  string          `json:"involved"`
	ParentRun int64           `json:"parentRun"`
	StartedAt string          `json:"startedAt"`
	SubRuns   json.RawMessage `json:"subRuns"`
}

// fetchRun 拉 单条 run（?run=N 瘦投影——404/缺席=ok=false）。
func (a *app) fetchRun(runNo int64) (workflowRun, bool, error) {
	var out struct {
		Runs []workflowRun `json:"runs"`
	}
	path := fmt.Sprintf("/v1/workflows/runs?run=%d", runNo)
	if err := a.fetchJSON(path, &out); err != nil {
		return workflowRun{}, false, err
	}
	if len(out.Runs) == 0 {
		return workflowRun{}, false, nil
	}
	return out.Runs[0], true, nil
}

// fetchJSON 复用既有 getJSON（query 形态）；404/空=ok=false 由调用方判。
func (a *app) fetchJSON(path string, out any) error {
	return a.getJSON(path, nil, out)
}

// cmdWorkflow workflow 子命令组入口。
func (a *app) cmdWorkflow(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(a.err, "用法：corectl workflow <info|run|upstream|self> [flags]")
		return 2
	}
	switch args[0] {
	case "info":
		return a.cmdWorkflowInfo(args[1:])
	case "run":
		return a.cmdWorkflowRun(args[1:])
	case "upstream":
		return a.cmdWorkflowUpstream(args[1:])
	case "self":
		return a.cmdWorkflowSelf(args[1:])
	default:
		fmt.Fprintf(a.err, "未知子命令 %q（info|run|upstream|self）\n", args[0])
		return 2
	}
}

// cmdWorkflowInfo workflow 本身信息（face 投影：声明相位/执行面/生效态/最近 run）。
func (a *app) cmdWorkflowInfo(args []string) int {
	fs := flag.NewFlagSet("workflow info", flag.ContinueOnError)
	fs.SetOutput(a.err)
	wf := fs.String("wf", "", "workflow 名（缺省=列出全部 workflow 概要）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var face struct {
		Workflows []struct {
			Name       string `json:"name"`
			Scope      string `json:"scope"`
			Enabled    bool   `json:"enabled"`
			Phases     []any  `json:"phases"`
			RunsTotal  any    `json:"runsTotal"`
			Execution  any    `json:"execution"`
			Connectops any    `json:"connectopsRun"`
		} `json:"workflows"`
	}
	if err := a.fetchJSON("/v1/workflows", &face); err != nil {
		fmt.Fprintf(a.err, "读取 workflows face 失败: %v\n", err)
		return 1
	}
	for _, w := range face.Workflows {
		if *wf != "" && w.Name != *wf {
			continue
		}
		if *wf == "" {
			fmt.Printf("%s\t%s\t%s\t相位=%d\n", w.Name, w.Scope, onOff(w.Enabled), len(w.Phases))
			continue
		}
		fmt.Printf("workflow: %s/%s\n生效态: %s\n相位: ", w.Scope, w.Name, onOff(w.Enabled))
		for i, p := range w.Phases {
			if i > 0 {
				fmt.Print(" → ")
			}
			name := ""
			switch v := p.(type) {
			case string:
				name = v
			case map[string]any:
				if n, ok := v["name"].(string); ok {
					name = n
				} else if t, ok := v["title"].(string); ok {
					name = t
				}
			}
			fmt.Print(name)
		}
		fmt.Printf("\nrunsTotal: %v\n执行面: %v\n连接ops: %v\n", w.RunsTotal, w.Execution, w.Connectops)
	}
	return 0
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// printRunChain 单条 run 的人读行。
func (a *app) printRunChain(r workflowRun, prefix string) {
	fmt.Printf("%srun=%d [%s] %s workflow=%s involved=%s started=%s\n",
		prefix, r.Run, r.Status, r.Phase, r.Workflow, r.Involved, r.StartedAt)
}

// cmdWorkflowRun 单条 run 全记录。
func (a *app) cmdWorkflowRun(args []string) int {
	fs := flag.NewFlagSet("workflow run", flag.ContinueOnError)
	fs.SetOutput(a.err)
	runNo := fs.Int64("run", 0, "run 号（必填）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *runNo <= 0 {
		fmt.Fprintln(a.err, "-run 必填")
		return 2
	}
	r, ok, err := a.fetchRun(*runNo)
	if err != nil {
		fmt.Fprintf(a.err, "读取失败: %v\n", err)
		return 1
	}
	if !ok {
		fmt.Fprintf(a.err, "run=%d 不在册\n", *runNo)
		return 1
	}
	if a.jsonOut {
		return a.printRawJSON(r)
	}
	a.printRunChain(r, "")
	return 0
}

// cmdWorkflowUpstream 沿 parentRun 逐级上溯（fanout 子 run → 批父 → …根）。
func (a *app) cmdWorkflowUpstream(args []string) int {
	fs := flag.NewFlagSet("workflow upstream", flag.ContinueOnError)
	fs.SetOutput(a.err)
	runNo := fs.Int64("run", 0, "run 号（必填——通常=当前会话所属 run）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *runNo <= 0 {
		fmt.Fprintln(a.err, "-run 必填")
		return 2
	}
	cur := *runNo
	seen := map[int64]bool{}
	depth := 0
	for {
		r, ok, err := a.fetchRun(cur)
		if err != nil {
			fmt.Fprintf(a.err, "读取失败: %v\n", err)
			return 1
		}
		if !ok {
			fmt.Printf("run=%d 不在册（上游链止于此）\n", cur)
			return 0
		}
		a.printRunChain(r, strings.Repeat("  ", depth)+"↑ ")
		seen[cur] = true
		parent := r.ParentRun
		if parent <= 0 || seen[parent] {
			return 0 // 根（无父）或环保护
		}
		cur = parent
		depth++
		if depth > 16 {
			fmt.Fprintln(a.err, "上游链超 16 级——停止（防环）")
			return 1
		}
	}
}

// cmdWorkflowSelf 从 env 解析自身 run/workflow（派发侧注入 CORED_RUN/CORED_WORKFLOW；
// 缺席=提示会话从 briefing 的 run 号回填），一把出 info+run+upstream。
func (a *app) cmdWorkflowSelf(args []string) int {
	fs := flag.NewFlagSet("workflow self", flag.ContinueOnError)
	fs.SetOutput(a.err)
	runNo := fs.Int64("run", envInt64("CORED_RUN"), "run 号（缺省读 CORED_RUN env）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *runNo <= 0 {
		fmt.Fprintln(a.err, "无法解析自身 run（CORED_RUN env 缺席且 -run 未给）——从 briefing 的 run 号取值后 -run <N> 重试")
		return 2
	}
	r, ok, err := a.fetchRun(*runNo)
	if err != nil || !ok {
		fmt.Fprintf(a.err, "run=%d 读取失败（%v）\n", *runNo, err)
		return 1
	}
	a.printRunChain(r, "self: ")
	if wfName := os.Getenv("CORED_WORKFLOW"); wfName != "" && wfName != r.Workflow {
		fmt.Printf("env workflow=%s（run 投影 workflow=%s——以投影为准）\n", wfName, r.Workflow)
	}
	return a.cmdWorkflowUpstream([]string{"-run", fmt.Sprint(*runNo)})
}

// printRawJSON 紧凑 JSON 输出（--json 口径）。
func (a *app) printRawJSON(v any) int {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Fprintln(a.out, string(b))
	return 0
}

func envInt64(key string) int64 {
	v := strings.TrimSpace(os.Getenv(key))
	var n int64
	for _, c := range v {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int64(c-'0')
	}
	return n
}
