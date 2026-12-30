package review

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// compareReduced names what the coarser model s lost of src, which it was reduced from, as far as it shows size pixels wide. level starts each message, and fix is what makes the reduction anew with more triangles.
func compareReduced(src, s *surface, size int, level, fix string) []Finding {
	m := measureReduced(src, s, size)
	var out []Finding
	// A few folds and slits in places too small to see are part of any strong reduction; what makes them a fault is a surface that is shaded wrongly.
	folded := m.folds > 3 && m.torn > 0.001
	if m.wrong > 0.05 && (folded || m.gaps > 0.01) {
		what := fmt.Sprintf("%d faces are folded over their neighbours", m.folds)
		if !folded {
			what = fmt.Sprintf("the surface has gaps that show the inside on %s of what is seen", percent(m.gaps))
		}
		out = append(out, Finding{Code: CodeTorn, Message: level + what + fmt.Sprintf(" and %s of the surface is shaded wrongly", percent(m.wrong)), Fix: fix, spot: m.foldSpot})
	}
	if m.lost > 0 {
		out = append(out, Finding{Code: CodePartsLost, Message: fmt.Sprintf("%s%d of %d parts that show in the source are gone or crumpled", level, m.lost, m.shown), Fix: fix, spot: m.lostSpot})
	}
	if m.outline < 0.95 {
		out = append(out, Finding{Code: CodeOutline, Message: fmt.Sprintf("%sthe outline matches the source's by only %s from its worst side", level, percent(m.outline)), Fix: fix})
	}
	return out
}

// compareLevels names the faults of b's coarser levels of detail, whose finest is s, each measured at the largest size on a screen 1080 pixels high at which its level is drawn. A fault that several levels share is named once, for the first of them.
func compareLevels(s *surface, b *scenemodel.Built, o Options) []Finding {
	const least = 24
	var out []Finding
	named := map[string][]string{}
	ratios, tris := []string{"1"}, []int{len(s.faces)}
	bad := false
	for level := 1; ; level++ {
		coarse := newSurface(b, level)
		if len(coarse.faces) == 0 {
			break
		}
		size := sideSize
		if from := levelStart(b, level); from > 0 {
			size = min(size, int(from*1080))
		}
		share := float64(len(coarse.faces)) / float64(len(s.faces))
		// Cards painted with the model stand for it far away and are no reduction of its surface.
		if size >= least && !paintedLevel(b, level) {
			for _, f := range compareReduced(s, coarse, size, fmt.Sprintf("level %d: ", level), "") {
				bad = true
				// The sheet shows level 0.
				f.spot = nil
				share = max(share, min(float64(len(coarse.faces))*1.6, float64(tris[level-1])*0.9)/float64(len(s.faces)))
				if named[f.Code] = append(named[f.Code], strconv.Itoa(level)); len(named[f.Code]) == 1 {
					out = append(out, f)
				}
			}
		}
		tris = append(tris, len(coarse.faces))
		ratios = append(ratios, strconv.FormatFloat(share, 'g', 3, 64))
	}
	if !bad {
		return nil
	}
	fix := onFile(o, "kiln lodgen %s -ratios "+strings.Join(ratios, ",")+" -o %s")
	for i := range out {
		if more := named[out[i].Code][1:]; len(more) > 0 {
			out[i].Message += "; also at level " + strings.Join(more, ", ")
		}
		out[i].Fix = fix
	}
	return out
}

// levelStart is the share of the screen's height below which level of b is drawn, 0 when it does not say.
func levelStart(b *scenemodel.Built, level int) float64 {
	most := 0.0
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			if l := d.Parts[i].LODs; level < len(l) {
				most = max(most, float64(l[level-1].MinScreenRatio))
			}
		}
	}
	return most
}

// paintedLevel reports whether level of b is drawn with materials of its own.
func paintedLevel(b *scenemodel.Built, level int) bool {
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			if l := d.Parts[i].LODs; level < len(l) && (l[level].Material != nil || len(l[level].Extra) > 0) {
				return true
			}
		}
	}
	return false
}

// foldAngle is the turn, in degrees, beyond which two faces at an edge lie on top of each other.
const foldAngle = 140

// reducedMeasure is what a reduction did to a model.
type reducedMeasure struct {
	// folds counts the visible edges at which a face lies folded back on its neighbour, beyond those of the source, and gaps is the share of the seen surface that turned into a view of the model's inside.
	folds int
	gaps  float64
	// shown counts the source's shells that a viewer sees and lost those of them that the coarser model no longer shows.
	shown, lost int
	// wrong is the share of the seen surface whose direction is more than 40 degrees off, and outline the least overlap of the outlines.
	wrong, outline float64
	// torn is the share of the seen surface that folded faces cover while they look another way than the source does there.
	torn               float64
	foldSpot, lostSpot *Spot
}

func measureReduced(src, s *surface, pixels int) reducedMeasure {
	m := reducedMeasure{outline: 1}
	a, b := src.look(src.bounds, pixels), s.look(src.bounds, pixels)
	size, kept := make([]int, len(src.shells)), make([]int, len(src.shells))
	all, off, inside, crumpled := 0, 0, 0, 0
	fold := map[int32]bool{}
	for i := range s.edges {
		if e := &s.edges[i]; e.n == 2 && e.angle > foldAngle {
			fold[e.f[0]], fold[e.f[1]] = true, true
		}
	}
	near := float32(src.diag * 0.02)
	for vi := range a {
		m.outline = min(m.outline, overlap(&a[vi], &b[vi]))
		for i, f := range a[vi].face {
			if f < 0 {
				continue
			}
			sh := src.faces[f].shell
			size[sh]++
			all++
			g := b[vi].face[i]
			if g >= 0 && src.faces[f].normal.Dot(a[vi].dir) > 0.1 && s.faces[g].normal.Dot(a[vi].dir) < -0.1 {
				inside++
			}
			if g < 0 || math.Abs(float64(a[vi].depth[i]-b[vi].depth[i])) > float64(near) {
				continue
			}
			if src.faces[f].normal.Dot(s.faces[g].normal) < 0.766 {
				off++
				if fold[g] {
					crumpled++
				}
			}
			if sameLook(&src.parts[src.faces[f].part], &s.parts[s.faces[g].part]) {
				kept[sh]++
			}
		}
	}
	if all > 0 {
		m.wrong, m.gaps, m.torn = float64(off)/float64(all), float64(inside)/float64(all), float64(crumpled)/float64(all)
	}
	largest := -1
	for i := range src.shells {
		// Under a dozen pixels a side on average it is not missed.
		if size[i] < 12*len(a) {
			continue
		}
		m.shown++
		if kept[i]*10 < size[i]*3 {
			m.lost++
			if largest < 0 || size[i] > size[largest] {
				largest = i
			}
		}
	}
	if largest >= 0 {
		m.lostSpot = src.spotOfShell(a, int32(largest))
	}
	folds := func(s *surface, sides []side) (int, *edge) {
		n := 0
		var worst *edge
		for i := range s.edges {
			if e := &s.edges[i]; e.n == 2 && e.angle > foldAngle && e.length > sides[0].perPixel && seenFrom(sides, e.mid(s)) > 0 {
				n++
				if worst == nil || e.length > worst.length {
					worst = e
				}
			}
		}
		return n, worst
	}
	before, _ := folds(src, a)
	after, worst := folds(s, b)
	if m.folds = after - before; m.folds > 0 {
		m.foldSpot = s.spotOn(b, worst.mid(s), s.faces[worst.f[0]].normal, max(worst.length, s.diag*0.1))
	}
	return m
}

// spotOfShell is a close-up of a shell from the side that shows most of it.
func (s *surface) spotOfShell(sides []side, shell int32) *Spot {
	best, most := 0, 0
	for vi := range sides {
		n := 0
		for _, f := range sides[vi].face {
			if f >= 0 && s.faces[f].shell == shell {
				n++
			}
		}
		if n > most {
			best, most = vi, n
		}
	}
	if most == 0 {
		return nil
	}
	v := &sides[best]
	center := s.shells[shell].bounds.Center()
	spot := Spot{From: v.dir, Radius: float32(min(max(s.shells[shell].size()*0.6, s.diag*0.06), s.diag*0.2))}
	near := math.Inf(1)
	for i, f := range v.face {
		if f >= 0 && s.faces[f].shell == shell {
			if p := v.at(i%v.size, i/v.size); float64(p.Sub(center).Len()) < near {
				spot.At, near = p, float64(p.Sub(center).Len())
			}
		}
	}
	return &spot
}

// sameLook reports whether two parts are drawn with much the same material. A texture counts as the same, since a reduction may bake it anew.
func sameLook(a, b *part) bool {
	if a.material.BaseColorTexture != nil || b.material.BaseColorTexture != nil {
		return true
	}
	c, d := a.material.BaseColor, b.material.BaseColor
	return c.Sub(d).Len() < 0.15
}
