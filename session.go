// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"time"
)

type data = map[string]any
type host interface {
	Command(context.Context, string, string, data) (data, error)
}
type session struct {
	p             host
	panel         *panel
	cfg           config
	own           levels
	display, ring data
	capture       func(context.Context) (context.CancelFunc, <-chan error, <-chan reading)
}

func (s *session) command(ctx context.Context, action string, args data) (data, error) {
	ctx, cancel := context.WithTimeout(ctx, 350*time.Millisecond)
	defer cancel()
	return s.p.Command(ctx, "", action, args)
}
func same(want data, got any) bool {
	m, _ := got.(data)
	if want == nil {
		return got == nil
	}
	return m != nil && m["until"] == want["until"] && m["mode"] == want["mode"] && m["scene"] == want["scene"] && m["color"] == want["color"]
}
func (s *session) release() {
	s.panel.clear(s.own)
	s.own = levels{}
	if s.display == nil && s.ring == nil {
		return
	}
	ctx := context.Background()
	st, err := s.command(ctx, "sensors.get", nil)
	if err == nil {
		if s.display != nil && same(s.display, st["display"]) {
			_, _ = s.command(ctx, "display.reset", nil)
		}
		if s.ring != nil && same(s.ring, st["ring"]) {
			_, _ = s.command(ctx, "ring.reset", nil)
		}
	}
	s.display = nil
	s.ring = nil
}
func (s *session) draw(ctx context.Context, f frame, pct int) error {
	actual, err := s.panel.read()
	if err != nil {
		return err
	}
	want := s.panel.paint(f, pct)
	for i, v := range actual {
		if v != 0 && v != s.own[i] {
			return fmt.Errorf("дисплей занят или изменён другим процессом")
		}
	}
	for i, v := range want {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if actual[i] != v {
			if err := s.panel[i].set(v); err != nil {
				return err
			}
		}
		s.own[i] = v
	}
	return nil
}

func (s *session) run(ctx context.Context) error {
	defer s.release()
	tick := time.NewTicker(120 * time.Millisecond)
	defer tick.Stop()
	var lease, lastRing, idle time.Time
	lastNote := time.Now()
	var cancel context.CancelFunc
	var ended <-chan error
	var out <-chan reading
	var lastSample time.Time
	stop := func() {
		if cancel != nil {
			cancel()
			<-ended
			cancel = nil
		}
	}
	defer stop()
	var r reading

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
		st, err := s.command(ctx, "sensors.get", nil)
		if err != nil {
			return err
		}
		if st["has_display"] != true {
			return fmt.Errorf("нет дисплея")
		}
		if st["mic_muted"] != false {
			return fmt.Errorf("микрофон отключён или статус недоступен")
		}
		if time.Since(lastNote) > 2*time.Minute {
			return nil
		}
		if st["state"] != "idle" {
			stop()
			s.release()
			idle = time.Time{}
			r = reading{}

			continue
		}
		if idle.IsZero() {
			idle = time.Now()
		}
		if time.Since(idle) < 400*time.Millisecond {
			continue
		}
		if !same(s.display, st["display"]) || !same(s.ring, st["ring"]) {
			return fmt.Errorf("обнаружено другое управление индикацией")
		}
		if s.display == nil || time.Since(lease) > 3*time.Second {
			d, err := s.command(ctx, "display.show", data{"mode": "off", "seconds": 5})
			if err != nil {
				return err
			}
			s.display = d
			lease = time.Now()
			continue
		}
		if cancel == nil {
			cancel, ended, out = s.capture(ctx)
			lastSample = time.Now()
		}
		select {
		case err := <-ended:
			cancel()
			cancel = nil
			return fmt.Errorf("захват звука: %w", err)
		case r = <-out:

			lastSample = time.Now()
			if r.note != "" {
				lastNote = time.Now()
			}
		default:
			if time.Since(lastSample) > time.Second {
				return fmt.Errorf("нет данных микрофона")
			}
		}
		f := render(r)
		pct := s.cfg.brightness(st["lux"])
		if err := s.draw(ctx, f, pct); err != nil {
			return err
		}
		if st["has_ring"] == true && (s.ring["color"] != f.color || time.Since(lastRing) > 3*time.Second) {
			ring, err := s.command(ctx, "ring.set", data{"scene": "solid", "color": f.color, "brightness": min(pct, 45), "seconds": 5})
			if err != nil {
				return err
			}
			s.ring = ring
			lastRing = time.Now()
		}
	}
}
