package blendgen

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// Ocean modifier settings.
const (
	oceanDisplace = 1
	oceanFoam     = 1
	oceanNormals  = 2
	oceanSpray    = 4
)

// Ocean is Blender's Ocean modifier, evaluated with kiln's FFT ocean (scenevertex.NewOcean) from the modifier's spectrum, wind, waves, depth, choppiness, seed and time. Generate replaces the mesh with Blender's grid: Repeat X by Repeat Y tiles of Spatial Size times Size, the first centred on the origin, each cut into the viewport resolution (the render resolution when evaluated for a render, blend.Modifier.ForRender) squared faces a side, with a UV map running from 0 to 1 over each tile; Displace keeps the mesh. Either moves each vertex by the ocean's height and, by the choppiness, horizontally, sampled where it lies on the ocean's periodic tile; Normals sets each corner's normal to the surface's, and Generate Foam adds the foam layer oceanFoamLayer describes, from the displacement Jacobian sampled where each vertex lies.
//
// kiln seeds its wave spectrum differently from Blender, so the surface has the settings' statistics and Blender's grid but not Blender's crests, and its foam follows Blender's rule on kiln's waves. Blender's crests could only be had by drawing its random numbers in its order, which its evaluated meshes do not show. The Texel-Marsen-Arsloe spectrum and the spray layer are not evaluated.
func Ocean(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	flag := v.Int("flag")
	if flag&oceanSpray != 0 {
		return nil, errors.New("the spray layer is not evaluated")
	}
	opts := scenevertex.DefaultOceanOptions()
	switch v.Int("spectrum") {
	case 0:
		opts.Spectrum = scenevertex.OceanSpectrumPhillips
	case 1:
		opts.Spectrum = scenevertex.OceanSpectrumPiersonMoskowitz
	case 2:
		opts.Spectrum = scenevertex.OceanSpectrumJONSWAP
	default:
		return nil, fmt.Errorf("spectrum %d is not evaluated", v.Int("spectrum"))
	}
	res := int(v.Int("viewport_resolution"))
	if md.ForRender() {
		res = int(v.Int("resolution"))
	}
	if res < 1 {
		return nil, fmt.Errorf("resolution %d is not evaluated", res)
	}
	opts.Resolution = scenevertex.MinOceanResolution
	for opts.Resolution < res*res && opts.Resolution < scenevertex.MaxOceanResolution {
		opts.Resolution *= 2
	}
	opts.SpatialSize, opts.Size = v.Float("spatial_size"), v.Float("size")
	opts.WindVelocity, opts.WaveAlignment, opts.WaveDirection = v.Float("wind_velocity"), v.Float("wave_alignment"), v.Float("wave_direction")
	opts.Choppiness, opts.Depth, opts.Damping = v.Float("chop_amount"), v.Float("depth"), v.Float("damp")
	opts.SmallestWave, opts.Seed = v.Float("smallest_wave"), v.Int("seed")
	// The waves are made at scale 1 and scaled after, since Blender's foam does not follow the wave scale.
	opts.WaveScale = 1
	scale := v.Float("wave_scale")
	if opts.Spectrum == scenevertex.OceanSpectrumJONSWAP {
		opts.Fetch, opts.SharpenPeak = v.Float("fetch_jonswap"), v.Float("sharpen_peak_jonswap")
	}
	oc, err := scenevertex.NewOcean(opts)
	if err != nil {
		return nil, err
	}
	field := oc.Evaluate(v.Float("time"))

	out := m
	if v.Int("geometry_mode") != oceanDisplace {
		if err := blend.CheckSize("faces", res*res, res*res, max(int(v.Int("repeat_x")), 1), max(int(v.Int("repeat_y")), 1)); err != nil {
			return nil, err
		}
		out = oceanGrid(m, res*res, int(v.Int("repeat_x")), int(v.Int("repeat_y")), field.Length)
	} else {
		cp := *m
		out = &cp
		out.ShapeKeys = nil
	}
	pos := make([][3]float32, len(out.Positions))
	var normals [][3]float64
	if flag&oceanNormals != 0 {
		normals = make([][3]float64, len(out.Positions))
	}
	var foam []float32
	var jscale, coverage float64
	if flag&oceanFoam != 0 {
		foam = make([]float32, len(out.Positions))
		// Blender's Jacobian less one is kiln's times this, on average (oceanFoamScale), the wavenumber step being 2 pi over the spatial size.
		jscale = math.Sqrt(oceanFoamScale*scenevertex.OceanDirectionNorm(opts.WaveAlignment, opts.Damping)) * opts.SpatialSize / (2 * math.Pi)
		coverage = v.Float("foam_coverage")
	}
	for i, p := range out.Positions {
		s := sampleOcean(field, float64(p[0]), float64(p[1]))
		pos[i] = [3]float32{p[0] + float32(scale*s.dx), p[1] + float32(scale*s.dy), p[2] + float32(scale*s.h)}
		if normals != nil {
			n := [3]float64{-scale * s.sx, -scale * s.sy, 1}
			l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
			normals[i] = [3]float64{n[0] / l, n[1] / l, n[2] / l}
		}
		if foam != nil {
			b := oceanFoamByte(oceanFoamValue(1+jscale*(s.jm-1), coverage))
			foam[i] = float32(srgbToLinear(float64(b) / 255))
		}
	}
	out.Positions = pos
	if normals != nil {
		out.CustomNormals, out.CustomNormalData = make([][3]float32, len(out.CornerVerts)), nil
		for c, vi := range out.CornerVerts {
			out.CustomNormals[c] = f32(normals[vi])
		}
	}
	if foam != nil {
		out.Colors = append(slices.Clip(out.Colors), oceanFoamLayer(out, v.String("foamlayername"), foam))
	}
	return out, nil
}

// oceanFoamScale is Blender's foam Jacobian's variance over kiln's, times the square of the grid's wavenumber step and over scenevertex.OceanDirectionNorm: Blender takes the Jacobian of its waves before it scales them to the wave scale, which scales its highest crest at time 0 to the wave scale, so its foam follows its own unnormalised amplitudes. kiln's waves have other amplitudes and crests, so the constant is a statistical match: the mean over 36 evaluations (six seeds of each of six Phillips settings, varying the alignment, damping, wind, spatial size and resolution) of the variance of the trace of Blender's Jacobian, recovered from its foam as TestOceanFoamMatchesBlender does, over kiln's expected one. Single evaluations ranged from half to twice it; for the Pierson-Moskowitz and JONSWAP spectra Blender's unnormalised amplitudes are larger by orders of magnitude, so its foam is mostly 0 or 1 where kiln's keeps the Phillips scale.
const oceanFoamScale = 1800

// oceanFoamValue is Blender's foam where the smaller eigenvalue of its displacement Jacobian is jminus: the coverage less 0.005 times jminus, held to [0, 1], as Blender's evaluated meshes show it, matching every byte of their foam when jminus is recomputed from their own surfaces (TestOceanFoamMatchesBlender).
func oceanFoamValue(jminus, coverage float64) float64 {
	return min(max(coverage-0.005*jminus, 0), 1)
}

// oceanFoamByte is the byte Blender stores foam f as: f times 255 rounded down.
func oceanFoamByte(f float64) byte {
	return byte(min(math.Floor(f*255), 255))
}

// oceanFoamLayer is the foam layer of mesh m: a byte colour on the corners, each grey with its vertex's foam, linear in foam, and opaque, named name, or Attribute when it is empty, with a number added, as Blender adds them, when the mesh has an attribute of that name.
func oceanFoamLayer(m *blend.Mesh, name string, foam []float32) blend.ColorAttribute {
	if name == "" {
		name = "Attribute"
	}
	taken := map[string]bool{}
	for _, c := range m.Colors {
		taken[c.Name] = true
	}
	for _, a := range m.Attributes {
		taken[a.Name] = true
	}
	for _, uv := range m.UVs {
		taken[uv.Name] = true
	}
	for i, base := 1, name; taken[name]; i++ {
		name = fmt.Sprintf("%s.%03d", base, i)
	}
	data := make([][4]float32, len(m.CornerVerts))
	for c, vi := range m.CornerVerts {
		f := foam[vi]
		data[c] = [4]float32{f, f, f, 1}
	}
	return blend.ColorAttribute{Name: name, Corner: true, Data: data}
}

// oceanGrid is the Ocean modifier's generated grid: rx by ry tiles of length l, n faces a side each, the first centred on the origin, vertices row by row along +X then +Y, and a UV map counting tiles.
func oceanGrid(m *blend.Mesh, n, rx, ry int, l float64) *blend.Mesh {
	rx, ry = max(rx, 1), max(ry, 1)
	w, h := rx*n+1, ry*n+1
	d := blend.Derived{Positions: make([][3]float32, 0, w*h), FaceOffsets: []int32{0}}
	step := l / float64(n)
	for y := range h {
		for x := range w {
			d.Verts = append(d.Verts, -1)
			d.Positions = append(d.Positions, [3]float32{float32(-l/2 + float64(x)*step), float32(-l/2 + float64(y)*step), 0})
		}
	}
	var uv [][2]float32
	d.Edges = [][2]int32{}
	for y := range h {
		for x := range w {
			i := int32(y*w + x)
			if x+1 < w {
				d.Edges = append(d.Edges, [2]int32{i, i + 1})
				d.EdgeSource = append(d.EdgeSource, -1)
			}
			if y+1 < h {
				d.Edges = append(d.Edges, [2]int32{i, i + int32(w)})
				d.EdgeSource = append(d.EdgeSource, -1)
			}
		}
	}
	for y := range h - 1 {
		for x := range w - 1 {
			i := int32(y*w + x)
			d.CornerVerts = append(d.CornerVerts, i, i+1, i+1+int32(w), i+int32(w))
			d.CornerSource = append(d.CornerSource, -1, -1, -1, -1)
			d.FaceOffsets = append(d.FaceOffsets, int32(len(d.CornerVerts)))
			d.FaceSource = append(d.FaceSource, -1)
			u0, v0, u1, v1 := float32(x)/float32(n), float32(y)/float32(n), float32(x+1)/float32(n), float32(y+1)/float32(n)
			uv = append(uv, [2]float32{u0, v0}, [2]float32{u1, v0}, [2]float32{u1, v1}, [2]float32{u0, v1})
		}
	}
	out := m.Derive(d)
	out.UVs = []blend.UVMap{{Name: "UVMap", Data: uv}}
	out.Colors, out.Attributes, out.Weights, out.MaterialIndex, out.SharpFaces, out.SharpEdges = nil, nil, nil, nil, nil, nil
	out.EdgeCrease, out.EdgeBevelWeight, out.Seams, out.VertexCrease, out.VertexBevelWeight = nil, nil, nil, nil, nil
	return out
}

// oceanSample is the ocean at one point in Blender's axes: its height, horizontal displacement, slopes and the smaller eigenvalue of its displacement Jacobian.
type oceanSample struct{ h, dx, dy, sx, sy, jm float64 }

// sampleOcean interpolates the field bilinearly at Blender's (x, y), which is kiln's (x, -z), on the field's periodic tile.
func sampleOcean(f *scenevertex.OceanField, x, y float64) oceanSample {
	n := f.N
	gx, gz := x/f.Length*float64(n), -y/f.Length*float64(n)
	x0, z0 := math.Floor(gx), math.Floor(gz)
	tx, tz := gx-x0, gz-z0
	at := func(s []float64, i, k int) float64 {
		return s[((k%n+n)%n)*n+(i%n+n)%n]
	}
	lerp := func(s []float64) float64 {
		i, k := int(x0), int(z0)
		a := at(s, i, k)*(1-tx) + at(s, i+1, k)*tx
		b := at(s, i, k+1)*(1-tx) + at(s, i+1, k+1)*tx
		return a*(1-tz) + b*tz
	}
	return oceanSample{h: lerp(f.Height), dx: lerp(f.DispX), dy: -lerp(f.DispZ), sx: lerp(f.SlopeX), sy: -lerp(f.SlopeZ), jm: lerp(f.JacobianMinus)}
}
