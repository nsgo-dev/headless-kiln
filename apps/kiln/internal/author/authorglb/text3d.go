package authorglb

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/draw/typeface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Text3D fill modes, horizontal alignments and vertical alignments, after Blender's Text object.
var (
	Text3DFills   = []string{"both", "front", "back", "none"}
	Text3DAligns  = []string{"left", "center", "right", "justify"}
	Text3DVAligns = []string{"baseline", "top", "center", "bottom"}
)

// Text3D material names: the front and back caps and the extruded and bevelled sides, Blender's two material slots of a converted text object.
const (
	Text3DFaceMaterial = "text_face"
	Text3DSideMaterial = "text_side"
)

// Text3DOptions describes a block of 3D text. Lengths are metres except where noted.
type Text3DOptions struct {
	Text string
	// Font is the TrueType or OpenType data; nil uses the embedded Go Regular.
	Font []byte
	// Face is the font when it was read from a file, instead of Font.
	Face *sfnt.Font
	// FontName names the font in the report.
	FontName string
	// Size is the em size.
	Size float64
	// Extrude is how far the text extends each way along Z, Blender's Extrude.
	Extrude float64
	// BevelDepth rounds the outline edges outward and the caps forward by this much; BevelResolution adds profile segments to the 45-degree chamfer of 0.
	BevelDepth      float64
	BevelResolution int
	// Offset grows (or, negative, shrinks) every outline.
	Offset float64
	Fill   string
	Align  string
	VAlign string
	// LineSpacing, CharSpacing and WordSpacing scale the line height, every advance and the advance of whitespace.
	LineSpacing float64
	CharSpacing float64
	WordSpacing float64
	// Resolution is how many straight pieces approximate each curve of a glyph outline.
	Resolution int
	// FaceColor and SideColor are sRGB #RRGGBB.
	FaceColor string
	SideColor string
}

// DefaultText3DOptions returns the defaults of kiln gen mesh text3d.
func DefaultText3DOptions() Text3DOptions {
	return Text3DOptions{
		Size:            1,
		Extrude:         0.1,
		BevelResolution: 4,
		Fill:            "both",
		Align:           "left",
		VAlign:          "baseline",
		LineSpacing:     1,
		CharSpacing:     1,
		WordSpacing:     1,
		Resolution:      12,
		FaceColor:       "#e8e8e8",
		SideColor:       "#8c8c8c",
	}
}

// Text3DReport describes built 3D text.
type Text3DReport struct {
	Font          string         `json:"font"`
	Lines         int            `json:"lines"`
	Glyphs        int            `json:"glyphs"`
	MissingGlyphs []string       `json:"missingGlyphs"`
	KernPairs     int            `json:"kernPairs"`
	Vertices      int            `json:"vertices"`
	Triangles     int            `json:"triangles"`
	FaceTriangles int            `json:"faceTriangles"`
	SideTriangles int            `json:"sideTriangles"`
	Materials     []string       `json:"materials"`
	Bounds        scenecore4.Box `json:"bounds"`
}

// UnescapeText3D turns the two-character escapes \n and \\ of a command-line text into a line break and a backslash, leaving any other backslash as it is.
func UnescapeText3D(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && (s[i+1] == 'n' || s[i+1] == '\\') {
			if s[i+1] == 'n' {
				b.WriteByte('\n')
			} else {
				b.WriteByte('\\')
			}
			i++
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func finitePositive(v float64) bool { return v > 0 && !math.IsInf(v, 0) }

func (o Text3DOptions) Validate() error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case strings.TrimSpace(o.Text) == "":
		return errors.New("text is empty")
	case !finitePositive(o.Size):
		return fmt.Errorf("size must be > 0, got %v", o.Size)
	case !finite(o.Extrude) || o.Extrude < 0:
		return fmt.Errorf("extrude must be >= 0, got %v", o.Extrude)
	case !finite(o.BevelDepth) || o.BevelDepth < 0:
		return fmt.Errorf("bevel depth must be >= 0, got %v", o.BevelDepth)
	case o.BevelResolution < 0 || o.BevelResolution > 32:
		return fmt.Errorf("bevel resolution must be 0-32, got %d", o.BevelResolution)
	case !finite(o.Offset):
		return fmt.Errorf("offset must be finite, got %v", o.Offset)
	case !slices.Contains(Text3DFills, o.Fill):
		return fmt.Errorf("fill must be %s, got %q", strings.Join(Text3DFills, ", "), o.Fill)
	case !slices.Contains(Text3DAligns, o.Align):
		return fmt.Errorf("align must be %s, got %q", strings.Join(Text3DAligns, ", "), o.Align)
	case !slices.Contains(Text3DVAligns, o.VAlign):
		return fmt.Errorf("valign must be %s, got %q", strings.Join(Text3DVAligns, ", "), o.VAlign)
	case !finitePositive(o.LineSpacing):
		return fmt.Errorf("line spacing must be > 0, got %v", o.LineSpacing)
	case !finitePositive(o.CharSpacing):
		return fmt.Errorf("char spacing must be > 0, got %v", o.CharSpacing)
	case !finitePositive(o.WordSpacing):
		return fmt.Errorf("word spacing must be > 0, got %v", o.WordSpacing)
	case o.Resolution < 1 || o.Resolution > 64:
		return fmt.Errorf("resolution must be 1-64, got %d", o.Resolution)
	}
	if _, err := ParseExtrude2DColor(o.FaceColor); err != nil {
		return fmt.Errorf("face color %q must be #RRGGBB", o.FaceColor)
	}
	if _, err := ParseExtrude2DColor(o.SideColor); err != nil {
		return fmt.Errorf("side color %q must be #RRGGBB", o.SideColor)
	}
	return nil
}

// text3dShape is one glyph outline with its counters, in font units: the outline counter-clockwise, the counters clockwise, so the solid lies to the left of every loop.
type text3dShape struct {
	loops []cadcore.OutlineLoop
}

// text3dSample is one ring of the side profile: the outward offset and Z in font units, the profile normal (outward, z) and the distance along the profile in ems.
type text3dSample struct {
	off, z, nr, nz, v float64
}

// BuildText3D lays out, extrudes and bevels o.Text and returns it as one object with a face and a side material.
func BuildText3D(o Text3DOptions) (*scenemodel.Built, Text3DReport, error) {
	if err := o.Validate(); err != nil {
		return nil, Text3DReport{}, err
	}
	f, ttf := o.Face, o.Font
	if f == nil {
		if ttf == nil {
			ttf, _ = cadcore.TextFont("")
		}
		var err error
		if f, err = sfnt.Parse(ttf); err != nil {
			return nil, Text3DReport{}, fmt.Errorf("font %s: %w", o.FontName, err)
		}
	}
	shapes, rep, err := text3dLayout(f, o)
	if err != nil {
		return nil, Text3DReport{}, err
	}
	if len(shapes) == 0 {
		return nil, Text3DReport{}, fmt.Errorf("text %q has no glyph outlines in font %s%s", o.Text, o.FontName, typeface.Hint(o.Text, false))
	}
	upem := float64(f.UnitsPerEm())
	face, side, err := text3dMeshes(shapes, o, upem)
	if err != nil {
		return nil, Text3DReport{}, err
	}

	faceLin, _ := ParseExtrude2DColor(o.FaceColor)
	sideLin, _ := ParseExtrude2DColor(o.SideColor)
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("text")
	_ = root.AddChild(n)
	d := &scenemodel.Drawable{Node: n}
	hollow := o.Fill != "both" && len(side.Indices) > 0 // the letters show their inside
	matNames := map[uint32]string{}
	var mn, mx [3]float64
	first := true
	for i, part := range []struct {
		mesh  render3d.Mesh
		name  string
		color [3]float32
		tris  *int
	}{{face, Text3DFaceMaterial, faceLin, &rep.FaceTriangles}, {side, Text3DSideMaterial, sideLin, &rep.SideTriangles}} {
		if len(part.mesh.Indices) == 0 {
			continue
		}
		id := uint32(i + 1)
		ext2dEnsureTangents(&part.mesh)
		d.Parts = append(d.Parts, scenemodel.Part{
			Mesh:       part.mesh,
			MeshID:     id,
			Material:   scenemodel.Material{Name: part.name, DoubleSided: hollow, BaseColor: math3d.Vec4{X: part.color[0], Y: part.color[1], Z: part.color[2], W: 1}, Roughness: 0.5},
			MaterialID: id,
		})
		matNames[id] = part.name
		rep.Materials = append(rep.Materials, part.name)
		*part.tris = len(part.mesh.Indices) / 3
		rep.Triangles += len(part.mesh.Indices) / 3
		rep.Vertices += len(part.mesh.Positions)
		for _, p := range part.mesh.Positions {
			v := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			for k := range 3 {
				if first || v[k] < mn[k] {
					mn[k] = v[k]
				}
				if first || v[k] > mx[k] {
					mx[k] = v[k]
				}
			}
			first = false
		}
	}
	if len(d.Parts) == 0 {
		return nil, Text3DReport{}, errors.New("text3d builds no faces: -fill none needs -extrude or -bevel-depth")
	}
	rep.Bounds = scenecore4.Box{Min: mn, Max: mx}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"text": n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    len(d.Parts),
		Materials: len(d.Parts),
	}
	scenelod.NameMaterials(b, matNames)
	return b, rep, nil
}

// text3dLayout places every glyph of o.Text in font units, x right and y up, and returns its outlines.
func text3dLayout(f *sfnt.Font, o Text3DOptions) ([]text3dShape, Text3DReport, error) {
	rep := Text3DReport{Font: o.FontName, MissingGlyphs: []string{}}
	var buf sfnt.Buffer
	ppem := fixed.I(int(f.UnitsPerEm()))
	met, err := f.Metrics(&buf, ppem, font.HintingNone)
	if err != nil {
		return nil, rep, fmt.Errorf("font %s: %w", o.FontName, err)
	}
	ascent, descent := float64(met.Ascent)/64, float64(met.Descent)/64
	lineH := float64(met.Height) / 64 * o.LineSpacing
	units := func(v fixed.Int26_6) float64 { return float64(v) / 64 }
	advance := func(gi sfnt.GlyphIndex) (float64, error) {
		a, err := f.GlyphAdvance(&buf, gi, ppem, font.HintingNone)
		return units(a), err
	}
	spaceGI, _ := f.GlyphIndex(&buf, ' ')
	spaceAdv, err := advance(spaceGI)
	if err != nil {
		return nil, rep, fmt.Errorf("font %s: %w", o.FontName, err)
	}

	type placed struct {
		gi    sfnt.GlyphIndex
		x     float64
		space bool
	}
	type line struct {
		glyphs []placed
		width  float64
		spaces int
	}
	text := strings.ReplaceAll(o.Text, "\r\n", "\n")
	var lines []line
	for _, s := range strings.Split(text, "\n") {
		var ln line
		pen := 0.0
		var prev sfnt.GlyphIndex
		for _, r := range s {
			if unicode.IsSpace(r) {
				ln.glyphs = append(ln.glyphs, placed{x: pen, space: true})
				pen += spaceAdv * o.WordSpacing * o.CharSpacing
				ln.spaces++
				prev = 0
				continue
			}
			gi, err := f.GlyphIndex(&buf, r)
			if err != nil || gi == 0 {
				if q := string(r); !slices.Contains(rep.MissingGlyphs, q) {
					rep.MissingGlyphs = append(rep.MissingGlyphs, q)
				}
				// The missing glyph keeps its place with the font's .notdef advance, as Blender keeps a box.
				a, err := advance(0)
				if err != nil {
					return nil, rep, fmt.Errorf("font %s: %w", o.FontName, err)
				}
				pen += a * o.CharSpacing
				prev = 0
				continue
			}
			if prev != 0 {
				if k, err := f.Kern(&buf, prev, gi, ppem, font.HintingNone); err == nil && k != 0 {
					pen += units(k)
					rep.KernPairs++
				}
			}
			ln.glyphs = append(ln.glyphs, placed{gi: gi, x: pen})
			a, err := advance(gi)
			if err != nil {
				return nil, rep, fmt.Errorf("font %s, glyph %q: %w", o.FontName, r, err)
			}
			pen += a * o.CharSpacing
			prev = gi
		}
		ln.width = pen
		lines = append(lines, ln)
	}
	rep.Lines = len(lines)

	widest := 0.0
	for _, ln := range lines {
		widest = max(widest, ln.width)
	}
	if o.Align == "justify" {
		// Every line but the last stretches its word gaps to the widest line.
		for li := range lines[:len(lines)-1] {
			ln := &lines[li]
			if ln.spaces == 0 {
				continue
			}
			gap := (widest - ln.width) / float64(ln.spaces)
			shift := 0.0
			for gi := range ln.glyphs {
				ln.glyphs[gi].x += shift
				if ln.glyphs[gi].space {
					shift += gap
				}
			}
			ln.width = widest
		}
	}

	top := ascent
	bottom := -float64(len(lines)-1)*lineH - descent
	var dy float64
	switch o.VAlign {
	case "top":
		dy = -top
	case "bottom":
		dy = -bottom
	case "center":
		dy = -(top + bottom) / 2
	}

	var shapes []text3dShape
	for li, ln := range lines {
		var dx float64
		switch o.Align {
		case "center":
			dx = -ln.width / 2
		case "right":
			dx = -ln.width
		}
		baseline := dy - float64(li)*lineH
		for _, g := range ln.glyphs {
			if g.space {
				continue
			}
			segs, err := f.LoadGlyph(&buf, g.gi, ppem, nil)
			if err != nil {
				return nil, rep, fmt.Errorf("font %s, glyph %d: %w", o.FontName, g.gi, err)
			}
			x0 := dx + g.x
			pt := func(p fixed.Point26_6) cadcore.Vec2 {
				return cadcore.Vec2{X: x0 + units(p.X), Y: baseline - units(p.Y)}
			}
			gs := text3dShapes(cadcore.FlattenOutline(segs, pt, o.Resolution))
			if len(gs) > 0 {
				rep.Glyphs++
				shapes = append(shapes, gs...)
			}
		}
	}
	return shapes, rep, nil
}

// text3dShapes cleans the loops of one glyph, nests counters in their outlines and orients them so the solid lies to the left of every loop.
func text3dShapes(raw []cadcore.OutlineLoop) []text3dShape {
	var loops []cadcore.OutlineLoop
	for _, l := range raw {
		var c cadcore.OutlineLoop
		for i, p := range l.Pts {
			if n := len(c.Pts); n > 0 && p.Sub(c.Pts[n-1]).LenSq() < 1e-12 {
				c.Corner[n-1] = c.Corner[n-1] || l.Corner[i]
				continue
			}
			c.Pts = append(c.Pts, p)
			c.Corner = append(c.Corner, l.Corner[i])
		}
		for n := len(c.Pts); n > 1 && c.Pts[0].Sub(c.Pts[n-1]).LenSq() < 1e-12; n = len(c.Pts) {
			c.Corner[0] = c.Corner[0] || c.Corner[n-1]
			c.Pts, c.Corner = c.Pts[:n-1], c.Corner[:n-1]
		}
		if len(c.Pts) >= 3 && math.Abs(text3dArea(c.Pts)) > 1e-9 {
			loops = append(loops, c)
		}
	}
	pts := make([][]cadcore.Vec2, len(loops))
	for i, l := range loops {
		pts[i] = l.Pts
	}
	parents := cadcore.NestLoops(pts)
	index := map[int]int{}
	var shapes []text3dShape
	for i, l := range loops {
		if parents[i] == -1 {
			index[i] = len(shapes)
			shapes = append(shapes, text3dShape{loops: []cadcore.OutlineLoop{text3dOrient(l, true)}})
		}
	}
	for i, l := range loops {
		if p := parents[i]; p >= 0 {
			s := &shapes[index[p]]
			s.loops = append(s.loops, text3dOrient(l, false))
		}
	}
	return shapes
}

func text3dOrient(l cadcore.OutlineLoop, ccw bool) cadcore.OutlineLoop {
	if (text3dArea(l.Pts) > 0) != ccw {
		l.Pts, l.Corner = slices.Clone(l.Pts), slices.Clone(l.Corner)
		slices.Reverse(l.Pts)
		slices.Reverse(l.Corner)
	}
	return l
}

func text3dArea(pts []cadcore.Vec2) float64 {
	a := 0.0
	for i, p := range pts {
		a += p.Cross(pts[(i+1)%len(pts)])
	}
	return a / 2
}

// text3dProfile returns the side rings from the back cap to the front cap in font units, and whether their normals blend smoothly from ring to ring.
func text3dProfile(e, b, off float64, res int) ([]text3dSample, bool) {
	var s []text3dSample
	add := func(o, z, nr, nz float64) { s = append(s, text3dSample{off: o, z: z, nr: nr, nz: nz}) }
	if b > 0 {
		segs := res + 1
		for k := 0; k <= segs; k++ {
			t := -math.Pi/2 + math.Pi/2*float64(k)/float64(segs)
			add(off+b*math.Cos(t), -e+b*math.Sin(t), math.Cos(t), math.Sin(t))
		}
		if e > 0 {
			add(off+b, e, 1, 0)
		}
		for k := 1; k <= segs; k++ {
			t := math.Pi / 2 * float64(k) / float64(segs)
			add(off+b*math.Cos(t), e+b*math.Sin(t), math.Cos(t), math.Sin(t))
		}
	} else if e > 0 {
		add(off, -e, 1, 0)
		add(off, e, 1, 0)
	}
	for i := 1; i < len(s); i++ {
		s[i].v = s[i-1].v + math.Hypot(s[i].off-s[i-1].off, s[i].z-s[i-1].z)
	}
	return s, b > 0 && res > 0
}

// text3dLoopFrame holds the per-vertex geometry of one loop: the outward normal of the edge leaving each vertex, the offset direction (a mitre), the smooth vertex normal, which vertices are hard corners and the distance along the loop.
type text3dLoopFrame struct {
	edgeN, miter, smoothN []cadcore.Vec2
	sharp                 []bool
	arc                   []float64
}

// text3dSharpCos is the cosine of the turn above which an outline corner keeps a hard edge, Blender's 30-degree auto smooth.
var text3dSharpCos = math.Cos(30 * math.Pi / 180)

func text3dFrame(l cadcore.OutlineLoop) text3dLoopFrame {
	n := len(l.Pts)
	fr := text3dLoopFrame{edgeN: make([]cadcore.Vec2, n), miter: make([]cadcore.Vec2, n), smoothN: make([]cadcore.Vec2, n), sharp: make([]bool, n), arc: make([]float64, n+1)}
	dir := make([]cadcore.Vec2, n)
	for i := range n {
		d := l.Pts[(i+1)%n].Sub(l.Pts[i])
		ln := d.Len()
		fr.arc[i+1] = fr.arc[i] + ln
		d = d.Scale(1 / ln)
		dir[i] = d
		fr.edgeN[i] = cadcore.Vec2{X: d.Y, Y: -d.X}
	}
	for i := range n {
		pn, nn := fr.edgeN[(i+n-1)%n], fr.edgeN[i]
		bis := pn.Add(nn)
		if bis.LenSq() < 1e-18 {
			bis = nn
		}
		bis = bis.Scale(1 / bis.Len())
		fr.smoothN[i] = bis
		// A mitre keeps both edges at the offset distance; the limit of 4 stops hairpin spikes.
		fr.miter[i] = bis.Scale(1 / max(bis.Dot(nn), 0.25))
		fr.sharp[i] = l.Corner[i] && dir[(i+n-1)%n].Dot(dir[i]) < text3dSharpCos
	}
	return fr
}

type text3dBuilder struct {
	pos, nrm []cadcore.Vec3
	uv       [][2]float64
	idx      []uint32
}

func (b *text3dBuilder) vert(p, n cadcore.Vec3, u, v float64) uint32 {
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, n)
	b.uv = append(b.uv, [2]float64{u, v})
	return uint32(len(b.pos) - 1)
}

func (b *text3dBuilder) Mesh(scale float64) render3d.Mesh {
	m := render3d.Mesh{
		Positions: make([]math3d.Vec3, len(b.pos)),
		Normals:   make([]math3d.Vec3, len(b.pos)),
		UVs:       make([]math3d.Vec2, len(b.pos)),
		Indices:   b.idx,
	}
	for i, p := range b.pos {
		nr := b.nrm[i]
		if l := nr.Len(); l > 0 {
			nr = nr.Scale(1 / l)
		}
		m.Positions[i] = math3d.Vec3{X: float32(p.X * scale), Y: float32(p.Y * scale), Z: float32(p.Z * scale)}
		m.Normals[i] = math3d.Vec3{X: float32(nr.X), Y: float32(nr.Y), Z: float32(nr.Z)}
		m.UVs[i] = math3d.Vec2{X: float32(b.uv[i][0]), Y: float32(b.uv[i][1])}
	}
	return sceneuvupright.Mesh(m)
}

// text3dMeshes builds the caps and the sides of every shape, in metres.
func text3dMeshes(shapes []text3dShape, o Text3DOptions, upem float64) (face, side render3d.Mesh, err error) {
	scale := o.Size / upem
	e, bv, off := o.Extrude/scale, o.BevelDepth/scale, o.Offset/scale
	prof, smooth := text3dProfile(e, bv, off, o.BevelResolution)
	frontZ, backZ := 0.0, 0.0
	if len(prof) > 0 {
		backZ, frontZ = prof[0].z, prof[len(prof)-1].z
	}
	front := o.Fill == "both" || o.Fill == "front"
	back := o.Fill == "both" || o.Fill == "back"
	if len(prof) == 0 && front {
		// Flat text is one sheet facing the reader, as Blender converts it.
		back = false
	}

	// Planar cap UVs are in ems from the upper left corner of the outlines as the reader of each cap sees them.
	minX, maxX, maxY := math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, s := range shapes {
		for _, p := range s.loops[0].Pts {
			minX, maxX, maxY = min(minX, p.X), max(maxX, p.X), max(maxY, p.Y)
		}
	}

	var fb, sb text3dBuilder
	for si, s := range shapes {
		frames := make([]text3dLoopFrame, len(s.loops))
		for li, l := range s.loops {
			frames[li] = text3dFrame(l)
		}
		if front || back {
			capLoops := make([][]cadcore.Vec2, len(s.loops))
			var flat []cadcore.Vec2
			for li, l := range s.loops {
				capLoops[li] = make([]cadcore.Vec2, len(l.Pts))
				for i, p := range l.Pts {
					capLoops[li][i] = p.Add(frames[li].miter[i].Scale(off))
				}
				flat = append(flat, capLoops[li]...)
			}
			tris, err := cadcore.TriangulatePolygon2D(capLoops[0], capLoops[1:])
			if err != nil {
				return face, side, fmt.Errorf("glyph outline %d: %w", si, err)
			}
			for _, c := range []struct {
				on   bool
				z, n float64
			}{{front, frontZ, 1}, {back, backZ, -1}} {
				if !c.on {
					continue
				}
				base := make([]uint32, len(flat))
				for i, p := range flat {
					u := p.X - minX
					if c.n < 0 {
						u = maxX - p.X
					}
					base[i] = fb.vert(cadcore.Vec3{X: p.X, Y: p.Y, Z: c.z}, cadcore.Vec3{Z: c.n}, u/upem, (maxY-p.Y)/upem)
				}
				for _, t := range tris {
					if c.n > 0 {
						fb.idx = append(fb.idx, base[t[0]], base[t[1]], base[t[2]])
					} else {
						fb.idx = append(fb.idx, base[t[0]], base[t[2]], base[t[1]])
					}
				}
			}
		}
		for li, l := range s.loops {
			text3dSides(&sb, l, frames[li], prof, smooth, upem)
		}
	}
	return fb.Mesh(scale), sb.Mesh(scale), nil
}

// text3dSides adds the side bands of one loop between consecutive profile rings. Each ring repeats its first vertex at the end so the U coordinate runs the loop's length without wrapping; hard corners get one vertex per edge.
func text3dSides(b *text3dBuilder, l cadcore.OutlineLoop, fr text3dLoopFrame, prof []text3dSample, smooth bool, upem float64) {
	n := len(l.Pts)
	type row struct{ in, out []uint32 }
	makeRow := func(s text3dSample, nr, nz float64) row {
		r := row{in: make([]uint32, n+1), out: make([]uint32, n+1)}
		for i := 0; i <= n; i++ {
			vi := i % n
			p := l.Pts[vi].Add(fr.miter[vi].Scale(s.off))
			pos := cadcore.Vec3{X: p.X, Y: p.Y, Z: s.z}
			u, v := fr.arc[i]/upem, s.v/upem
			normal := func(d cadcore.Vec2) cadcore.Vec3 { return cadcore.Vec3{X: d.X * nr, Y: d.Y * nr, Z: nz} }
			if fr.sharp[vi] {
				r.in[i] = b.vert(pos, normal(fr.edgeN[(vi+n-1)%n]), u, v)
				r.out[i] = b.vert(pos, normal(fr.edgeN[vi]), u, v)
			} else {
				r.in[i] = b.vert(pos, normal(fr.smoothN[vi]), u, v)
				r.out[i] = r.in[i]
			}
		}
		return r
	}
	band := func(a, c row) {
		for i := range n {
			b.idx = append(b.idx, a.out[i], a.in[i+1], c.in[i+1], a.out[i], c.in[i+1], c.out[i])
		}
	}
	if smooth {
		rows := make([]row, len(prof))
		for k, s := range prof {
			rows[k] = makeRow(s, s.nr, s.nz)
		}
		for k := 1; k < len(rows); k++ {
			band(rows[k-1], rows[k])
		}
		return
	}
	for k := 1; k < len(prof); k++ {
		s0, s1 := prof[k-1], prof[k]
		dOff, dz := s1.off-s0.off, s1.z-s0.z
		ln := math.Hypot(dOff, dz)
		band(makeRow(s0, dz/ln, -dOff/ln), makeRow(s1, dz/ln, -dOff/ln))
	}
}
