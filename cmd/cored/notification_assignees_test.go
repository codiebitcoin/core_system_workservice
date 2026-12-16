package main

import (
	"maps"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/permission"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

func TestNotificationRoutesApprovalToAgentRoleHolders(t *testing.T) {
	perms := &permission.System{}
	if err := perms.LoadObjects([]permission.ObjectDoc{
		{Kind: "Role", Name: "reviewer", Content: []byte("spec: {on: [agent/review], permissions: [{scope: global, actions: [approve]}]}")},
		{Kind: "Role", Name: "backup-reviewer", Content: []byte("spec: {permissions: [{scope: global, actions: [approve]}]}")},
		{Kind: "Group", Name: "reviewers", Content: []byte("spec: {roles: [role/global/reviewer]}")},
		{Kind: "Role", Name: "other-reviewer", Content: []byte("spec: {on: [agent/other-system/review], permissions: [{scope: global, actions: [approve]}]}")},
	}); err != nil {
		t.Fatal(err)
	}
	repo := &w7OwnerFakeRepo{objs: []*repository.Object{
		{Kind: "Agent", Scope: "global", Name: "review", Content: []byte("spec: {roles: [role/backup-reviewer]}")},
		{Kind: "User", Scope: "global", Name: "backup", Content: []byte("spec: {roles: [role/backup-reviewer]}")},
		{Kind: "User", Scope: "global", Name: "direct", Content: []byte("spec: {roles: [role/reviewer]}")},
		{Kind: "User", Scope: "global", Name: "group-member", Content: []byte("spec: {groups: [group/global/reviewers]}")},
		{Kind: "User", Scope: "global", Name: "both", Content: []byte("spec: {roles: [role/reviewer], groups: [group/reviewers]}")},
		{Kind: "User", Scope: "global", Name: "muted", Content: []byte("spec: {groups: [group/reviewers], feishuNotify: false}")},
		{Kind: "User", Scope: "global", Name: "admin", Content: []byte("spec: {roles: [role/global/admin]}")},
		{Kind: "User", Scope: "global", Name: "other", Content: []byte("spec: {roles: [role/other-reviewer]}")},
	}}
	resolve := notificationAssignees(repo, func() *permission.System { return perms }, func(runID int64) (workflow.RunRecord, bool) {
		return workflow.RunRecord{Workflow: "changes", Owner: "global", Agent: "Agent/global/review"}, runID == 5
	})
	delivery := workflow.NewDeliveryLog(&workflow.DeliveryOptions{
		ResolveAssignees: resolve, AssigneeChannel: approvalChannel, DedupWindow: time.Minute,
	})
	defer delivery.Close()
	record := workflow.TriggerRecord{Type: "ApprovalNeeded", Involved: "Workflow/global/changes", TargetRun: 5, DedupKey: "approval-needed:5"}
	binding := workflow.ExecutorBinding{Target: workflow.Wildcard}
	delivery.Deliver(record, binding, workflow.OriginRoute)
	delivery.Deliver(record, binding, workflow.OriginCC)
	state := delivery.State()
	got := map[string]string{}
	for _, row := range state.Deliveries {
		got[row.Assignee] = row.Channel
	}
	want := map[string]string{"direct": approvalChannel, "group-member": approvalChannel, "both": approvalChannel, "backup": approvalChannel}
	if len(state.Deliveries) != len(want) || !maps.Equal(got, want) {
		t.Fatalf("approval deliveries = %+v, want one per declared role holder %v", state.Deliveries, want)
	}
	for _, record := range []workflow.TriggerRecord{
		{Type: "ApprovalNeeded", Involved: "Workflow/global/another-workflow", TargetRun: 5},
		{Type: "ApprovalNeeded", Involved: "Agent/global/unbound"},
	} {
		if got := resolve(record); len(got) != 1 || got[0].User != "admin" {
			t.Fatalf("fallback recipients for %s = %+v, want root administrator", record.Involved, got)
		}
	}
}
