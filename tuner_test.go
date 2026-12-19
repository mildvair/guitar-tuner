// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPitch(t *testing.T) {
	var buf [samples]int16
	if pitch(&buf) != 0 {
		t.Fatal("silence")
	}
	for _, m := range []int{64, 59, 55, 50, 45, 40} {
		for _, c := range []int{-47, -24, 0, 17, 47} {
			freq := 440 * math.Exp2((float64(m-69)+float64(c)/100)/12)
			for j := range buf {
				a := 2 * math.Pi * freq * float64(j) / 16000
				buf[j] = int16(5000*math.Sin(a) + 7000*math.Sin(2*a) + 1500*math.Sin(3*a))
			}
			f := pitch(&buf)
			if f == 0 {
				t.Fatalf("miss %f", freq)
			}
			got := measure(f)
			if got.note != names[m%12] || math.Abs(float64(got.cents-c)) > 2 {
				t.Errorf("%f -> %f %+v want %d", freq, f, got, c)
			}
		}
	}
	if measure(233.08).note != "Bb" || measure(138.59).note != "Db" {
		t.Fatal("flats")
	}
}
func TestFrames(t *testing.T) {
	if glyph['G'] != glyph['C']|4 {
		t.Fatal("G")
	}
	for i := 1; i <= 50; i++ {
		a, b := render(reading{"Gb", i}), render(reading{"Gb", -i})
		if !a.top || a.bottom || b.top || !b.bottom || a.color != b.color || a.text != fmt.Sprintf("Gb%02d", i) {
			t.Fatal(a, b)
		}
	}
	if render(reading{"E", 0}) != (frame{"E 00", true, true, "00ff00"}) {
		t.Fatal("limits")
	}
	c := config{Fallback: 30}
	if c.brightness(nil) != 30 || c.brightness(0.0) != 10 || c.brightness(99.0) != 70 || c.brightness(10000.0) != 100 {
		t.Fatal("lux")
	}
}
func mockPanel(t *testing.T) *panel {
	t.Helper()
	var p panel
	dir := t.TempDir()
	for i := range p {
		path := filepath.Join(dir, fmt.Sprint(i))
		if err := os.WriteFile(path, []byte("0"), 0600); err != nil {
			t.Fatal(err)
		}
		p[i] = led{path, 255}
	}
	return &p
}
func TestConflict(t *testing.T) {
	s := session{panel: mockPanel(t)}
	if err := s.draw(context.Background(), render(reading{"G", -24}), 50); err != nil {
		t.Fatal(err)
	}
	if s.own[28] != 0 || s.own[29] != 127 {
		t.Fatal(s.own)
	}
	if err := s.panel[28].set(5); err != nil {
		t.Fatal(err)
	}
	if s.draw(context.Background(), render(reading{"Bb", 24}), 50) == nil {
		t.Fatal("conflict ignored")
	}
	s.release()
	a, err := s.panel.read()
	if err != nil || a != (levels{28: 5}) {
		t.Fatal(a, err)
	}
}

type fakeHost struct {
	st   data
	drew bool
	busy bool
}

func (h *fakeHost) Command(ctx context.Context, _ string, action string, args data) (data, error) {
	switch action {
	case "sensors.get":
		return h.st, nil
	case "display.show":
		args["until"] = "test"
		h.st["display"] = args
		return args, nil
	case "ring.set":
		h.drew = true
		args["until"] = "test"
		h.st["ring"] = args
		if h.busy {
			h.st["state"] = "speaking"
		}
		return args, nil
	case "display.reset":
		delete(h.st, "display")
	case "ring.reset":
		delete(h.st, "ring")
	default:
		return nil, fmt.Errorf("unknown command %q", action)
	}
	return nil, nil
}
func TestSession(t *testing.T) {
	h := &fakeHost{st: data{"has_display": true, "has_ring": true, "state": "idle", "mic_muted": true, "lux": 99.0}, busy: true}
	s := session{panel: mockPanel(t), p: h}
	ctx, cancel := context.WithTimeout(context.Background(), 1700*time.Millisecond)
	defer cancel()
	if err := s.run(ctx); err == nil || h.drew {
		t.Fatal("muted")
	}
	h.st["mic_muted"] = false
	s.capture = func(ctx context.Context) (context.CancelFunc, <-chan error, <-chan reading) {
		ctx, cancel := context.WithCancel(ctx)
		ended := make(chan error, 1)
		out := make(chan reading, 1)
		out <- reading{"Bb", 24}
		go func() { <-ctx.Done(); ended <- ctx.Err() }()
		return cancel, ended, out
	}
	if err := s.run(ctx); err != context.DeadlineExceeded {
		t.Fatal(err)
	}
	a, err := s.panel.read()
	if err != nil || !h.drew || h.st["display"] != nil || h.st["ring"] != nil || a != (levels{}) {
		t.Fatal(a, err, h.st)
	}
}
func TestQuietChromatic(t *testing.T) {
	for midi := 48; midi < 60; midi++ {
		var pcm [samples]int16
		hz := 440 * math.Exp2(float64(midi-69)/12)
		for i := range pcm {
			pcm[i] = int16(math.Round(4 * math.Sin(2*math.Pi*hz*float64(i)/16000)))
		}
		var tr tracker
		var r reading
		for range 3 {
			r = tr.push(pitch(&pcm))
		}
		if r.note != names[midi%12] || math.Abs(float64(r.cents)) > 3 {
			t.Fatal(midi, r)
		}
	}
}
