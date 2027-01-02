package clibakemaps

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const (
	// suggestDepthFactor scales a region's depth into the DELTA suggested for the numbers that can close it, so the search has room past the measured gap; suggestMinPixels is the least DELTA, in pixels of the view, so a shallow region still gets a range the masks resolve.
	suggestDepthFactor = 1.5
	suggestMinPixels   = 2
	// suggestMinAxis is the least share of a region's direction on a world axis for the primitive's position and size on that axis to be suggested.
	suggestMinAxis = 0.3
)

// fitSuggestion is the -vary flags kiln compare -suggest and kiln fit -auto derive from the regions where the silhouettes disagree, and the numbers they considered but left out.
type fitSuggestion struct {
	Vary    []string      `json:"vary"`
	Skipped []suggestSkip `json:"skipped,omitempty"`
}

// suggestSkip is a number the suggestion left out and why: kiln fit could not vary it, or the 64 numbers were already named.
type suggestSkip struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// suggestCand is one suggested path and its DELTA in metres.
type suggestCand struct {
	Path  string  `json:"-" yaml:"-" xml:"-"`
	Delta float64 `json:"-" yaml:"-" xml:"-"`
}

// suggestVary derives bounded -vary flags from the regions of views, compared against the sculpt doc parsed from data: for each region, the primitive its part names first (and the second when it is within a pixel as near), with a repeat's copy standing for its primitive, gets its position on the world axes the region's direction runs along and its size there, each with a DELTA of 1.5 times the region's depth and at least 2 pixels. A number several regions name keeps the largest DELTA. Paths kiln fit refuses (a snapped anchor, a key the file does not write) are skipped with the reason, and so is everything past limit numbers. The order is the regions' (views in file order, each view's regions largest first), so the result does not depend on anything but the input.
func SuggestVary(doc *scenesculpt.SculptDoc, data []byte, views []CompareView, limit int) fitSuggestion {
	var cands []suggestCand
	at := map[string]int{}
	add := func(path string, delta float64) {
		if i, ok := at[path]; ok {
			cands[i].Delta = max(cands[i].Delta, delta)
			return
		}
		at[path] = len(cands)
		cands = append(cands, suggestCand{path, delta})
	}
	for _, v := range views {
		for _, r := range v.Regions {
			if r.Part == nil || len(r.Part.Primitives) == 0 {
				continue
			}
			delta := max(suggestDepthFactor*r.Depth, suggestMinPixels*v.MetresPerPixel)
			// The region's axes: those its direction runs along, or both of the view's when it has none.
			var axes []int
			for c, name := range [3]string{"x", "y", "z"} {
				if d, ok := r.Direction[name]; ok && math.Abs(d) >= suggestMinAxis {
					axes = append(axes, c)
				}
			}
			if len(r.Direction) == 0 {
				for _, name := range []string{v.Axes.Right, v.Axes.Up} {
					axes = append(axes, int(strings.TrimLeft(name, "+-")[0]-'x'))
				}
			}
			near := r.Part.Primitives
			for k, n := range near[:min(2, len(near))] {
				if k == 1 && math.Abs(n.Distance)-math.Abs(near[0].Distance) > v.MetresPerPixel {
					break
				}
				i, ok := suggestPrimIndex(n.Path)
				if !ok || i >= len(doc.Primitives) {
					continue
				}
				for _, c := range SuggestPrimPaths(doc, i, axes, delta) {
					add(c.Path, c.Delta)
				}
			}
		}
	}
	out := fitSuggestion{Vary: []string{}}
	count := 0
	for _, c := range cands {
		params, err := scenesculpt.ResolveSculptParams(doc, data, c.Path)
		switch {
		case err != nil:
			out.Skipped = append(out.Skipped, suggestSkip{c.Path, err.Error()})
		case count+len(params) > limit:
			out.Skipped = append(out.Skipped, suggestSkip{c.Path, fmt.Sprintf("kiln fit varies at most %d numbers at a time", FitMaxParams)})
		default:
			count += len(params)
			out.Vary = append(out.Vary, c.Path+":"+strconv.FormatFloat(math.Ceil(c.Delta/FitRound-1e-9)*FitRound, 'f', -1, 64))
		}
	}
	return out
}

// suggestPrimIndex is i of "primitives[i]" or of a repeat's copy "primitives[i]#j".
func suggestPrimIndex(path string) (int, bool) {
	s, ok := strings.CutPrefix(path, "primitives[")
	if !ok {
		return 0, false
	}
	s, _, ok = strings.Cut(s, "]")
	if !ok {
		return 0, false
	}
	i, err := strconv.Atoi(s)
	return i, err == nil
}

// suggestPrimPaths is the position and size numbers of primitive i that move its surface along the world axes: its pos (a capsule's a and b, a tube's points' pos) and its radius, radii or size; for a tube's locks their scalp, lift and lengths, for a panel its pos and the last point of its wrap, and for a cover its plates' size and lift. A primitive written in a frame, or a turned ellipsoid or box, has axes of its own, so every component is suggested rather than the world axes'.
func SuggestPrimPaths(doc *scenesculpt.SculptDoc, i int, axes []int, delta float64) []suggestCand {
	p := &doc.Primitives[i]
	base := fmt.Sprintf("primitives[%d]", i)
	framed := p.Frame != ""
	for _, g := range doc.Groups {
		if p.Frame == "" && p.Group != "" && g.Name == p.Group && g.Frame != "" {
			framed = true
		}
	}
	turned := framed || p.Rot != [3]float64{}
	comps := func(field string, local bool, d float64) []suggestCand {
		if local {
			return []suggestCand{{base + "." + field, d}}
		}
		var out []suggestCand
		for _, c := range axes {
			out = append(out, suggestCand{fmt.Sprintf("%s.%s[%d]", base, field, c), d})
		}
		return out
	}
	var out []suggestCand
	if c := p.Cover; c != nil {
		// The body places a cover's plates; their size and lift are what moves their outline.
		if c.Size != 0 {
			out = append(out, suggestCand{base + ".cover.size", delta})
		}
		if c.Lift != nil {
			out = append(out, suggestCand{base + ".cover.lift", delta})
		}
		return out
	}
	switch strings.ToLower(strings.TrimSpace(p.Shape)) {
	case "sphere", "torus", "eye":
		out = append(comps("pos", framed, delta), suggestCand{base + ".radius", delta})
	case "ellipsoid":
		out = append(comps("pos", framed, delta), comps("radii", turned, delta)...)
	case "box":
		// size is the full extent, so closing a gap on one side takes twice the change of a half-axis.
		out = append(comps("pos", framed, delta), comps("size", turned, 2*delta)...)
	case "capsule":
		out = append(comps("a", framed, delta), comps("b", framed, delta)...)
		out = append(out, suggestCand{base + ".radius", delta})
		if p.RadiusB != 0 {
			out = append(out, suggestCand{base + ".radiusB", delta})
		}
	case "tube":
		if p.Locks != nil {
			// Locks are placed by their scalp: its size and the locks' lift and lengths move the hair's outline.
			out = append(out, suggestCand{base + ".locks.radii", delta}, suggestCand{base + ".locks.lift", delta}, suggestCand{base + ".locks.length", 2 * delta})
			break
		}
		out = append(comps("points[*].pos", turned, delta), suggestCand{base + ".points[*].radius", delta})
	case "band", "wing", "fan":
		out = comps("pos", turned, delta)
	case "beard":
		for n := range p.Tips {
			out = append(out, suggestCand{fmt.Sprintf("%s.tips[%d]", base, n), delta})
		}
	case "panel":
		out = comps("pos", turned, delta)
		if n := len(p.Wrap); n > 0 {
			// The wrap's last point sets how far a skirt or cape flares and how long it hangs.
			out = append(out, suggestCand{fmt.Sprintf("%s.wrap[%d]", base, n-1), delta})
		}
	}
	return out
}

// fitCommandLine is the kiln fit command that fits in to the references refArgs name (-ref and its file, or the direct -ref-* flags) by vary, each argument quoted for a POSIX shell.
func FitCommandLine(in string, refArgs, vary []string) string {
	var b strings.Builder
	b.WriteString("kiln fit " + ShellQuote(in))
	for _, a := range refArgs {
		b.WriteString(" " + ShellQuote(a))
	}
	for _, v := range vary {
		b.WriteString(" -vary " + ShellQuote(v))
	}
	return b.String()
}

// shellQuote quotes s for a POSIX shell when it holds anything but letters, digits and ./_-.
func ShellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789./_-") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
