package apiserver

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestSnapshotSelectionKeepsOnlyRequestedObjects(t *testing.T) {
	selection := selectionFromQuery(url.Values{"fields": {"objects, events"}, "objectKinds": {"Agent"}})
	full := map[string]any{
		"objects": map[string][]map[string]any{"Agent": {{"name": "a"}}, "SessionLog": {{"name": "b"}}},
		"events":  []any{}, "tasks": []any{},
	}
	selected := selection.project(full)
	if _, exists := selected["tasks"]; exists {
		t.Fatal("unrequested section was returned")
	}
	objects := selected["objects"].(map[string][]map[string]any)
	if len(objects) != 1 || len(objects["Agent"]) != 1 || len(full["objects"].(map[string][]map[string]any)) != 2 {
		t.Fatalf("projection mutated the baseline or included another kind: %v", objects)
	}
}

func TestSnapshotAndStreamHonorFieldSelection(t *testing.T) {
	server := httptest.NewServer(New(testScheme(t), nil, nil, nil, nil, nil, nil, nil, nil))
	defer server.Close()
	const query = "?fields=writeGate,eventTypes"
	response, err := server.Client().Get(server.URL + "/v1/snapshot" + query)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	assertFields := func(data map[string]any) {
		t.Helper()
		if _, exists := data["objects"]; exists || data["eventTypes"] == nil || data["writeGate"] == nil {
			t.Fatalf("unexpected fields: %v", data)
		}
	}
	assertFields(body)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws://"+strings.TrimPrefix(server.URL, "http://")+"/v1/stream"+query, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	var frame struct {
		Type string         `json:"type"`
		Data map[string]any `json:"data"`
	}
	if err := readJSONFrame(ctx, ws, &frame, time.Second); err != nil {
		t.Fatal(err)
	}
	if frame.Type != "snapshot" {
		t.Fatalf("first frame is %q", frame.Type)
	}
	assertFields(frame.Data)
}
