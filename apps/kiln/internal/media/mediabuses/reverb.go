package mediabuses

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

// The constants of NSGo Game's reverb (sound.Reverb, pkg/sound/dsp.go): a Freeverb whose eight comb filters feed back offsetRoom + scaleRoom·roomSize through a one-pole low-pass with pole scaleDamp·damping.
const (
	// combDelay is the mean of the comb delays, 1116 to 1617 frames at 44.1 kHz, scaled with the rate so it is the same in seconds at every rate.
	combDelay  = (1116.0 + 1188 + 1277 + 1356 + 1422 + 1491 + 1557 + 1617) / 8 / 44100
	offsetRoom = 0.7
	scaleRoom  = 0.28
	scaleDamp  = 0.4
)

// The frequencies standing for the mid (800 Hz to 8 kHz) and high (above 8 kHz) bands of a kiln acoustics report: the mid band's geometric centre and the octave above the high band's edge.
const (
	midHz  = 2529.8221281347035
	highHz = 11313.708498984761
)

// ReverbWet is the wet level of the reverb on a send bus: fully wet, so the bus returns only the reverb, as an auxiliary send bus does, and a sound zone's reverbSend alone sets how much of it a sound gets. NSGo Game's reverb mixes dry·(1-wet) with the reverb·3·wet, so a lower wet would also send the dry sound back into the mix.
const ReverbWet = 1.0

// MixRate is the rate in Hz the reverbs are fitted at: NSGo Game's SoftwareMixer runs its bus effects at its own rate, 48 kHz by default, whatever the clips' rate.
const MixRate = 48000

// ReverbFit is the reverb FitReverb fitted to a room. RT60 is the room's low, mid and high band RT60 in seconds, as the report gives it, and Decay the times NSGo Game's reverb decays in with the rounded parameters.
type ReverbFit struct {
	Room     string     `json:"room"`
	RT60     [3]float64 `json:"rt60"`
	RoomSize float64    `json:"roomSize"`
	Damping  float64    `json:"damping"`
	Wet      float64    `json:"wet"`
	Decay    [3]float64 `json:"decay"`
	Clamped  []Clamp    `json:"clamped,omitempty"`
}

// Clamp is a reverb parameter the room's decay would put out of the runtime's range, and the finding about it.
type Clamp struct {
	Param   string `json:"param"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

// loopMag is the gain of the comb filters' damping low-pass at w radians per sample with pole p: (1-p) / |1 - p·e^(-iw)|.
func loopMag(w, p float64) float64 {
	return (1 - p) / math.Sqrt(1-2*p*math.Cos(w)+p*p)
}

// decayOf is the time a comb loop of gain g takes to fall by 60 dB.
func decayOf(g float64) float64 {
	if g >= 1 {
		return math.Inf(1)
	}
	return -3 * combDelay / math.Log10(g)
}

// FitReverb finds NSGo Game reverb parameters whose comb filters decay by 60 dB in the room's mid-band RT60 at the mid band and in its high-band RT60 at the high band, for a mixer at rate Hz. Freeverb has no control of its own over the low band, which decays at the undamped comb gain, a little longer than the mid band. A decay the reverb cannot reach is clamped to its range and reported in Clamped.
func FitReverb(room string, rt60 [3]float64, rate int) (*ReverbFit, error) {
	for _, v := range rt60[1:] {
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return nil, errors.New("the mid and high band RT60 must be positive seconds")
		}
	}
	fs := float64(rate)
	wm := 2 * math.Pi * min(midHz, 0.45*fs) / fs
	wh := 2 * math.Pi * min(highHz, 0.45*fs) / fs
	gm := math.Pow(10, -3*combDelay/rt60[1])
	gh := math.Pow(10, -3*combDelay/rt60[2])
	fit := &ReverbFit{Room: room, RT60: rt60, Wet: ReverbWet}

	// The damping sets how much faster the highs die than the mids: the high band's loop gain over the mid band's is gh/gm, and it falls as the pole grows.
	pole := 0.0
	if want := gh / gm; want < 1 {
		ratio := func(p float64) float64 { return loopMag(wh, p) / loopMag(wm, p) }
		if ratio(scaleDamp) > want {
			pole = scaleDamp
			strongest := decayOf(gm * loopMag(wh, scaleDamp) / loopMag(wm, scaleDamp))
			fit.Clamped = append(fit.Clamped, Clamp{Param: "damping", Message: fmt.Sprintf("room %q loses its highs in %.2f s, faster than NSGo Game's reverb at its strongest damping of 1, which takes %.2f s against its %.2f s mid band, so the reverb sounds brighter than the room", room, rt60[2], strongest, rt60[1]), Fix: "accept damping 1, or add a lowPass after the reverb on its bus"})
		} else {
			lo, hi := 0.0, scaleDamp
			for range 60 {
				mid := (lo + hi) / 2
				if ratio(mid) > want {
					lo = mid
				} else {
					hi = mid
				}
			}
			pole = (lo + hi) / 2
		}
	}
	g := gm / loopMag(wm, pole)
	size := (g - offsetRoom) / scaleRoom
	switch {
	case size < 0:
		size = 0
		fit.Clamped = append(fit.Clamped, Clamp{Param: "roomSize", Message: fmt.Sprintf("room %q's mid-band RT60 of %.2f s is shorter than the %.2f s NSGo Game's reverb decays in at its smallest roomSize of 0", room, rt60[1], decayOf(offsetRoom*loopMag(wm, pole))), Fix: "accept roomSize 0: the sound zones' sends level the longer tail to the room's reverberant energy"})
	case size > 1:
		size = 1
		fit.Clamped = append(fit.Clamped, Clamp{Param: "roomSize", Message: fmt.Sprintf("room %q's mid-band RT60 of %.2f s is longer than the %.2f s NSGo Game's reverb decays in at its largest roomSize of 1", room, rt60[1], decayOf((offsetRoom+scaleRoom)*loopMag(wm, pole))), Fix: "accept roomSize 1, or render the room's tail with kiln acoustics -ir and play it as a sound"})
	}
	fit.RoomSize = round(size, 3)
	fit.Damping = round(pole/scaleDamp, 3)
	gr := offsetRoom + scaleRoom*fit.RoomSize
	pr := scaleDamp * fit.Damping
	fit.Decay = [3]float64{round(decayOf(gr), 3), round(decayOf(gr*loopMag(wm, pr)), 3), round(decayOf(gr*loopMag(wh, pr)), 3)}
	return fit, nil
}

// ReverbEnergy is the energy NSGo Game's reverb with these parameters returns for a unit impulse, run as its SoftwareMixer runs it at rate Hz on one channel: the sum of the squared samples after the first, which holds only the dry part, until even the slowest comb has fallen over 75 dB. A sound zone's reverbSend scales the reverb's amplitude, so the reverb returns reverbSend² times this energy for the sound's own.
func ReverbEnergy(roomSize, damping, wet float64, rate int) float64 {
	fx, ok := sound.Reverb(roomSize, damping, wet).(sound.StatefulBusEffect)
	if !ok || rate <= 0 {
		return 0
	}
	g := offsetRoom + scaleRoom*min(max(roomSize, 0), 1)
	secs := min(1.5*decayOf(g)+0.1, 30)
	buf := make([]float32, int(secs*float64(rate)))
	buf[0] = 1
	fx.Instance(rate, 1).Process(buf)
	var e float64
	for _, v := range buf[1:] {
		e += float64(v) * float64(v)
	}
	return e
}
