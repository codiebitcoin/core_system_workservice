package nodeexecute

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/connectors"
)

const WorkerOp = "nodeexecute-run"

// WorkerRequest carries an operation of the declaration already loaded by the engine.
type WorkerRequest struct {
	Op               string            `json:"op"`
	Input            json.RawMessage   `json:"input"`
	Deadline         *time.Time        `json:"deadline,omitempty"`
	CredentialValues map[string]string `json:"credentialValues,omitempty"`
}

var imageRef = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/:@-]*$`)

func validImageRef(image string) bool { return imageRef.MatchString(image) }

// RunOnWorker runs Shell or CLI declarations on this machine or in the selected image.
func RunOnWorker(ctx context.Context, spec NodeExecuteOps, req WorkerRequest) Result {
	if req.Deadline != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, *req.Deadline)
		defer cancel()
	}
	if err := spec.Validate(); err != nil {
		return Result{Error: err.Error()}
	}
	if spec.Remote != nil || (spec.Implementation.Type != ImplScript && spec.Implementation.Type != ImplCLI) {
		return Result{Error: "worker 只接受已选定机器的 script 或 cli 声明"}
	}
	if spec.Container == nil {
		raw, cleanup, err := MaterializeCredentials(req.Input, spec.CredentialFiles, req.CredentialValues)
		if err != nil {
			return Result{Error: err.Error()}
		}
		defer cleanup()
		return NewRunner("").RunDeclared(ctx, spec, req.Op, raw)
	}
	return runInImage(ctx, spec, req)
}

func runInImage(ctx context.Context, spec NodeExecuteOps, req WorkerRequest) Result {
	image := spec.Container.Image
	spec.Container = nil
	exe, err := os.Executable()
	if err != nil {
		return Result{Error: "NodeExecution worker 路径不可用"}
	}
	if os.Getuid() == 0 {
		return Result{Error: "NodeExecution 镜像执行需要非 root 的宿主账号"}
	}
	body, err := json.Marshal(req)
	if err != nil {
		return Result{Error: err.Error()}
	}
	runtime, err := json.Marshal(spec)
	if err != nil {
		return Result{Error: err.Error()}
	}
	user := strconv.Itoa(os.Getuid()) + ":" + strconv.Itoa(os.Getgid())
	name := "nodeexecute-" + rand.Text()
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = exec.CommandContext(cleanup, "docker", "rm", "-f", name).Run()
	}()
	args := []string{"run", "--rm", "--name", name, "--pull=never", "--interactive", "--read-only",
		"--cap-drop=ALL", "--security-opt=no-new-privileges", "--user", user,
		"--tmpfs", "/tmp:rw,nosuid,nodev,mode=1777", "--workdir", "/tmp",
		"--mount", "type=bind,source=" + exe + ",target=/nodeexecute-worker,readonly",
		"--entrypoint", "/nodeexecute-worker", image, WorkerOp, "--payload-file", "-"}
	reply, err := connectors.InvokeCommandRuntime(ctx, "docker", args, WorkerOp, body, runtime)
	if err != nil {
		return Result{Error: fmt.Sprintf("NodeExecution 镜像执行失败: %v", err)}
	}
	return DecodeWorkerResult(reply)
}

func DecodeWorkerResult(raw []byte) Result {
	var result Result
	if json.Unmarshal(raw, &result) != nil || (!result.OK && result.Error == "") {
		return Result{Error: "NodeExecution worker 缺有效回执"}
	}
	return result
}
