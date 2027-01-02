package review

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// The faults Look can name, worst first.
const (
	CodeTorn       = "torn"
	CodePartsLost  = "parts-lost"
	CodeInsideOut  = "inside-out"
	CodeOutline    = "outline-lost"
	CodeWhite      = "pure-white"
	CodeFlatGround = "flat-ground"
	CodeSharpEdges = "sharp-edges"
	CodeFacets     = "facets"
)

// Finding is one measured fault of a model.
type Finding struct {
	// Code names the kind of fault, Message says what was measured and Fix the command or key that mends it.
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
	// At is where it shows best, in world space.
	At [3]float32 `json:"at"`

	spot *Spot
}

// Spot is a place on the model worth a close-up: a point, how far around it to show and the direction to look from.
type Spot struct {
	At, From math3d.Vec3
	Radius   float32
	// Finding is the 1-based number of the finding it shows and Place that of the Options.Places it shows; both are 0 for a place that is only full of detail.
	Finding, Place int
	// Tile is the name of the picture when a question asks about it.
	Tile string
}

// Report is what Look saw.
type Report struct {
	Bounds                     math3d.AABB
	Triangles, Vertices, Parts int
	// Materials are the triangles of each material, the most first.
	Materials []MaterialTriangles
	Findings  []Finding
	// Plain are the places with the least to look at, no faults, and none for a model measured against a finer one.
	Plain []Finding
	// Questions are what is left to judge, the weightiest first, and none for a model measured against a finer one.
	Questions []Question
	// Shown are points of the model as the large picture of a sheet shows it.
	Shown []Shown
	Spots []Spot
}

// MaterialTriangles is how many triangles the parts of one material have, Material being its name in the file, or that of the object for one without a name.
type MaterialTriangles struct {
	Material  string `json:"material"`
	Triangles int    `json:"triangles"`
}

// Options say what Look compares with and how its fixes name the files.
type Options struct {
	// Path is the model's file and Authored the source file it is built from, if there is one.
	Path, Authored string
	// Unit is how many metres a length of 1 is in Authored, 0 for 1.
	Unit float64
	// Source is the finer model this one was reduced from, or nil, and SourcePath its file.
	Source     *scenemodel.Built
	SourcePath string
	// Places are the close-ups to take whatever else there is to show.
	Places []Place
	// Named are the things in the model that only its source or its skeleton has names for.
	Named []Named
	// AuthoredAt is the source file, with its unit, of what the model has at a point, for a model of several files; nil when Authored made all of it.
	AuthoredAt func(math3d.Vec3) (path string, unit float64)
	// Rebuilt says that Path is written anew from its sources each time, so that a fix made in the source holds and one made in the file is lost.
	Rebuilt bool
	// Quote writes a file name as a shell takes it, in the commands of the fixes; nil leaves names as they are.
	Quote func(string) string
}

func (o Options) quote(path string) string {
	if o.Quote == nil {
		return path
	}
	return o.Quote(path)
}

// at is o for what the model has at p.
func (o Options) at(p math3d.Vec3) Options {
	if o.AuthoredAt != nil {
		o.Authored, o.Unit = o.AuthoredAt(p)
	}
	return o
}

// spots is how many close-ups a report asks for: a row of them, or as many rows as Options.Places fill.
const spots = 4

// reviewDir is where the large picture of a sheet looks from, 32 degrees round and 22 up.
var reviewDir = math3d.Vec3{X: 0.4913, Y: 0.3746, Z: 0.7863}

// Look examines what b draws at its current pose. It fails only when b draws no surface.
func Look(b *scenemodel.Built, o Options) (*Report, error) {
	s := newSurface(b, 0)
	if len(s.faces) == 0 {
		return nil, errors.New("review: the model draws no surface")
	}
	rep := &Report{Bounds: s.bounds, Triangles: len(s.faces), Parts: len(s.parts)}
	for i := range s.parts {
		rep.Vertices += len(s.parts[i].mesh.Positions)
	}
	rep.Materials = s.materials()
	sides := s.look(s.bounds, sideSize)
	add := func(f *Finding) {
		if f != nil {
			rep.Findings = append(rep.Findings, *f)
		}
	}
	reduced := false
	if o.Source != nil {
		if src := newSurface(o.Source, 0); len(src.faces) > len(s.faces)*21/20 {
			reduced = true
			for _, f := range compareReduced(src, s, sideSize, "", fmt.Sprintf("kiln mesh %s -target-tris %d -o %s", o.quote(o.SourcePath), len(s.faces)*3/2, o.quote(o.Path))) {
				add(&f)
			}
		}
	}
	for _, f := range compareLevels(s, b, o) {
		add(&f)
	}
	add(insideOut(s, sides, o))
	add(pureWhite(s, sides, o))
	add(flatGround(s, sides, o))
	// A reduced level has the edges and facets of the model it was made from, or fewer to save triangles.
	if !reduced {
		add(sharpEdges(s, sides, o))
		add(visibleFacets(s, sides, o))
	}
	order := []string{CodeTorn, CodePartsLost, CodeInsideOut, CodeOutline, CodeWhite, CodeFlatGround, CodeSharpEdges, CodeFacets}
	slices.SortStableFunc(rep.Findings, func(a, b Finding) int {
		return cmp.Compare(slices.Index(order, a.Code), slices.Index(order, b.Code))
	})
	wanted := max(1, (len(o.Places)+spots-1)/spots) * spots
	for i, p := range o.Places {
		spot := s.placeSpot(sides, p)
		spot.Place = i + 1
		rep.Spots = append(rep.Spots, spot)
	}
	for i := range rep.Findings {
		f := &rep.Findings[i]
		if f.spot == nil {
			continue
		}
		f.At = [3]float32{f.spot.At.X, f.spot.At.Y, f.spot.At.Z}
		if len(rep.Spots) < wanted {
			spot := *f.spot
			spot.Finding = i + 1
			rep.Spots = append(rep.Spots, spot)
		}
	}
	if o.Source == nil {
		p := newPainter(s)
		tones := make([][]tone, len(quarters))
		for i, q := range quarters {
			tones[i] = p.paint(s, &sides[q.side])
		}
		rep.Plain = plainest(s, sides, tones, o)
		rep.Questions, rep.Shown = ask(s, sides, tones, o), s.shown(p, reviewDir)
		if slices.ContainsFunc(rep.Plain, func(f Finding) bool { return f.Code == PlainGlow }) {
			rep.Questions = slices.DeleteFunc(rep.Questions, func(q Question) bool { return q.Tile == "GLOW" })
		}
		n := min(len(rep.Questions), askTiles)
		if len(rep.Findings) == 0 {
			// Places that were asked for leave the questions a row of their own.
			wanted = max(wanted, (len(rep.Spots)+n+spots-1)/spots*spots)
		}
		for i := range rep.Questions[:n] {
			if len(rep.Spots) >= wanted {
				break
			}
			q := &rep.Questions[i]
			q.Pictured = true
			spot := *q.Spot
			spot.Tile = q.Tile
			rep.Spots = append(rep.Spots, spot)
		}
	}
	rep.Spots = append(rep.Spots, s.busySpots(sides, rep.Spots, wanted-len(rep.Spots))...)
	return rep, nil
}

// spotOn is a close-up of p from the side that shows it most squarely, or nil when none shows it.
func (s *surface) spotOn(sides []side, p, normal math3d.Vec3, radius float64) *Spot {
	best, at := -1.0, -1
	for i := range sides {
		// The view from below comes last: what only it shows matters least.
		if d := float64(sides[i].dir.Dot(normal)); d > best && sides[i].shows(p) {
			best, at = d, i
		}
	}
	if at < 0 {
		return nil
	}
	return &Spot{At: p, From: sides[at].dir, Radius: float32(radius)}
}

// spotOf is a close-up of the point of a part nearest to p that a three-quarter view shows, or nil.
func (s *surface) spotOf(sides []side, part int32, p math3d.Vec3, radius float64) *Spot {
	var best *Spot
	for vi := 1; vi < 16; vi += 2 {
		v := &sides[vi]
		for i, f := range v.face {
			if f < 0 || s.faces[f].part != part {
				continue
			}
			if q := v.at(i%v.size, i/v.size); best == nil || q.Sub(p).Len() < best.At.Sub(p).Len() {
				best = &Spot{At: q, From: v.dir, Radius: float32(radius)}
			}
		}
	}
	return best
}

// busySpots picks up to n places with the most going on, apart from each other and from taken, among those that the three-quarter views show.
func (s *surface) busySpots(sides []side, taken []Spot, n int) []Spot {
	const cell = sideSize / 10
	type place struct {
		score float64
		p     math3d.Vec3
		from  math3d.Vec3
	}
	var places []place
	for vi := range min(16, len(sides)) {
		v := &sides[vi]
		if v.dir.Y < 0.3 {
			continue
		}
		for cy := cell; cy+cell < sideSize; cy += cell / 2 {
			for cx := cell; cx+cell < sideSize; cx += cell / 2 {
				turns, hit := 0, 0
				var last int32 = -1
				for y := cy; y < cy+cell; y += 2 {
					for x := cx; x < cx+cell; x++ {
						f := v.face[y*sideSize+x]
						if f < 0 {
							last = f
							continue
						}
						hit++
						if last >= 0 && last != f && (s.faces[f].normal.Dot(s.faces[last].normal) < 0.94 || s.faces[f].part != s.faces[last].part) {
							turns++
						}
						last = f
					}
				}
				f := v.face[(cy+cell/2)*sideSize+cx+cell/2]
				if f < 0 || hit < cell*cell/4 {
					continue
				}
				places = append(places, place{float64(turns), v.at(cx+cell/2, cy+cell/2), v.dir})
			}
		}
	}
	slices.SortStableFunc(places, func(a, b place) int { return cmp.Compare(b.score, a.score) })
	var out []Spot
	apart := float32(s.diag * 0.22)
	// Each close-up looks from another side and at another height, so that the like parts of a round model are not shown twice, unless that finds too few.
	for _, varied := range []bool{true, false} {
		for _, p := range places {
			if len(out) >= n {
				return out
			}
			like := func(q Spot) bool {
				return q.At.Sub(p.p).Len() < apart || varied && (q.From == p.from || math.Abs(float64(q.At.Y-p.p.Y)) < float64(s.bounds.Size().Y)*0.15)
			}
			if !slices.ContainsFunc(taken, like) && !slices.ContainsFunc(out, like) {
				out = append(out, Spot{At: p.p, From: p.from, Radius: float32(s.diag * 0.12)})
			}
		}
	}
	return out
}

// insideOut finds closed shells whose faces look inward, which an engine draws hollow.
func insideOut(s *surface, sides []side, o Options) *Finding {
	volume := make([]float64, len(s.shells))
	for i := range s.faces {
		f := &s.faces[i]
		c := s.shells[f.shell].bounds.Center()
		a, b, d := s.pos[f.v[0]].Sub(c), s.pos[f.v[1]].Sub(c), s.pos[f.v[2]].Sub(c)
		volume[f.shell] += float64(a.Dot(b.Cross(d))) / 6
	}
	// Seen counts the pixels at which each shell shows its back.
	backs, seen := make([]int, len(s.shells)), make([]int, len(s.shells))
	first := map[int32]int32{}
	for vi := range sides {
		for _, f := range sides[vi].face {
			if f < 0 {
				continue
			}
			sh := s.faces[f].shell
			seen[sh]++
			if s.faces[f].normal.Dot(sides[vi].dir) < 0 {
				if backs[sh]++; backs[sh] == 1 {
					first[sh] = f
				}
			}
		}
	}
	n, worst, total, shown := 0, -1, 0, 0
	for i := range s.shells {
		sh := &s.shells[i]
		total += seen[i]
		m := s.parts[sh.part].material
		// The inner wall of a hollow part looks inward too, but nothing outside sees it, and a room or a sky is meant to be seen from within.
		if s.surrounds(int32(i)) || sh.open > 0 || volume[i] >= 0 || m.DoubleSided || m.CullFront || backs[i]*10 < seen[i]*9 || seen[i] < 40 {
			continue
		}
		n++
		shown += seen[i]
		if worst < 0 || seen[i] > seen[worst] {
			worst = i
		}
	}
	if n == 0 || shown*200 < total {
		return nil
	}
	f := &s.faces[first[int32(worst)]]
	return &Finding{
		Code:    CodeInsideOut,
		Message: fmt.Sprintf("%s of %d closed shells %s inward, %s of what is seen; engines draw them hollow", count(n), len(s.shells), verb(n, "faces", "face"), percent(float64(shown)/float64(total))),
		Fix:     onFile(o, "kiln meshclean %s -o %s"),
		spot:    s.spotOn(sides, s.middle(f), f.normal.Scale(-1), max(s.shells[worst].size()*0.6, s.diag*0.05)),
	}
}

// surrounds reports whether shell i reaches all round the rest of the model, as the walls of a room do.
func (s *surface) surrounds(i int32) bool {
	if len(s.shells) < 2 {
		return false
	}
	have, all := s.shells[i].bounds.Size(), s.bounds.Size()
	return have.X > all.X*0.95 && have.Y > all.Y*0.95 && have.Z > all.Z*0.95
}

func (s *surface) middle(f *face) math3d.Vec3 {
	return s.pos[f.v[0]].Add(s.pos[f.v[1]]).Add(s.pos[f.v[2]]).Scale(1.0 / 3)
}

// seenByPart is how many pixels each part takes over all sides, and in all.
func (s *surface) seenByPart(sides []side) ([]int, int) {
	n, total := make([]int, len(s.parts)), 0
	for vi := range sides {
		for _, f := range sides[vi].face {
			if f >= 0 {
				n[s.faces[f].part]++
				total++
			}
		}
	}
	return n, total
}

// pureWhite finds a model that is mostly the white of a missing material, which burns out under any light.
func pureWhite(s *surface, sides []side, o Options) *Finding {
	// A missing material is 1 throughout; a white of one's own, of paint or paper, is less.
	const white = 0.99
	seen, total := s.seenByPart(sides)
	shown, plain := 0, true
	worst := -1
	for i := range s.parts {
		m := s.parts[i].material
		if m.BaseColorTexture != nil || m.Shader != nil || m.ShaderGraph != nil || m.Unlit || m.Transmission > 0 || min(m.BaseColor.X, m.BaseColor.Y, m.BaseColor.Z) < white || m.AlphaMode == render3d.AlphaBlend || m.Emissive.Len() > 0.01 {
			continue
		}
		if slices.ContainsFunc(s.parts[i].colors, func(c math3d.Vec4) bool { return min(c.X, c.Y, c.Z) < white }) {
			continue
		}
		shown += seen[i]
		plain = plain && s.parts[i].name == ""
		if worst < 0 || seen[i] > seen[worst] {
			worst = i
		}
	}
	if total == 0 || shown*2 < total {
		return nil
	}
	what := "is pure white"
	if plain {
		what = "has no colour of its own and is drawn pure white"
	}
	return &Finding{
		Code:    CodeWhite,
		Message: fmt.Sprintf("%s of what is seen %s, which burns out and hides the shape", percent(float64(shown)/float64(total)), what),
		Fix:     onFile(o, "kiln texture %s -preset stone -tile-size "+number(s.diag/2)+" -o %s") + " (-preset takes wood, leather, painted-metal and more), or give the material the object's own colour",
	}
}

// ground is what flatGround measures of one level part.
type ground struct {
	part          int32
	size, repeats float64
	middle        math3d.Vec3
}

// flatGround finds a ground that is one level plane tiled with a texture, the plainest mark of an unfinished scene.
func flatGround(s *surface, sides []side, o Options) *Finding {
	foot := s.bounds.Size()
	base := float64(foot.X) * float64(foot.Z)
	var worst *ground
	uneven := 0.0
	for i := range s.parts {
		g := s.levelPart(int32(i), base)
		if g == nil || worst != nil && g.size <= worst.size {
			continue
		}
		t := s.parts[i].material.BaseColorTexture
		within := repeatsWithin(t)
		if g.repeats *= float64(within); g.repeats < groundRepeats {
			continue
		}
		if u := unevenness(t, within); u > 0 {
			worst, uneven = g, u
		}
	}
	if worst == nil {
		return nil
	}
	// What stands on the ground breaks it up: seen from above, an even one has to lie mostly bare to look empty.
	bare, seen := 0, 0
	for _, f := range sides[straightDown].face {
		if f >= 0 {
			seen++
			if s.faces[f].part == worst.part {
				bare++
			}
		}
	}
	what := "which shows as a pattern"
	if uneven < 3 {
		if bare*10 < seen*6 {
			return nil
		}
		what = "the same everywhere"
	}
	return &Finding{
		Code:    CodeFlatGround,
		Message: fmt.Sprintf("the ground is a level plane %s m across whose texture repeats %.0f times, %s", number(worst.size), worst.repeats, what),
		Fix:     fmt.Sprintf("kiln gen kit ground -size %s -o ground.glb makes one that is uneven and never repeats (-biome takes forest, desert and more, -prop stands a model on it)", number(worst.size)),
		spot:    s.spotOf(sides, worst.part, worst.middle, worst.size*0.3),
	}
}

// groundSize is the least width, in metres, of a ground: below it a level textured face is a table top, a rug or a tile.
const groundSize = 3

// groundRepeats is how many times a texture must repeat across a ground to show as a pattern. A little less than 4, which the sum of the UVs may miss by a rounding.
const groundRepeats = 3.95

// levelPart measures part i when it is a textured level plane under most of the model's footprint, base, or returns nil.
func (s *surface) levelPart(i int32, base float64) *ground {
	p := &s.parts[i]
	m := p.material
	if m.BaseColorTexture == nil || len(p.mesh.UVs) != len(p.mesh.Positions) || p.area < base*0.5 {
		return nil
	}
	var level, uvArea float64
	lo, hi := math3d.Vec3{X: math.MaxFloat32, Y: math.MaxFloat32, Z: math.MaxFloat32}, math3d.Vec3{X: -math.MaxFloat32, Y: -math.MaxFloat32, Z: -math.MaxFloat32}
	for fi := range s.faces {
		f := &s.faces[fi]
		if f.part != i || f.normal.Y < 0.999 {
			continue
		}
		level += f.area
		a, b, c := p.mesh.UVs[f.corner[0]], p.mesh.UVs[f.corner[1]], p.mesh.UVs[f.corner[2]]
		uvArea += math.Abs(float64((b.X-a.X)*(c.Y-a.Y)-(b.Y-a.Y)*(c.X-a.X))) / 2
		for _, v := range f.v {
			q := s.pos[v]
			lo = math3d.Vec3{X: min(lo.X, q.X), Y: min(lo.Y, q.Y), Z: min(lo.Z, q.Z)}
			hi = math3d.Vec3{X: max(hi.X, q.X), Y: max(hi.Y, q.Y), Z: max(hi.Z, q.Z)}
		}
	}
	size := math.Max(float64(hi.X-lo.X), float64(hi.Z-lo.Z))
	if level < base*0.5 || float64(hi.Y-lo.Y) > size*0.002 || size < groundSize {
		return nil
	}
	// A roof or a stage is level too, but the model lies below it.
	if float64(hi.Y-s.bounds.Min.Y) > max(float64(s.bounds.Size().Y)*0.1, size*0.05) {
		return nil
	}
	if sc := m.UVTransform.Scale; sc[0] != 0 && sc[1] != 0 {
		uvArea *= math.Abs(float64(sc[0] * sc[1]))
	}
	mid := lo.Add(hi).Scale(0.5)
	return &ground{part: i, size: size, repeats: math.Sqrt(uvArea/level) * size, middle: mid}
}

// greyGrid is part r of t's picture as n by n brightnesses in sRGB steps, each the mean of taps by taps points.
type greyGrid struct {
	n           int
	at          []float64
	mean, whole float64
}

func newGreyGrid(t *scenemodel.Texture, r image.Rectangle, n, taps int) *greyGrid {
	g := &greyGrid{n: n, at: make([]float64, n*n)}
	for i := range g.at {
		for k := range taps * taps {
			x, y := i%n*taps+k%taps, i/n*taps+k/taps
			cr, cg, cb, _ := t.Image.At(r.Min.X+x*r.Dx()/(n*taps), r.Min.Y+y*r.Dy()/(n*taps)).RGBA()
			g.at[i] += (0.299*float64(cr) + 0.587*float64(cg) + 0.114*float64(cb)) / 257 / float64(taps*taps)
		}
		g.mean += g.at[i] / float64(n*n)
	}
	for _, v := range g.at {
		g.whole += (v - g.mean) * (v - g.mean)
	}
	return g
}

// alike is how alike, from -1 to 1, the picture and itself shifted by dx and dy cells are.
func (g *greyGrid) alike(dx, dy int) float64 {
	sum := 0.0
	for i, v := range g.at {
		sum += (v - g.mean) * (g.at[(i/g.n+dy)%g.n*g.n+(i%g.n+dx)%g.n] - g.mean)
	}
	return sum / g.whole
}

// lined is the share of the picture's contrast that lines straight across the whole of it make, as joints and planks do: how alike the profiles of its quarters are, the least alike two of them.
func (g *greyGrid) lined() float64 {
	const bands = 4
	most := 0.0
	for axis := range 2 {
		profile := make([]float64, bands*g.n)
		for i, v := range g.at {
			along, across := i%g.n, i/g.n
			if axis == 1 {
				along, across = across, along
			}
			profile[across*bands/g.n*g.n+along] += (v - g.mean) / float64(g.n/bands)
		}
		least := math.Inf(1)
		for a := range bands {
			for b := range a {
				sum := 0.0
				for i := range g.n {
					sum += profile[a*g.n+i] * profile[b*g.n+i]
				}
				least = min(least, sum*float64(g.n)/g.whole)
			}
		}
		most = max(most, least)
	}
	return most
}

// repeatsWithin is how many times t's picture repeats within itself, across and down, such as a small tile of grass painted side by side into one picture of the whole ground, or 1.
func repeatsWithin(t *scenemodel.Texture) int {
	// All the counts below divide it, and half of each step too.
	const n = 240
	if t == nil || t.Image == nil || t.Image.Bounds().Dx() < n/2 || t.Image.Bounds().Dy() < n/2 {
		return 1
	}
	g := newGreyGrid(t, t.Image.Bounds(), n, 2)
	if g.whole < n*n {
		return 1
	}
	for _, k := range []int{12, 10, 8, 6, 5, 4, 3, 2} {
		// Something may be painted over the tiles in places. A smooth picture is like itself at any short step, but no less so at half of it.
		step := n / k
		if x, y := g.alike(step, 0), g.alike(0, step); min(x, y) > 0.6 && x > g.alike(step/2, 0)+0.2 && y > g.alike(0, step/2)+0.2 {
			return k
		}
	}
	return 1
}

// unevenness is how much, in sRGB steps, the tile that t's picture holds within times across still varies when it is a few pixels wide, which is what lines repeats up into a pattern. An even grain has next to none, and tiles, planks, bricks and checkers count as 0: they are meant to repeat.
func unevenness(t *scenemodel.Texture, within int) float64 {
	const n, coarse = 48, 6
	if t == nil || t.Image == nil {
		return 0
	}
	b := t.Image.Bounds()
	b.Max = b.Min.Add(b.Size().Div(within))
	if b.Dx() < coarse || b.Dy() < coarse {
		return 0
	}
	g := newGreyGrid(t, b, n, 3)
	if g.whole == 0 || g.lined() > 0.15 || min(g.alike(n/2, 0), g.alike(0, n/2)) < -0.6 {
		return 0
	}
	for _, step := range []int{n / 8, n / 6, n / 4, n / 3, n / 2} {
		// A pattern is more like itself a whole step on than half a step on, which soft blotches are not.
		if a := g.alike(step, 0); a > regular && a > g.alike(step/2, 0) {
			return 0
		}
		if a := g.alike(0, step); a > regular && a > g.alike(0, step/2) {
			return 0
		}
	}
	var cells [coarse * coarse]float64
	for i, v := range g.at {
		cells[i/n*coarse/n*coarse+i%n*coarse/n] += v / (n / coarse * n / coarse)
	}
	dev := 0.0
	for _, c := range cells {
		dev += (c - g.mean) * (c - g.mean) / (coarse * coarse)
	}
	return math.Sqrt(dev)
}

// regular is how alike, of 1, a texture and its shifted self are for it to count as tiles of its own.
const regular = 0.3

// glossy reports whether m shows its edges by what they reflect: metal, and smooth paint or plastic. Glass, crystal and what glows are cut sharp and flat on purpose or show no edge at all.
func glossy(m *scenemodel.Material) bool {
	if m.Transmission > 0 || m.AlphaMode == render3d.AlphaBlend || m.Emissive.Len() > 0.05 || m.Unlit {
		return false
	}
	metal, rough := float64(m.Metallic), float64(m.Roughness)
	if t := m.MetallicRoughnessTexture; t != nil && t.Image != nil {
		// glTF keeps roughness in green and metalness in blue.
		var g, b float64
		const taps = 16
		r := t.Image.Bounds()
		for i := range taps * taps {
			_, tg, tb, _ := t.Image.At(r.Min.X+(2*(i%taps)+1)*r.Dx()/(2*taps), r.Min.Y+(2*(i/taps)+1)*r.Dy()/(2*taps)).RGBA()
			g += float64(tg) / 0xffff / (taps * taps)
			b += float64(tb) / 0xffff / (taps * taps)
		}
		metal, rough = metal*b, rough*g
	}
	return metal >= 0.5 && rough < 0.75 || rough <= 0.4 || m.Clearcoat > 0.3
}

// glossShare is the least share of what is seen that glossy parts must take for their edges to matter: hoops and screws alone do not make a model look raw.
const glossShare = 0.15

// shiny is which parts are glossy, or nil when they are few.
func (s *surface) shiny(sides []side) []bool {
	seen, total := s.seenByPart(sides)
	out, shown := make([]bool, len(s.parts)), 0
	for i := range s.parts {
		if out[i] = glossy(s.parts[i].material); out[i] {
			shown += seen[i]
		}
	}
	if float64(shown) < float64(total)*glossShare {
		return nil
	}
	return out
}

// sharpEdges finds machined metal and glossy parts whose outer edges meet at a point. Real edges are rounded and catch the light; without that a part reads as a raw solid.
func sharpEdges(s *surface, sides []side, o Options) *Finding {
	// The rounding of a real edge is a few millimetres, too little to see on a building.
	if s.diag > 8 {
		return nil
	}
	shiny := s.shiny(sides)
	if shiny == nil {
		return nil
	}
	g := s.flatFacets()
	var sharp, soft, longest, narrow float64
	var worst *edge
	for i := range s.edges {
		e := &s.edges[i]
		if e.n != 2 || !e.convex || e.angle < 12 || e.angle > 150 || !shiny[s.faces[e.f[0]].part] || seenFrom(sides, e.mid(s)) == 0 {
			continue
		}
		if e.angle < 50 || !e.split {
			// Two of these make the round or the chamfer that a sharp edge lacks.
			soft += e.length / 2
			continue
		}
		// The edge of a sheet or a blade is thin already.
		across := min(g.width(s, e.f[0], e), g.width(s, e.f[1], e))
		if across < s.diag*0.012 {
			continue
		}
		sharp += e.length
		if e.length > longest {
			longest, worst, narrow = e.length, e, across
		}
	}
	if worst == nil || sharp < s.diag*5 || sharp < (sharp+soft)*0.7 {
		return nil
	}
	f, h := &s.faces[worst.f[0]], &s.faces[worst.f[1]]
	// Wide enough to see on the whole model, and no wider than a slim part can carry.
	width := min(s.diag*0.006, narrow/4)
	return &Finding{
		Code:    CodeSharpEdges,
		Message: fmt.Sprintf("%s of the outer edges of the metal and glossy parts are razor-sharp, so none catches the light", percent(sharp/(sharp+soft))),
		Fix:     bevelFix(o.at(worst.mid(s)), width),
		spot:    s.spotOn(sides, worst.mid(s), f.normal.Add(h.normal).Norm(), max(worst.length*0.7, s.diag*0.08)),
	}
}

func bevelFix(o Options, width float64) string {
	if strings.HasSuffix(o.Authored, ".cad.yaml") {
		if o.Unit > 0 {
			width /= o.Unit
		}
		return fmt.Sprintf("in %s give the part modifiers: [{op: bevel, width: %s, segments: 2}]", o.Authored, number(width))
	}
	return onFile(o, "kiln bevel %s -width "+number(width)+" -segments 2 -o %s")
}

// visibleFacets finds curved metal and glossy surfaces drawn as flat strips: runs of faces that each turn a little from the last with a line between them.
func visibleFacets(s *surface, sides []side, o Options) *Finding {
	shiny := s.shiny(sides)
	if shiny == nil {
		return nil
	}
	g := s.flatFacets()
	turns := make([]int, len(g.verts))
	gentle := func(e *edge) bool {
		return e.n == 2 && e.angle >= 4 && e.angle < 32
	}
	for i := range s.edges {
		if e := &s.edges[i]; gentle(e) && e.split {
			turns[g.of[e.f[0]]]++
			turns[g.of[e.f[1]]]++
		}
	}
	var flat, round, longest float64
	var worst *edge
	for i := range s.edges {
		e := &s.edges[i]
		if !gentle(e) || !shiny[s.faces[e.f[0]].part] || seenFrom(sides, e.mid(s)) == 0 {
			continue
		}
		if !e.split {
			round += e.length
			continue
		}
		// A lone chamfer turns once; a curve turns again and again.
		if turns[g.of[e.f[0]]] < 2 || turns[g.of[e.f[1]]] < 2 {
			continue
		}
		flat += e.length
		if e.length > longest {
			longest, worst = e.length, e
		}
	}
	if worst == nil || flat < s.diag*5 || flat < (flat+round)*0.5 {
		return nil
	}
	f := &s.faces[worst.f[0]]
	o = o.at(worst.mid(s))
	fix := onFile(o, "kiln wnormals %s -sharp-angle 35 -o %s")
	if strings.HasSuffix(o.Authored, ".cad.yaml") {
		segments := "more segments on its curved shapes in " + o.Authored
		if o.Rebuilt {
			fix = segments + ", or after the last build " + fix
		} else {
			fix += ", or " + segments
		}
	}
	return &Finding{
		Code:    CodeFacets,
		Message: fmt.Sprintf("%s of the curved metal and glossy surfaces show flat strips instead of a round", percent(flat/(flat+round))),
		Fix:     fix,
		spot:    s.spotOn(sides, worst.mid(s), f.normal, max(worst.length*0.7, s.diag*0.08)),
	}
}

// onFile fills format's two files: the model as it is, and the file to write.
func onFile(o Options, format string) string {
	in := o.Path
	ext := strings.ToLower(filepath.Ext(in))
	out := in
	if ext == ".yaml" || ext == ".yml" {
		// A built source: the command takes the model it writes.
		in = strings.TrimSuffix(strings.TrimSuffix(in, filepath.Ext(in)), filepath.Ext(strings.TrimSuffix(in, filepath.Ext(in)))) + ".glb"
		out = in
	} else if ext != ".glb" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".glb"
	}
	return fmt.Sprintf(format, o.quote(in), o.quote(out))
}

func percent(share float64) string { return strconv.Itoa(int(math.Round(share*100))) + " %" }

// number writes v in two digits.
func number(v float64) string {
	if v <= 0 {
		return "0"
	}
	scale := math.Pow(10, math.Floor(math.Log10(v))-1)
	return strconv.FormatFloat(math.Round(v/scale)*scale, 'g', 3, 64)
}

func count(n int) string { return strconv.Itoa(n) }

func verb(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
