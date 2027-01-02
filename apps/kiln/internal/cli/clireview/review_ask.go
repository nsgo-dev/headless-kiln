package clireview

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/review"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// reviewQuestions is how many questions about the model a review asks, before the one for the rest: more are not answered one by one.
	reviewQuestions = 4
	// askPale is the share of the model that is painted white and does not look it from which that is worth a question.
	askPale = 0.08
)

// namedThings are what the bones of b hold, by the names of the bones, and what the sculpts it was built of call their primitives, for the questions.
func namedThings(b *scenemodel.Built, written []reviewPart) []review.Named {
	var out []review.Named
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || d.Skin == nil || d.LODLevel() > 0 || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		held := make([]math3d.AABB, len(d.Skin.Joints))
		for i := range held {
			held[i] = math3d.AABBEmpty()
		}
		var jm []math3d.Mat4
		for pi := range d.Parts {
			ps := d.Parts[pi].Skin
			if ps == nil || len(ps.Weights) != len(d.Parts[pi].Mesh.Positions) {
				continue
			}
			for v, p := range scenecore6.PartWorldPositions(d, pi, &jm) {
				w := ps.Weights[v]
				for k, share := range [4]float32{w.X, w.Y, w.Z, w.W} {
					if j := int(ps.Joints[v][k]); share > 0.5 && j < len(held) {
						held[j] = held[j].ExpandPoint(p)
					}
				}
			}
		}
		for i, j := range d.Skin.Joints {
			if j != nil && !held[i].Empty() {
				out = append(out, review.Named{Names: []string{j.Name}, Box: held[i]})
			}
		}
	}
	for _, p := range written {
		out = append(out, review.Named{Names: p.names, Box: p.box})
	}
	return out
}

// reviewAsked are the questions of a sheet, the weightiest first: those of rep, and those that the pictures themselves raise, as far as found does not answer them.
func reviewAsked(b *scenemodel.Built, rep *review.Report, found []review.Finding, sheet *image.RGBA, tile image.Point, moments []reviewMoment) []review.Question {
	if len(rep.Shown) == 0 && len(rep.Questions) == 0 {
		return nil
	}
	out := slices.Clone(rep.Questions)
	if text := askLooks(b, rep, sheet, tile); text != "" {
		out = append(out, review.Question{Tile: "REVIEW", Pictured: true, Weight: 0.95, Text: text})
	}
	if m, ok := widest(b, moments); ok {
		out = append(out, review.Question{Tile: m.label, Pictured: true, Weight: 0.85, Text: askClip(b, found)})
	}
	slices.SortStableFunc(out, func(a, b review.Question) int { return cmp.Compare(b.Weight, a.Weight) })
	rest := "what else would a strict judge mark down first"
	if len(out) == 0 {
		rest = "what would a strict judge mark down first"
	}
	return append(out[:min(len(out), reviewQuestions)], review.Question{Text: rest, Pictured: true})
}

// askClip is the question about the moment of a clip: only what is held by bones stretches, and what has been found to needs no asking.
func askClip(b *scenemodel.Built, found []review.Finding) string {
	if !slices.ContainsFunc(found, func(f review.Finding) bool { return f.Code == codeSmear }) && slices.ContainsFunc(b.Drawables, func(d *scenemodel.Drawable) bool { return d != nil && d.Skin != nil }) {
		return "does a stripe or the skin stretch where the limb joins; would a stranger name the clip"
	}
	return "would a stranger name what moves and how"
}

// askLooks asks about white paint that the large picture, of the given size in the corner of sheet, shows as grey or brown, or "" when it shows little of it: paint is not what a viewer sees.
func askLooks(b *scenemodel.Built, rep *review.Report, sheet *image.RGBA, size image.Point) string {
	cam := scenecore8.FittedOrbitCamera(b, "", rep.Bounds, 32, 22, 38, float32(size.X)/float32(size.Y))
	hex := func(c [3]uint8) string { return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2]) }
	light := func(c [3]uint8) int { return 2*int(c[0]) + 7*int(c[1]) + int(c[2]) }
	painted := map[int32][][3]uint8{}
	n := 0
	for _, p := range rep.Shown {
		at, _, ok := cam.WorldToScreen(p.At, float32(size.X), float32(size.Y))
		if px := image.Pt(int(at.X), int(at.Y)); ok && px.In(image.Rectangle{Max: size}) {
			if n++; clibakemaps.ColorName(hex(p.Paint)) == "white" {
				c := sheet.RGBAAt(px.X, px.Y)
				painted[p.Part] = append(painted[p.Part], [3]uint8{c.R, c.G, c.B})
			}
		}
	}
	// What a part shows is what most of its lighter half does: the shaded half would only darken it, and the lightest of a metal mirrors a lamp.
	shows := map[string]int{}
	for _, cs := range painted {
		slices.SortFunc(cs, func(a, b [3]uint8) int { return cmp.Compare(light(a), light(b)) })
		named, most := map[string]int{}, ""
		for _, c := range cs[len(cs)/2 : max(len(cs)*9/10, len(cs)/2+1)] {
			name := clibakemaps.ColorName(hex(c))
			if named[name]++; most == "" || named[name] > named[most] || named[name] == named[most] && name < most {
				most = name
			}
		}
		if most != "white" {
			shows[most] += len(cs)
		}
	}
	dull := ""
	for name, c := range shows {
		if dull == "" || c > shows[dull] || c == shows[dull] && name < dull {
			dull = name
		}
	}
	if share := float64(shows[dull]) / float64(max(n, 1)); share >= askPale {
		return fmt.Sprintf("%.0f %% of it is painted white and comes out %s: as pale as the request wants", 100*share, dull)
	}
	return ""
}

// widest is the moment in which something has moved furthest from where it is at rest, whatever the model as a whole has gone.
func widest(b *scenemodel.Built, moments []reviewMoment) (reviewMoment, bool) {
	nodes, reach := movingNodes(b)
	where := func() []math3d.Vec3 {
		gone := whereabouts(nodes)
		out := make([]math3d.Vec3, len(nodes))
		for i, n := range nodes {
			out[i] = n.WorldMatrix().TransformPoint(math3d.Vec3{}).Sub(gone)
		}
		return out
	}
	best, at := reach/2, -1
	for i, m := range moments {
		m.clip.Reset()
		rest := where()
		m.clip.Pose(m.at)
		for k, p := range where() {
			if d := p.Sub(rest[k]).Len(); d > best {
				best, at = d, i
			}
		}
		m.clip.Reset()
	}
	if at < 0 {
		return reviewMoment{}, false
	}
	return moments[at], true
}

// reviewAskedLines are the questions as kiln review prints them.
func reviewAskedLines(qs []review.Question) []string {
	if len(qs) == 0 {
		return nil
	}
	lines := []string{"answer from the tiles, and change only what is not plainly good:"}
	for i, q := range qs {
		where := q.Tile
		if !q.Pictured {
			where = fmt.Sprintf("-at %.3g,%.3g,%.3g,%.2g", q.Spot.At.X, q.Spot.At.Y, q.Spot.At.Z, q.Spot.Radius)
		}
		if where != "" {
			where += ": "
		}
		lines = append(lines, fmt.Sprintf("%c. %s%s?", 'a'+i, where, strings.TrimSuffix(q.Text, "?")))
	}
	return lines
}
