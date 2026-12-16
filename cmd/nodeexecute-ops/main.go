package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/friddle-self-recursive-agent/core_system_workservice/connectors"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/nodeexecute"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	result := run(ctx, os.Args[1:], os.Stdin)
	if err := json.NewEncoder(os.Stdout).Encode(struct {
		OK     bool               `json:"ok"`
		Result nodeexecute.Result `json:"result"`
	}{OK: true, Result: result}); err != nil {
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, input io.Reader) nodeexecute.Result {
	if len(args) != 3 || args[0] != nodeexecute.WorkerOp || args[1] != "--payload-file" || args[2] != "-" {
		return nodeexecute.Result{Error: "invalid NodeExecution worker command"}
	}
	const maxInput = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(input, maxInput+1))
	var env connectors.OpsEnvelope
	var spec nodeexecute.NodeExecuteOps
	var req nodeexecute.WorkerRequest
	if err != nil || len(raw) > maxInput || json.Unmarshal(raw, &env) != nil || env.Op != nodeexecute.WorkerOp ||
		json.Unmarshal(env.Runtime, &spec) != nil || json.Unmarshal(env.Payload, &req) != nil || req.Op == "" {
		return nodeexecute.Result{Error: "invalid NodeExecution worker request"}
	}
	return nodeexecute.RunOnWorker(ctx, spec, req)
}
