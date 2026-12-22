package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/eventpub"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

// Approval notifications are not a log transport. Only render the declared
// gate and its unambiguous successor, plus a bounded set of incident fields.
var approvalIdentifier = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._:/#-]{0,159}$`)

func approvalSummary(rec workflow.TriggerRecord, lookup func(int64) (workflow.RunRecord, bool)) string {
	id, ok := workflow.RunOfApprovalNeededDedup(rec.DedupKey)
	if !ok || rec.TargetRun != id || rec.Type != workflow.SignalSuspend || rec.Source != eventpub.SourceSystem {
		return ""
	}
	run, found := lookup(id)
	if !found || run.Run != id || run.Status != workflow.RunSuspended || run.Phase != string(workflow.AwaitingApproval) ||
		!approvalIdentifier.MatchString(run.Workflow) || rec.Involved != approvalWorkflowRef(run) {
		return ""
	}
	nodes := run.TraceNodes
	if len(nodes) == 0 {
		nodes = run.Nodes
	}
	byPhase := map[string]workflow.NodeView{}
	for _, n := range nodes {
		byPhase[n.Phase] = n
	}
	var lines []string
	name := run.Workflow
	if approvalIdentifier.MatchString(run.WorkflowScope) {
		name = run.WorkflowScope + "/" + name
	}
	lines = append(lines, fmt.Sprintf("申请流程  %s  #%d", name, id))
	if incident := approvalIncident(run.NodeArtifacts); incident != "" {
		lines = append(lines, incident)
	} else if approvalIdentifier.MatchString(run.Involved) {
		lines = append(lines, "关联对象  "+run.Involved)
	}
	if title := approvalLabel(byPhase[run.Phase].Title); title != "" {
		lines = append(lines, "审批事项  "+title)
	} else {
		lines = append(lines, "流程未声明审批范围，请先在运行详情核实。")
	}
	var steps []string
	var agent string
	phase, on := run.Phase, workflow.SignalResume
	seen := map[string]bool{phase: true}
	for len(seen) <= len(nodes) {
		next := approvalNext(run.Transitions, phase, on)
		node, ok := byPhase[next]
		if !ok || seen[next] {
			break
		}
		seen[next] = true
		label := approvalLabel(node.Title)
		if label == "" && approvalIdentifier.MatchString(node.Op) {
			label = node.Op
		}
		if label == "" && approvalIdentifier.MatchString(next) {
			label = next
		}
		if label != "" {
			steps = append(steps, label)
		}
		if node.Unit != "gate" {
			if approvalIdentifier.MatchString(node.AgentRef) {
				agent = node.AgentRef
			}
			break
		}
		phase, on = next, workflow.EdgeAdvance
	}
	if len(steps) > 0 {
		lines = append(lines, "批准后  "+strings.Join(steps, " → "))
	} else {
		lines = append(lines, "未能确认批准后的动作，请核对运行详情。")
	}
	if agent != "" {
		lines = append(lines, "执行方  "+agent)
	}
	if next := approvalNext(run.Transitions, run.Phase, workflow.SignalReject); approvalIdentifier.MatchString(next) {
		if next == string(workflow.Failed) {
			next = "本次运行结束（Failed）"
		}
		lines = append(lines, "驳回后  "+next)
	}
	return strings.Join(lines, "\n")
}

func approvalNext(edges []workflow.TransitionRow, phase, on string) string {
	next := ""
	for _, e := range edges {
		if e.From != phase || e.On != on {
			continue
		}
		if next != "" && next != e.To {
			return ""
		}
		next = e.To
	}
	return next
}

func approvalLabel(s string) string {
	if len(s) > 480 || len([]rune(s)) > 120 || strings.ContainsAny(s, "\r\n<>") || strings.Contains(s, "/approve") || strings.Contains(s, "/reject") {
		return ""
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ""
		}
	}
	return strings.TrimSpace(s)
}

func approvalIncident(artifacts []workflow.NodeArtifact) string {
	for i := len(artifacts) - 1; i >= 0; i-- {
		a := artifacts[i]
		if a.Kind != "NodeResult" || a.Role != "result" || len(a.Summary) > 4096 {
			continue
		}
		var c struct {
			Kind, Env, Namespace, Service, Rule, Ticket string
			Count                                       int
		}
		if json.Unmarshal([]byte(a.Summary), &c) != nil || c.Kind != "Collector" {
			continue
		}
		for _, v := range []string{c.Env, c.Namespace, c.Service, c.Rule, c.Ticket} {
			if !approvalIdentifier.MatchString(v) {
				return ""
			}
		}
		if c.Count <= 0 {
			return ""
		}
		return fmt.Sprintf("目标  %s / %s / %s\n触发原因  %s × %d  ·  %s", c.Env, c.Namespace, c.Service, c.Rule, c.Count, c.Ticket)
	}
	return ""
}
