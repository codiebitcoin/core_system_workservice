package aliyunsystemone

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestInvokeDecision(t *testing.T) {
	t.Setenv("BAILIAN_WORKSPACE_ID", "ws_example")
	t.Setenv("DASHSCOPE_API_KEY", "synthetic-api-key")
	const params = `{"state":{"type":"SystemChannel"},"instructions":"Evaluate the plan","choices":{"development":"Code fix","close":"No action"}}`
	for _, tc := range []struct {
		name, body string
		status     int
		wantError  bool
	}{
		{"valid", `{"answers":{"route":{"type":"choice","choice":"development","confidence":0.92,"probabilities":{"development":0.92,"close":0.08}}}}`, 200, false},
		{"unlisted branch", `{"answers":{"route":{"type":"choice","choice":"operations","confidence":0.9}}}`, 200, true},
		{"missing confidence", `{"answers":{"route":{"type":"choice","choice":"development"}}}`, 200, true},
		{"upstream error", `{"message":"synthetic-api-key"}`, 401, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := New(nil, roundTripFunc(func(req *http.Request) (*http.Response, error) {
				const endpoint = "https://ws_example.cn-beijing.maas.aliyuncs.com/compatible-mode/v1/systemone"
				if req.URL.String() != endpoint || req.Method != http.MethodPost ||
					req.Header.Get("Authorization") != "Bearer synthetic-api-key" {
					t.Fatal("unexpected decision API request")
				}
				var body struct {
					Model     string                    `json:"model"`
					State     json.RawMessage           `json:"state"`
					Questions map[string]choiceQuestion `json:"questions"`
				}
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Model != "decision-model" ||
					string(body.State) != `{"type":"SystemChannel"}` || len(body.Questions) != 1 ||
					body.Questions["route"].Type != "choice" || body.Questions["route"].Instructions != "Evaluate the plan" ||
					body.Questions["route"].Criteria["development"] != "Code fix" || body.Questions["route"].Criteria["close"] != "No action" {
					t.Fatalf("unexpected decision API payload: %+v (%v)", body, err)
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			}))
			out, err := c.Invoke(t.Context(), "judge", []byte(params))
			if tc.wantError {
				if err == nil || len(out) != 0 || strings.Contains(err.Error(), "synthetic-api-key") {
					t.Fatalf("expected a safe error, got %q (%v)", out, err)
				}
				return
			}
			var verdict Verdict
			if err != nil || json.Unmarshal(out, &verdict) != nil || verdict.Decision != "development" ||
				verdict.Model != "decision-model" || verdict.Confidence != 0.92 || verdict.Probabilities["close"] != 0.08 {
				t.Fatalf("unexpected verdict: %s (%v)", out, err)
			}
		})
	}
}

type fixtureSecrets map[string]string

func (s fixtureSecrets) Secret(name string) (string, error) {
	if v, ok := s[name]; ok {
		return v, nil
	}
	return "", errors.New("secret absent")
}

func TestDecisionConnectionConfiguration(t *testing.T) {
	t.Setenv("BAILIAN_WORKSPACE_ID", "")
	t.Setenv("DASHSCOPE_API_KEY", "")
	c := New(fixtureSecrets{"aliyun-bailian-workspace-id": "llm-configured", "aliyun-bailian-api-key": "fixture-key"}, nil)
	if endpoint, key, err := c.configuredConnection(); err != nil || key != "fixture-key" ||
		endpoint != "https://llm-configured.cn-beijing.maas.aliyuncs.com/compatible-mode/v1/systemone" {
		t.Fatalf("unexpected default connection endpoint %q (err=%v)", endpoint, err)
	}
	if err := c.ApplyConfig([]byte(`{"workspaceId":"host/path","region":"cn-beijing"}`)); err == nil {
		t.Fatal("invalid workspace ID was accepted")
	}
	if err := c.ApplyConfig([]byte(`{"workspaceId":"llm-other","region":"ap-southeast-1","apiKeyRef":"env:DASHSCOPE_API_KEY"}`)); err != nil {
		t.Fatal(err)
	}
	if err := c.Probe(t.Context()); err == nil {
		t.Fatal("explicit key reference must be available")
	}
}
