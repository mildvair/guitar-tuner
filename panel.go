// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Bits 0..6 correspond to a..g. G adds the lower right stroke to C.
var glyph = map[byte]byte{
	'0': 0x3f, '1': 0x06, '2': 0x5b, '3': 0x4f, '4': 0x66, '5': 0x6d, '6': 0x7d, '7': 0x07, '8': 0x7f, '9': 0x6f,
	'A': 0x77, 'B': 0x7c, 'b': 0x7c, 'C': 0x39, 'D': 0x5e, 'E': 0x79, 'F': 0x71, 'G': 0x3d,
	'-': 0x40, ' ': 0,
}

type frame struct {
	text        string
	top, bottom bool
	color       string
}

func render(r reading) frame {
	if r.note == "" {
		return frame{text: "----", color: "000000"}
	}
	n := int(math.Abs(float64(r.cents)))
	value := fmt.Sprintf("%02d", n)
	v := int(math.Round(510 * float64(min(47, max(0, n-3))) / 47))
	return frame{fmt.Sprintf("%-2s%s", r.note, value), r.cents >= 0, r.cents <= 0, fmt.Sprintf("%02x%02x00", min(255, v), min(255, 510-v))}
}

type config struct {
	Rotate   bool `json:"rotate_180"`
	Swap     bool `json:"swap_dots"`
	Fallback int  `json:"fallback_brightness"`
}

func (c config) brightness(lux any) int {
	if l, ok := lux.(float64); ok && l >= 0 {
		return int(min(100, 10+30*math.Log10(l+1)))
	}
	return c.Fallback
}

type led struct {
	path    string
	maximum int
}
type panel [30]led

func readInt(path string) (int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(b)))
}

// Only accept the documented named LED layout.
func openPanel(root string, c config) (*panel, error) {
	var p panel
	for i := range p {
		var name string
		if i < 28 {
			d, s := i/7, i%7
			if c.Rotate {
				d = 3 - d
				s = [...]int{3, 4, 5, 0, 1, 2, 6}[s]
			}
			name = fmt.Sprintf("clock:d%d:%c", d+1, 'a'+s)
		} else if (i == 28) != c.Swap {
			name = "clock:colon:top"
		} else {
			name = "clock:colon:bottom"
		}
		dir := filepath.Join(root, name)
		m, err := readInt(filepath.Join(dir, "max_brightness"))
		if err != nil || m <= 0 || m > 65535 {
			return nil, fmt.Errorf("недоступна яркость %s", name)
		}
		path := filepath.Join(dir, "brightness")
		if _, err := readInt(path); err != nil {
			return nil, err
		}
		p[i] = led{path, m}
	}
	return &p, nil
}

type levels [30]int

func (p *panel) read() (a levels, err error) {
	for i, l := range p {
		a[i], err = readInt(l.path)
		if err != nil {
			return a, err
		}
	}
	return a, nil
}
func (p *panel) paint(f frame, pct int) (a levels) {
	for i, l := range p {
		on := i == 28 && f.top || i == 29 && f.bottom
		if i < 28 && len(f.text) == 4 {
			on = glyph[f.text[i/7]]&(1<<(i%7)) != 0
		}
		if on {
			a[i] = max(1, l.maximum*pct/100)
		}
	}
	return a
}
func (l led) set(v int) error {
	f, err := os.OpenFile(l.path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f, v)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

// Clear only LEDs that still match our last write.
func (p *panel) clear(own levels) {
	for i, v := range own {
		if v == 0 {
			continue
		}
		if n, err := readInt(p[i].path); err == nil && n == v {
			_ = p[i].set(0)
		}
	}
}
