package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Question operations run on the supervisor host, outside the model container.
// Only connector runtime settings can select the cored endpoint.
func forwardQuestion(ctx context.Context, action, op string, raw []byte, out io.Writer) error {
	var packet struct {
		Payload map[string]json.RawMessage
		Runtime struct {
			QuestionsWebhook string
			QuestionsToken   string
		}
	}
	if err := json.Unmarshal(raw, &packet); err != nil {
		return err
	}
	base := strings.TrimSuffix(strings.TrimSpace(packet.Runtime.QuestionsWebhook), "/")
	if base == "" {
		base = strings.TrimSuffix(os.Getenv("CONNECTOPS_QUESTIONS_WEBHOOK"), "/")
	}
	if base == "" {
		return errors.New("questions webhook is not configured")
	}
	if !strings.HasSuffix(base, "/webhook") {
		base += "/webhook"
	}
	var callID string
	if json.Unmarshal(packet.Payload["callId"], &callID) != nil || strings.TrimSpace(callID) == "" {
		return errors.New("question callId is required")
	}
	if action == "reply" {
		base += "/reply"
	} else if _, ok := packet.Payload["op"]; !ok {
		packet.Payload["op"], _ = json.Marshal(op)
	}
	body, err := json.Marshal(packet.Payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", base, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid questions webhook")
	}
	token := packet.Runtime.QuestionsToken
	if token == "" {
		token = os.Getenv("CONNECTOPS_QUESTIONS_TOKEN")
	}
	if token != "" {
		req.Header.Set("X-Agent-Question-Token", token)
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 35 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("questions webhook unavailable")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		return errors.New("invalid question response")
	}
	var result struct{ OK, Settled bool }
	if json.Unmarshal(data, &result) != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("questions webhook rejected request")
	}
	enc := json.NewEncoder(out)
	if action == "reply" && !result.Settled {
		return enc.Encode(map[string]any{"ok": false, "pending": true})
	}
	if !result.OK {
		return errors.New("question was not accepted")
	}
	return enc.Encode(map[string]any{"ok": true, "result": json.RawMessage(data)})
}
