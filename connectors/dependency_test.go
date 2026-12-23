package connectors

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

type checkFixture struct {
	ops, invoked []string
	checks       []DependencyCheck
	invalid      bool
}

func (d *checkFixture) Type() string                      { return "fixture" }
func (d *checkFixture) Version() string                   { return "1" }
func (d *checkFixture) Ops() []string                     { return d.ops }
func (d *checkFixture) Probe(context.Context) error       { return nil }
func (d *checkFixture) ReadOnlyChecks() []DependencyCheck { return d.checks }
func (d *checkFixture) Invoke(ctx context.Context, op string, input []byte) ([]byte, error) {
	host, ok := CheckEndpoint(ctx)
	if !ok || host != "example.invalid:443" || string(input) != "{}" {
		return nil, errors.New("unbound")
	}
	d.invoked = append(d.invoked, op)
	if d.invalid {
		return []byte(`{"healthy":true}`), nil
	}
	return fmt.Appendf(nil, `{"operation":%q,"healthy":%t}`, op, op == "read-version"), nil
}
func TestDependencyCapabilities(t *testing.T) {
	d := &checkFixture{ops: []string{"get-status", "apply", "read-version"}, checks: []DependencyCheck{{Diagnose, "sample", "get-status"}, {Verify, "sample", "read-version"}, {Diagnose, "other", "apply"}}}
	plan := func() (CheckPlan, error) { return PlanChecks(d, d.ops, "sample", "example.invalid:443") }
	p, e := plan()
	if e != nil {
		t.Fatal(e)
	}
	if ok, e := p.Run(t.Context(), Diagnose); ok || e != nil {
		t.Fatal(ok, e)
	}
	if ok, e := p.Run(t.Context(), Verify); !ok || e != nil {
		t.Fatal(ok, e)
	}
	if fmt.Sprint(d.invoked) != "[get-status read-version]" {
		t.Fatal(d.invoked)
	}
	d.invalid = true
	if _, e := p.Run(t.Context(), Verify); e == nil {
		t.Fatal("invalid receipt")
	}
	if _, e := PlanChecks(d, d.ops[:2], "sample", "example.invalid:443"); e == nil {
		t.Fatal("not declared")
	}
	d.checks = append(d.checks, d.checks[0])
	if _, e := plan(); e == nil {
		t.Fatal("ambiguous")
	}
	d.checks = d.checks[:2]
	d.ops = d.ops[:2]
	if _, e := PlanChecks(d, []string{"get-status", "read-version"}, "sample", "example.invalid:443"); e == nil {
		t.Fatal("not implemented")
	}
}
