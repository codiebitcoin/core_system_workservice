package workflow

// AgentSession is the evidence a runtime exposes for one execution. A runtime
// can read a transcript from its completion receipt or its session store.
type AgentSession interface {
	Conversation() (AgentConversation, error)
}

// AgentConversation holds user-visible input and output. Raw is optional
// runtime data that a runtime has explicitly made available for archiving.
type AgentConversation struct {
	SessionID      string
	Prompt         string
	Transcript     string
	Reply          string
	TranscriptNote string
	Raw            string
	SourcePath     string
	PromptPath     string
	TranscriptPath string
	Resume         *AgentResumeRef
}

// AgentResumeRef binds an archived session to its original connector and
// worker. The key locates native history and never grants access by itself.
type AgentResumeRef struct {
	Key       string `json:"key"`
	Connector string `json:"connector"`
	Agent     string `json:"agent"`
	Provider  string `json:"provider"`
	Machine   string `json:"machine"`
	Op        string `json:"op"`
}

// AgentContextAssembler supplies the same retrieval contract to each runtime.
type AgentContextAssembler interface {
	Pack(involved, contextText string) map[string]any
}

// AgentContextFunc adapts a context assembler function, including existing
// service bridge injections, to the Agent context contract.
type AgentContextFunc func(involved, contextText string) map[string]any

func (f AgentContextFunc) Pack(involved, contextText string) map[string]any {
	return f(involved, contextText)
}
