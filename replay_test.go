// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"testing"
	"time"
)

func TestWeakHarmonics(t *testing.T) {
	for _, test := range []struct {
		hz       float64
		partials []int
	}{
		{110, []int{1, 2, 3}}, {82.4, []int{1, 2, 3, 4}}, {138, []int{3, 4, 5}}, {311, []int{3, 4, 5}}, {69.4, []int{6, 7}},
	} {
		var pcm [samples]int16
		for i := range pcm {
			var v float64
			for _, n := range test.partials {
				v += 5 * math.Sin(2*math.Pi*test.hz*float64(i*n)/16000)
			}
			pcm[i] = int16(math.Round(v))
		}
		if f := pitch(&pcm); math.Abs(f-test.hz) > .4 {
			t.Errorf("%v Hz: %v", test, f)
		}
	}
}

// Optional private fixtures. Windows below are the observed attacks on
// the raw 15 s captures. The second low string starts in file 5.
func TestReplay(t *testing.T) {
	type attack struct {
		at   int
		note string
	}
	groups := [][]attack{
		{{6650, "Eb"}, {10000, "Eb"}},
		{{7800, "Bb"}, {11200, "Bb"}},
		{{7450, "Gb"}, {11350, "Gb"}},
		{{10050, "Db"}, {12800, "Db"}},
		{{1890, "Db"}, {5400, "Ab"}, {7760, "Ab"}},
		{{13000, "Db"}},
	}
	for i, group := range groups {
		path := fmt.Sprintf("recordings/strings-An7DUg/%d-%s.wav", i+1, []string{"E4", "B3", "G3", "D3", "A2", "E2"}[i])
		wav, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			t.Skip("local recordings unavailable")
		}
		if err != nil || len(wav) != 480044 {
			t.Fatal(path, err)
		}
		b := wav[44:]
		for offset := 0; offset < 512; offset += 128 {
			var d noteDisplay
			var pcm [samples]int16
			var last reading
			tick := 120
			first := make([]int, len(group))
			duration := make([]int, len(group))
			for k := offset; k+samples <= len(b)/2; k += 512 {
				ms := (k + samples) / 16
				if tick < ms {
					if last.note != "" {
						index := -1
						for j, a := range group {
							if tick >= a.at {
								index = j
							}
						}
						if index < 0 || last.note != group[index].note || tick-group[index].at > 3750 {
							t.Errorf("%s offset %d unexpected %s at %d", path, offset, last.note, tick)
						} else {
							if first[index] == 0 {
								first[index] = tick - group[index].at
							}
							duration[index] += 120
						}
					}
					tick += 120
				}
				for j := range pcm {
					pcm[j] = int16(binary.LittleEndian.Uint16(b[2*(k+j):]))
				}
				last = d.update(&pcm, time.UnixMilli(int64(ms)))
			}
			for j := range group {
				if duration[j] < 1080 || first[j] > 480 {
					t.Errorf("%s offset %d pluck %d latency %d visible %d", path, offset, j, first[j], duration[j])
				}
			}
			if offset == 0 {
				t.Logf("%s ms to display %v, visible ms %v", path, first, duration)
			}
		}
	}
}
