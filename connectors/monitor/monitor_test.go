package monitor

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

func TestInspectRejectsInput(t *testing.T) {
	c := Connector{Name: "tmux", Inspect: func(context.Context, string) (Result, error) { t.Fatal("unexpected invocation"); return Result{}, nil }}
	for _, p := range []string{`{"script":"echo unexpected"}`, `{"environment":"prod"}`} {
		if _, err := c.Invoke(context.Background(), "inspect", []byte(p)); err == nil {
			t.Fatal("untrusted input")
		}
	}
}
func TestCollectorFiltering(t *testing.T) {
	code := strings.Split(script, `if __name__ == "__main__":`)[0] + `
assert not finding("pressure", "prod", "app", "panic", 10)
assert not finding("test", "production", "app", "panic", 10)
assert finding("bi", "management", "app", "panic", 10)
assert classify("panic: token=secret")=="panic"
assert frame("panic: secret internal/worker.go:123 token=x")=="internal/worker.go:123"
def request(c,path,body):
    assert 'now-5m' in str(body) and 'test-dev' in str(body)
    bucket={"key":"app-2026.12.18","doc_count":120,"errors":{"doc_count":8,"samples":{"hits":{"hits":[{"_source":{"message":"ERROR token=hidden"}}]}}}}
    return {"hits":{"total":{"value":120}},"aggregations":{"namespaces":{"buckets":[{"key":"test","services":{"buckets":[bucket]}},{"key":"prod","services":{"buckets":[bucket]}}]}}}
stats,items=elk("test",{})
assert len(items)==1 and items[0]["service"]=="app"
assert "hidden" not in json.dumps(items)
`
	if out, err := exec.Command("python3", "-I", "-c", code).CombinedOutput(); err != nil {
		t.Fatalf("sample: %v %s", err, out)
	}
}
