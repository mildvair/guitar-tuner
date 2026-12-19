// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	sdk "github.com/yawaflua/marusya-gemini/pkg/pluginsdk"
	"io"
	"testing"
	"time"
)

func event(mode string) sdk.Event {
	return sdk.Event{Kind: "command", Device: "mini", Data: map[string]any{
		"source": "voice", "name": "guitar_tuner", "time": time.Now().Format(time.RFC3339Nano),
		"args": map[string]any{"mode": mode}, "result": map[string]any{"status": "ok"},
	}}
}
func TestIgnore(t *testing.T) {
	for key, value := range map[string]any{"source": "panel", "name": "volume.set", "error": "failed", "cancelled": true, "result": nil, "time": time.Now().Add(-2 * time.Second).Format(time.RFC3339Nano), "args": map[string]any{"mode": "test"}} {
		e := event("stop")
		e.Data[key] = value
		if shouldEnd(e, time.Now()) {
			t.Fatal(key)
		}
	}
	e := event("stop")
	e.Device = ""
	if shouldEnd(e, time.Now()) {
		t.Fatal("missing device")
	}
	e = event("stop")
	e.Data["name"] = "conversation.end"
	e.Data["source"] = "plugin:guitar-tuner"
	if shouldEnd(e, time.Now()) {
		t.Fatal("recursive event")
	}
}
func TestProtocol(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	in, send := io.Pipe()
	receive, out := io.Pipe()
	defer send.Close()
	defer receive.Close()
	go func() { defer out.Close(); defer in.Close(); newServer().Serve(ctx, in, out) }()
	go func() { <-ctx.Done(); send.Close(); receive.Close() }()
	enc, dec := json.NewEncoder(send), json.NewDecoder(receive)
	exchange := func(msg any) map[string]any {
		if err := enc.Encode(msg); err != nil {
			t.Fatal(err)
		}
		var res map[string]any
		if err := dec.Decode(&res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	type obj = map[string]any
	init := exchange(obj{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": obj{"host": "server", "protocol": 1}})
	result := init["result"].(obj)
	if result["events"].([]any)[0] != "command" || result["tools"] != nil {
		t.Fatal(init)
	}
	for _, mode := range []string{"chromatic", "stop"} {
		req := exchange(obj{"jsonrpc": "2.0", "method": "event", "params": event(mode)})
		args := req["params"].(obj)
		if req["method"] != "host.command" || args["device"] != "mini" || args["action"] != "conversation.end" {
			t.Fatal(req)
		}
		if err := enc.Encode(obj{"jsonrpc": "2.0", "id": req["id"], "result": obj{}}); err != nil {
			t.Fatal(err)
		}
	}
}
