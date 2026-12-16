package connectors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
)

// InvokeCommandRuntime sends a private CLI envelope through an authorized process
// launcher such as a container runtime or SSH. Stderr never enters the run receipt.
func InvokeCommandRuntime(ctx context.Context, command string, args []string, op string, payload, runtime json.RawMessage) ([]byte, error) {
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	input, err := json.Marshal(OpsEnvelope{Op: op, Payload: payload, Runtime: runtime})
	if err != nil {
		return nil, errors.New("invalid runtime CLI envelope")
	}
	raw, err := runRuntimeCommand(ctx, command, args, input)
	if err != nil {
		return nil, err
	}
	return decodeResultEnvelope(raw, command+" runtime launcher")
}

func runRuntimeCommand(ctx context.Context, command string, args []string, input []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stderr = io.Discard
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%s runtime launcher could not start: %w", command, err)
	}
	raw, readErr := io.ReadAll(io.LimitReader(out, channelBodyMax+1))
	_ = out.Close()
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s runtime launcher failed: %w", command, err)
	}
	if readErr != nil || len(raw) > channelBodyMax {
		return nil, errors.New("invalid runtime CLI response size")
	}
	return raw, nil
}
