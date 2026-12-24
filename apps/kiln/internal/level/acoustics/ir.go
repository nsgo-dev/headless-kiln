package acoustics

import (
	"bytes"
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasfx"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// Impulse response defaults and limits.
const (
	DefaultIROrder    = 10
	MaxIROrder        = 30
	DefaultIRChannels = 2
	DefaultIRRate     = 48000
	// MinIRRate keeps an octave above the 8 kHz band edge below Nyquist, where the high band's decay is measured.
	MinIRRate     = 32000
	MaxIRRate     = 192000
	DefaultIRBits = 24
	DefaultIRSeed = 1
	MaxIRSeconds  = 30
	// AutoIRSecondsCap caps the automatic length, 1.5 times the room's longest band RT60.
	AutoIRSecondsCap = 10
	// MinIRSeconds is the shortest automatic length.
	MinIRSeconds = 0.1
)

const (
	// irPeak is the peak an impulse response is normalized to, -1 dBFS.
	irPeak = 0.8912509381337456
	// lowEdge and highEdge split the bands as Steam Audio does.
	lowEdge  = 800.0
	highEdge = 8000.0
	// decayK is 3 ln 10: an amplitude of exp(-decayK t / T) falls 60 dB in T seconds.
	decayK = 3 * math.Ln10
	// fadeIn is how long the late tail takes to fade in before the mixing time, in seconds.
	fadeIn = 0.005
	// panWidth scales how far a reflection's direction pans it between the stereo channels.
	panWidth = 0.5
)

// irSource and irListener place the source and the listener in a room's box, as fractions of its size from its minimum corner: apart, off the centre and off each other's planes, so no two walls give a reflection at the same time.
var (
	irSource   = [3]float64{0.3, 0.4, 0.35}
	irListener = [3]float64{0.7, 0.5, 0.6}
)

// IROptions configures RoomImpulseResponse.
type IROptions struct {
	// Order is the highest reflection order the image sources reach.
	Order int
	// Channels is 1 for mono or 2 for stereo, whose late tails are decorrelated.
	Channels   int
	SampleRate int
	// Bits is the WAV sample depth, 16 or 24.
	Bits int
	// Seconds is the length, or 0 for 1.5 times the room's longest band RT60 between MinIRSeconds and AutoIRSecondsCap.
	Seconds float64
	// Seed seeds the late tail's noise, together with the room's ID.
	Seed uint64
}

// DefaultIROptions returns the defaults of `kiln acoustics -ir`.
func DefaultIROptions() IROptions {
	return IROptions{Order: DefaultIROrder, Channels: DefaultIRChannels, SampleRate: DefaultIRRate, Bits: DefaultIRBits, Seed: DefaultIRSeed}
}

// Validate reports the first option RoomImpulseResponse cannot use.
func (o IROptions) Validate() error {
	switch {
	case o.Order < 0 || o.Order > MaxIROrder:
		return fmt.Errorf("order is %d; it must lie in 0..%d", o.Order, MaxIROrder)
	case o.Channels != 1 && o.Channels != 2:
		return fmt.Errorf("channels is %d; it must be 1 or 2", o.Channels)
	case o.SampleRate < MinIRRate || o.SampleRate > MaxIRRate:
		return fmt.Errorf("sample rate is %d; it must lie in %d..%d", o.SampleRate, MinIRRate, MaxIRRate)
	case o.Bits != 16 && o.Bits != 24:
		return fmt.Errorf("bits is %d; it must be 16 or 24", o.Bits)
	case math.IsNaN(o.Seconds) || o.Seconds < 0 || o.Seconds > MaxIRSeconds || (o.Seconds > 0 && o.Seconds < 0.01):
		return fmt.Errorf("seconds is %v; it must be 0 (automatic) or lie in 0.01..%d", o.Seconds, MaxIRSeconds)
	}
	return nil
}

// RoomIR describes the convolution reverb impulse response of a room. Positions are metres in glTF's axes and times seconds.
type RoomIR struct {
	// File is the WAV, relative to the output directory and slash separated.
	File       string  `json:"file"`
	Channels   int     `json:"channels"`
	SampleRate int     `json:"sampleRate"`
	Bits       int     `json:"bits"`
	Seconds    float64 `json:"seconds"`
	Order      int     `json:"order"`
	Seed       uint64  `json:"seed"`
	// Source and Listener are where in the room's box the impulse is played and heard.
	Source   [3]float64 `json:"source"`
	Listener [3]float64 `json:"listener"`
	// Walls are the absorption of the box's faces the image sources reflect from, in the order -X, +X, -Y, +Y, -Z, +Z: the acoustic mesh's materials and the doorways in each face's plane, and the room's mean absorption where they leave the face uncovered.
	Walls [6]Bands `json:"walls"`
	// Reflections counts the image sources written as discrete reflections, the direct sound not included.
	Reflections int `json:"reflections"`
	// MixingTime is when, after the direct sound, the late tail takes over from the image sources: the arrival of the nearest image source above Order.
	MixingTime float64 `json:"mixingTime"`
	// RT60 is measured from the impulse response itself by Schroeder backward integration of each band's late tail (T20, from 5 to 25 dB below its level at MixingTime), to compare with the room's RT60 the tail was made to decay at.
	RT60 Bands `json:"rt60"`
}

// Reflection is one image source of an impulse response.
type Reflection struct {
	// Time is the arrival after the direct sound, Distance the path length.
	Time     float64
	Distance float64
	Order    int
	// Gain is the amplitude relative to the direct sound in each band: the distance's 1/r and the reflection coefficient of every wall on the path.
	Gain Bands
	// Pan is the lateral direction of arrival along X, -1 to 1.
	Pan float64
}

// ImpulseResponse is a room's generated impulse response, a WAV that NSGo Game's convolution bus effect (convolution: {ir, wet}) and other engines' convolution reverbs load.
type ImpulseResponse struct {
	Buf  *audioconv.Buffer
	Info RoomIR
	// Reflections are the direct sound, first, and the image sources written before the mixing time, by arrival.
	Reflections []Reflection
}

// IRFile names the impulse response of room r of the level stem.
func IRFile(stem string, r *Room) string { return stem + "." + safeName(r.Name) + ".ir.wav" }

// WAV encodes ir at its bit depth.
func (ir *ImpulseResponse) WAV() ([]byte, error) {
	var b bytes.Buffer
	if err := mediasfx.EncodeWAV(&b, ir.Buf, ir.Info.Bits); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// RoomImpulseResponse generates the convolution reverb impulse response of lv.Rooms[room]: the direct impulse at time 0, the early reflections of an image-source pass over the room's box up to o.Order, each filtered by the absorption of the walls it reflects from, and from the mixing time on a late tail of noise whose low, mid and high bands decay at the room's RT60 in each band, at the level the image sources' density would carry it. The bands are split by zero-phase complementary filters at 800 Hz and 8 kHz, so a sound the same in all bands passes unchanged. The result is normalized to a -1 dBFS peak, and its bytes depend only on lv, room and o within one GOARCH.
func RoomImpulseResponse(lv *Level, room int, o IROptions) (*ImpulseResponse, error) {
	if err := o.Validate(); err != nil {
		return nil, fmt.Errorf("acoustics: impulse response: %w", err)
	}
	if room < 0 || room >= len(lv.Rooms) {
		return nil, fmt.Errorf("acoustics: impulse response: no room %d", room)
	}
	r := &lv.Rooms[room]
	var lo, size, src, lis [3]float64
	for k := range 3 {
		lo[k], size[k] = r.Bounds.Min[k], r.Bounds.Max[k]-r.Bounds.Min[k]
		if !(size[k] > 0) {
			return nil, fmt.Errorf("acoustics: impulse response: room %s has a flat box", r.Name)
		}
		if !(r.RT60[k] > 0) {
			return nil, fmt.Errorf("acoustics: impulse response: room %s has no RT60 in band %d", r.Name, k)
		}
		src[k], lis[k] = size[k]*irSource[k], size[k]*irListener[k]
	}
	seconds := o.Seconds
	if seconds == 0 {
		seconds = clamp(1.5*math.Max(r.RT60[0], math.Max(r.RT60[1], r.RT60[2])), MinIRSeconds, AutoIRSecondsCap)
	}
	rate := float64(o.SampleRate)
	frames := int(math.Ceil(seconds * rate))
	walls := wallAbsorption(lv, r)
	refl, mixDist := imageSources(size, src, lis, walls, o.Order)
	d0 := refl[0].Distance
	mix := (mixDist - d0) / SpeedOfSound

	// Each band and channel is built on its own, padded so the zero-phase filters have room to ring before time 0 and after the end.
	pad := o.SampleRate / 50
	n := pad + frames + pad
	var bands [3][][]float64
	for b := range bands {
		bands[b] = make([][]float64, o.Channels)
		for c := range o.Channels {
			bands[b][c] = make([]float64, n)
		}
	}
	chanGain := func(pan float64, c int) float64 {
		if o.Channels == 1 {
			return 1
		}
		if c == 0 {
			return math.Sqrt(1 - panWidth*pan)
		}
		return math.Sqrt(1 + panWidth*pan)
	}
	for _, rf := range refl {
		pos := float64(pad) + rf.Time*rate
		i := int(math.Floor(pos))
		f := pos - float64(i)
		if i >= pad+frames {
			continue
		}
		for c := range o.Channels {
			g := chanGain(rf.Pan, c)
			for b := range 3 {
				a := rf.Gain[b] * g
				bands[b][c][i] += a * (1 - f)
				if i+1 < n {
					bands[b][c][i+1] += a * f
				}
			}
		}
	}
	// The image lattice of a box of volume V holds 4π d² c dt / V images arriving in dt, each of energy (d0/d)², so the reflections carry 4π c d0² / V of the direct sound's energy per second before absorption.
	sigma := math.Sqrt(4*math.Pi*SpeedOfSound*d0*d0/(size[0]*size[1]*size[2]*rate)) * math.Sqrt(3)
	start := max(0, int(math.Floor((mix-fadeIn)*rate)))
	for c := range o.Channels {
		rng := rand.New(rand.NewPCG(o.Seed, uint64(r.ID)<<8|uint64(c)))
		for j := start; j < frames; j++ {
			t := float64(j) / rate
			w := 1.0
			if t < mix {
				w = 0.5 - 0.5*math.Cos(math.Pi*(t-(mix-fadeIn))/fadeIn)
			}
			u := (2*rng.Float64() - 1) * sigma * w
			ta := t + d0/SpeedOfSound
			for b := range 3 {
				bands[b][c][pad+j] += u * math.Exp(-decayK*ta/r.RT60[b])
			}
		}
	}

	out := make([]float64, frames*o.Channels)
	peak := 0.0
	for c := range o.Channels {
		low := bandLow(bands[0][c], rate)
		mid := bandMid(bands[1][c], rate)
		high := bandHigh(bands[2][c], rate)
		for j := range frames {
			v := low[pad+j] + mid[pad+j] + high[pad+j]
			out[j*o.Channels+c] = v
			peak = math.Max(peak, math.Abs(v))
		}
	}
	if peak > 0 {
		g := irPeak / peak
		for i := range out {
			out[i] *= g
		}
	}
	buf := &audioconv.Buffer{SampleRate: o.SampleRate, Channels: o.Channels, Samples: out}
	info := RoomIR{
		Channels: o.Channels, SampleRate: o.SampleRate, Bits: o.Bits, Seconds: round6(float64(frames) / rate), Order: o.Order, Seed: o.Seed,
		Source: round3v(add3(lo, src)), Listener: round3v(add3(lo, lis)), Reflections: len(refl) - 1, MixingTime: round6(mix),
		RT60: round3v(MeasureRT60(buf, mix)),
	}
	for f := range walls {
		info.Walls[f] = round3v(walls[f])
	}
	return &ImpulseResponse{Buf: buf, Info: info, Reflections: refl}, nil
}

func add3(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

// imageSources returns the direct sound and the image sources of a box of size from the source src to the listener lis, both relative to the box's minimum corner, up to order reflections, by arrival, and the distance of the nearest image source above order, before which the list is complete.
func imageSources(size, src, lis [3]float64, walls [6]Bands, order int) ([]Reflection, float64) {
	// Along one axis, the image 2mL + s reflects |m| times off each wall, and 2mL - s |m-1| times off the low wall and |m| off the high one.
	type axisImage struct {
		x      float64
		lo, hi int
	}
	m := order/2 + 3
	var axes [3][]axisImage
	for k := range 3 {
		for i := -m; i <= m; i++ {
			a := absInt(i)
			axes[k] = append(axes[k], axisImage{2*float64(i)*size[k] + src[k], a, a}, axisImage{2*float64(i)*size[k] - src[k], absInt(i - 1), a})
		}
	}
	var beta [6]Bands
	for f := range walls {
		for b := range 3 {
			beta[f][b] = math.Sqrt(1 - clamp(walls[f][b], 0, 1))
		}
	}
	var out []Reflection
	mixDist := math.Inf(1)
	d0 := 0.0
	for k := range 3 {
		d0 += (src[k] - lis[k]) * (src[k] - lis[k])
	}
	d0 = math.Sqrt(d0)
	for _, ax := range axes[0] {
		for _, ay := range axes[1] {
			for _, az := range axes[2] {
				img := [3]axisImage{ax, ay, az}
				ord, d2 := 0, 0.0
				for k, a := range img {
					ord += a.lo + a.hi
					d2 += (a.x - lis[k]) * (a.x - lis[k])
				}
				if ord > order+2 {
					continue
				}
				d := math.Sqrt(d2)
				if ord > order {
					mixDist = math.Min(mixDist, d)
					continue
				}
				rf := Reflection{Distance: d, Order: ord, Pan: (ax.x - lis[0]) / d}
				for b := range 3 {
					g := d0 / d
					for k, a := range img {
						g *= math.Pow(beta[2*k][b], float64(a.lo)) * math.Pow(beta[2*k+1][b], float64(a.hi))
					}
					rf.Gain[b] = g
				}
				if ord == 0 {
					rf.Pan = 0
				}
				out = append(out, rf)
			}
		}
	}
	out = slices.DeleteFunc(out, func(rf Reflection) bool { return rf.Order > 0 && rf.Distance >= mixDist })
	// A reflected path is always longer than the direct one, so the direct sound sorts first.
	slices.SortStableFunc(out, func(a, b Reflection) int { return cmp.Compare(a.Distance, b.Distance) })
	for i := range out {
		out[i].Time = (out[i].Distance - d0) / SpeedOfSound
	}
	return out, mixDist
}

func absInt(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

// wallAbsorption is the absorption of each face of r's box, -X, +X, -Y, +Y, -Z, +Z: the acoustic mesh's triangles that lie in the face's plane, within a portal cell, facing along its axis, and the room's doorways in that plane, which absorb everything; the room's mean absorption covers whatever of the face they leave open.
func wallAbsorption(lv *Level, r *Room) [6]Bands {
	lo, hi := r.Bounds.Min, r.Bounds.Max
	tol := math.Max(lv.CellSize, 0.05)
	var area [6]float64
	var absorb [6]Bands
	addFace := func(k int, c [3]float64, a float64, alpha Bands, tol float64) {
		for j := range 3 {
			if j != k && (c[j] < lo[j]-tol || c[j] > hi[j]+tol) {
				return
			}
		}
		for side, plane := range [2]float64{lo[k], hi[k]} {
			if math.Abs(c[k]-plane) <= tol {
				f := 2*k + side
				area[f] += a
				for b := range 3 {
					absorb[f][b] += a * alpha[b]
				}
			}
		}
	}
	if m := lv.Mesh; m != nil {
		for ti, pm := range m.TriMaterial {
			idx := m.Indices[3*ti : 3*ti+3]
			t := [3][3]float64{m.Positions[idx[0]], m.Positions[idx[1]], m.Positions[idx[2]]}
			n, a := normalArea(t)
			if !(a > 0) || pm < 0 || pm >= len(lv.Presets) {
				continue
			}
			c := [3]float64{(t[0][0] + t[1][0] + t[2][0]) / 3, (t[0][1] + t[1][1] + t[2][1]) / 3, (t[0][2] + t[1][2] + t[2][2]) / 3}
			for k := range 3 {
				if math.Abs(n[k]) >= 0.9 {
					addFace(k, c, a, lv.Presets[pm].Absorption, tol)
				}
			}
		}
	}
	for _, pi := range r.Portals {
		if pi < 0 || pi >= len(lv.Portals) {
			continue
		}
		p := lv.Portals[pi]
		for k := range 3 {
			if math.Abs(p.Normal[k]) >= 0.9 {
				addFace(k, p.Center, p.Width*p.Height, Bands{1, 1, 1}, math.Max(tol, p.Depth))
			}
		}
	}
	var out [6]Bands
	for f := range out {
		k := f / 2
		face := 1.0
		for j := range 3 {
			if j != k {
				face *= hi[j] - lo[j]
			}
		}
		rest := math.Max(0, face-area[f])
		total := area[f] + rest
		for b := range 3 {
			out[f][b] = r.Absorption[b]
			if total > 0 {
				out[f][b] = clamp((absorb[f][b]+rest*r.Absorption[b])/total, 0, 1)
			}
		}
	}
	return out
}

// MeasureRT60 measures the reverberation time of buf in each band by Schroeder backward integration of its energy, summed over its channels, in an octave inside the band (250 Hz, 2.5 kHz and 11 kHz up to 0.45 of the sample rate, clear of the band edges): the T20 slope from 5 to 25 dB below the decay curve's level at from seconds, extrapolated to 60 dB. A band whose decay does not fall that far measures 0.
func MeasureRT60(buf *audioconv.Buffer, from float64) Bands {
	rate := float64(buf.SampleRate)
	pad := buf.SampleRate / 50
	var out Bands
	for b := range 3 {
		energy := octaveEnergy(buf, b, pad)
		n := len(energy)
		// Backward integration: edc[j] is the energy from j to the end.
		edc := make([]float64, n+1)
		for j := n - 1; j >= 0; j-- {
			edc[j] = edc[j+1] + energy[j]
		}
		s0 := min(max(pad+int(math.Round(from*rate)), 0), n-1)
		if !(edc[s0] > 0) {
			continue
		}
		ref := 10 * math.Log10(edc[s0])
		// Least squares of the decay in dB against time over 5 to 25 dB down.
		var sn, st, sl, stt, stl float64
		reached := false
		for j := s0; j < n && edc[j] > 0; j++ {
			l := 10*math.Log10(edc[j]) - ref
			if l > -5 {
				continue
			}
			if l < -25 {
				reached = true
				break
			}
			t := float64(j) / rate
			sn++
			st += t
			sl += l
			stt += t * t
			stl += t * l
		}
		den := sn*stt - st*st
		if !reached || sn < 2 || den == 0 {
			continue
		}
		if slope := (sn*stl - st*sl) / den; slope < 0 {
			out[b] = -60 / slope
		}
	}
	return out
}

// octaveEnergy is the energy of buf summed over its channels in band b's measuring octave, padded with pad frames of silence at both ends for the zero-phase filters.
func octaveEnergy(buf *audioconv.Buffer, b, pad int) []float64 {
	rate := float64(buf.SampleRate)
	octaves := [3][2]float64{{250 / math.Sqrt2, 250 * math.Sqrt2}, {2500 / math.Sqrt2, 2500 * math.Sqrt2}, {11000, math.Min(22000, 0.45*rate)}}
	ch := buf.Channels
	frames := len(buf.Samples) / ch
	n := pad + frames + pad
	energy := make([]float64, n)
	for c := range ch {
		x := make([]float64, n)
		for j := range frames {
			x[pad+j] = buf.Samples[j*ch+c]
		}
		y := zeroPhaseLowPass(sub(x, zeroPhaseLowPass(x, octaves[b][0], rate)), octaves[b][1], rate)
		for j, v := range y {
			energy[j] += v * v
		}
	}
	return energy
}

func sub(a, b []float64) []float64 {
	out := make([]float64, len(a))
	for i := range a {
		out[i] = a[i] - b[i]
	}
	return out
}

// bandLow, bandMid and bandHigh keep one band of x; they add up to x.
func bandLow(x []float64, rate float64) []float64 { return zeroPhaseLowPass(x, lowEdge, rate) }

func bandMid(x []float64, rate float64) []float64 {
	return zeroPhaseLowPass(sub(x, zeroPhaseLowPass(x, lowEdge, rate)), highEdge, rate)
}

func bandHigh(x []float64, rate float64) []float64 {
	rest := sub(x, zeroPhaseLowPass(x, lowEdge, rate))
	return sub(rest, zeroPhaseLowPass(rest, highEdge, rate))
}

// zeroPhaseLowPass runs a fourth-order Butterworth low-pass at fc forward and then backward over x, so its response is the filter's squared magnitude with no phase shift, and x minus it is the matching high-pass.
func zeroPhaseLowPass(x []float64, fc, rate float64) []float64 {
	y := slices.Clone(x)
	// The two sections of a fourth-order Butterworth filter have Q = 1 / (2 cos(π/8)) and 1 / (2 cos(3π/8)).
	qs := [2]float64{1 / (2 * math.Cos(math.Pi/8)), 1 / (2 * math.Cos(3*math.Pi/8))}
	for _, q := range qs {
		lowPassBiquad(y, fc, q, rate, false)
	}
	for _, q := range qs {
		lowPassBiquad(y, fc, q, rate, true)
	}
	return y
}

// lowPassBiquad filters x in place with the RBJ cookbook low-pass at fc and q, from the end when backward.
func lowPassBiquad(x []float64, fc, q, rate float64, backward bool) {
	w := 2 * math.Pi * fc / rate
	alpha := math.Sin(w) / (2 * q)
	cw := math.Cos(w)
	a0 := 1 + alpha
	b0 := (1 - cw) / 2 / a0
	b1 := (1 - cw) / a0
	b2 := b0
	a1 := -2 * cw / a0
	a2 := (1 - alpha) / a0
	var x1, x2, y1, y2 float64
	n := len(x)
	for i := range n {
		j := i
		if backward {
			j = n - 1 - i
		}
		v := x[j]
		y := b0*v + b1*x1 + b2*x2 - a1*y1 - a2*y2
		x2, x1 = x1, v
		y2, y1 = y1, y
		x[j] = y
	}
}
