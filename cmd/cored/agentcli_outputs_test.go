package main

import (
	"encoding/json"
	"testing"
)

func TestConnectorAgentOutputsForPlanning(t *testing.T) {
	receipt := json.RawMessage(`{"sessionId":"fixture","status":"completed"}`)
	out, err := connectorAgentOutputs([]string{"planItem", "diff", "result"}, receipt,
		"{\"planItem\":{\"steps\":[\"validate\"]},\"diff\":{\"files\":[]}}\n[decision:advance]", "advance")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || string(got["result"]) != string(receipt) ||
		string(got["planItem"]) != `{"steps":["validate"]}` || string(got["diff"]) != `{"files":[]}` {
		t.Fatalf("unexpected structural outputs: %s", out)
	}
	if _, err := connectorAgentOutputs([]string{"planItem"}, receipt, "plain text", ""); err == nil {
		t.Fatal("plain text cannot satisfy a declared planning result")
	}
}
