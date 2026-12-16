package sessionchat

import "testing"

func TestParseChatWorkflowCommand(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"跑个workflow pool-demo", "pool-demo", true},
		{"跑个workflow `pool-demo`", "pool-demo", true},
		{"帮我跑个工作流 agent-demo", "agent-demo", true},
		{"run workflow demo-wf", "demo-wf", true},
		{"执行工作流：wf-x", "wf-x", true},
		{"跑个workflow", "", false},
		{"跑个workflow ", "", false},
		{"今天天气不错", "", false},
		{"这就是聊天", "", false},
	}
	for _, c := range cases {
		got, ok := ParseChatWorkflowCommand(c.in)
		if ok != c.ok || got != c.want {
			t.Fatalf("Parse(%q) = (%q,%v)，期望 (%q,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestChatWorkflowCommandLike(t *testing.T) {
	if !chatWorkflowCommandLike("跑个workflow") {
		t.Fatalf("裸词形应命中 like")
	}
	if chatWorkflowCommandLike("帮我看看这个文档") {
		t.Fatalf("普通消息不应命中 like")
	}
}
