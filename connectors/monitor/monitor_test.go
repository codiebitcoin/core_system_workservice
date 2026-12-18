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
assert classify('{"level":"DEBUG","error":null}')=="unclassified"
assert classify('{"level":"INFO","msg":"timeout error:"}')=="unclassified"
assert classify('{"level":"ERROR","error":"rabbitmq Exception 403 user not allowed"}')=="rabbitmq-access-refused"
def request(c,path,body):
    assert 'now-5m' in str(body) and 'test-dev' in str(body)
    bucket={"key":"app-2026.12.18","doc_count":120}
    def hit(ns): return {"_index":bucket["key"],"_source":{"message":"ERROR token=hidden","kubernetes":{"namespace":ns}}}
    return {"hits":{"total":{"value":9},"hits":[hit("test")]*8+[hit("prod")]},"aggregations":{"namespaces":{"buckets":[{"key":"test","services":{"buckets":[bucket]}}]}}}
stats,items=elk("test",{})
assert len(items)==1 and items[0]["service"]=="app"
assert "hidden" not in json.dumps(items)
`
	if out, err := exec.Command("python3", "-I", "-c", code).CombinedOutput(); err != nil {
		t.Fatalf("sample: %v %s", err, out)
	}
}
