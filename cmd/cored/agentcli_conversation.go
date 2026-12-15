package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

func workflowAgentInputs(run workflow.RunRecord, node workflow.NodeView, memo *workflow.RunMemo) map[string]any {
	inputs := map[string]any{"run": run.Run, "workflow": run.Workflow, "node": node.Name}
	var missing []string
	for _, key := range node.ContextFields {
		switch key {
		case "trigger":
			trigger := map[string]string{"id": run.EventID, "type": run.Type, "involved": run.Involved}
			var evidence struct {
				ID   string `json:"id"`
				Type string `json:"type"`
			}
			if json.Unmarshal(nodeExecutionOutput(run, "event"), &evidence) == nil &&
				evidence.ID != "" && evidence.ID == run.EventID && evidence.Type != "" {
				trigger["type"] = evidence.Type
			}
			inputs[key] = trigger
		case "planItem":
			if item := nodeExecutePlanItem(run, memo); len(item) > 0 {
				inputs[key] = item
			}
		case "judge":
			if memo != nil {
				for _, id := range []int64{run.Run, run.ParentRun} {
					if value := memo.GetString(id, "planSummary"); value != "" {
						inputs[key] = value
						break
					}
				}
			}
		default:
			var value any
			if json.Unmarshal(nodeExecutionOutput(run, key), &value) == nil && value != nil {
				inputs[key] = value
			}
		}
		if _, exists := inputs[key]; !exists {
			missing = append(missing, key)
		}
	}
	if node.ContextPreviousRound {
		for i := len(run.LLMSnapshots) - 1; i >= 0; i-- {
			last := run.LLMSnapshots[i]
			if (last.Kind == "connector-agent" || last.Kind == "service-session") && last.Response != "" {
				inputs["previousRound"] = map[string]any{"node": last.Node, "reply": last.Response, "truncated": last.ResponseTrunc}
				break
			}
		}
	}
	if len(missing) != 0 {
		inputs["missingContextFields"] = missing
	}
	return inputs
}

func (r *connectorAgentRuntime) archiveConnectorConversation(ctx context.Context, run workflow.RunRecord,
	node workflow.NodeView, prompt string, result connectorAgentReceipt) error {
	if !codexRuntimeModelLabel.MatchString(result.SessionID) || strings.ContainsAny(result.SessionID, ":/") {
		return fmt.Errorf("Codex session ID is not an archive key")
	}
	name := sessionRawDocName(run.Run, node.Name) + "-" + strings.ToLower(result.SessionID)
	captured := time.Now().UTC().Format(time.RFC3339Nano)
	spawn := workflow.ServiceSpawnRecord{Node: node.Name, Phase: node.Phase, Status: workflow.SpawnCompleted}
	if result.Status != "completed" {
		spawn.Status = workflow.SpawnFailed
	}
	prompt = workflow.RedactSecrets(prompt)
	var transcript strings.Builder
	transcript.WriteString("User\n")
	transcript.WriteString(prompt)
	note := ""
	if result.MessagesOmitted > 0 {
		note = "较早或过长的会话消息超出归档上限"
		transcript.WriteString("\n\n[" + note + "]")
	}
	for _, message := range result.Messages {
		transcript.WriteString("\n\nAssistant\n")
		transcript.WriteString(workflow.RedactSecrets(message))
	}
	content, err := buildSessionLogYAML(name, run, spawn, result.SessionID,
		"", "", prompt, "", transcript.String(), note, captured, "",
		buildSessionLogRefs(name, run, spawn, nil, ""))
	if err != nil {
		return err
	}
	obj := &repository.Object{Kind: "SessionLog", Scope: "global", Name: name, Content: content}
	if old, err := r.repo.Get(ctx, obj.Kind, obj.Scope, obj.Name); err == nil {
		obj.ResourceVersion = old.ResourceVersion
	}
	if _, _, err := r.repo.Write(ctx, obj, "workflow-engine", "codex-conversation:run:"+fmt.Sprint(run.Run)); err != nil {
		return err
	}
	if !r.ops.runs.RecordRawSession(run.Run, workflow.RawSessionRef{
		Node: node.Name, Phase: node.Phase, SessionID: result.SessionID, DocKind: obj.Kind, DocScope: obj.Scope,
		DocName: obj.Name, Bytes: len(content), CapturedAt: captured,
	}) {
		return fmt.Errorf("Codex session reference could not be recorded")
	}
	return nil
}
