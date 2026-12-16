package nodeexecute

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var credentialName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,63}$`)

// MaterializeCredentials adds per-invocation file paths to the input. The
// credential values stay in the execution process and its private directory.
func MaterializeCredentials(raw json.RawMessage, declared, values map[string]string) (json.RawMessage, func(), error) {
	if len(declared) != len(values) {
		return nil, nil, fmt.Errorf("NodeExecution 凭据声明与运行时配置不一致")
	}
	if len(declared) == 0 {
		return raw, func() {}, nil
	}
	var input map[string]json.RawMessage
	if json.Unmarshal(raw, &input) != nil || input == nil {
		return nil, nil, fmt.Errorf("NodeExecution 凭据文件需要 JSON 对象输入")
	}
	dir, err := os.MkdirTemp("", "nodeexecute-credentials-")
	if err != nil {
		return nil, nil, fmt.Errorf("无法准备 NodeExecution 凭据文件目录")
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	files := make(map[string]string, len(declared))
	for name := range declared {
		if !credentialName.MatchString(name) || values[name] == "" {
			cleanup()
			return nil, nil, fmt.Errorf("NodeExecution 凭据缺失或声明无效")
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(values[name]), 0o600); err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("无法准备 NodeExecution 凭据文件")
		}
		files[name] = path
	}
	if ref := declared["kubeconfig"]; strings.HasPrefix(ref, "provider:Provider/") {
		input["kubeconfigRef"], _ = json.Marshal("secret:file:" + files["kubeconfig"])
	}
	input["credentialFiles"], _ = json.Marshal(files)

	encoded, err := json.Marshal(input)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return encoded, cleanup, nil
}
