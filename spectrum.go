// SPDX-License-Identifier: Apache-2.0

package main

import (
	"math"
	"math/bits"
	"math/cmplx"
	"slices"
)

// A 128 ms Hann window at 8 kHz, zero-padded for peak interpolation.
const fftBits = 11
const fftSize = 1 << fftBits
const binHz = 8000.0 / fftSize

var window [samples / 2]float64
var roots [fftSize / 2]complex128

func init() {
	for i := range window {
		window[i] = inputGain * 0.25 * (1 - math.Cos(2*math.Pi*float64(i)/float64(len(window))))
	}
	for i := range roots {
		roots[i] = cmplx.Rect(1, -2*math.Pi*float64(i)/fftSize)
	}
}

type peak struct{ hz, power float64 }

func spectrum(pcm *[samples]int16) ([]peak, float64) {
	var z [fftSize]complex128
	for i, w := range window {
		j := bits.Reverse16(uint16(i)) >> (16 - fftBits)
		z[j] = complex(w*(float64(pcm[2*i])+float64(pcm[2*i+1])), 0)
	}
	for width := 2; width <= fftSize; width *= 2 {
		half := width / 2
		for off := 0; off < fftSize; off += width {
			for i := 0; i < half; i++ {
				a, b := z[off+i], z[off+i+half]*roots[i*fftSize/width]
				z[off+i], z[off+i+half] = a+b, a-b
			}
		}
	}
	var p [520]float64
	var total float64
	for i := range p {
		p[i] = real(z[i])*real(z[i]) + imag(z[i])*imag(z[i])
		if i >= 14 {
			total += p[i]
		}
	}
	peaks := make([]peak, 0, 24)
	for i := 14; i < len(p)-1; i++ {
		a, b, c := p[i-1], p[i], p[i+1]
		if b <= a || b < c || b < 0.0004*total {
			continue
		}
		// Interpolate the maximum of a parabola in log power.
		l, r := math.Log(max(a/b, 1e-12)), math.Log(max(c/b, 1e-12))
		peaks = append(peaks, peak{(float64(i) + 0.5*(l-r)/(l+r)) * binHz, b})
	}
	slices.SortFunc(peaks, func(a, b peak) int {
		if a.power > b.power {
			return -1
		}
		if a.power < b.power {
			return 1
		}
		return 0
	})
	return peaks, total
}

// Recover the fundamental even when the strongest peak is an overtone.
func pitch(pcm *[samples]int16) float64 {
	peaks, total := spectrum(pcm)
	if len(peaks) == 0 {
		return 0
	}
	main := peaks[0]
	// A Hann-windowed sinusoid spreads its energy across about three bins.
	// Low frequencies are more easily confused with steady room hum.
	concentration := main.power * 3 / total
	if concentration < 0.16 {
		return 0
	}
	var best, frequency float64
	// Try integer divisors of the strongest partial. Adjacent harmonics
	// distinguish a missing fundamental from its subharmonics.
	for n := 1; n <= 12; n++ {
		f := main.hz / float64(n)
		if f < 60 || f > 450 {
			continue
		}
		var score, support float64
		var harmonicPower float64
		for _, p := range peaks[1:min(len(peaks), 18)] {
			k := math.Round(p.hz / f)
			if k < 1 || k > 16 || k == float64(n) {
				continue
			}
			err := math.Abs(k*f - p.hz)
			if err > max(3.0, p.hz*0.006) {
				continue
			}
			weight := math.Sqrt(p.power / main.power)
			if p.hz < main.hz && weight < 0.2 {
				continue
			}
			if p.hz < 300 && weight < 0.3 {
				continue
			}
			if weight < 0.07 {
				continue
			}
			harmonicPower += p.power
			if math.Abs(k-float64(n)) == 1 {
				weight *= 1.6
			}
			score += weight
			support = max(support, weight)
		}
		if (main.hz < 300 && concentration < 0.55 || concentration < 0.24) &&
			(concentration+3*harmonicPower/total < 0.78 || harmonicPower < 0.3*main.power) {
			continue
		}
		if n == 1 && concentration > 0.78 {
			score += 0.075
		} else if support < 0.11 || concentration < .38 && score < .5 {
			continue
		}
		score /= 1 + 0.12*float64(n)
		if score > best {
			frequency = f
			best = score
		}
	}
	return frequency
}
