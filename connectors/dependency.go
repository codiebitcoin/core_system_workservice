package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"
)

type CheckStage string

const (
	Diagnose CheckStage = "diagnose"
	Verify   CheckStage = "verify"
)

// DependencyOps opts into the read-only dependency contract. Ordinary Ops()
// entries, including Probe and repair operations, never imply this capability.
// The implementation must bind its request to CheckEndpoint(ctx), not params.
type DependencyOps interface {
	OpsConnector
	ReadOnlyChecks() []DependencyCheck
}
type DependencyCheck struct {
	Stage     CheckStage
	Protocol  string
	Operation string
}

type CheckPlan struct {
	diagnose string
	verify   string
	driver   DependencyOps
	endpoint string
}

// Operations returns the diagnostic and verification operation names, in order.
func (p CheckPlan) Operations() (string, string) { return p.diagnose, p.verify }

type endpointKey struct{}

// CheckEndpoint is available only for an in-process call with a resolved
// provider. A generic tool invocation cannot inject a destination through JSON.
func CheckEndpoint(ctx context.Context) (string, bool) {
	addr, ok := ctx.Value(endpointKey{}).(string)
	return addr, ok && addr != ""
}

var ErrCheckUnsupported = errors.New("unsupported or ambiguous read-only dependency checks")

// PlanChecks intersects the trusted driver's capabilities and the deployment's
// ConnectorOps allowlist. Only call with a provider endpoint that the caller
// has already authorized and matched against the incident.
func PlanChecks(c OpsConnector, declared []string, protocol, endpoint string) (CheckPlan, error) {
	d, ok := c.(DependencyOps)
	host, port, err := net.SplitHostPort(endpoint)
	n, portErr := strconv.ParseUint(port, 10, 16)
	if !ok || protocol == "" || err != nil || host == "" || portErr != nil || n == 0 || strings.ContainsAny(host, "/@?#") {
		return CheckPlan{}, ErrCheckUnsupported
	}
	p := CheckPlan{driver: d, endpoint: endpoint}
	for _, ch := range d.ReadOnlyChecks() {
		if ch.Protocol != protocol || ch.Operation == "" || !slices.Contains(declared, ch.Operation) || !HasOp(d, ch.Operation) {
			continue
		}
		switch ch.Stage {
		case Diagnose:
			if p.diagnose != "" {
				return CheckPlan{}, ErrCheckUnsupported
			}
			p.diagnose = ch.Operation
		case Verify:
			if p.verify != "" {
				return CheckPlan{}, ErrCheckUnsupported
			}
			p.verify = ch.Operation
		}
	}
	if p.diagnose == "" || p.verify == "" || p.diagnose == p.verify {
		return CheckPlan{}, ErrCheckUnsupported
	}
	return p, nil
}

// Run invokes a fresh observation. Never expose raw backend output, errors
// or an empty/mismatched receipt as evidence of recovery.
func (p CheckPlan) Run(ctx context.Context, stage CheckStage) (bool, error) {
	if p.driver == nil || ctx.Err() != nil {
		return false, ErrCheckUnsupported
	}
	op := p.diagnose
	switch stage {
	case Verify:
		op = p.verify
	case Diagnose:
	default:
		return false, ErrCheckUnsupported
	}
	raw, err := p.driver.Invoke(context.WithValue(ctx, endpointKey{}, p.endpoint), op, []byte("{}"))
	var receipt struct {
		Operation string
		Healthy   *bool
	}
	if err != nil || ctx.Err() != nil || json.Unmarshal(raw, &receipt) != nil || receipt.Operation != op || receipt.Healthy == nil {
		return false, errors.New("dependency check failed or returned an invalid receipt")
	}
	return *receipt.Healthy, nil
}
