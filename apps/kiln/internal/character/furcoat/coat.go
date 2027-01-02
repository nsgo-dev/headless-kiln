// Package furcoat grows shell fur on a built model as one more part of the mesh it covers: the shells share one material and one strand pattern, take the colours, skin weights and morph targets of the surface under them, and so walk with it in one extra draw call. kiln fur and the fur key of a sculpt file use it.
package furcoat

import (
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Limits and defaults of the options.
const (
	MinShells     = 4
	MaxShells     = 64
	DefaultShells = 14
	// DefaultTriangles is the budget of a whole coat, shared by its shells.
	DefaultTriangles = 60000
	DefaultClump     = 0.5
	DefaultVariation = 0.25
	MaxComb          = 2
	// TuftMottle is the Mottle of shaggy fur, whose tufts would melt into felt from across a room; an even plush needs none.
	TuftMottle = 0.15
	// minSkin is the fewest triangles a shell is simplified to.
	minSkin = 200
)

// Options say what the fur is like. Lengths are in world metres.
type Options struct {
	// Length is how long the fur is where nothing shortens it.
	Length float64
	// Density is the strands per square centimetre; 0 suits Length.
	Density float64
	// Clump, from 0 to 1, gathers the strands into tufts with gaps between their tips: 0 is a short even plush, 1 shaggy.
	Clump float64
	// Variation, from 0 to 1, is the largest share by which a strand is randomly shortened.
	Variation float64
	// Comb is the world direction the fur is laid in; its length, up to MaxComb, is how far the tips lean as a share of Length. Only its part along the surface counts.
	Comb [3]float64
	// Strokes are strokes of a comb over the body in world space, each through two or more points: fur near one lies along it, and Comb holds away from them.
	Strokes [][][3]float64
	// Ties are the places the hair is tied at, in world space: cards run from where they grow to the nearest, flat on what they grow on, and Length is then as far as that.
	Ties [][3]float64
	// From is an animal's nose in world space: its fur flows away from there over the whole body instead of along Comb. Nil uses Comb.
	From *[3]float64
	// Shells is the number of layers, 0 to let Triangles choose it.
	Shells int
	// Triangles is the budget of the coat; 0 means DefaultTriangles.
	Triangles int
	// Mottle, from 0 to 1, is how much the strands differ in brightness, which is what tells them apart from far away; 0 is an even coat. The fur is as much brighter as its dark strands take away.
	Mottle float64
	// Ticked, from 0 to 1, is the share of dark hairs among the pale ones, which have the coat's colour, as in the agouti fur of a tabby cat, a wolf or a deer; 0 is fur of one colour. Hairs as short as a face's differ less.
	Ticked float64
	// Flat, from 0 to 1, is how close to the skin the fur lies beyond what Comb says: at 1 each hair shows as a stroke, as in a short sleek coat.
	Flat float64
	// Seed seeds the strands.
	Seed int64
	// Kept, when not nil, holds where earlier coats lay, which one that differs in colours only takes up. The coat is the same either way.
	Kept scenesculpt.SculptKept
	// bright is how much brighter than the surface dark fur is that lies in the shade of longer hair, 0 for as bright.
	bright float64
	// grey is how much less colour it has.
	grey float64
}

// Validate reports the first option out of range.
func (o Options) Validate() error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case !finite(o.Length) || o.Length <= 0:
		return fmt.Errorf("length must be above 0 metres, got %v", o.Length)
	case !finite(o.Density) || o.Density < 0:
		return fmt.Errorf("density must be above 0 strands per cm², got %v", o.Density)
	case !finite(o.Clump) || o.Clump < 0 || o.Clump > 1:
		return fmt.Errorf("clump must be from 0 to 1, got %v", o.Clump)
	case !finite(o.Variation) || o.Variation < 0 || o.Variation > 1:
		return fmt.Errorf("length variation must be from 0 to 1, got %v", o.Variation)
	case !finite(o.Ticked) || o.Ticked < 0 || o.Ticked > 1:
		return fmt.Errorf("ticked must be from 0 to 1, got %v", o.Ticked)
	case !finite(o.Flat) || o.Flat < 0 || o.Flat > 1:
		return fmt.Errorf("flat must be from 0 to 1, got %v", o.Flat)
	case !finite(scenecore3.Dot3(o.Comb, o.Comb)) || norm(o.Comb) > MaxComb:
		return fmt.Errorf("comb must be a direction no longer than %d, got %v", MaxComb, o.Comb)
	case o.Shells != 0 && (o.Shells < MinShells || o.Shells > MaxShells):
		return fmt.Errorf("shells must be from %d to %d, got %d", MinShells, MaxShells, o.Shells)
	case o.Triangles < 0:
		return fmt.Errorf("the triangle budget must be 0 or more, got %d", o.Triangles)
	}
	return nil
}

// cell is the distance in metres between strands.
func (o Options) cell() float64 {
	if o.Density > 0 {
		return 0.01 / math.Sqrt(o.Density)
	}
	return min(max(0.1*o.Length, 0.0005), 0.005)
}

// Stats summarises a coat.
type Stats struct {
	Shells int `json:"shells"`
	// Locks is how many locks of hair a coat of cards has; its Shells are then the layers they are shared over.
	Locks     int `json:"locks,omitempty"`
	Triangles int `json:"triangles"`
	Vertices  int `json:"vertices"`
	// Undercoat is how many of the triangles of a coat of cards are those of the short fur under them.
	Undercoat int `json:"undercoat,omitempty"`
	// SkinTriangles is how many triangles each shell has, and SourceTriangles how many the surface it grows on has.
	SkinTriangles   int `json:"skinTriangles"`
	SourceTriangles int `json:"sourceTriangles"`
	// Area is the furry area in square metres, and MeanLength the fur's mean length over it, after thin parts, edges and clothes have shortened it.
	Area       float64 `json:"area"`
	MeanLength float64 `json:"meanLength"`
	Density    float64 `json:"density"`
	// MapWidth and MapHeight are the size in texels of the colour map of fur whose markings are finer than its shells' corners, which carry the colours otherwise.
	MapWidth  int `json:"mapWidth,omitempty"`
	MapHeight int `json:"mapHeight,omitempty"`
}

// ErrBare is returned for a drawable with no triangle to grow fur on.
var ErrBare = errors.New("nothing of the model takes fur")

// Cover is the fur at one vertex. Share is how much of Options.Length it has, 0 for bare skin; below 0 the vertex belongs to another coat, which this one may meet but does not grow on. Root and Tip, in linear RGB, replace the surface's own colour; nil keeps it.
//
// Bare is how much of the vertex, up to 1, is bare skin it blends into, whose colour the fur does not take.
type Cover struct {
	Share     float64
	Bare      float64
	Root, Tip *[3]float64
	// Face marks an eye, a nose, a claw or the like, round which the fur of an animal is short.
	Face bool
	// Line is how near a thin line painted on a face is, such as a mouth or a brow, which the fur leaves clear: 1 at its edge and more inside, falling to 0 one Options.Length away.
	Line float64
	// Laid marks the face of a layer that lies on something else, such as moss on a stone: what is under it makes it neither thin nor short.
	Laid bool
}

// Grow adds a coat to drawable d of b as its last part, cover saying what vertex v of part pi carries.
//
// The fur is shorter than asked for on thin parts such as ears and muzzles, fades out towards bare skin, eyes and whatever else lies on or near the surface, and stays above the lowest point of the model.
func Grow(b *scenemodel.Built, d *scenemodel.Drawable, cover func(pi, v int) Cover, o Options) (Stats, error) {
	if err := o.Validate(); err != nil {
		return Stats{}, err
	}
	s, err := gather(b, d, cover)
	if err != nil {
		return Stats{}, err
	}
	s.gain, s.bright, s.grey = 1+o.Mottle, o.bright, o.grey
	budget := o.Triangles
	if budget == 0 {
		budget = DefaultTriangles
	}
	shells, each := split(o.Shells, budget, len(s.tris))
	l, name := &laid{}, ""
	if o.Kept != nil {
		name = s.name(each, o)
		if was := o.kept(name, len(s.tris)); was != nil {
			l = was
		}
	}
	known := len(l.Positions) > 0
	if !known {
		s.plant()
	}
	c, err := s.skin(each, o.Length, l)
	if err != nil {
		return Stats{}, err
	}
	near := c.neighbours()
	c.keepColours(near)
	c.calm(near)
	if known {
		c.len, c.lift = l.Len, l.Lift
	} else {
		s.lengths(c, near, o)
		if l.Len, l.Lift = c.len, c.lift; o.Kept != nil {
			o.keep(name, l)
		}
	}
	if o.bright > 0 {
		c.sink(o.Length)
	}
	if o.From != nil {
		c.way = c.flow(*o.From)
	}
	c.untangle(o)
	c.dropBare(true)
	marked := len(c.idx) > 0 && s.blurs(c, o)
	if !marked {
		c.dropBare(false)
	}
	if len(c.idx) == 0 {
		return Stats{}, ErrBare
	}
	c.unfold(marked)
	stride := c.comb(o, shells)
	var colours image.Image
	if marked {
		s.plant()
		if colours = s.colourMap(c, o); colours == nil {
			c.dropBare(false)
		}
	}
	if colours == nil {
		tile := patternCells * o.cell()
		for i := range c.uv {
			c.uv[i] = [2]float64{c.uv[i][0] / tile, c.uv[i][1] / tile}
		}
	}
	st := Stats{Shells: shells, SkinTriangles: len(c.idx) / 3, SourceTriangles: len(s.tris), Density: 1e-4 / (o.cell() * o.cell())}
	for t := 0; t < len(c.idx); t += 3 {
		i, j, k := c.idx[t], c.idx[t+1], c.idx[t+2]
		a := norm(cross(sub(c.pos[j], c.pos[i]), sub(c.pos[k], c.pos[i]))) / 2
		st.Area += a
		st.MeanLength += a * (c.len[i] + c.len[j] + c.len[k]) / 3
	}
	st.MeanLength /= max(st.Area, 1e-12)
	if colours != nil {
		st.MapWidth, st.MapHeight = colours.Bounds().Dx(), colours.Bounds().Dy()
	}
	part, targets := c.part(s, shells, o, stride, colours)
	st.Vertices, st.Triangles = len(part.Mesh.Positions), len(part.Mesh.Indices)/3
	weights := d.MorphWeights()
	d.Parts = append(d.Parts, part)
	if len(targets) > 0 {
		if err := d.SetMorphTargets(len(d.Parts)-1, targets); err != nil {
			return Stats{}, err
		}
		if err := d.SetMorphWeights(weights); err != nil {
			return Stats{}, err
		}
	}
	return st, nil
}

// split shares budget among the shells: as many as asked for, or DefaultShells and more where the surface is so coarse that the budget has room for them.
func split(asked, budget, source int) (shells, each int) {
	shells = asked
	if shells == 0 {
		shells = min(max(budget/max(source, 1), DefaultShells), 20)
		if budget < DefaultShells*minSkin {
			shells = max(budget/minSkin, MinShells)
		}
	}
	return shells, min(max(budget/shells, minSkin), source)
}

// part stacks the shells over c. Shell k of n stands about k/n of the fur's length above the skin (see height). Its vertex alpha makes the strands' heights, which the pattern keeps in its own alpha, pass the one cutoff only where they reach the shell, so the shells share a material. colours is the coat's colour map, nil for the seamless pattern, of strands with the one stride, under the colours of the corners.
func (c *coarse) part(s *source, shells int, o Options, stride float64, colours image.Image) (scenemodel.Part, []scenemodel.MorphTarget) {
	n := len(c.pos)
	m := render3d.Mesh{}
	var colors []math3d.Vec4
	var skin *scenemodel.PartSkin
	if c.joints != nil {
		skin = &scenemodel.PartSkin{}
	}
	lie := make([][3]float64, n)
	for i := range n {
		lie[i] = c.lie(i, o)
	}
	for k := 1; k <= shells; k++ {
		for i := range n {
			h := height(c.pos[i], k, shells)
			reach := h - 0.5/float64(shells)
			m.Positions = append(m.Positions, vec3(add(c.local[i], c.toLocal[i].vector(c.stand(i, lie[i], h)))))
			m.Normals = append(m.Normals, vec3(unit(c.toLocal[i].vector(c.nrm[i]))))
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(c.uv[i][0]), Y: float32(c.uv[i][1])})
			m.UV2s = append(m.UV2s, math3d.Vec2{X: float32(luminance(c.tip[i])), Y: float32(reach)})
			col := shade(c.root[i], c.tip[i], reach)
			if colours != nil {
				// The map has the colour itself, so the corner keeps what the height does to it.
				own := c.root[i]
				for k := range own {
					own[k] = max(own[k], 0.02)
				}
				col = shade(own, own, reach)
				for k := range col {
					col[k] /= own[k]
				}
			}
			if o.Ticked > 0 {
				col = scale(col, banded(o.Ticked, reach))
			}
			colors = append(colors, math3d.Vec4{X: float32(col[0]), Y: float32(col[1]), Z: float32(col[2]), W: float32(patternCutoff / (patternCutoff + (1-patternCutoff)*reach))})
		}
		if skin != nil {
			skin.Joints = append(skin.Joints, c.joints...)
			skin.Weights = append(skin.Weights, c.weights...)
		}
		for _, i := range c.idx {
			m.Indices = append(m.Indices, uint32((k-1)*n)+i)
		}
	}
	var targets []scenemodel.MorphTarget
	for t, name := range s.morphs {
		mt := scenemodel.MorphTarget{Name: name}
		for range shells {
			mt.Positions = append(mt.Positions, c.morphPos[t]...)
			if c.morphNrm[t] != nil {
				mt.Normals = append(mt.Normals, c.morphNrm[t]...)
			}
		}
		targets = append(targets, mt)
	}
	mean := [3]float64{}
	for i := range n {
		mean = add(mean, scale(c.tip[i], 1/float64(n)))
	}
	if colours == nil {
		colours = newPattern(o, stride).tile(mean)
	}
	mat := scenemodel.Material{
		Name:        PartName,
		BaseColor:   math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:   0.9,
		AlphaMode:   render3d.AlphaMask,
		AlphaCutoff: patternCutoff,
		// The pattern's alpha is a height, so its mips average to shorter, denser fur instead of thinning it to nothing as a mask's would.
		BaseColorTexture: &scenemodel.Texture{Name: PartName, Image: colours, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true},
		OcclusionTexture: depthMap(), OcclusionStrength: 1,
		SlotUVs: render3d.MaterialSlotUVs{Occlusion: render3d.TextureUV{UVSet: 1}},
		Sheen:   render3d.SheenFeature{Color: [3]float32{float32(0.25 * mean[0]), float32(0.25 * mean[1]), float32(0.25 * mean[2])}, Roughness: 0.6},
	}
	id := uint32(0)
	for _, d := range s.b.Drawables {
		for pi := range d.Parts {
			id = max(id, d.Parts[pi].MeshID+1, d.Parts[pi].MaterialID+1)
		}
	}
	return scenemodel.Part{Mesh: m, MeshID: id, VertexColors: colors, Material: mat, MaterialID: id, Skin: skin}, targets
}

// shade is the colour at height h of fur that runs from root to tip, linear colours: deeper at the roots, where coloured fur also grows more saturated while white fur stays white (see lit): what lights a root comes off the tips round it.
func shade(root, tip [3]float64, h float64) [3]float64 {
	t := h * h * (3 - 2*h)
	open := 0.6 + 0.4*math.Pow(h, 0.9)
	var out [3]float64
	for k := range 3 {
		v := root[k] + (tip[k]-root[k])*t
		out[k] = math.Pow(max(v, 0), 1+0.12*(1-h)) * lit(open, tip[k])
	}
	return out
}

// palest is the most a hair throws back, without which white strands would not stand apart where nothing else shades them.
const palest = 0.95

// lit is how bright a hair looks among others that leave open to the light a share of it, when each throws back albedo of what falls on it: the light the others keep off comes back from them, so dark fur has depth and white fur next to none. Shade baked any deeper would count twice in a renderer that traces light, which shades the shells by themselves and loses some at every bounce.
func lit(open, albedo float64) float64 {
	albedo = min(max(albedo, 0), palest)
	return open / (1 - albedo*(1-open))
}

// lie is how the tip of the fur at vertex i moves along the surface, as a share of its length: along the comb, and a little to a side that changes over about three lengths, so the coat is not laid by a machine.
func (c *coarse) lie(i int, o Options) [3]float64 { return c.lieOn(c.nrm[i], i, o) }

// lieOn is the same on a surface that faces along n there.
func (c *coarse) lieOn(n [3]float64, i int, o Options) [3]float64 {
	rest := o.Comb
	if c.way != nil {
		rest = add(scale(c.way[i], shortLean), [3]float64{0, -sag, 0})
	}
	v := scale(o.CombAt(c.pos[i], rest), 1+flatLean*o.Flat)
	size := 3 * o.Length
	p := scale(c.pos[i], 1/size)
	v = add(v, scale([3]float64{noise(p, o.Seed, 1), noise(p, o.Seed, 2), noise(p, o.Seed, 3)}, 0.6*(0.4+0.6*o.Clump)))
	return sub(v, scale(n, scenecore3.Dot3(v, n)))
}

// flatLean is how much farther than combed the tips of flat fur lean.
const flatLean = 1.5

// tie is the nearest of the ties to p and how far it is, 0 without any.
func (o *Options) tie(p [3]float64) (at [3]float64, far float64) {
	for i, t := range o.Ties {
		if d := norm(sub(t, p)); i == 0 || d < far {
			at, far = t, d
		}
	}
	return at, far
}

// onStroke is how far along the stroke nearest to p the place nearest to it lies, from 0 to 1, and 1 without strokes.
func (o *Options) onStroke(p [3]float64) float64 {
	near, on := math.Inf(1), 1.0
	for _, s := range o.Strokes {
		long, at, mine := 0.0, 0.0, false
		for i := range len(s) - 1 {
			d := sub(s[i+1], s[i])
			l := norm(d)
			t := min(max(dot(sub(p, s[i]), d)/max(l*l, 1e-30), 0), 1)
			if far := norm(sub(p, add(s[i], scale(d, t)))); far < near {
				near, at, mine = far, long+t*l, true
			}
			long += l
		}
		if mine {
			on = at / max(long, 1e-30)
		}
	}
	return on
}

// CombAt is the direction the fur is combed in at p: along the strokes near it, by how near they are, and otherwise rest.
func (o *Options) CombAt(p, rest [3]float64) [3]float64 {
	if tie, d := o.tie(p); d > 0 {
		return scale(sub(tie, p), 1/d)
	}
	if len(o.Strokes) == 0 {
		return rest
	}
	var sum [3]float64
	weight, free := 0.0, 1.0
	for _, s := range o.Strokes {
		near, long := math.Inf(1), 0.0
		var way [3]float64
		for i := range len(s) - 1 {
			d := sub(s[i+1], s[i])
			l := norm(d)
			t := min(max(dot(sub(p, s[i]), d)/max(l*l, 1e-30), 0), 1)
			long += l
			if far := norm(sub(p, add(s[i], scale(d, t)))); far < near {
				near = far
				// It turns from corner to corner rather than at each.
				way = unit(add(scale(tangent(s, i), 1-t), scale(tangent(s, i+1), t)))
			}
		}
		r := near / max(0.5*long, 2*o.Length)
		w := math.Exp(-2 * r * r)
		free *= 1 - w
		sum, weight = add(sum, scale(way, w*w)), weight+w*w
	}
	if weight < 1e-12 {
		return rest
	}
	return add(scale(rest, free), scale(sum, (1-free)*max(norm(rest), strokeLean)/weight))
}

// strokeLean is the least the tips lean along a stroke as a share of their length, however upright the fur is elsewhere.
const strokeLean = 0.8

// tangent is the direction of the stroke s at its point i.
func tangent(s [][3]float64, i int) [3]float64 {
	return unit(sub(s[min(i+1, len(s)-1)], s[max(i-1, 0)]))
}

// noise is smooth value noise from -1 to 1 over the unit lattice.
func noise(p [3]float64, seed int64, channel uint64) float64 {
	var base [3]int64
	var f [3]float64
	for k := range 3 {
		fl := math.Floor(p[k])
		base[k], f[k] = int64(fl), p[k]-fl
		f[k] = f[k] * f[k] * (3 - 2*f[k])
	}
	sum := 0.0
	for c := range 8 {
		w := 1.0
		h := uint64(seed)*0x9e3779b97f4a7c15 + channel*0xd6e8feb86659fd93
		for k := range 3 {
			b := int64(c>>k) & 1
			if b == 1 {
				w *= f[k]
			} else {
				w *= 1 - f[k]
			}
			h = mix(h ^ uint64(base[k]+b)*0xbf58476d1ce4e5b9)
		}
		sum += w * (2*unitFloat(h) - 1)
	}
	return sum
}

// mix is splitmix64's finalizer.
func mix(z uint64) uint64 {
	z += 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func unitFloat(h uint64) float64 { return float64(h>>11) / (1 << 53) }

func add(a, b [3]float64) [3]float64 { return scenecore3.Vec3Add(a, b) }
func sub(a, b [3]float64) [3]float64 { return scenecore3.Sub3(a, b) }
func scale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}
func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func norm(a [3]float64) float64 { return math.Sqrt(scenecore3.Dot3(a, a)) }
func unit(a [3]float64) [3]float64 {
	if l := norm(a); l > 1e-20 {
		return scale(a, 1/l)
	}
	return [3]float64{0, 1, 0}
}
func vec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}
func array(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }
