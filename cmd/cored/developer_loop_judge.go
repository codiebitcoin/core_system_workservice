package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

const developerLoopJudge = "core-development-judge"

func judgeDeveloperLoop(repo repository.Repository) func(context.Context, string, json.RawMessage) (json.RawMessage, error) {
	return func(ctx context.Context, op string, raw json.RawMessage) (json.RawMessage, error) {
		var req struct {
			Run, ReplayOf int64
			Repository    string
			Trigger       struct{ Type, Source, Involved string }
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, err
		}
		if req.Trigger.Type == "DevOpsIncidentRequested" {
			output, err := judgeInnerDevOps(ctx, op, raw)
			if err != nil {
				return nil, err
			}
			var verdict struct{ Decision string }
			if json.Unmarshal(output, &verdict) == nil && verdict.Decision == "operations" {
				return output, nil
			}
		}
		decision := "close"
		basis := "事件没有已登记的代码修复计划或可执行的运维动作"
		result := map[string]any{}
		// A document event identifies context. Only a matching, stored fix plan
		// can authorize preparing a branch in the configured repository.
		if repo != nil && req.Repository != "" && req.Trigger.Involved != "" {
			bridge := fanoutBridge{repo: repo}
			for _, plan := range bridge.planItems(workflow.RunRecord{Run: req.Run, ReplayOf: req.ReplayOf}) {
				if plan.Action != "fix" || plan.Repo != req.Repository ||
					plan.Involved != req.Trigger.Involved || strings.TrimSpace(plan.Reason) == "" {
					continue
				}
				decision = "development"
				basis = "事件与登记的代码修复计划及目标仓库一致"
				result["planItem"] = plan
				break
			}
		}
		result["route"], result["basis"] = decision, basis
		if req.Run <= 0 {
			return nil, fmt.Errorf("工作流判断缺少运行编号")
		}
		return json.Marshal(map[string]any{"decision": decision, "result": result})
	}
}
