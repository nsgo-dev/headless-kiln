package animwarp

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Auto-detection kinds.
const (
	AutoContact = "contact"
	AutoLunge   = "lunge"
)

// DetectOptions tunes auto-detection; zero values take the defaults.
type DetectOptions struct {
	// Effectors are the joints a contact can plant, default DefaultEffectors.
	Effectors []string
	// MinHeight is how far above the lowest point any effector reaches a plant must be to count as on a raised surface, default 0.3 m.
	MinHeight float64
	// LungeSpeed is the least peak ground speed of the root, in m/s, that counts as a lunge, default 1.5.
	LungeSpeed float64
	// Effector is the joint whose position at a lunge's end is its target offset, such as the striking hand; empty targets the root.
	Effector string
}

// rootSpeeds is the root's ground speed at each track sample, by central differences.
func rootSpeeds(tr *Track) []float64 {
	n := len(tr.Times)
	out := make([]float64, n)
	for k := range n {
		a, b := max(0, k-1), min(n-1, k+1)
		if dt := tr.Times[b] - tr.Times[a]; dt > 0 {
			d := sub(tr.Pos[b], tr.Pos[a])
			out[k] = math.Hypot(d[0], d[2]) / dt
		}
	}
	return out
}

func speeds3(p [][3]float64, times []float64) []float64 {
	n := len(p)
	out := make([]float64, n)
	for k := range n {
		a, b := max(0, k-1), min(n-1, k+1)
		if dt := times[b] - times[a]; dt > 0 {
			d := sub(p[b], p[a])
			out[k] = math.Sqrt(d[0]*d[0]+d[1]*d[1]+d[2]*d[2]) / dt
		}
	}
	return out
}

func numbered(base string, i int) string {
	if i == 0 {
		return base
	}
	return fmt.Sprintf("%s_%d", base, i+1)
}

// DetectContact finds the windows of a vault, climb or mantle: each phase where hands or feet plant on a raised surface, a stretch in which an effector held above MinHeight stays still while the body travels on. A window runs from the end of the previous phase, or the clip's start, to the moment the phase's first effector plants, so the warp brings the body to the surface, and its target offset is the mean plant point of the phase's effectors relative to the root then. It warps xy, z and yaw.
func (c *Clip) DetectContact(o DetectOptions) ([]Window, []string, error) {
	effectors := o.Effectors
	if len(effectors) == 0 {
		effectors = DefaultEffectors(c.doc)
	}
	if len(effectors) == 0 {
		return nil, nil, fmt.Errorf("clip %q: no hand or foot joints found for contact detection; name them with -effectors", c.Name)
	}
	minH := o.MinHeight
	if minH <= 0 {
		minH = 0.3
	}
	pos, err := c.JointPositions(effectors)
	if err != nil {
		return nil, nil, err
	}
	tr := c.Track
	times := tr.Times
	n := len(times)
	ground := math.Inf(1)
	for _, p := range pos {
		for _, q := range p {
			ground = min(ground, q[1])
		}
	}
	vr := rootSpeeds(tr)
	peak := slices.Max(vr)
	var notes []string
	if peak < 1e-3 {
		return nil, []string{fmt.Sprintf("clip %q: the root does not travel, so nothing plants while the body moves on", c.Name)}, nil
	}
	stillTol := max(0.05, 0.15*peak)
	type span struct {
		e, s, t int
	}
	var spans []span
	for e, p := range pos {
		ve := speeds3(p, times)
		planted := func(k int) bool {
			return ve[k] <= stillTol && p[k][1] >= ground+minH && vr[k] >= 0.2*peak
		}
		for k := 0; k < n; {
			if !planted(k) {
				k++
				continue
			}
			s := k
			for k < n && planted(k) {
				k++
			}
			if k-s >= 3 {
				spans = append(spans, span{e, s, k - 1})
			}
		}
	}
	slices.SortFunc(spans, func(a, b span) int { return a.s - b.s })
	// Merge the effectors' plants into phases.
	type phase struct {
		s, t  int
		plant map[int]int // effector -> plant frame
	}
	var phases []phase
	for _, sp := range spans {
		if len(phases) > 0 && sp.s <= phases[len(phases)-1].t {
			ph := &phases[len(phases)-1]
			ph.t = max(ph.t, sp.t)
			if _, ok := ph.plant[sp.e]; !ok {
				ph.plant[sp.e] = sp.s
			}
			continue
		}
		phases = append(phases, phase{s: sp.s, t: sp.t, plant: map[int]int{sp.e: sp.s}})
	}
	var out []Window
	prev := 0
	for _, ph := range phases {
		s0 := prev
		prev = ph.t
		start, end := times[s0], times[ph.s]
		if ph.s-s0 < 2 {
			notes = append(notes, fmt.Sprintf("clip %q: a contact at %gs plants too soon after the previous one to warp toward", c.Name, r6(end)))
			continue
		}
		var names []string
		var mean [3]float64
		keys := make([]int, 0, len(ph.plant))
		for e := range ph.plant {
			keys = append(keys, e)
		}
		slices.Sort(keys)
		for _, e := range keys {
			names = append(names, effectors[e])
			q := pos[e][ph.plant[e]]
			for i := range mean {
				mean[i] += q[i] / float64(len(keys))
			}
		}
		w := Window{Target: numbered(AutoContact, len(out)), Start: r6(start), End: r6(end), Warp: []string{CompXY, CompZ, CompYaw}, Source: SourceContact, Effectors: names}
		d := tr.Delta(w.Start, w.End)
		w.RootDelta = Delta{Translation: [3]float64{r6(d.Translation[0]), r6(d.Translation[1]), r6(d.Translation[2])}, YawDegrees: r6(deg(d.Yaw))}
		w.TargetOffset = c.localOffset(mean, w.End)
		out = append(out, w)
	}
	if len(out) == 0 && len(notes) == 0 {
		notes = append(notes, fmt.Sprintf("clip %q: no %s plants still at least %gm up while the body travels", c.Name, strings.Join(effectors, ", "), minH))
	}
	return out, notes, nil
}

// DetectLunge finds the windows of an attack lunge: each run of high root ground speed before impact, frames at half the clip's peak speed or more around a peak of at least LungeSpeed that is also 1.5 times the clip's median speed, so a steady run cycle is not a lunge. A window runs from where the root speeds up past half the peak to where it slows below it, the impact; it warps xy and yaw, leaving height as authored.
func (c *Clip) DetectLunge(o DetectOptions) ([]Window, []string, error) {
	minPeak := o.LungeSpeed
	if minPeak <= 0 {
		minPeak = 1.5
	}
	tr := c.Track
	vr := rootSpeeds(tr)
	peak := slices.Max(vr)
	sorted := slices.Clone(vr)
	slices.Sort(sorted)
	median := sorted[len(sorted)/2]
	if peak < minPeak || peak < 1.5*median {
		return nil, []string{fmt.Sprintf("clip %q: the root peaks at %.2f m/s against a median of %.2f m/s, short of a lunge (%.2f m/s and 1.5 times the median)", c.Name, peak, median, minPeak)}, nil
	}
	thr := 0.5 * peak
	var effectors []string
	if o.Effector != "" {
		effectors = []string{o.Effector}
	}
	var out []Window
	n := len(vr)
	for k := 0; k < n; {
		if vr[k] < thr {
			k++
			continue
		}
		s := k
		runPeak := 0.0
		for k < n && vr[k] >= thr {
			runPeak = max(runPeak, vr[k])
			k++
		}
		e := min(k, n-1)
		if runPeak < minPeak || e <= s {
			continue
		}
		w := Window{Target: numbered(AutoLunge, len(out)), Start: r6(tr.Times[s]), End: r6(tr.Times[e]), Warp: []string{CompXY, CompYaw}, Source: SourceLunge}
		if err := c.Measure(&w, effectors); err != nil {
			return nil, nil, err
		}
		out = append(out, w)
	}
	return out, nil, nil
}
