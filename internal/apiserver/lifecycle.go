package apiserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/apply"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/eventbus"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/eventpub"
	lc "github.com/friddle-self-recursive-agent/core_system_workservice/internal/lifecycle"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/providerhealth"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"net/http"
	"strings"
	"sync"
	"time"
)

func WithLifecycleRepos(m map[string]string, health *providerhealth.Registry) Option {
	return func(o *options) { o.lifecycleRepos = m; o.health = health }
}

type systemLifecycle struct {
	*deps
	mu sync.Mutex
}

func (l *systemLifecycle) admin(r *http.Request) bool {
	if !authenticatedSubject(r) || subjectFrom(r, nil) == nil || l.o.perm == nil {
		return false
	}
	for _, role := range l.o.perm.ResolvedRoles(*subjectFrom(r, nil)) {
		if role.Holds("*", "*") {
			return true
		}
	}
	return false
}
func (l *systemLifecycle) context(r *http.Request) context.Context {
	return repository.WithDocumentAccess(r.Context(), subjectFrom(r, nil).ID(), func(_, a string) bool { return a == "read" || a == "write" })
}
func registerLifecycle(d *deps, mux *http.ServeMux) {
	if d.sch == nil || d.objects == nil {
		return
	}
	l := &systemLifecycle{deps: d}
	mux.HandleFunc("GET /v1/concepts", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if !l.admin(r) {
			writeJSON(w, 200, lc.Graph{Kinds: d.sch.ListKinds(), Events: d.sch.EventTypeNames()})
			return
		}
		g, e := lc.Snapshot(l.context(r), d.objects, d.sch)
		if e != nil {
			writeJSON(w, 503, lc.Map{"error": "无法读取依赖关系"})
			return
		}
		writeJSON(w, 200, g)
	})
	mux.HandleFunc("POST /v1/system/lifecycle", func(w http.ResponseWriter, r *http.Request) {
		var q lc.Request
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
		dec.DisallowUnknownFields()
		if dec.Decode(&q) != nil {
			writeJSON(w, 400, lc.Map{"error": "无效的生命周期请求"})
			return
		}
		l.respond(w, r, q)
	})
	mux.HandleFunc("POST /v1/system/lifecycle/advance", l.advance)
	if d.o.chat != nil {
		d.o.chat.Lifecycle = func(r *http.Request, q lc.Request) (string, error) {
			p, e := l.run(r, q)
			if e != nil {
				return "", e
			}
			var b strings.Builder
			fmt.Fprintf(&b, "**%s · %s** · %s\n\n涉及 %d 个系统、%d 个上游引用。", p.Operation, p.Target, p.Phase, len(p.Systems), len(p.Impact))
			if p.Sync != nil {
				fmt.Fprintf(&b, "新增 %d 页，更新 %d 页，未变 %d 页。", p.Sync.Create, p.Sync.Update, p.Sync.Same)
			}
			for _, v := range append(append(p.Changes, p.Blockers...), p.Warnings...) {
				fmt.Fprintf(&b, "\n- %s", v)
			}
			if p.Receipt != "" {
				fmt.Fprintf(&b, "\n\n[查看变更](#/obj/%s)", p.Receipt)
			}
			if p.TaskRef != "" {
				fmt.Fprintf(&b, " · [查看任务](#/obj/%s)", p.TaskRef)
			}
			if q.Confirm == "" && len(p.Blockers) == 0 {
				fmt.Fprintf(&b, "\n\n尚未执行。确认后可在原命令第一行使用 \u0060--confirm=%s\u0060 替换 \u0060--plan\u0060。", p.Digest)
			}
			return b.String(), nil
		}
		d.o.chat.SystemFileChanged = l.designChanged
	}
	if a, ok := d.applier.(*apply.Engine); ok && a != nil {
		a.SetSystemObserver(l.changed)
		if d.o.health != nil {
			d.o.health.OnTransition(func(ref string, obs providerhealth.Observation) {
				parts := strings.Split(ref, "/")
				if len(parts) < 3 || parts[0] != "Provider" {
					return
				}
				transition := "ProviderUnavailable"
				if obs.Status == "ok" {
					transition = "ProviderRecovered"
				}
				l.changed(context.Background(), &repository.Object{Kind: "Provider", Scope: strings.Join(parts[1:len(parts)-1], "/"), Name: parts[len(parts)-1]}, obs.Revision, transition+"/"+obs.CheckedAt.Format(time.RFC3339Nano))
			})
		}
	}
}
func (l *systemLifecycle) respond(w http.ResponseWriter, r *http.Request, q lc.Request) {
	if !l.admin(r) {
		writeJSON(w, 403, lc.Map{"error": "需要系统管理权限"})
		return
	}
	p, err := l.run(r, q)
	if err != nil {
		writeJSON(w, 409, lc.Map{"error": err.Error(), "plan": p})
		return
	}
	writeJSON(w, 200, p)
}
func (l *systemLifecycle) run(r *http.Request, q lc.Request) (lc.Plan, error) {
	var zero lc.Plan
	if !l.admin(r) {
		return zero, errors.New("需要系统管理权限")
	}
	ctx := l.context(r)
	sub := subjectFrom(r, nil)
	if q.Confirm != "" {
		l.mu.Lock()
		defer l.mu.Unlock()
	}
	g, err := lc.Snapshot(ctx, l.objects, l.sch)
	if err != nil {
		return zero, errors.New("对象读取失败，未执行")
	}
	p, err := g.Plan(ctx, q, l.o.lifecycleRepos)
	if err != nil {
		return zero, err
	}
	if l.applier == nil && q.Confirm != "" {
		return p, errors.New("当前实例为只读")
	}
	for _, o := range p.Objects() {
		if l.applier == nil {
			p.Blockers = append(p.Blockers, "当前实例为只读")
			break
		}
		if _, err := l.applier.Apply(apply.WithChangePlan(ctx), o, apply.Options{Subject: sub, DryRun: true, DesignAck: true, FieldManager: "lifecycle:check"}); err != nil {
			p.Blockers = append(p.Blockers, lc.ID(o)+" 未通过准入检查")
		}
	}
	if len(p.Blockers) > 0 {
		p.Phase = "Blocked"
	}
	if q.Confirm == "" {
		return p, nil
	}
	if p.Digest != q.Confirm || p.Phase == "Blocked" {
		return p, errors.New("计划已变化或存在阻塞项，请重新预览")
	}
	repo, ok := l.objects.(repository.Repository)
	if !ok {
		return p, errors.New("对象库不可写")
	}
	// Do not turn a second sync into another write or a workflow notification.
	if p.Sync != nil && p.Sync.Update+p.Sync.Create == 0 {
		p.Phase = "DocumentsSynced"
		return p, nil
	}
	scope := "global"
	if len(p.Systems) == 1 && p.Systems[0] != "" {
		scope = p.Systems[0]
		if sys, ok := g.System(p.Systems[0]); ok {
			scope = sys.Scope
		}
	}
	rec := p.Record(scope, 0)
	if old, e := repo.Get(ctx, rec.Kind, scope, rec.Name); e == nil {
		return lc.ReadPlan(old)
	} else if !errors.Is(e, repository.ErrNotFound) {
		return p, errors.New("无法核查历史回执")
	}
	p.Phase = "Executing"
	rec = p.Record(scope, 0)
	rv, _, err := repo.Write(ctx, rec, "lifecycle:"+sub.ID(), p.Digest)
	if err != nil {
		return p, fmt.Errorf("无法记录变更计划: %w", err)
	}
	p.Receipt = lc.ID(rec)
	fail := func(e error) (lc.Plan, error) {
		p.Phase = "Failed"
		p.Warnings = append(p.Warnings, e.Error())
		if _, _, werr := repo.Write(ctx, p.Record(scope, rv), "lifecycle:"+sub.ID(), p.Digest); werr != nil {
			return p, errors.New("执行异常，回执更新失败，请核对已提交版本")
		}
		return p, e
	}
	p.Phase = "Completed"
	switch p.Operation {
	case "sync":
		batch, ok := l.objects.(lc.Batch)
		if !ok {
			return fail(errors.New("当前后端不支持事务文档同步"))
		}
		if e := p.Sync.Apply(ctx, batch, p.Sync.Digest); e != nil {
			return fail(e)
		}
		p.Phase = "DocumentsSynced"
	case "delete":
		o := g.Object(p.Target)
		del, ok := l.objects.(repository.ObjectDeleter)
		if o == nil || !ok {
			return fail(errors.New("无法解除登记"))
		}
		if q.Provider != "" {
			if e := l.emit(p.Event, p.Target, p.Digest); e != nil {
				return fail(e)
			}
			p.Event = "ProviderDeleted"
		}
		if _, e := del.Delete(o.Kind, o.Scope, o.Name, o.ResourceVersion, "lifecycle:"+sub.ID(), p.Receipt); e != nil {
			return fail(e)
		}
	case "publish":
		if e := p.Git.Publish(ctx); e != nil {
			return fail(e)
		}
		p.Phase = "Published"
	case "replace":
		p.Phase = "NeedsMigration"
	default:
		for _, o := range p.Objects() {
			if old := g.Object(lc.ID(o)); old != nil && lc.Equivalent(old, o) {
				continue
			}
			_, e := l.applier.Apply(apply.WithChangePlan(ctx), o, apply.Options{Subject: sub, DesignAck: true, FieldManager: "lifecycle:" + sub.ID(), ReasonRef: p.Receipt})
			if e != nil {
				return fail(fmt.Errorf("%s 写入中断，请按当前版本重试", lc.ID(o)))
			}
			if o.Kind == "ServiceDesc" {
				// Use the same scope ownership rules as startup translation.
				if _, err := l.sch.BindScopeSystem(scheme.ScopeDecl{Name: o.Scope, System: o.Name}); err != nil {
					p.Warnings = append(p.Warnings, err.Error())
				}
			}
		}
		if len(p.Stages) > 0 {
			p.Phase = "NeedsReview"
		}
	}
	if err := l.emit(p.Event, p.Target, p.Digest); err != nil {
		p.Warnings = append(p.Warnings, err.Error())
	}
	if q.Task {
		task := p.Task(scope, 0)
		if _, _, err = repo.Write(ctx, task, "lifecycle:"+sub.ID(), p.Receipt); err != nil {
			return fail(errors.New("操作已落地，任务回执入库失败"))
		}
		p.TaskRef = lc.ID(task)
	}
	if _, _, err = repo.Write(ctx, p.Record(scope, rv), "lifecycle:"+sub.ID(), p.Digest); err != nil {
		return p, errors.New("操作已落地，计划回执写入失败")
	}
	return p, nil
}
func (l *systemLifecycle) emit(event, target, digest string) error {
	publisher, ok := l.publisher.(interface {
		PublishAs(eventpub.Request, string) (*eventbus.Event, error)
	})
	if !ok {
		return errors.New("未接入事件发布器")
	}
	_, err := publisher.PublishAs(eventpub.Request{Type: event, Involved: target, DedupKey: event + ":" + digest, Note: "ChangePlan " + digest}, eventpub.SourceSystem)
	if err != nil {
		return errors.New("事件未送达，请核对变更记录")
	}
	return nil
}
func (l *systemLifecycle) designChanged(ctx context.Context, repo, path, version string) string {
	system := repo
	parts := strings.Split(path, "/")
	if len(parts) > 2 && parts[0] == "systems" {
		system = parts[1]
	}
	return l.changed(ctx, &repository.Object{Kind: "DesignDoc", Scope: system, Name: path}, 0, version)
}
func (l *systemLifecycle) changed(ctx context.Context, o *repository.Object, rv int64, action string) string {
	if o == nil || action == "noop" || action == "dry-run" {
		return ""
	}
	switch o.Kind {
	case "DesignDoc", "ServiceDesc", "ServiceInstance", "SystemScheme", "Provider", "Doc", "Capability", "ChangeScheme", "Workflow", "ConnectorOps", "Agent", "Ref":
	default:
		return ""
	}
	repo, ok := l.objects.(repository.Repository)
	if !ok {
		return ""
	}
	system, _, _ := strings.Cut(o.Scope, "/")
	if o.Kind == "DesignDoc" {
		parts := strings.Split(o.Name, "/")
		if len(parts) > 2 && parts[0] == "systems" {
			system = parts[1]
		}
	}
	if o.Kind != "Provider" && o.Kind != "Capability" && (system == "global" || system == "builtin") {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	ctx = repository.WithDocumentAccess(ctx, "cored-change", func(_, a string) bool { return a == "read" })
	g, e := lc.Snapshot(ctx, l.objects, l.sch)
	if e != nil {
		return "无法建立变更计划"
	}
	id := lc.ID(o)
	event := "SystemChanged"
	scope := system
	var p lc.Plan
	if o.Kind == "Provider" {
		event = "ProviderUpdated"
		switch {
		case action == "create":
			event = "ProviderCreated"
		case action == "delete":
			event = "ProviderDeleted"
		case strings.HasPrefix(action, "ProviderUnavailable/"), strings.HasPrefix(action, "ProviderRecovered/"):
			if n := g.Index[id]; n == nil || n.Revision != rv {
				return ""
			}
			event, _, _ = strings.Cut(action, "/")
		case rv > 1:
			if reader, ok := repo.(interface {
				RevContent(context.Context, string, string, string, int64) (string, error)
			}); ok {
				if old, err := reader.RevContent(ctx, o.Kind, o.Scope, o.Name, rv-1); err == nil {
					event = lc.ProviderEvent(&repository.Object{Scope: o.Scope, Content: []byte(old)}, o)
				}
			}
		}
		p = g.ProviderChange(id, "", event, "")
		p.Phase = "NeedsReview"
		if action == "delete" {
			p.Phase = "Completed"
		}
		p.Digest = lc.Hash([]any{p, rv, action})
		scope = "global"
	} else {
		sys, ok := g.System(system)
		if o.Kind == "Capability" && system == "global" {
			p = g.FileChange("", id, fmt.Sprint(rv, "/", action), event)
			scope = "global"
		} else if !ok {
			return ""
		} else {
			p = g.FileChange(system, id, fmt.Sprint(rv, "/", action), event)
			scope = sys.Scope
		}
	}
	if len(p.Systems) > 1 {
		scope = "global"
	}
	rec := p.Record(scope, 0)
	if _, _, e = repo.Write(ctx, rec, "cored-change", p.Digest); e != nil {
		return "无法保存变更计划"
	}
	if e = l.emit(event, id, p.Digest); e != nil {
		return e.Error()
	}
	return lc.ID(rec)
}
