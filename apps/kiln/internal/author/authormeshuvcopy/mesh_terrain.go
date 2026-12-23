package authormeshuvcopy

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mterDefaultPreset     = "hills"
	mterDefaultWidth      = 20.0
	mterDefaultDepth      = 20.0
	mterDefaultHeight     = 5.0
	mterDefaultSegs       = 64
	mterDefaultFrequency  = 2.0
	mterDefaultOctaves    = 5
	mterDefaultSeed       = int64(1)
	mterDefaultSkirtDepth = 0.0
	mterDefaultUVTile     = 4.0

	mterMinSegs    = 4
	mterMaxSegs    = 256
	mterMinOctaves = 1
	mterMaxOctaves = 8
)

// MeshTerrainOptions configures BuildMeshTerrain and WriteMeshTerrainGLB.
type MeshTerrainOptions struct {
	Preset      string
	Width       float64
	Depth       float64
	Height      float64
	Segs        int
	Frequency   float64
	Octaves     int
	Seed        int64
	BiomeColors bool
	SkirtDepth  float64
	UVTile      float64
}

// DefaultMeshTerrainOptions returns the default procedural terrain generator options.
func DefaultMeshTerrainOptions() MeshTerrainOptions {
	return MeshTerrainOptions{
		Preset:      mterDefaultPreset,
		Width:       mterDefaultWidth,
		Depth:       mterDefaultDepth,
		Height:      mterDefaultHeight,
		Segs:        mterDefaultSegs,
		Frequency:   mterDefaultFrequency,
		Octaves:     mterDefaultOctaves,
		Seed:        mterDefaultSeed,
		BiomeColors: true,
		SkirtDepth:  mterDefaultSkirtDepth,
		UVTile:      mterDefaultUVTile,
	}
}

// MeshTerrainReport summarizes a BuildMeshTerrain or WriteMeshTerrainGLB run.
type MeshTerrainReport struct {
	Output      string  `json:"output,omitempty"`
	Preset      string  `json:"preset"`
	Width       float64 `json:"width"`
	Depth       float64 `json:"depth"`
	Height      float64 `json:"height"`
	Segs        int     `json:"segs"`
	Seed        int64   `json:"seed"`
	Vertices    int     `json:"vertices"`
	Triangles   int     `json:"triangles"`
	MinY        float64 `json:"minY"`
	MaxY        float64 `json:"maxY"`
	MeanY       float64 `json:"meanY"`
	BiomeColors bool    `json:"biomeColors"`
}

type mterNormalizedOpts struct {
	preset      string
	width       float64
	depth       float64
	height      float64
	segs        int
	frequency   float64
	octaves     int
	seed        int64
	biomeColors bool
	skirtDepth  float64
	uvTile      float64
}

func mterNormalizeOptions(opts MeshTerrainOptions) (mterNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mterDefaultPreset
	}
	switch preset {
	case "hills", "mountains", "canyon", "island", "crater", "dunes":
	default:
		return mterNormalizedOpts{}, fmt.Errorf("gen mesh terrain: unsupported preset %q (want hills, mountains, canyon, island, crater, or dunes)", opts.Preset)
	}

	if !mterIsFinite(opts.Width) || opts.Width <= 0 {
		return mterNormalizedOpts{}, fmt.Errorf("gen mesh terrain: width must be finite and > 0, got %v", opts.Width)
	}
	if !mterIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mterNormalizedOpts{}, fmt.Errorf("gen mesh terrain: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mterIsFinite(opts.Height) || opts.Height <= 0 {
		return mterNormalizedOpts{}, fmt.Errorf("gen mesh terrain: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Segs < mterMinSegs || opts.Segs > mterMaxSegs {
		return mterNormalizedOpts{}, fmt.Errorf("gen mesh terrain: segs must be in [%d, %d], got %d", mterMinSegs, mterMaxSegs, opts.Segs)
	}
	if !mterIsFinite(opts.Frequency) || opts.Frequency <= 0 {
		return mterNormalizedOpts{}, fmt.Errorf("gen mesh terrain: freq must be finite and > 0, got %v", opts.Frequency)
	}
	if opts.Octaves < mterMinOctaves || opts.Octaves > mterMaxOctaves {
		return mterNormalizedOpts{}, fmt.Errorf("gen mesh terrain: octaves must be in [%d, %d], got %d", mterMinOctaves, mterMaxOctaves, opts.Octaves)
	}
	if !mterIsFinite(opts.SkirtDepth) || opts.SkirtDepth < 0 {
		return mterNormalizedOpts{}, fmt.Errorf("gen mesh terrain: skirt must be finite and >= 0, got %v", opts.SkirtDepth)
	}
	if !mterIsFinite(opts.UVTile) || opts.UVTile <= 0 {
		return mterNormalizedOpts{}, fmt.Errorf("gen mesh terrain: uv-tile must be finite and > 0, got %v", opts.UVTile)
	}

	return mterNormalizedOpts{
		preset:      preset,
		width:       opts.Width,
		depth:       opts.Depth,
		height:      opts.Height,
		segs:        opts.Segs,
		frequency:   opts.Frequency,
		octaves:     opts.Octaves,
		seed:        opts.Seed,
		biomeColors: opts.BiomeColors,
		skirtDepth:  opts.SkirtDepth,
		uvTile:      opts.UVTile,
	}, nil
}

// BuildMeshTerrain constructs a deterministic procedural 3D terrain chunk model
// according to opts.
func BuildMeshTerrain(opts MeshTerrainOptions) (*scenemodel.Built, MeshTerrainReport, error) {
	cfg, err := mterNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTerrainReport{}, err
	}

	cols := cfg.segs + 1
	rows := cfg.segs + 1
	topVerts := cols * rows
	topTris := cfg.segs * cfg.segs * 2

	skirtVerts := 0
	skirtTris := 0
	if cfg.skirtDepth > 0 {
		skirtVerts = 4 * cols * 2
		skirtTris = 4 * cfg.segs * 2
	}

	positions := make([]math3d.Vec3, topVerts, topVerts+skirtVerts)
	normals := make([]math3d.Vec3, topVerts, topVerts+skirtVerts)
	uvs := make([]math3d.Vec2, topVerts, topVerts+skirtVerts)
	indices := make([]uint32, 0, (topTris+skirtTris)*3)

	heights := make([]float64, topVerts)
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	sumY := 0.0

	invSegs := 1.0 / float64(cfg.segs)
	for iz := 0; iz <= cfg.segs; iz++ {
		v := float64(iz) * invSegs
		z := (v - 0.5) * cfg.depth
		for ix := 0; ix <= cfg.segs; ix++ {
			u := float64(ix) * invSegs
			x := (u - 0.5) * cfg.width
			h := mterSamplePreset(cfg.preset, u, v, cfg.frequency, cfg.octaves, cfg.seed)
			y := h * cfg.height

			idx := iz*cols + ix
			heights[idx] = y
			positions[idx] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
			uvs[idx] = math3d.Vec2{X: float32(u * cfg.uvTile), Y: float32(v * cfg.uvTile)}

			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
			sumY += y
		}
	}
	meanY := sumY / float64(topVerts)

	// Build top surface triangles with CCW +Y-facing winding and accumulate
	// area-weighted face normals onto vertices.
	normAccum := make([][3]float64, topVerts)
	for iz := 0; iz < cfg.segs; iz++ {
		for ix := 0; ix < cfg.segs; ix++ {
			i00 := uint32(iz*cols + ix)
			i10 := i00 + 1
			i01 := i00 + uint32(cols)
			i11 := i01 + 1

			indices = append(indices, i00, i01, i10)
			mterAccumFaceNormal(normAccum, positions, i00, i01, i10)

			indices = append(indices, i10, i01, i11)
			mterAccumFaceNormal(normAccum, positions, i10, i01, i11)
		}
	}

	for i := 0; i < topVerts; i++ {
		nx, ny, nz := mterNormalize3(normAccum[i][0], normAccum[i][1], normAccum[i][2])
		normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	}

	var vcolors []math3d.Vec4
	if cfg.biomeColors {
		vcolors = make([]math3d.Vec4, topVerts, topVerts+skirtVerts)
		yRange := maxY - minY
		if yRange < 1e-6 {
			yRange = 1.0
		}
		for i := 0; i < topVerts; i++ {
			elev := mterClamp01((heights[i] - minY) / yRange)
			slope := mterClamp01(1.0 - float64(normals[i].Y))
			vcolors[i] = mterBiomeColor(elev, slope)
		}
	}

	if cfg.skirtDepth > 0 {
		mterAppendSkirt(
			cfg, cols,
			&positions, &normals, &uvs, &indices, &vcolors,
		)
	}

	mat := scenemodel.Material{
		Name:      "terrain_" + cfg.preset,
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness: 0.9,
		Metallic:  0.0,
	}

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	if cfg.biomeColors {
		mesh.LinearColors = slices.Clone(vcolors)
	}

	part := scenemodel.Part{
		Mesh:         mesh,
		VertexColors: vcolors,
		MeshID:       0,
		MaterialID:   0,
		Material:     mat,
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("terrain")
	if err := root.AddChild(node); err != nil {
		return nil, MeshTerrainReport{}, fmt.Errorf("gen mesh terrain: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"terrain": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "terrain",
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}

	rep := MeshTerrainReport{
		Preset:      cfg.preset,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		Segs:        cfg.segs,
		Seed:        cfg.seed,
		Vertices:    len(positions),
		Triangles:   len(indices) / 3,
		MinY:        mterCleanZero(minY),
		MaxY:        mterCleanZero(maxY),
		MeanY:       mterCleanZero(meanY),
		BiomeColors: cfg.biomeColors,
	}
	return built, rep, nil
}

// WriteMeshTerrainGLB generates a procedural terrain chunk mesh and writes it atomically to outPath.
func WriteMeshTerrainGLB(outPath string, opts MeshTerrainOptions) (MeshTerrainReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTerrainReport{}, errors.New("gen mesh terrain: output path is required")
	}

	built, rep, err := BuildMeshTerrain(opts)
	if err != nil {
		return MeshTerrainReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTerrainReport{}, fmt.Errorf("gen mesh terrain: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTerrainReport{}, fmt.Errorf("gen mesh terrain: mkdir: %w", err)
	}
	if err := mterWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTerrainReport{}, fmt.Errorf("gen mesh terrain: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mterAppendSkirt(
	cfg mterNormalizedOpts,
	cols int,
	positions *[]math3d.Vec3,
	normals *[]math3d.Vec3,
	uvs *[]math3d.Vec2,
	indices *[]uint32,
	vcolors *[]math3d.Vec4,
) {
	skirtY := float32(-cfg.skirtDepth)
	rockColor := mterHexLinearVec4(0x5c, 0x57, 0x52)

	addEdge := func(edgeIndices []int, outward math3d.Vec3, flipWinding bool) {
		base := uint32(len(*positions))
		n := len(edgeIndices)
		for _, srcIdx := range edgeIndices {
			topPos := (*positions)[srcIdx]
			topUV := (*uvs)[srcIdx]
			botPos := math3d.Vec3{X: topPos.X, Y: skirtY, Z: topPos.Z}
			vDrop := float32((float64(topPos.Y) + cfg.skirtDepth) / math.Max(cfg.height, 1e-6))
			botUV := math3d.Vec2{X: topUV.X, Y: topUV.Y - vDrop}

			*positions = append(*positions, topPos, botPos)
			*normals = append(*normals, outward, outward)
			*uvs = append(*uvs, topUV, botUV)
			if cfg.biomeColors {
				topCol := (*vcolors)[srcIdx]
				*vcolors = append(*vcolors, topCol, rockColor)
			}
		}
		for i := 0; i < n-1; i++ {
			t0 := base + uint32(i*2)
			b0 := t0 + 1
			t1 := t0 + 2
			b1 := t0 + 3
			if flipWinding {
				*indices = append(*indices, t0, b0, t1, t1, b0, b1)
			} else {
				*indices = append(*indices, t0, t1, b0, t1, b1, b0)
			}
		}
	}

	north := make([]int, cols)
	south := make([]int, cols)
	west := make([]int, cols)
	east := make([]int, cols)
	for i := 0; i < cols; i++ {
		north[i] = i
		south[i] = cfg.segs*cols + i
		west[i] = i * cols
		east[i] = i*cols + cfg.segs
	}

	addEdge(north, math3d.Vec3{X: 0, Y: 0, Z: -1}, false)
	addEdge(south, math3d.Vec3{X: 0, Y: 0, Z: 1}, true)
	addEdge(west, math3d.Vec3{X: -1, Y: 0, Z: 0}, true)
	addEdge(east, math3d.Vec3{X: 1, Y: 0, Z: 0}, false)
}

func mterSamplePreset(preset string, u, v, freq float64, octaves int, seed int64) float64 {
	nx := u * freq
	nz := v * freq
	switch preset {
	case "hills":
		h := mterFBM(nx, nz, octaves, 2.0, 0.5, seed)
		return mterClamp01(0.5 + 0.5*h)

	case "mountains":
		r := mterRidged(nx, nz, octaves, 2.1, 0.52, seed)
		base := 0.5 + 0.5*mterFBM(nx*0.6, nz*0.6, max(1, octaves-1), 2.0, 0.5, seed+101)
		h := 0.85*r + 0.15*base
		return mterClamp01(math.Pow(mterClamp01(h), 1.35))

	case "canyon":
		warpX := mterFBM(nx*0.7, nz*0.7, max(1, octaves-2), 2.0, 0.5, seed+211) * 0.35
		warpZ := mterFBM(nx*0.7+7.3, nz*0.7-4.1, max(1, octaves-2), 2.0, 0.5, seed+223) * 0.35
		raw := 0.5 + 0.5*mterFBM(nx+warpX, nz+warpZ, octaves, 2.0, 0.5, seed)
		// Carve a meandering central valley channel before terracing.
		channelCenter := 0.5 + 0.2*mterFBM(nz*0.5, 1.7, 2, 2.0, 0.5, seed+239)
		distChannel := math.Abs(u - channelCenter)
		carve := mterSmoothstep(0.06, 0.34, distChannel)
		h := mterClamp01(raw*0.65 + carve*0.35)
		return mterTerrace(h, 5.0, 0.72)

	case "island":
		dx := (u - 0.5) * 2.0
		dz := (v - 0.5) * 2.0
		dist := math.Sqrt(dx*dx + dz*dz)
		mask := mterSmoothstep(0.98, 0.12, dist)
		detail := 0.5 + 0.5*mterFBM(nx, nz, octaves, 2.0, 0.5, seed)
		peak := math.Pow(mterClamp01(1.0-dist), 1.6)
		h := (0.28 + 0.48*detail + 0.42*peak) * mask
		return mterClamp01(h)

	case "crater":
		dx := (u - 0.5) * 2.0
		dz := (v - 0.5) * 2.0
		r := math.Sqrt(dx*dx + dz*dz)
		pert := mterFBM(nx*0.8, nz*0.8, max(1, octaves-1), 2.0, 0.5, seed+307) * 0.08
		rp := math.Max(0, r+pert)

		const rimRadius = 0.52
		var profile float64
		if rp < rimRadius {
			// Bowl depression rising steeply toward the crater rim.
			t := rp / rimRadius
			profile = 0.08 + 0.77*math.Pow(t, 2.4)
		} else {
			// Ejecta rim decaying smoothly out to surrounding plains.
			t := (rp - rimRadius) / (1.0 - rimRadius)
			profile = 0.34 + 0.51*math.Exp(-t*t*3.8)
		}
		detail := mterFBM(nx*1.3, nz*1.3, octaves, 2.05, 0.48, seed) * 0.14
		return mterClamp01(profile + detail)

	case "dunes":
		const windCos = 0.906307787 // cos(25 deg)
		const windSin = 0.422618262 // sin(25 deg)
		warp := mterFBM(nx*0.55, nz*0.55, max(1, octaves-2), 2.0, 0.5, seed+409)
		phase := (nx*windCos+nz*windSin)*2.0*math.Pi + warp*2.4
		// Asymmetric windward/leeward sand dune profile.
		primary := 0.5 + 0.5*math.Sin(phase-0.48*math.Sin(phase))
		secondary := 0.5 + 0.5*math.Sin(phase*2.3+1.1-0.3*math.Sin(phase*2.3+1.1))
		mod := 0.5 + 0.5*mterFBM(nx*0.4, nz*0.4, octaves, 2.0, 0.5, seed)
		h := (0.72*primary + 0.16*secondary) * (0.65 + 0.35*mod)
		return mterClamp01(h)

	default:
		return 0
	}
}

func mterTerrace(h, steps, sharpness float64) float64 {
	scaled := h * steps
	fl := math.Floor(scaled)
	frac := scaled - fl
	// Smooth step concentrates transition near the upper part of each terrace.
	edge0 := (1.0 - sharpness) * 0.5
	edge1 := 1.0 - edge0
	smooth := mterSmoothstep(edge0, edge1, frac)
	return mterClamp01((fl + smooth) / steps)
}

func mterBiomeColor(elev, slope float64) math3d.Vec4 {
	sand := mterHexLinearRGB(0xd4, 0xbe, 0x8a)
	grass := mterHexLinearRGB(0x4d, 0x7c, 0x3f)
	meadow := mterHexLinearRGB(0x3f, 0x63, 0x36)
	rock := mterHexLinearRGB(0x6d, 0x67, 0x60)
	cliff := mterHexLinearRGB(0x55, 0x50, 0x4b)
	snow := mterHexLinearRGB(0xee, 0xf2, 0xf7)

	var col [3]float64
	switch {
	case elev < 0.18:
		col = sand
	case elev < 0.30:
		t := mterSmoothstep(0.18, 0.30, elev)
		col = mterLerpRGB(sand, grass, t)
	case elev < 0.58:
		t := mterSmoothstep(0.30, 0.58, elev)
		col = mterLerpRGB(grass, meadow, t)
	case elev < 0.76:
		t := mterSmoothstep(0.58, 0.76, elev)
		col = mterLerpRGB(meadow, rock, t)
	case elev < 0.88:
		t := mterSmoothstep(0.76, 0.88, elev)
		col = mterLerpRGB(rock, snow, t)
	default:
		col = snow
	}

	cliffBlend := mterSmoothstep(0.16, 0.42, slope)
	col = mterLerpRGB(col, cliff, cliffBlend)

	return math3d.Vec4{
		X: float32(col[0]),
		Y: float32(col[1]),
		Z: float32(col[2]),
		W: 1.0,
	}
}

// mterFBM evaluates multi-octave 2D gradient noise in roughly [-1, 1].
func mterFBM(x, z float64, octaves int, lacunarity, gain float64, seed int64) float64 {
	amp := 1.0
	freq := 1.0
	sum := 0.0
	norm := 0.0
	for o := 0; o < octaves; o++ {
		sum += amp * mterGradNoise2D(x*freq, z*freq, seed+int64(o)*131)
		norm += amp
		amp *= gain
		freq *= lacunarity
	}
	if norm <= 0 {
		return 0
	}
	return sum / norm
}

// mterRidged evaluates ridged multifractal noise in [0, 1].
func mterRidged(x, z float64, octaves int, lacunarity, gain float64, seed int64) float64 {
	amp := 1.0
	freq := 1.0
	weight := 1.0
	sum := 0.0
	norm := 0.0
	for o := 0; o < octaves; o++ {
		n := mterGradNoise2D(x*freq, z*freq, seed+int64(o)*197)
		signal := 1.0 - math.Abs(n)
		signal *= signal
		signal *= weight
		weight = mterClamp01(signal * 1.8)
		sum += signal * amp
		norm += amp
		amp *= gain
		freq *= lacunarity
	}
	if norm <= 0 {
		return 0
	}
	return mterClamp01(sum / norm)
}

// mterGradNoise2D evaluates deterministic 2D Perlin gradient noise in [-1, 1].
func mterGradNoise2D(x, z float64, seed int64) float64 {
	x0 := int64(math.Floor(x))
	z0 := int64(math.Floor(z))
	fx := x - float64(x0)
	fz := z - float64(z0)

	u := mterFade(fx)
	v := mterFade(fz)

	n00 := mterGradDot(x0, z0, seed, fx, fz)
	n10 := mterGradDot(x0+1, z0, seed, fx-1.0, fz)
	n01 := mterGradDot(x0, z0+1, seed, fx, fz-1.0)
	n11 := mterGradDot(x0+1, z0+1, seed, fx-1.0, fz-1.0)

	nx0 := n00 + u*(n10-n00)
	nx1 := n01 + u*(n11-n01)
	return nx0 + v*(nx1-nx0)
}

func mterGradDot(ix, iz, seed int64, dx, dz float64) float64 {
	h := mterHash2D(ix, iz, seed) & 7
	switch h {
	case 0:
		return dx + dz
	case 1:
		return -dx + dz
	case 2:
		return dx - dz
	case 3:
		return -dx - dz
	case 4:
		return dx * math.Sqrt2
	case 5:
		return -dx * math.Sqrt2
	case 6:
		return dz * math.Sqrt2
	default:
		return -dz * math.Sqrt2
	}
}

func mterHash2D(ix, iz, seed int64) uint64 {
	h := uint64(ix)*0x9e3779b97f4a7c15 ^ uint64(iz)*0xbf58476d1ce4e5b9 ^ uint64(seed)*0x94d049bb133111eb
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	return h ^ (h >> 31)
}

func mterFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func mterAccumFaceNormal(accum [][3]float64, pos []math3d.Vec3, i0, i1, i2 uint32) {
	p0, p1, p2 := pos[i0], pos[i1], pos[i2]
	e1x := float64(p1.X - p0.X)
	e1y := float64(p1.Y - p0.Y)
	e1z := float64(p1.Z - p0.Z)
	e2x := float64(p2.X - p0.X)
	e2y := float64(p2.Y - p0.Y)
	e2z := float64(p2.Z - p0.Z)

	nx := e1y*e2z - e1z*e2y
	ny := e1z*e2x - e1x*e2z
	nz := e1x*e2y - e1y*e2x

	for _, idx := range [3]uint32{i0, i1, i2} {
		accum[idx][0] += nx
		accum[idx][1] += ny
		accum[idx][2] += nz
	}
}

func mterNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mterClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func mterSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := mterClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func mterLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mterHexLinearRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mterSRGBToLinear(float64(r) / 255.0),
		mterSRGBToLinear(float64(g) / 255.0),
		mterSRGBToLinear(float64(b) / 255.0),
	}
}

func mterHexLinearVec4(r, g, b uint8) math3d.Vec4 {
	c := mterHexLinearRGB(r, g, b)
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1.0}
}

func mterSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mterCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mterIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mterWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshterrain-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
