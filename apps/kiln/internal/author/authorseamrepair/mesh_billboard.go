package authorseamrepair

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mblbDefaultLayout       = "cross"
	mblbDefaultStarCards    = 3
	mblbDefaultClumpCards   = 5
	mblbDefaultWidth        = 1.0
	mblbDefaultHeight       = 1.0
	mblbDefaultSubdivY      = 1
	mblbDefaultBend         = 0.0
	mblbDefaultSpread       = 0.35
	mblbDefaultNormalMode   = "up"
	mblbDefaultBaseColor    = "#ffffff"
	mblbDefaultMaterialName = "billboard"
	mblbDefaultSeed         = int64(1)

	mblbMinSubdivY    = 1
	mblbMaxSubdivY    = 8
	mblbMinStarCards  = 2
	mblbMaxStarCards  = 12
	mblbMinClumpCards = 2
	mblbMaxClumpCards = 16
	mblbMinBend       = -1.0
	mblbMaxBend       = 1.0
)

// MeshBillboardOptions configures BuildMeshBillboard and WriteMeshBillboardGLB.
type MeshBillboardOptions struct {
	Layout       string
	Cards        int
	Width        float64
	Height       float64
	SubdivY      int
	Bend         float64
	Spread       float64
	NormalMode   string
	DoubleSided  bool
	Backfaces    bool
	WindColors   bool
	BaseColor    string
	MaterialName string
	Seed         int64
}

// DefaultMeshBillboardOptions returns the default foliage billboard generator options.
func DefaultMeshBillboardOptions() MeshBillboardOptions {
	return MeshBillboardOptions{
		Layout:       mblbDefaultLayout,
		Cards:        0,
		Width:        mblbDefaultWidth,
		Height:       mblbDefaultHeight,
		SubdivY:      mblbDefaultSubdivY,
		Bend:         mblbDefaultBend,
		Spread:       mblbDefaultSpread,
		NormalMode:   mblbDefaultNormalMode,
		DoubleSided:  true,
		Backfaces:    false,
		BaseColor:    mblbDefaultBaseColor,
		MaterialName: mblbDefaultMaterialName,
		Seed:         mblbDefaultSeed,
	}
}

// MeshBillboardReport summarizes a BuildMeshBillboard or WriteMeshBillboardGLB run.
type MeshBillboardReport struct {
	Output      string     `json:"output,omitempty"`
	Layout      string     `json:"layout"`
	Cards       int        `json:"cards"`
	SubdivY     int        `json:"subdivY"`
	NormalMode  string     `json:"normalMode"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	DoubleSided bool       `json:"doubleSided"`
	Backfaces   bool       `json:"backfaces"`
	WindColors  bool       `json:"windColors"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mblbNormalizedOpts struct {
	layout       string
	cards        int
	width        float64
	height       float64
	subdivY      int
	bend         float64
	spread       float64
	normalMode   string
	doubleSided  bool
	backfaces    bool
	windColors   bool
	baseColor    [3]float64
	materialName string
	seed         int64
}

func mblbNormalizeOptions(opts MeshBillboardOptions) (mblbNormalizedOpts, error) {
	layout := strings.ToLower(strings.TrimSpace(opts.Layout))
	if layout == "" {
		layout = mblbDefaultLayout
	}
	if opts.Cards < 0 {
		return mblbNormalizedOpts{}, fmt.Errorf("gen mesh billboard: cards must be >= 0, got %d", opts.Cards)
	}
	cards := opts.Cards
	switch layout {
	case "single":
		if cards == 0 {
			cards = 1
		} else if cards != 1 {
			return mblbNormalizedOpts{}, fmt.Errorf("gen mesh billboard: single layout requires 1 card, got %d", cards)
		}
	case "cross":
		if cards == 0 {
			cards = 2
		} else if cards != 2 {
			return mblbNormalizedOpts{}, fmt.Errorf("gen mesh billboard: cross layout requires 2 cards, got %d", cards)
		}
	case "star":
		if cards == 0 {
			cards = mblbDefaultStarCards
		}
		if cards < mblbMinStarCards || cards > mblbMaxStarCards {
			return mblbNormalizedOpts{}, fmt.Errorf("gen mesh billboard: star cards must be in [%d, %d], got %d", mblbMinStarCards, mblbMaxStarCards, cards)
		}
	case "clump":
		if cards == 0 {
			cards = mblbDefaultClumpCards
		}
		if cards < mblbMinClumpCards || cards > mblbMaxClumpCards {
			return mblbNormalizedOpts{}, fmt.Errorf("gen mesh billboard: clump cards must be in [%d, %d], got %d", mblbMinClumpCards, mblbMaxClumpCards, cards)
		}
	default:
		return mblbNormalizedOpts{}, fmt.Errorf("gen mesh billboard: unsupported layout %q (want single, cross, star, or clump)", opts.Layout)
	}

	if !mblbIsFinite(opts.Width) || opts.Width <= 0 {
		return mblbNormalizedOpts{}, fmt.Errorf("gen mesh billboard: width must be finite and > 0, got %v", opts.Width)
	}
	if !mblbIsFinite(opts.Height) || opts.Height <= 0 {
		return mblbNormalizedOpts{}, fmt.Errorf("gen mesh billboard: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.SubdivY < mblbMinSubdivY || opts.SubdivY > mblbMaxSubdivY {
		return mblbNormalizedOpts{}, fmt.Errorf("gen mesh billboard: subdiv-y must be in [%d, %d], got %d", mblbMinSubdivY, mblbMaxSubdivY, opts.SubdivY)
	}
	if !mblbIsFinite(opts.Bend) || opts.Bend < mblbMinBend || opts.Bend > mblbMaxBend {
		return mblbNormalizedOpts{}, fmt.Errorf("gen mesh billboard: bend must be in [%.0f, %.0f], got %v", mblbMinBend, mblbMaxBend, opts.Bend)
	}
	if !mblbIsFinite(opts.Spread) || opts.Spread < 0 {
		return mblbNormalizedOpts{}, fmt.Errorf("gen mesh billboard: spread must be finite and >= 0, got %v", opts.Spread)
	}

	normalMode := strings.ToLower(strings.TrimSpace(opts.NormalMode))
	if normalMode == "" {
		normalMode = mblbDefaultNormalMode
	}
	switch normalMode {
	case "up", "radial", "face":
	default:
		return mblbNormalizedOpts{}, fmt.Errorf("gen mesh billboard: unsupported normal-mode %q (want up, radial, or face)", opts.NormalMode)
	}

	hexColor := strings.TrimSpace(opts.BaseColor)
	if hexColor == "" {
		hexColor = mblbDefaultBaseColor
	}
	baseColor, err := mblbParseHexRGBLinear(hexColor)
	if err != nil {
		return mblbNormalizedOpts{}, diag.Usagef("-base-color: %v", err)
	}

	matName := strings.TrimSpace(opts.MaterialName)
	if matName == "" {
		matName = mblbDefaultMaterialName
	}

	return mblbNormalizedOpts{
		layout:       layout,
		cards:        cards,
		width:        opts.Width,
		height:       opts.Height,
		subdivY:      opts.SubdivY,
		bend:         opts.Bend,
		spread:       opts.Spread,
		normalMode:   normalMode,
		doubleSided:  opts.DoubleSided,
		backfaces:    opts.Backfaces,
		windColors:   opts.WindColors,
		baseColor:    baseColor,
		materialName: matName,
		seed:         opts.Seed,
	}, nil
}

type mblbCardPlacement struct {
	offsetX float64
	offsetZ float64
	yaw     float64
	pitch   float64
}

// BuildMeshBillboard constructs a deterministic foliage billboard scene model
// according to opts.
func BuildMeshBillboard(opts MeshBillboardOptions) (*scenemodel.Built, MeshBillboardReport, error) {
	cfg, err := mblbNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBillboardReport{}, err
	}

	placements := mblbBuildPlacements(cfg)
	vertsPerCard := (cfg.subdivY + 1) * 2
	trisPerCard := cfg.subdivY * 2
	sideMult := 1
	if cfg.backfaces {
		sideMult = 2
	}

	totalVerts := cfg.cards * vertsPerCard * sideMult
	totalIndices := cfg.cards * trisPerCard * 3 * sideMult

	positions := make([]math3d.Vec3, 0, totalVerts)
	normals := make([]math3d.Vec3, 0, totalVerts)
	uvs := make([]math3d.Vec2, 0, totalVerts)
	indices := make([]uint32, 0, totalIndices)
	var vcolors []math3d.Vec4
	if cfg.windColors {
		vcolors = make([]math3d.Vec4, 0, totalVerts)
	}

	center := [3]float64{0, cfg.height * 0.5, 0}

	for _, pl := range placements {
		cosY, sinY := math.Cos(pl.yaw), math.Sin(pl.yaw)
		cosP, sinP := math.Cos(pl.pitch), math.Sin(pl.pitch)

		frontBase := uint32(len(positions))
		cardPos := make([]math3d.Vec3, vertsPerCard)
		cardNorm := make([]math3d.Vec3, vertsPerCard)
		cardUV := make([]math3d.Vec2, vertsPerCard)
		var cardCol []math3d.Vec4
		if cfg.windColors {
			cardCol = make([]math3d.Vec4, vertsPerCard)
		}

		for r := 0; r <= cfg.subdivY; r++ {
			v := float64(r) / float64(cfg.subdivY)
			ly := v * cfg.height
			lz := cfg.bend * cfg.height * v * v
			// Geometric front normal in local card space: (1, 0, 0) x (0, 1, 2*bend*v).
			lnx, lny, lnz := mblbNormalize3(0, -2.0*cfg.bend*v, 1.0)

			// Rotate local normal by pitch (around X) then yaw (around Y).
			pny := lny*cosP - lnz*sinP
			pnz := lny*sinP + lnz*cosP
			fnx := lnx*cosY + pnz*sinY
			fny := pny
			fnz := -lnx*sinY + pnz*cosY
			fnx, fny, fnz = mblbNormalize3(fnx, fny, fnz)

			for c := 0; c < 2; c++ {
				u := float64(c)
				lx := (u - 0.5) * cfg.width

				// Pitch around local X axis keeps the bottom edge (ly=0, lz=0) grounded at Y=0.
				py := ly*cosP - lz*sinP
				pz := ly*sinP + lz*cosP

				// Yaw around Y axis, then translate in XZ.
				wx := lx*cosY + pz*sinY + pl.offsetX
				wy := py
				wz := -lx*sinY + pz*cosY + pl.offsetZ

				var nx, ny, nz float64
				switch cfg.normalMode {
				case "up":
					nx, ny, nz = 0, 1, 0
				case "radial":
					dx, dy, dz := wx-center[0], wy-center[1], wz-center[2]
					if dx*dx+dy*dy+dz*dz > 1e-16 {
						nx, ny, nz = mblbNormalize3(dx, dy, dz)
					} else {
						nx, ny, nz = 0, 1, 0
					}
				case "face":
					nx, ny, nz = fnx, fny, fnz
				}

				vi := r*2 + c
				cardPos[vi] = math3d.Vec3{X: float32(wx), Y: float32(wy), Z: float32(wz)}
				cardNorm[vi] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
				cardUV[vi] = math3d.Vec2{X: float32(u), Y: float32(1.0 - v)}
				if cfg.windColors {
					w := float32(v)
					cardCol[vi] = math3d.Vec4{X: w, Y: w, Z: w, W: 1.0}
				}
			}
		}

		positions = append(positions, cardPos...)
		normals = append(normals, cardNorm...)
		uvs = append(uvs, cardUV...)
		if cfg.windColors {
			vcolors = append(vcolors, cardCol...)
		}

		for r := 0; r < cfg.subdivY; r++ {
			i00 := frontBase + uint32(r*2)
			i10 := i00 + 1
			i01 := i00 + 2
			i11 := i00 + 3
			indices = append(indices, i00, i10, i11, i00, i11, i01)
		}

		if cfg.backfaces {
			backBase := uint32(len(positions))
			positions = append(positions, cardPos...)
			for _, n := range cardNorm {
				normals = append(normals, math3d.Vec3{X: -n.X, Y: -n.Y, Z: -n.Z})
			}
			uvs = append(uvs, cardUV...)
			if cfg.windColors {
				vcolors = append(vcolors, cardCol...)
			}
			for r := 0; r < cfg.subdivY; r++ {
				i00 := backBase + uint32(r*2)
				i10 := i00 + 1
				i01 := i00 + 2
				i11 := i00 + 3
				indices = append(indices, i00, i11, i10, i00, i01, i11)
			}
		}
	}

	bMin, bMax := mblbComputeBounds(positions)

	mat := scenemodel.Material{
		Name: cfg.materialName,
		BaseColor: math3d.Vec4{
			X: float32(cfg.baseColor[0]),
			Y: float32(cfg.baseColor[1]),
			Z: float32(cfg.baseColor[2]),
			W: 1.0,
		},
		Roughness:   0.85,
		Metallic:    0.0,
		AlphaMode:   render3d.AlphaMask,
		AlphaCutoff: 0.5,
		DoubleSided: cfg.doubleSided,
	}

	mesh := sceneuvupright.Mesh(render3d.Mesh{
		Positions:    positions,
		Normals:      normals,
		UVs:          uvs,
		Indices:      indices,
		LinearColors: vcolors,
	})

	part := scenemodel.Part{
		Mesh:         mesh,
		VertexColors: slices.Clone(mesh.LinearColors),
		MeshID:       0,
		MaterialID:   0,
		Material:     mat,
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("billboard")
	if err := root.AddChild(node); err != nil {
		return nil, MeshBillboardReport{}, fmt.Errorf("gen mesh billboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"billboard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "billboard",
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}

	rep := MeshBillboardReport{
		Layout:      cfg.layout,
		Cards:       cfg.cards,
		SubdivY:     cfg.subdivY,
		NormalMode:  cfg.normalMode,
		Vertices:    len(mesh.Positions),
		Triangles:   len(indices) / 3,
		DoubleSided: cfg.doubleSided,
		Backfaces:   cfg.backfaces,
		WindColors:  cfg.windColors,
		BoundsMin:   mblbCleanVec3(bMin),
		BoundsMax:   mblbCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBillboardGLB generates a foliage billboard mesh and writes it atomically to outPath.
func WriteMeshBillboardGLB(outPath string, opts MeshBillboardOptions) (MeshBillboardReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBillboardReport{}, errors.New("gen mesh billboard: output path is required")
	}

	built, rep, err := BuildMeshBillboard(opts)
	if err != nil {
		return MeshBillboardReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBillboardReport{}, fmt.Errorf("gen mesh billboard: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBillboardReport{}, fmt.Errorf("gen mesh billboard: mkdir: %w", err)
	}
	if err := mblbWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBillboardReport{}, fmt.Errorf("gen mesh billboard: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mblbBuildPlacements(cfg mblbNormalizedOpts) []mblbCardPlacement {
	switch cfg.layout {
	case "single":
		return []mblbCardPlacement{{}}
	case "cross":
		return []mblbCardPlacement{
			{yaw: 0},
			{yaw: math.Pi * 0.5},
		}
	case "star":
		out := make([]mblbCardPlacement, cfg.cards)
		step := math.Pi / float64(cfg.cards)
		for i := range out {
			out[i] = mblbCardPlacement{yaw: float64(i) * step}
		}
		return out
	case "clump":
		rng := mblbNewRNG(cfg.seed)
		out := make([]mblbCardPlacement, cfg.cards)
		sector := (2.0 * math.Pi) / float64(cfg.cards)
		for i := range out {
			angle := (float64(i) + rng.Float64()*0.75) * sector
			radius := cfg.spread * math.Sqrt(rng.Float64())
			ox := radius * math.Cos(angle)
			oz := radius * math.Sin(angle)
			yaw := rng.Float64() * 2.0 * math.Pi
			// Slight forward/backward pitch around local X keeps the bottom edge flush on Y=0.
			pitch := (rng.Float64()*2.0 - 1.0) * 0.22
			out[i] = mblbCardPlacement{
				offsetX: ox,
				offsetZ: oz,
				yaw:     yaw,
				pitch:   pitch,
			}
		}
		return out
	default:
		return nil
	}
}

type mblbRNG struct {
	state uint64
}

func mblbNewRNG(seed int64) *mblbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mblbRNG{state: s}
}

func (r *mblbRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mblbRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mblbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mblbComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
	if len(pos) == 0 {
		return [3]float64{}, [3]float64{}
	}
	bMin := [3]float64{float64(pos[0].X), float64(pos[0].Y), float64(pos[0].Z)}
	bMax := bMin
	for _, p := range pos[1:] {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		if x < bMin[0] {
			bMin[0] = x
		}
		if y < bMin[1] {
			bMin[1] = y
		}
		if z < bMin[2] {
			bMin[2] = z
		}
		if x > bMax[0] {
			bMax[0] = x
		}
		if y > bMax[1] {
			bMax[1] = y
		}
		if z > bMax[2] {
			bMax[2] = z
		}
	}
	return bMin, bMax
}

func mblbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mblbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mblbCleanZero(v[0]), mblbCleanZero(v[1]), mblbCleanZero(v[2])}
}

func mblbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mblbParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mblbSRGBToLinear(float64(r) / 255.0),
		mblbSRGBToLinear(float64(g) / 255.0),
		mblbSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mblbSRGBToLinear(c float64) float64 {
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

func mblbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbillboard-*.tmp")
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
