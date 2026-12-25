package ebridge

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestCallBridgeRequestResponse(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	bridge := NewCallBridge(ctx, func(*EventData) {
		t.Fatal("response unexpectedly reached callback")
	})
	defer bridge.Close()

	wait, cancelWait := bridge.WaitResponse(ctx, "42")
	defer cancelWait()
	type receiveResult struct {
		data *EventData
		err  error
	}
	received := make(chan receiveResult, 1)
	go func() {
		data, err := bridge.ReadEvent(ctx)
		received <- receiveResult{data: data, err: err}
	}()
	if err := bridge.Inject(ctx, &EventData{RID: 42, URI: "/demo", Body: json.RawMessage(`{"request":true}`)}); err != nil {
		t.Fatal(err)
	}
	result := <-received
	if result.err != nil {
		t.Fatal(result.err)
	}
	req := result.data
	if req.RID != 42 || req.URI != "/demo" {
		t.Fatalf("unexpected request: %#v", req)
	}
	if err := bridge.WriteEvent(&EventData{RID: 42, URI: req.URI, Body: json.RawMessage(`{"ok":true}`)}); err != nil {
		t.Fatal(err)
	}
	response, err := wait()
	if err != nil {
		t.Fatal(err)
	}
	if response.RID != 42 || string(response.Body) != `{"ok":true}` {
		t.Fatalf("unexpected response: %#v", response)
	}
}
