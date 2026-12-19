// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"time"
)

func startCapture(ctx context.Context) (context.CancelFunc, <-chan error, <-chan reading) {
	capture, cancel := context.WithCancel(ctx)
	ended := make(chan error, 1)
	out := make(chan reading, 1)
	go func() { ended <- record(capture, out) }()
	return cancel, ended, out
}

// Keep only the newest estimate, even while the agent is busy.
func record(ctx context.Context, out chan reading) error {
	cmd := exec.CommandContext(ctx, "arecord", "-q", "-D", "dsnoopmic", "-t", "raw", "-f", "S16_LE", "-r", "16000", "-c", "1", "--buffer-time=100000")
	cmd.Stderr = os.Stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	defer cmd.Wait()
	var pcm [samples]int16
	var display noteDisplay
	var buf [1024]byte
	for i := 0; ; i++ {
		if _, err = io.ReadFull(pipe, buf[:]); err != nil {
			return err
		}
		copy(pcm[:], pcm[512:])
		for j := range 512 {
			pcm[samples-512+j] = int16(binary.LittleEndian.Uint16(buf[2*j:]))
		}
		if i < 3 {
			continue
		}
		r := display.update(&pcm, time.Now())
		select {
		case <-out:
		default:
		}
		select {
		case out <- r:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Keep a short pluck readable. A new confirmed note replaces it immediately.
type noteDisplay struct {
	tr    tracker
	last  reading
	until time.Time
}

func (d *noteDisplay) update(pcm *[samples]int16, now time.Time) reading {
	if r := d.tr.push(pitch(pcm)); r.note != "" {
		d.last = r
		d.until = now.Add(1200 * time.Millisecond)
	}
	if now.Before(d.until) {
		return d.last
	}
	return reading{}
}
