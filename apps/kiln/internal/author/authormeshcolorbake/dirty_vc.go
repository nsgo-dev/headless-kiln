package authormeshcolorbake

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"maps"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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

func (o *DirtyVCOptions) Validate() error {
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
	Bake           string  `json:"bake,omitempty"`
	BakeSize       int     `json:"bakeSize,omitempty"`
	BakedTexels    int     `json:"bakedTexels,omitempty"`
	PartsWithoutUV int     `json:"partsWithoutUV,omitempty"`
}

// DirtyVertexColorsGLB runs Blender's Dirty Vertex Colors on the GLB at inPath and atomically writes the result to outPath, and the UV bake to opts.BakePath when set.
func DirtyVertexColorsGLB(inPath, outPath string, opts DirtyVCOptions) (DirtyVCReport, error) {
	if err := opts.Validate(); err != nil {
		return DirtyVCReport{}, fmt.Errorf("dirtyvc: %w", err)
	}
	built, err := vbakLoadGLB(inPath)
	if err != nil {
		return DirtyVCReport{}, fmt.Errorf("dirtyvc: load %s: %w", inPath, err)
	}
	parts, _, _, totalVerts := vbakCollectParts(built)
	rep := DirtyVCReport{Input: inPath, Output: outPath, Mode: string(opts.Mode), Attr: opts.Attr, Vertices: totalVerts}
	if len(parts) == 0 || totalVerts == 0 {
		return rep, errors.New("dirtyvc: the model has no mesh vertices")
	}
	// Welding by position joins vertices split by UV seams or hard normals, so the mask is continuous across them.
	pos, norm, nbrs, _, _, tris := vbakBuildTopology(parts)
	rep.WeldedVertices = len(pos)
	rep.Triangles = len(tris)

	angles, tones := dvcTones(pos, dvcCornerNormals(parts, pos, norm), nbrs, opts)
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

	for _, pd := range parts {
		if opts.Attr == "" {
			dvcWriteColors(pd, tones, opts.Mode)
			continue
		}
		dvcWriteAttr(pd, tones, opts.Attr)
		rep.Primitives++
	}
	var anims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(built, 30)
	for _, mc := range clips {
		anims = append(anims, mc.Animation)
	}
	data, _, err := sceneexportglb.ExportGLB(built, anims)
	if err != nil {
		return rep, fmt.Errorf("dirtyvc: export %s: %w", outPath, err)
	}
	if err := vbakWriteAtomic(outPath, data); err != nil {
		return rep, fmt.Errorf("dirtyvc: write %s: %w", outPath, err)
	}
	return rep, nil
}

// dvcCornerNormals returns each welded vertex's normal as the sum of its triangles' unit normals weighted by the triangle's corner angle there, which keeps a vertex's normal independent of how its faces are split into triangles; fallback supplies the normal of a vertex no triangle touches.
func dvcCornerNormals(parts []vbakPartData, pos, fallback [][3]float64) [][3]float64 {
	acc := make([][3]float64, len(pos))
	for _, pd := range parts {
		for _, t := range vbakPartTriangles(pd.part, len(pd.wPos)) {
			w := [3]int{pd.weldedIDs[t[0]], pd.weldedIDs[t[1]], pd.weldedIDs[t[2]]}
			if pd.flip {
				w[1], w[2] = w[2], w[1]
			}
			if w[0] == w[1] || w[1] == w[2] || w[2] == w[0] {
				continue
			}
			fn := vbakVecCross(vbakVecSub(pos[w[1]], pos[w[0]]), vbakVecSub(pos[w[2]], pos[w[0]]))
			if vbakVecLen(fn) <= 1e-14 {
				continue
			}
			fn = vbakVecNorm(fn)
			for k := range 3 {
				e1 := vbakVecNorm(vbakVecSub(pos[w[(k+1)%3]], pos[w[k]]))
				e2 := vbakVecNorm(vbakVecSub(pos[w[(k+2)%3]], pos[w[k]]))
				corner := math.Acos(max(-1, min(1, vbakVecDot(e1, e2))))
				acc[w[k]] = vbakVecAdd(acc[w[k]], vbakVecScale(fn, corner))
			}
		}
	}
	out := make([][3]float64, len(pos))
	for i, a := range acc {
		if vbakVecLen(a) > 1e-12 {
			out[i] = vbakVecNorm(a)
		} else {
			out[i] = fallback[i]
		}
	}
	return out
}

// dvcTones measures how open each welded vertex is and maps it to a dirt tone, following the Dirty Vertex Colors options in the Blender manual. The measure is the angle between the vertex normal and the mean of the unit directions to its edge neighbours: 90 degrees on flat ground, less in a crevice, more on a ridge. Blur passes average each angle with its neighbours, the neighbours weighted by BlurStrength; the angles are then clamped to [DirtAngle, CleanAngle] (CleanAngle at most 90 degrees with DirtOnly, so ridges read as flat) and mapped linearly to [0, 1] over that range, or with Normalize over the part of it the mesh actually spans. It returns the blurred angles in radians and the tones.
func dvcTones(pos, norm [][3]float64, nbrs [][]int, opts DirtyVCOptions) (angles, tones []float64) {
	n := len(pos)
	angles = make([]float64, n)
	for i := range n {
		if len(nbrs[i]) == 0 {
			angles[i] = math.Pi / 2
			continue
		}
		var cos float64
		for _, j := range nbrs[i] {
			cos += vbakVecDot(norm[i], vbakVecNorm(vbakVecSub(pos[j], pos[i])))
		}
		angles[i] = math.Acos(max(-1, min(1, cos/float64(len(nbrs[i])))))
	}

	next := make([]float64, n)
	for range opts.BlurIterations {
		for i := range n {
			sum := angles[i]
			for _, j := range nbrs[i] {
				sum += opts.BlurStrength * angles[j]
			}
			next[i] = sum / (1 + opts.BlurStrength*float64(len(nbrs[i])))
		}
		angles, next = next, angles
	}

	lo := opts.DirtAngle * math.Pi / 180
	hi := opts.CleanAngle * math.Pi / 180
	if opts.DirtOnly {
		hi = min(hi, math.Pi/2)
	}
	if opts.Normalize {
		minA, maxA := math.Inf(1), math.Inf(-1)
		for _, a := range angles {
			minA, maxA = min(minA, a), max(maxA, a)
		}
		lo, hi = max(lo, minA), min(hi, maxA)
	}
	tones = make([]float64, n)
	for i, a := range angles {
		if hi-lo <= 1e-12 {
			// A mesh with no spread at all, such as a flat plane under Normalize, reads as mid grey; Blender's operator makes it black instead.
			tones[i] = 0.5
			continue
		}
		tones[i] = vbakClamp01((a - lo) / (hi - lo))
	}
	return angles, tones
}

// dvcBake rasterizes the welded tones through each part's UV0 into a size x size grayscale PNG at path, rows running down the image with v as glTF has it, and pads the islands by dvcBakeMargin texels so mipmaps do not bleed the background in. It returns how many texels the triangles covered and how many parts had no UV0.
func dvcBake(parts []vbakPartData, tones []float64, path string, size int) (texels, noUV int, err error) {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	covered := make([]bool, size*size)
	fsize := float64(size)
	for _, pd := range parts {
		uvs := pd.part.Mesh.UVs
		if len(uvs) != len(pd.wPos) {
			noUV++
			continue
		}
		for _, t := range vbakPartTriangles(pd.part, len(pd.wPos)) {
			var px, py, tv [3]float64
			for k, vi := range t {
				px[k], py[k] = float64(uvs[vi].X)*fsize, float64(uvs[vi].Y)*fsize
				tv[k] = tones[pd.weldedIDs[vi]]
			}
			area := (px[1]-px[0])*(py[2]-py[0]) - (px[2]-px[0])*(py[1]-py[0])
			if math.Abs(area) < 1e-12 {
				continue
			}
			x0 := max(0, int(math.Floor(min(px[0], px[1], px[2]))))
			x1 := min(size-1, int(math.Ceil(max(px[0], px[1], px[2]))))
			y0 := max(0, int(math.Floor(min(py[0], py[1], py[2]))))
			y1 := min(size-1, int(math.Ceil(max(py[0], py[1], py[2]))))
			for y := y0; y <= y1; y++ {
				cy := float64(y) + 0.5
				for x := x0; x <= x1; x++ {
					cx := float64(x) + 0.5
					// Barycentric weights of the texel centre; a small tolerance closes hairline gaps along shared edges.
					w0 := ((px[1]-cx)*(py[2]-cy) - (px[2]-cx)*(py[1]-cy)) / area
					w1 := ((px[2]-cx)*(py[0]-cy) - (px[0]-cx)*(py[2]-cy)) / area
					w2 := 1 - w0 - w1
					const eps = -1e-6
					if w0 < eps || w1 < eps || w2 < eps {
						continue
					}
					g := dsQuantizeU8(w0*tv[0] + w1*tv[1] + w2*tv[2])
					o := img.PixOffset(x, y)
					copy(img.Pix[o:o+4], []uint8{g, g, g, 255})
					if !covered[y*size+x] {
						covered[y*size+x] = true
						texels++
					}
				}
			}
		}
	}
	if texels == 0 {
		return 0, noUV, errors.New("no part has UV0 triangles covering a texel")
	}
	dilated, _, err := mediatexfoam.DilateTexture(img, mediatexfoam.DilateOptions{
		Mode: mediatexfoam.DilateModeAlpha, Method: mediatexfoam.DilateMethodNearest,
		Margin: dvcBakeMargin, MarginSet: true,
	})
	if err != nil {
		return texels, noUV, err
	}
	gray := image.NewGray(img.Rect)
	for y := range size {
		for x := range size {
			gray.SetGray(x, y, color.Gray{Y: dilated.Pix[dilated.PixOffset(x, y)]})
		}
	}
	return texels, noUV, mediaexr.WritePNG(path, gray)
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

// dvcWriteAttr stores each vertex's tone in the part's FLOAT SCALAR attribute name, which the export writes beside COLOR_0.
func dvcWriteAttr(pd vbakPartData, tones []float64, name string) {
	m := &pd.part.Mesh
	vals := make([]float32, len(m.Positions))
	for vi := range vals {
		vals[vi] = float32(tones[pd.weldedIDs[vi]])
	}
	m.Custom = maps.Clone(m.Custom)
	if m.Custom == nil {
		m.Custom = map[string]render3d.VertexAttribute{}
	}
	m.Custom[name] = render3d.VertexAttribute{Format: render3d.VertexAttributeFloat, Components: 1, Data: vals}
}

func sig6f(v float64) float64 {
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return v
	}
	return math.Round(v*1e6) / 1e6
}
