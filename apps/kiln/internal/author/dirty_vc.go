package author

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// Defaults and limits of Blender's Dirty Vertex Colors operator (paint.vertex_color_dirt).
const (
	DefaultDirtyVCBlurStrength   = 1.0
	MinDirtyVCBlurStrength       = 0.01
	MaxDirtyVCBlurStrength       = 1.0
	DefaultDirtyVCBlurIterations = 1
	MaxDirtyVCBlurIterations     = 40
	DefaultDirtyVCCleanAngle     = 180.0
	DefaultDirtyVCDirtAngle      = 0.0
	MaxDirtyVCAngle              = 180.0
	DefaultDirtyVCBakeSize       = 1024
	MinDirtyVCBakeSize           = 8
	MaxDirtyVCBakeSize           = 8192

	dvcBakeMargin = 16
)

// DirtyVCMode selects how the dirt mask is combined with existing COLOR_0.
type DirtyVCMode string

const (
	DirtyVCReplace  DirtyVCMode = "replace"
	DirtyVCMultiply DirtyVCMode = "multiply"
)

// ParseDirtyVCMode parses a dirty vertex colour combine mode.
func ParseDirtyVCMode(s string) (DirtyVCMode, error) {
	switch m := DirtyVCMode(strings.ToLower(strings.TrimSpace(s))); m {
	case DirtyVCReplace, DirtyVCMultiply:
		return m, nil
	}
	return "", fmt.Errorf("unknown mode %q (want replace or multiply)", s)
}

// DirtyVCOptions configures DirtyVertexColorsGLB. Angles are in degrees.
type DirtyVCOptions struct {
	BlurStrength   float64
	BlurIterations int
	CleanAngle     float64
	DirtAngle      float64
	DirtOnly       bool
	Normalize      bool
	Mode           DirtyVCMode
	// Attr, when set, writes the mask as this FLOAT SCALAR vertex attribute (leading underscore) instead of into COLOR_0.
	Attr string
	// BakePath, when set, also writes the mask baked through each part's UV0 as a grayscale PNG of BakeSize square.
	BakePath string
	BakeSize int
}

// DefaultDirtyVCOptions returns Blender's operator defaults.
func DefaultDirtyVCOptions() DirtyVCOptions {
	return DirtyVCOptions{
		BlurStrength:   DefaultDirtyVCBlurStrength,
		BlurIterations: DefaultDirtyVCBlurIterations,
		CleanAngle:     DefaultDirtyVCCleanAngle,
		DirtAngle:      DefaultDirtyVCDirtAngle,
		Normalize:      true,
		Mode:           DirtyVCReplace,
		BakeSize:       DefaultDirtyVCBakeSize,
	}
}

func (o *DirtyVCOptions) validate() error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	if !finite(o.BlurStrength) || o.BlurStrength < MinDirtyVCBlurStrength || o.BlurStrength > MaxDirtyVCBlurStrength {
		return fmt.Errorf("blur strength must be between %g and %g, got %v", MinDirtyVCBlurStrength, MaxDirtyVCBlurStrength, o.BlurStrength)
	}
	if o.BlurIterations < 0 || o.BlurIterations > MaxDirtyVCBlurIterations {
		return fmt.Errorf("blur iterations must be between 0 and %d, got %d", MaxDirtyVCBlurIterations, o.BlurIterations)
	}
	for _, a := range []struct {
		name string
		v    float64
	}{{"clean angle", o.CleanAngle}, {"dirt angle", o.DirtAngle}} {
		if !finite(a.v) || a.v < 0 || a.v > MaxDirtyVCAngle {
			return fmt.Errorf("%s must be between 0 and %g degrees, got %v", a.name, MaxDirtyVCAngle, a.v)
		}
	}
	if o.DirtAngle >= o.CleanAngle {
		return fmt.Errorf("dirt angle (%v) must be below clean angle (%v)", o.DirtAngle, o.CleanAngle)
	}
	if _, err := ParseDirtyVCMode(string(o.Mode)); err != nil {
		return err
	}
	if o.Attr != "" {
		if !strings.HasPrefix(o.Attr, "_") || len(o.Attr) < 2 {
			return fmt.Errorf("attribute %q must start with an underscore, as glTF requires of application-specific attributes", o.Attr)
		}
		if o.Mode == DirtyVCMultiply {
			return errors.New("multiply combines with COLOR_0 and cannot be used with a named attribute")
		}
	}
	if o.BakePath != "" && (o.BakeSize < MinDirtyVCBakeSize || o.BakeSize > MaxDirtyVCBakeSize) {
		return fmt.Errorf("bake size must be between %d and %d, got %d", MinDirtyVCBakeSize, MaxDirtyVCBakeSize, o.BakeSize)
	}
	return nil
}

// DirtyVCReport summarizes a dirty vertex colour bake. Tone statistics are over welded vertices.
type DirtyVCReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Mode           string  `json:"mode"`
	Attr           string  `json:"attr,omitempty"`
	Vertices       int     `json:"vertices"`
	WeldedVertices int     `json:"weldedVertices"`
	Triangles      int     `json:"triangles"`
	MinAngle       float64 `json:"minAngle"`
	MaxAngle       float64 `json:"maxAngle"`
	MinTone        float64 `json:"minTone"`
	MaxTone        float64 `json:"maxTone"`
	MeanTone       float64 `json:"meanTone"`
	Primitives     int     `json:"primitives,omitempty"`
	Unmatched      int     `json:"unmatched,omitempty"`
	Bake           string  `json:"bake,omitempty"`
	BakeSize       int     `json:"bakeSize,omitempty"`
	BakedTexels    int     `json:"bakedTexels,omitempty"`
	PartsWithoutUV int     `json:"partsWithoutUV,omitempty"`
}

// DirtyVertexColorsGLB runs Blender's Dirty Vertex Colors on the GLB at inPath and atomically writes the result to outPath, and the UV bake to opts.BakePath when set.
func DirtyVertexColorsGLB(inPath, outPath string, opts DirtyVCOptions) (DirtyVCReport, error) {
	if err := opts.validate(); err != nil {
		return DirtyVCReport{}, fmt.Errorf("dirtyvc: %w", err)
	}
	built, err := vbakLoadGLB(inPath)
	if err != nil {
		return DirtyVCReport{}, fmt.Errorf("dirtyvc: load %s: %w", inPath, err)
	}
	parts, bMin, bMax, totalVerts := vbakCollectParts(built)
	rep := DirtyVCReport{Input: inPath, Output: outPath, Mode: string(opts.Mode), Attr: opts.Attr, Vertices: totalVerts}
	if len(parts) == 0 || totalVerts == 0 {
		return rep, errors.New("dirtyvc: the model has no mesh vertices")
	}
	// Welding by position joins vertices split by UV seams or hard normals, so the mask is continuous across them.
	pos, norm, nbrs, _, _, tris := vbakBuildTopology(parts)
	rep.WeldedVertices = len(pos)
	rep.Triangles = len(tris)

	angles, tones := dvcTones(pos, norm, nbrs, opts)
	rep.MinAngle, rep.MaxAngle = math.Inf(1), math.Inf(-1)
	for _, a := range angles {
		rep.MinAngle = min(rep.MinAngle, a*180/math.Pi)
		rep.MaxAngle = max(rep.MaxAngle, a*180/math.Pi)
	}
	rep.MinAngle, rep.MaxAngle = sig6f(rep.MinAngle), sig6f(rep.MaxAngle)
	rep.MinTone, rep.MaxTone = math.Inf(1), math.Inf(-1)
	sum := 0.0
	for _, t := range tones {
		rep.MinTone, rep.MaxTone = min(rep.MinTone, t), max(rep.MaxTone, t)
		sum += t
	}
	rep.MeanTone = sig6f(sum / float64(len(tones)))
	rep.MinTone, rep.MaxTone = sig6f(rep.MinTone), sig6f(rep.MaxTone)

	if opts.BakePath != "" {
		texels, noUV, err := dvcBake(parts, tones, opts.BakePath, opts.BakeSize)
		if err != nil {
			return rep, fmt.Errorf("dirtyvc: bake %s: %w", opts.BakePath, err)
		}
		rep.Bake, rep.BakeSize, rep.BakedTexels, rep.PartsWithoutUV = opts.BakePath, opts.BakeSize, texels, noUV
	}

	if opts.Attr == "" {
		for _, pd := range parts {
			dvcWriteColors(pd, tones, opts.Mode)
		}
	}
	var anims []scenemodel.GLBAnimation
	clips, _ := scene.ModelClips(built, 30)
	for _, mc := range clips {
		anims = append(anims, mc.Animation)
	}
	data, _, err := scene.ExportGLB(built, anims)
	if err != nil {
		return rep, fmt.Errorf("dirtyvc: export %s: %w", outPath, err)
	}
	if opts.Attr != "" {
		diagLen := vbakVecLen(vbakVecSub(bMax, bMin))
		lookup := newDvcLookup(pos, max(1e-5*diagLen, 2*vbakWeldTol))
		data, rep.Primitives, err = scene.SetVertexScalarAttributeGLB(data, opts.Attr, func(p [3]float64) float32 {
			if id, ok := lookup.find(p); ok {
				return float32(tones[id])
			}
			rep.Unmatched++
			return 0.5
		})
		if err != nil {
			return rep, fmt.Errorf("dirtyvc: attribute %s: %w", opts.Attr, err)
		}
	}
	if err := vbakWriteAtomic(outPath, data); err != nil {
		return rep, fmt.Errorf("dirtyvc: write %s: %w", outPath, err)
	}
	return rep, nil
}

// dvcTones follows Blender's applyVertexDirt (scripts/startup/bl_operators/vertexpaint_dirt.py): the angle between a vertex normal and the mean direction to its edge neighbours is 90 degrees on a flat surface, smaller in a crevice and larger on a ridge; it is clamped to the dirt and clean angles, blurred over edges and mapped to [0, 1]. It returns the per-vertex angles in radians before blurring and the final tones.
func dvcTones(pos, norm [][3]float64, nbrs [][]int, opts DirtyVCOptions) ([]float64, []float64) {
	n := len(pos)
	dirt := opts.DirtAngle * math.Pi / 180
	clean := opts.CleanAngle * math.Pi / 180
	angles := make([]float64, n)
	tone := make([]float64, n)
	for i := range n {
		ang := math.Pi / 2
		if len(nbrs[i]) > 0 {
			var vec [3]float64
			for _, j := range nbrs[i] {
				d := vbakVecSub(pos[j], pos[i])
				if l := vbakVecLen(d); l > 1e-12 {
					vec = vbakVecAdd(vec, vbakVecScale(d, 1/l))
				}
			}
			vec = vbakVecScale(vec, 1/float64(len(nbrs[i])))
			ang = math.Acos(max(-1, min(1, vbakVecDot(norm[i], vec))))
		}
		angles[i] = ang
		ang = max(dirt, ang)
		if !opts.DirtOnly {
			ang = min(clean, ang)
		}
		tone[i] = ang
	}
	orig := make([]float64, n)
	for range opts.BlurIterations {
		copy(orig, tone)
		for j, c := range nbrs {
			for _, v := range c {
				tone[j] += opts.BlurStrength * orig[v]
			}
			tone[j] /= float64(len(c))*opts.BlurStrength + 1
		}
	}
	lo, hi := dirt, clean
	if opts.Normalize {
		lo, hi = math.Inf(1), math.Inf(-1)
		for _, t := range tone {
			lo, hi = min(lo, t), max(hi, t)
		}
	}
	rng := hi - lo
	for i, t := range tone {
		if rng < 1e-4 {
			// Blender maps a mesh with no tone range to black; mid grey keeps a flat mesh neutral, as it is without -normalize.
			tone[i] = 0.5
			continue
		}
		t = (t - lo) / rng
		if opts.DirtOnly {
			t = min(t, 0.5) * 2
		}
		tone[i] = max(0, min(1, t))
	}
	return angles, tone
}

func dvcWriteColors(pd vbakPartData, tones []float64, mode DirtyVCMode) {
	p := pd.part
	m := &p.Mesh
	n := len(m.Positions)
	existing := p.VertexColors
	if len(existing) != n {
		existing = nil
	}
	dst := make([]math3d.Vec4, n)
	for vi := range n {
		t := float32(tones[pd.weldedIDs[vi]])
		c := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		if existing != nil {
			c = existing[vi]
		}
		if mode == DirtyVCMultiply {
			dst[vi] = math3d.Vec4{X: c.X * t, Y: c.Y * t, Z: c.Z * t, W: c.W}
		} else {
			dst[vi] = math3d.Vec4{X: t, Y: t, Z: t, W: c.W}
		}
	}
	p.VertexColors = dst
	if len(m.LinearColors) == n {
		m.LinearColors = append(m.LinearColors[:0], dst...)
	}
	if len(m.Colors) == n {
		for vi, c := range dst {
			m.Colors[vi] = vbakPackColor(c)
		}
	}
}

// dvcBake rasterizes the tones through each part's UV0 into a grayscale PNG, pads the islands so mipmaps do not pull in the background, and fills the rest with mid grey.
func dvcBake(parts []vbakPartData, tones []float64, path string, size int) (int, int, error) {
	acc := make([]float64, size*size)
	wsum := make([]float64, size*size)
	noUV := 0
	for _, pd := range parts {
		m := &pd.part.Mesh
		n := len(m.Positions)
		if len(m.UVs) != n {
			noUV++
			continue
		}
		for _, t := range vbakPartTriangles(pd.part, n) {
			uv := [3]math3d.Vec2{m.UVs[t[0]], m.UVs[t[1]], m.UVs[t[2]]}
			v := [3]float64{tones[pd.weldedIDs[t[0]]], tones[pd.weldedIDs[t[1]]], tones[pd.weldedIDs[t[2]]]}
			scene.RasterUVTriangle(uv, size, size, func(x, y int, b [3]float32) {
				i := y*size + x
				acc[i] += float64(b[0])*v[0] + float64(b[1])*v[1] + float64(b[2])*v[2]
				wsum[i]++
			})
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	texels := 0
	for i := range acc {
		o := i * 4
		if wsum[i] == 0 {
			img.Pix[o], img.Pix[o+1], img.Pix[o+2] = 128, 128, 128
			continue
		}
		g := uint8(math.Round(255 * max(0, min(1, acc[i]/wsum[i]))))
		img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = g, g, g, 255
		texels++
	}
	if texels == 0 {
		return 0, noUV, errors.New("no part has UV0 texture coordinates to bake through")
	}
	padded, _, err := media.DilateTexture(img, media.DilateOptions{Mode: media.DilateModeAlpha, Margin: dvcBakeMargin, MarginSet: true})
	if err != nil {
		return 0, noUV, err
	}
	gray := image.NewGray(padded.Bounds())
	for y := range size {
		for x := range size {
			gray.SetGray(x, y, color.Gray{Y: padded.NRGBAAt(x, y).R})
		}
	}
	return texels, noUV, media.WritePNG(path, gray)
}

type dvcCell struct{ x, y, z int64 }

// dvcLookup finds the welded vertex nearest a position within tol, so exported vertices map back to the tones computed on the welded mesh despite float32 transform rounding.
type dvcLookup struct {
	tol   float64
	cells map[dvcCell][]int
	pos   [][3]float64
}

func newDvcLookup(pos [][3]float64, tol float64) *dvcLookup {
	l := &dvcLookup{tol: tol, cells: make(map[dvcCell][]int), pos: pos}
	for i, p := range pos {
		c := l.cell(p)
		l.cells[c] = append(l.cells[c], i)
	}
	return l
}

func (l *dvcLookup) cell(p [3]float64) dvcCell {
	return dvcCell{int64(math.Floor(p[0] / l.tol)), int64(math.Floor(p[1] / l.tol)), int64(math.Floor(p[2] / l.tol))}
}

func (l *dvcLookup) find(p [3]float64) (int, bool) {
	c := l.cell(p)
	best, bestD := -1, l.tol*l.tol
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				for _, i := range l.cells[dvcCell{c.x + dx, c.y + dy, c.z + dz}] {
					d := vbakVecSub(l.pos[i], p)
					if dd := vbakVecDot(d, d); dd < bestD || (dd == bestD && (best < 0 || i < best)) {
						best, bestD = i, dd
					}
				}
			}
		}
	}
	return best, best >= 0
}

func sig6f(v float64) float64 {
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return v
	}
	return math.Round(v*1e6) / 1e6
}
