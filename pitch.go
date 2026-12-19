// SPDX-License-Identifier: Apache-2.0

package main

import (
	"math"
	"slices"
)

const samples = 2048

type reading struct {
	note  string
	cents int
}

// +24 dB in floating point, without saturating the analysis input.
const inputGain = 15.848931924611133

var names = [...]string{"C", "Db", "D", "Eb", "E", "F", "Gb", "G", "Ab", "A", "Bb", "B"}

func measure(hz float64) reading {
	m := 69 + 12*math.Log2(hz/440)
	key := int(math.Round(m))
	return reading{names[key%12], int(math.Round((m - float64(key)) * 100))}
}

// Require three close estimates to start. A large jump during decay must
// persist longer, so a fading overtone cannot immediately replace the note.
type tracker struct {
	last          [3]float64
	count, misses int
	locked        float64
}

func (t *tracker) push(hz float64) reading {
	t.misses++
	if t.misses > 15 {
		t.locked = 0
	}
	if hz == 0 {
		t.count = 0
		return reading{}
	}
	if t.count > 0 && math.Abs(hz/t.last[(t.count-1)%3]-1) > 0.02 {
		t.count = 0
	}
	t.last[t.count%3] = hz
	t.count++
	if t.count < 3 {
		return reading{}
	}
	if t.locked > 0 && math.Abs(hz/t.locked-1) > .1 && t.count < 5 {
		return reading{}
	}
	a := t.last
	slices.Sort(a[:])
	t.locked = a[1]
	t.misses = 0
	return measure(a[1])
}
