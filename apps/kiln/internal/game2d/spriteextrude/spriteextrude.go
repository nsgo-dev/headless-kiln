// Package spriteextrude turns a 2D sprite into a closed 3D item mesh textured with the sprite itself, as Blockbench's "Generate from image" and Minecraft's held-item models do (kiln extrude -image): a column per opaque pixel merged into rectangles, or the traced alpha outline extruded with an optional bevel.
package spriteextrude

import (
	"errors"
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Styles and defaults of Options.
const (
	StylePixel  = "pixel"
	StyleSmooth = "smooth"

	PivotCenter = "center"
	PivotBottom = "bottom"
	PivotCustom = "custom"

	DefaultAlphaCutoff = 0.5
	DefaultPixelSize   = 1.0 / 16
	DefaultTolerance   = 1.0
	DefaultBevelSteps  = 2
	MaxBevelSteps      = 8

	// maxMiter caps how far a bevel inset moves a sharp corner, in multiples of the bevel.
	maxMiter = 2.2
	// maxBevelDepth caps the bevel at this fraction of the depth, so the two bevels never meet.
	maxBevelDepth = 0.48
	// smoothCos is the cosine of the widest angle between two side walls that still share a smoothed normal (35 degrees).
	smoothCos = 0.8191520442889918
)

// Pivot is the sprite point that lands on the origin.
type Pivot struct {
	// Mode is PivotCenter (the centre of the opaque pixels' bounds), PivotBottom (the middle of their lowest edge, so the item stands on y = 0) or PivotCustom (X, Y).
	Mode string
	// X and Y are the custom pivot as fractions of the image from its top left, y down.
	X, Y float64
}

// ParsePivot reads center, bottom or x,y fractions of the image from its top left, y down.
func ParsePivot(s string) (Pivot, error) {
	switch v := strings.ToLower(strings.TrimSpace(s)); v {
	case "", PivotCenter:
		return Pivot{Mode: PivotCenter}, nil
	case PivotBottom:
		return Pivot{Mode: PivotBottom}, nil
	}
	xs, ys, ok := strings.Cut(s, ",")
	if !ok {
		return Pivot{}, fmt.Errorf("pivot %q must be center, bottom or x,y fractions of the image", s)
	}
	x, err1 := strconv.ParseFloat(strings.TrimSpace(xs), 64)
	y, err2 := strconv.ParseFloat(strings.TrimSpace(ys), 64)
	if err1 != nil || err2 != nil || math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
		return Pivot{}, fmt.Errorf("pivot %q must be center, bottom or x,y fractions of the image", s)
	}
	return Pivot{Mode: PivotCustom, X: x, Y: y}, nil
}

// Options configures Mesh and Build.
type Options struct {
	// Name names the texture and the node, usually the image's file name.
	Name string
	// Style is StylePixel or StyleSmooth.
	Style string
	// AlphaCutoff is the alpha, as a fraction of full, at or above which a pixel is solid, in (0, 1].
	AlphaCutoff float64
	// PixelSize is the edge of one pixel in metres.
	PixelSize float64
	// Depth is the thickness in metres; 0 makes it one pixel.
	Depth float64
	Pivot Pivot
	// Tolerance is how far, in pixels, a smooth outline may stray from the traced one.
	Tolerance float64
	// Bevel is the smooth style's front and back bevel in metres, and BevelSteps its quarter-circle segments.
	Bevel      float64
	BevelSteps int
	// Axis is "z" (upright, the front facing +Z) or "y" (lying flat, the front facing +Y).
	Axis string
}

// Material is the surface the sprite's texture is multiplied by.
type Material struct {
	// BaseColor and Emissive are linear RGB.
	BaseColor           [3]float32
	Metallic, Roughness float32
	Emissive            [3]float32
}

// Bounds is an axis-aligned box in metres.
type Bounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// Report describes the mesh Mesh built.
type Report struct {
	Image        string     `json:"image"`
	Style        string     `json:"style"`
	Width        int        `json:"width"`
	Height       int        `json:"height"`
	AlphaCutoff  float64    `json:"alphaCutoff"`
	OpaquePixels int        `json:"opaquePixels"`
	PixelSize    float64    `json:"pixelSize"`
	Depth        float64    `json:"depth"`
	Pivot        [2]float64 `json:"pivot"`
	Axis         string     `json:"axis"`
	// Rects and Walls count the pixel style's merged front rectangles and side walls.
	Rects int `json:"rects,omitempty"`
	Walls int `json:"walls,omitempty"`
	// Islands, Holes, OutlineVertices and MaxError describe the smooth style's simplified outlines, MaxError in pixels; Bevel is the bevel it could fit, in metres.
	Islands         int     `json:"islands,omitempty"`
	Holes           int     `json:"holes,omitempty"`
	OutlineVertices int     `json:"outlineVertices,omitempty"`
	MaxError        float64 `json:"maxError,omitempty"`
	Bevel           float64 `json:"bevel,omitempty"`
	BevelSteps      int     `json:"bevelSteps,omitempty"`
	Vertices        int     `json:"vertices"`
	Triangles       int     `json:"triangles"`
	Bounds          Bounds  `json:"bounds"`
}

type sprite struct {
	img  *image.NRGBA
	w, h int
	cut  uint8 // solid when alpha >= cut
}

func (s *sprite) solid(x, y int) bool {
	return x >= 0 && y >= 0 && x < s.w && y < s.h && s.img.Pix[y*s.img.Stride+x*4+3] >= s.cut
}

func (o Options) normalized() (Options, error) {
	switch o.Style {
	case "":
		o.Style = StylePixel
	case StylePixel, StyleSmooth:
	default:
		return o, fmt.Errorf("style must be %s or %s, got %q", StylePixel, StyleSmooth, o.Style)
	}
	if o.AlphaCutoff == 0 {
		o.AlphaCutoff = DefaultAlphaCutoff
	}
	if !(o.AlphaCutoff > 0 && o.AlphaCutoff <= 1) {
		return o, fmt.Errorf("alpha cutoff must be above 0 and at most 1, got %v", o.AlphaCutoff)
	}
	if o.PixelSize == 0 {
		o.PixelSize = DefaultPixelSize
	}
	if !(o.PixelSize > 0) || math.IsInf(o.PixelSize, 0) {
		return o, fmt.Errorf("pixel size must be > 0, got %v", o.PixelSize)
	}
	if o.Depth == 0 {
		o.Depth = o.PixelSize
	}
	if !(o.Depth > 0) || math.IsInf(o.Depth, 0) {
		return o, fmt.Errorf("depth must be > 0, got %v", o.Depth)
	}
	if o.Tolerance == 0 {
		o.Tolerance = DefaultTolerance
	}
	if !(o.Tolerance >= 0) || math.IsInf(o.Tolerance, 0) {
		return o, fmt.Errorf("tolerance must be 0 or more pixels, got %v", o.Tolerance)
	}
	if !(o.Bevel >= 0) || math.IsInf(o.Bevel, 0) {
		return o, fmt.Errorf("bevel must be >= 0, got %v", o.Bevel)
	}
	if o.Bevel > 0 && o.Style == StylePixel {
		return o, errors.New("the pixel style has no bevel; use -style smooth")
	}
	if o.BevelSteps == 0 {
		o.BevelSteps = DefaultBevelSteps
	}
	o.BevelSteps = min(max(o.BevelSteps, 1), MaxBevelSteps)
	switch o.Axis {
	case "":
		o.Axis = "z"
	case "z", "y":
	default:
		return o, fmt.Errorf("axis must be z or y, got %q", o.Axis)
	}
	if o.Pivot.Mode == "" {
		o.Pivot.Mode = PivotCenter
	}
	return o, nil
}

// Mesh builds the closed mesh of img and the texture it is drawn with: img itself for the pixel style, and for the smooth style img with the colours of its solid pixels bled into the transparent ones around them, so the outline's simplification and the bevel never show the transparent background.
func Mesh(img image.Image, opts Options) (render3d.Mesh, *image.NRGBA, Report, error) {
	o, err := opts.normalized()
	if err != nil {
		return render3d.Mesh{}, nil, Report{}, err
	}
	nrgba := mediasprite.ToNRGBA(img)
	b := nrgba.Bounds()
	s := &sprite{img: nrgba, w: b.Dx(), h: b.Dy(), cut: alphaCut(o.AlphaCutoff)}
	if s.w == 0 || s.h == 0 {
		return render3d.Mesh{}, nil, Report{}, errors.New("the image is empty")
	}
	x0, y0, x1, y1, n := s.w, s.h, 0, 0, 0
	for y := range s.h {
		for x := range s.w {
			if s.solid(x, y) {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
				n++
			}
		}
	}
	if n == 0 {
		return render3d.Mesh{}, nil, Report{}, fmt.Errorf("no pixel of the %dx%d image has alpha at or above %v", s.w, s.h, o.AlphaCutoff)
	}
	var px, py float64
	switch o.Pivot.Mode {
	case PivotCenter:
		px, py = float64(x0+x1)/2, float64(y0+y1)/2
	case PivotBottom:
		px, py = float64(x0+x1)/2, float64(y1)
	case PivotCustom:
		px, py = o.Pivot.X*float64(s.w), o.Pivot.Y*float64(s.h)
	default:
		return render3d.Mesh{}, nil, Report{}, fmt.Errorf("pivot mode must be %s, %s or %s, got %q", PivotCenter, PivotBottom, PivotCustom, o.Pivot.Mode)
	}
	mb := &meshBuilder{
		w: float64(s.w), h: float64(s.h),
		toWorld: func(x, y, z float64) [3]float64 {
			return [3]float64{(x - px) * o.PixelSize, (py - y) * o.PixelSize, z}
		},
	}
	rep := Report{Image: o.Name, Style: o.Style, Width: s.w, Height: s.h, AlphaCutoff: o.AlphaCutoff, OpaquePixels: n, PixelSize: o.PixelSize, Depth: o.Depth, Pivot: [2]float64{px, py}, Axis: o.Axis}
	tex := nrgba
	if o.Style == StylePixel {
		pixelMesh(s, o, mb, &rep)
	} else {
		if err := smoothMesh(s, o, mb, &rep); err != nil {
			return render3d.Mesh{}, nil, Report{}, err
		}
		bled, _, err := mediatexpack.BleedTextureAlpha(nrgba, mediatexpack.TexBleedOptions{AlphaCutoff: s.cut - 1, Radius: int(math.Ceil(o.Tolerance)) + 2, PreserveAlphaSet: true})
		if err != nil {
			return render3d.Mesh{}, nil, Report{}, err
		}
		tex = bled
	}
	mesh := mb.mesh(o.Axis == "y")
	rep.Vertices, rep.Triangles = len(mesh.Positions), len(mesh.Indices)/3
	rep.Bounds = meshBounds(mesh)
	return mesh, tex, rep, nil
}

// alphaCut is the 8-bit alpha at or above which a pixel is solid.
func alphaCut(cutoff float64) uint8 {
	return uint8(min(max(math.Ceil(cutoff*255-1e-9), 1), 255))
}

// Build is Mesh as a model of one node and one material: the texture as base colour, cut out at the alpha cutoff (glTF alphaMode MASK), sampled nearest for the pixel style and linear for the smooth one, single-sided.
func Build(img image.Image, opts Options, mat Material) (*scenemodel.Built, Report, error) {
	mesh, tex, rep, err := Mesh(img, opts)
	if err != nil {
		return nil, Report{}, err
	}
	sampler := render3d.SamplerNearestClamp()
	if rep.Style == StyleSmooth {
		sampler = render3d.SamplerLinearClamp()
	}
	name := "sprite"
	if stem := nodeName(rep.Image); stem != "" {
		name = stem
	}
	m := scenemodel.Material{
		Name:             name,
		BaseColor:        math3d.Vec4{X: mat.BaseColor[0], Y: mat.BaseColor[1], Z: mat.BaseColor[2], W: 1},
		Metallic:         mat.Metallic,
		Roughness:        mat.Roughness,
		Emissive:         math3d.Vec3{X: mat.Emissive[0], Y: mat.Emissive[1], Z: mat.Emissive[2]},
		BaseColorTexture: &scenemodel.Texture{Name: rep.Image, Image: tex, Sampler: sampler},
		AlphaMode:        render3d.AlphaMask,
		AlphaCutoff:      (float32(alphaCut(rep.AlphaCutoff)) - 0.5) / 255,
	}
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)
	d := &scenemodel.Drawable{Node: n, Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, Material: m, MaterialID: 1}}}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}, rep, nil
}

// nodeName is the file stem of path with every character but letters, digits and underscores replaced by underscores.
func nodeName(path string) string {
	stem := path[strings.LastIndexAny(path, `/\`)+1:]
	if i := strings.LastIndexByte(stem, '.'); i > 0 {
		stem = stem[:i]
	}
	return strings.Map(func(r rune) rune {
		if r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, stem)
}

// meshBuilder collects faces in image coordinates (x right, y down, in pixels) and places them in metres.
type meshBuilder struct {
	w, h      float64
	toWorld   func(x, y, z float64) [3]float64
	positions [][3]float64
	normals   [][3]float64
	uvs       [][2]float64
	indices   []uint32
}

// vertex is a face corner: its position in metres before the axis turn, its normal and its texture coordinate.
type vertex struct {
	pos [3]float64
	n   [3]float64
	uv  [2]float64
}

// face adds the triangles tris over verts, each wound so its geometric normal points along ref.
func (b *meshBuilder) face(verts []vertex, tris [][3]int, ref [3]float64) {
	base := uint32(len(b.positions))
	for _, v := range verts {
		b.positions = append(b.positions, v.pos)
		b.normals = append(b.normals, v.n)
		b.uvs = append(b.uvs, v.uv)
	}
	for _, t := range tris {
		p0, p1, p2 := verts[t[0]].pos, verts[t[1]].pos, verts[t[2]].pos
		c := cross3(sub3(p1, p0), sub3(p2, p0))
		if dot3(c, ref) < 0 {
			t[1], t[2] = t[2], t[1]
		}
		b.indices = append(b.indices, base+uint32(t[0]), base+uint32(t[1]), base+uint32(t[2]))
	}
}

// mesh is what the builder holds, turned to lie flat when flat is set: +Z goes to +Y and +Y to -Z.
func (b *meshBuilder) mesh(flat bool) render3d.Mesh {
	turn := func(v [3]float64) [3]float64 {
		if flat {
			return [3]float64{v[0], v[2], -v[1]}
		}
		return v
	}
	m := render3d.Mesh{
		Positions: make([]math3d.Vec3, len(b.positions)),
		Normals:   make([]math3d.Vec3, len(b.normals)),
		UVs:       make([]math3d.Vec2, len(b.uvs)),
		Indices:   b.indices,
	}
	for i, p := range b.positions {
		p = turn(p)
		n := turn(b.normals[i])
		m.Positions[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
		m.Normals[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
		m.UVs[i] = math3d.Vec2{X: float32(b.uvs[i][0]), Y: float32(b.uvs[i][1])}
	}
	return m
}

func meshBounds(m render3d.Mesh) Bounds {
	var bd Bounds
	for i, p := range m.Positions {
		v := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		for k := range 3 {
			if i == 0 || v[k] < bd.Min[k] {
				bd.Min[k] = v[k]
			}
			if i == 0 || v[k] > bd.Max[k] {
				bd.Max[k] = v[k]
			}
		}
	}
	for k := range 3 {
		bd.Min[k], bd.Max[k] = round6(bd.Min[k]), round6(bd.Max[k])
		bd.Size[k] = round6(bd.Max[k] - bd.Min[k])
	}
	return bd
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

func sub3(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func dot3(a, b [3]float64) float64    { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross3(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func norm3(v [3]float64) [3]float64 {
	l := math.Sqrt(dot3(v, v))
	if l == 0 {
		return v
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}
