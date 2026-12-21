package apiserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/apply"
	lc "github.com/friddle-self-recursive-agent/core_system_workservice/internal/lifecycle"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

// One reviewed transition per request. Polling a run never starts the next one.
func (l *systemLifecycle) advance(w http.ResponseWriter, r *http.Request) {
	if !l.admin(r) || l.applier == nil {
		writeJSON(w, 403, lc.Map{"error": "需要写入权限"})
		return
	}
	var q struct {
		Ref      string
		Revision int64
		Step     int
		Retry    bool
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil || q.Revision < 1 {
		writeJSON(w, 400, lc.Map{"error": "需要计划和版本"})
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	ctx := l.context(r)
	repo, ok := l.objects.(repository.Repository)
	parts := strings.Split(q.Ref, "/")
	reject := func(msg string) { writeJSON(w, 409, lc.Map{"error": msg}) }
	if !ok || len(parts) != 3 || parts[0] != "ChangePlan" {
		reject("无效的变更记录")
		return
	}
	obj, e := repo.Get(ctx, parts[0], parts[1], parts[2])
	if e != nil || obj.ResourceVersion != q.Revision {
		reject("版本已改变，请刷新")
		return
	}
	p, e := lc.ReadPlan(obj)
	if e != nil || len(p.Blockers) > 0 || q.Step < 0 || q.Step >= len(p.Stages) {
		reject("阶段不可执行")
		return
	}
	for i := 0; i < q.Step; i++ {
		if p.Stages[i].State != "Succeeded" {
			reject("上一步尚未通过")
			return
		}
	}
	step := &p.Stages[q.Step]
	if step.State == "Succeeded" || step.State == "Blocked" || step.State == "Failed" && !q.Retry {
		reject("阶段已结束或被阻塞")
		return
	}
	actor := subjectFrom(r, nil).ID()
	g, e := lc.Snapshot(ctx, l.objects, l.sch)
	if e != nil {
		reject("无法核查当前依赖")
		return
	}
	if step.State == "Running" {
		if l.runs == nil {
			reject("没有可用的运行记录")
			return
		}
		for _, row := range l.runs.State().Runs {
			if row.Run != step.Run {
				continue
			}
			if row.Status == workflow.RunConverged {
				step.State = "Succeeded"
			} else if row.Status == workflow.RunFailed {
				step.State = "Failed"
			}
			break
		}
		if step.State == "Running" {
			reject("运行尚未返回终态")
			return
		}
	} else if step.Kind == "rebind" {
		objects, err := g.Rebind(p)
		if err != nil {
			reject(err.Error())
			return
		}
		for _, dryRun := range []bool{true, false} {
			for _, obj := range objects {
				if _, err = l.applier.Apply(apply.WithChangePlan(ctx), obj, apply.Options{DryRun: dryRun, Subject: subjectFrom(r, nil), DesignAck: true, FieldManager: "lifecycle:" + actor, ReasonRef: p.Receipt}); err != nil {
					reject("迁移中断，请核对 " + lc.ID(obj) + " 及已写入版本，原 Provider 仍保留")
					return
				}
			}
		}
		if err = l.emit("ProviderDependencyChanged", p.Target, p.Digest); err != nil {
			p.Warnings = append(p.Warnings, err.Error())
		}
		step.State = "Succeeded"
	} else if step.Kind == "document" && step.Workflow == "" {
		batch, ok := l.objects.(lc.Batch)
		sp, e := g.PlanSync(step.System)
		if !ok || e != nil || len(sp.Warnings) > 0 || sp.Apply(ctx, batch, sp.Digest) != nil {
			reject("同步被阻止，请核对文档差异与写入权限")
			return
		}
		step.State = "Succeeded"
		if err := l.emit("SystemDocumentsSynced", p.Receipt, sp.Digest); err != nil {
			p.Warnings = append(p.Warnings, err.Error())
		}
	} else {
		if err := l.startStage(ctx, &p, q.Step, g, actor); err != nil {
			reject(err.Error())
			return
		}
	}
	p.Phase = "NeedsReview"
	if step.State == "Running" {
		p.Phase = "Running"
	}
	if step.State == "Failed" {
		p.Phase = "Failed"
	}
	if step.State == "Succeeded" && q.Step == len(p.Stages)-1 {
		p.Phase = "Completed"
		if p.Operation == "replace" && len(g.Impact(p.Target)) > 0 {
			p.Phase = "NeedsMigration"
		}
		if (step.Kind == "verification" || p.BindingDigest != "") && p.Phase == "Completed" {
			if err := l.emit("ChangeVerified", p.Receipt, p.Digest); err != nil {
				p.Warnings = append(p.Warnings, err.Error())
			}
		}
	}
	rv, _, err := repo.Write(ctx, p.Record(obj.Scope, q.Revision), "lifecycle:"+actor, p.Digest)
	if err != nil {
		writeJSON(w, 409, lc.Map{"error": "阶段已处理，回执有冲突，请核查运行编号", "plan": p})
		return
	}
	if p.TaskRef != "" {
		if t, e := repo.Get(ctx, "Task", obj.Scope, obj.Name); e == nil {
			_, _, e = repo.Write(ctx, p.Task(obj.Scope, t.ResourceVersion), "lifecycle:"+actor, p.Receipt)
			if e != nil {
				p.Warnings = append(p.Warnings, "任务回执未更新")
			}
		}
	}
	writeJSON(w, 200, lc.Map{"plan": p, "revision": rv})
}
func (l *systemLifecycle) startStage(ctx context.Context, p *lc.Plan, index int, g *lc.Graph, actor string) error {
	s := &p.Stages[index]
	if s.Workflow == "" || l.o.manualRun == nil {
		return errors.New("请先绑定可运行的标准工作流并重新生成计划")
	}
	n := g.Index[s.Workflow]
	if n == nil || n.Kind != "Workflow" || n.Revision != s.WorkflowRevision || n.Owner != s.System && n.Scope != "global" || !g.Enabled(n.ID) {
		return errors.New("工作流已修改或停用，需要重新规划")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	now := time.Now().UTC()
	rec := workflow.TriggerRecord{Type: "ManualRun", DedupKey: fmt.Sprintf("change:%s:%d:%d", p.Digest, index, s.Run), Source: "manual", Involved: p.Receipt, Level: "info", At: now, ReceivedAt: now, Route: "workflows/" + n.Name, For: "manual", Actor: actor, Note: fmt.Sprintf("%s %s %s → %s (%s)", s.System, s.Kind, p.Target, p.Replacement, p.Receipt)}
	if n.Scope != "global" {
		rec.ReplayWorkflowScope = n.Scope
	}
	out := l.o.manualRun.StartRunOutcome(rec, workflow.ExecutorBinding{Executor: workflow.ExecWorkflow, Target: n.Name})
	if !out.Accepted {
		return errors.New("工作流未受理，请核查预算、授权和去重状态")
	}
	s.Run = out.RunID
	s.State = "Running"
	return nil
}
