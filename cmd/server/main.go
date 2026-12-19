// SPDX-License-Identifier: Apache-2.0

// The server can send conversation.end to the agent's session. A local
// host.command only reaches the hardware dispatcher, which cannot do this.
package main

import (
	"context"
	"log"
	"time"

	sdk "github.com/yawaflua/marusya-gemini/pkg/pluginsdk"
)

func shouldEnd(e sdk.Event, now time.Time) bool {
	d := e.Data
	if e.Kind != sdk.EventCommand || e.Device == "" || d["source"] != "voice" || d["name"] != "guitar_tuner" || d["cancelled"] == true {
		return false
	}
	if errText, _ := d["error"].(string); errText != "" {
		return false
	}
	args, _ := d["args"].(map[string]any)
	if args["mode"] != "chromatic" && args["mode"] != "stop" {
		return false
	}
	result, _ := d["result"].(map[string]any)
	if status, _ := result["status"].(string); status == "" {
		return false
	}
	// A delayed event must not end the following request.
	stamp, _ := d["time"].(string)
	at, err := time.Parse(time.RFC3339Nano, stamp)
	return err == nil && !at.After(now) && now.Sub(at) < time.Second
}

func newServer() *sdk.Plugin {
	p := sdk.New()
	p.OnEvent(func(ctx context.Context, e sdk.Event) {
		if !shouldEnd(e, time.Now()) {
			return
		}
		// Send once before the spoken reply drains. Do not retry on the next turn.
		ctx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		if _, err := p.Command(ctx, e.Device, "conversation.end", nil); err != nil {
			log.Printf("Не удалось завершить диалог после команды тюнера: %v", err)
		}
	}, sdk.EventCommand)
	return p
}

func main() {
	if err := newServer().Run(); err != nil {
		log.Fatal(err)
	}
}
