package meshgr

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mgrwDefaultStyle  = "core"
	mgrwDefaultRings  = 3
	mgrwDefaultPylons = 4
	mgrwDefaultActive = true
	mgrwDefaultSeed   = int64(1)

	mgrwMinRings  = 2
	mgrwMaxRings  = 6
	mgrwMinPylons = 3
	mgrwMaxPylons = 8
)

var MeshgravitywellCommand = &clikit.Command{
	Name:    "meshgravitywell",
	Summary: "Generate procedural sci-fi artificial gravity generator core, anti-grav lift pad, and singularity containment well GLBs (core, lift, singularity)",
	Define:  mgrwDefine,
}

type mgrwOptions struct {
	Style      string
	Width      float64
	Depth      float64
	Height     float64
	Rings      int
	Pylons     int
	FieldColor string
	Active     bool
	Seed       int64
}

type mgrwReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Width      float64    `json:"width"`
	Depth      float64    `json:"depth"`
	Height     float64    `json:"height"`
	Rings      int        `json:"rings"`
	Pylons     int        `json:"pylons"`
	FieldColor string     `json:"fieldColor"`
	Active     bool       `json:"active"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  int        `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mgrwResult struct {
	clikit.Result
	mgrwReport
}

func mgrwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		height     float64
		rings      int
		pylons     int
		fieldColor string
		active     bool
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgrwDefaultStyle, "gravity well `style`: core, lift, or singularity")
	fs.Float64Var(&width, "width", 0, "overall X-axis `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall Z-axis `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall Y-axis `height` in meters (0 uses style default)")
	fs.IntVar(&rings, "rings", mgrwDefaultRings, "number of gimbal, chevron field, or orbital `rings` (2..6)")
	fs.IntVar(&pylons, "pylons", mgrwDefaultPylons, "number of radial stabilizer `pylons`, guardrail posts, or warning bollards (3..8)")
	fs.StringVar(&fieldColor, "field-color", "", "emissive graviton `color`: violet, cyan, amber, or #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&active, "active", mgrwDefaultActive, "include emissive graviton rings, lift beam column, and containment energy halo")
	fs.Int64Var(&seed, "seed", mgrwDefaultSeed, "deterministic PRNG `seed` for structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gravitywell takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gravitywell needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mgrwValidStyle(style) {
			return clikit.Usagef("-style must be core, lift, or singularity, got %q", style)
		}
		if !mgrwIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mgrwIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if !mgrwIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if rings < mgrwMinRings || rings > mgrwMaxRings {
			return clikit.Usagef("-rings must be in [%d, %d], got %d", mgrwMinRings, mgrwMaxRings, rings)
		}
		if pylons < mgrwMinPylons || pylons > mgrwMaxPylons {
			return clikit.Usagef("-pylons must be in [%d, %d], got %d", mgrwMinPylons, mgrwMaxPylons, pylons)
		}
		if _, err := mgrwResolveFieldColor(fieldColor, style); err != nil {
			return clikit.Usagef("-field-color: %v", err)
		}

		opts := mgrwOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			Height:     height,
			Rings:      rings,
			Pylons:     pylons,
			FieldColor: fieldColor,
			Active:     active,
			Seed:       seed,
		}

		rep, err := mgrwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrwResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshgravitywell"},
			mgrwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, rings=%d, pylons=%d, active=%t, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Rings, rep.Pylons, rep.Active, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgrwValidStyle(s string) bool {
	switch s {
	case "core", "lift", "singularity":
		return true
	default:
		return false
	}
}

func mgrwDefaultFieldColor(style string) string {
	switch style {
	case "lift":
		return "#1fe0ff"
	case "singularity":
		return "#ff9a1f"
	default:
		return "#9b4dff"
	}
}

func mgrwResolveFieldColor(raw, style string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return mgrwDefaultFieldColor(style), nil
	}
	switch s {
	case "violet":
		return "#9b4dff", nil
	case "cyan":
		return "#1fe0ff", nil
	case "amber":
		return "#ff9a1f", nil
	}
	if _, err := mgrwParseHexLinear(s); err != nil {
		return "", fmt.Errorf("must be violet, cyan, amber, or #RRGGBB hex, got %q", raw)
	}
	return s, nil
}

type mgrwNormalizedOpts struct {
	style    string
	width    float64
	depth    float64
	height   float64
	rings    int
	pylons   int
	fieldHex string
	active   bool
	seed     int64
}

func mgrwNormalizeOptions(opts mgrwOptions) (mgrwNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mgrwDefaultStyle
	}
	if !mgrwValidStyle(style) {
		return mgrwNormalizedOpts{}, fmt.Errorf("gen mesh gravitywell: unsupported style %q", opts.Style)
	}
	if !mgrwIsFinite(opts.Width) || opts.Width < 0 {
		return mgrwNormalizedOpts{}, fmt.Errorf("gen mesh gravitywell: width must be finite and >= 0, got %v", opts.Width)
	}
	if !mgrwIsFinite(opts.Depth) || opts.Depth < 0 {
		return mgrwNormalizedOpts{}, fmt.Errorf("gen mesh gravitywell: depth must be finite and >= 0, got %v", opts.Depth)
	}
	if !mgrwIsFinite(opts.Height) || opts.Height < 0 {
		return mgrwNormalizedOpts{}, fmt.Errorf("gen mesh gravitywell: height must be finite and >= 0, got %v", opts.Height)
	}
	rings := opts.Rings
	if rings == 0 {
		rings = mgrwDefaultRings
	}
	if rings < mgrwMinRings || rings > mgrwMaxRings {
		return mgrwNormalizedOpts{}, fmt.Errorf("gen mesh gravitywell: rings must be in [%d, %d], got %d", mgrwMinRings, mgrwMaxRings, rings)
	}
	pylons := opts.Pylons
	if pylons == 0 {
		pylons = mgrwDefaultPylons
	}
	if pylons < mgrwMinPylons || pylons > mgrwMaxPylons {
		return mgrwNormalizedOpts{}, fmt.Errorf("gen mesh gravitywell: pylons must be in [%d, %d], got %d", mgrwMinPylons, mgrwMaxPylons, pylons)
	}
	fieldHex, err := mgrwResolveFieldColor(opts.FieldColor, style)
	if err != nil {
		return mgrwNormalizedOpts{}, diag.Usagef("-field-color: %v", err)
	}

	return mgrwNormalizedOpts{
		style:    style,
		width:    opts.Width,
		depth:    opts.Depth,
		height:   opts.Height,
		rings:    rings,
		pylons:   pylons,
		fieldHex: fieldHex,
		active:   opts.Active,
		seed:     opts.Seed,
	}, nil
}

// -----------------------------------------------------------------------------
// Mesh builder & material buckets
// -----------------------------------------------------------------------------

type mgrwSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgrwSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mgrwNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgrwSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgrwSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
	nx, ny, nz := mgrwTriNormal(p0[0], p0[1], p0[2], p1[0], p1[1], p1[2], p2[0], p2[1], p2[2])
	i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, uScale, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, uScale, vScale)
	i3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, vScale)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

type mgrwBuckets struct {
	gunmetal *mgrwSubmesh
	titanium *mgrwSubmesh
	copper   *mgrwSubmesh
	obsidian *mgrwSubmesh
	hazard   *mgrwSubmesh
	emissive *mgrwSubmesh
	beam     *mgrwSubmesh
}

func mgrwNewBuckets() *mgrwBuckets {
	return &mgrwBuckets{
		gunmetal: &mgrwSubmesh{},
		titanium: &mgrwSubmesh{},
		copper:   &mgrwSubmesh{},
		obsidian: &mgrwSubmesh{},
		hazard:   &mgrwSubmesh{},
		emissive: &mgrwSubmesh{},
		beam:     &mgrwSubmesh{},
	}
}

func (b *mgrwBuckets) all() []*mgrwSubmesh {
	return []*mgrwSubmesh{b.gunmetal, b.titanium, b.copper, b.obsidian, b.hazard, b.emissive, b.beam}
}

func mgrwGroundAndFit(b *mgrwBuckets, targetW, targetD, targetH float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range b.all() {
		for _, p := range sm.positions {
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
	}
	if math.IsInf(bMin[1], 1) {
		return
	}

	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if targetW > 0 && curW > 1e-6 {
		sx = targetW / curW
	}
	if targetH > 0 && curH > 1e-6 {
		sy = targetH / curH
	}
	if targetD > 0 && curD > 1e-6 {
		sz = targetD / curD
	}

	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	minY := bMin[1]

	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, sm := range b.all() {
		for i := range sm.positions {
			p := sm.positions[i]
			sm.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			if nonUniform {
				n := sm.normals[i]
				nx, ny, nz := mgrwNormalize3(float64(n.X)*invSX, float64(n.Y)*invSY, float64(n.Z)*invSZ)
				sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}
}

func mgrwBuild(opts mgrwOptions) (*scenemodel.Built, mgrwReport, error) {
	cfg, err := mgrwNormalizeOptions(opts)
	if err != nil {
		return nil, mgrwReport{}, err
	}

	b := mgrwNewBuckets()
	rng := mgrwNewRNG(cfg.seed)

	switch cfg.style {
	case "core":
		mgrwBuildCore(cfg, rng, b)
	case "lift":
		mgrwBuildLift(cfg, rng, b)
	case "singularity":
		mgrwBuildSingularity(cfg, rng, b)
	}

	mgrwGroundAndFit(b, cfg.width, cfg.depth, cfg.height)

	gunmetalRGB := mgrwMustHexLinear("#252a32")
	titaniumRGB := mgrwMustHexLinear("#8d96a3")
	copperRGB := mgrwMustHexLinear("#b86b38")
	obsidianRGB := mgrwMustHexLinear("#0c0a14")
	hazardRGB := mgrwMustHexLinear("#d89c1e")
	fieldRGB := mgrwMustHexLinear(cfg.fieldHex)

	specs := []struct {
		mesh *mgrwSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: b.gunmetal,
			mat: scenemodel.Material{
				Name:        "gravitywell_gunmetal",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(gunmetalRGB[0]), Y: float32(gunmetalRGB[1]), Z: float32(gunmetalRGB[2]), W: 1.0},
				Metallic:    0.84,
				Roughness:   0.42,
			},
		},
		{
			mesh: b.titanium,
			mat: scenemodel.Material{
				Name:      "gravitywell_titanium",
				BaseColor: math3d.Vec4{X: float32(titaniumRGB[0]), Y: float32(titaniumRGB[1]), Z: float32(titaniumRGB[2]), W: 1.0},
				Metallic:  0.88,
				Roughness: 0.28,
			},
		},
		{
			mesh: b.copper,
			mat: scenemodel.Material{
				Name:      "gravitywell_copper",
				BaseColor: math3d.Vec4{X: float32(copperRGB[0]), Y: float32(copperRGB[1]), Z: float32(copperRGB[2]), W: 1.0},
				Metallic:  0.92,
				Roughness: 0.26,
			},
		},
		{
			mesh: b.obsidian,
			mat: scenemodel.Material{
				Name:               "gravitywell_obsidian",
				BaseColor:          math3d.Vec4{X: float32(obsidianRGB[0]), Y: float32(obsidianRGB[1]), Z: float32(obsidianRGB[2]), W: 1.0},
				Metallic:           0.15,
				Roughness:          0.08,
				Clearcoat:          1.0,
				ClearcoatRoughness: 0.06,
			},
		},
		{
			mesh: b.hazard,
			mat: scenemodel.Material{
				Name:      "gravitywell_hazard",
				BaseColor: math3d.Vec4{X: float32(hazardRGB[0]), Y: float32(hazardRGB[1]), Z: float32(hazardRGB[2]), W: 1.0},
				Metallic:  0.18,
				Roughness: 0.48,
			},
		},
		{
			mesh: b.emissive,
			mat: scenemodel.Material{
				Name:      "gravitywell_emissive",
				BaseColor: math3d.Vec4{X: float32(fieldRGB[0]), Y: float32(fieldRGB[1]), Z: float32(fieldRGB[2]), W: 1.0},
				Metallic:  0.08,
				Roughness: 0.16,
				Emissive: math3d.Vec3{
					X: float32(fieldRGB[0]) * 2.6,
					Y: float32(fieldRGB[1]) * 2.6,
					Z: float32(fieldRGB[2]) * 2.6,
				},
			},
		},
		{
			mesh: b.beam,
			mat: scenemodel.Material{
				Name:        "gravitywell_beam",
				BaseColor:   math3d.Vec4{X: float32(fieldRGB[0]), Y: float32(fieldRGB[1]), Z: float32(fieldRGB[2]), W: 0.34},
				Metallic:    0.0,
				Roughness:   0.12,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
				Emissive: math3d.Vec3{
					X: float32(fieldRGB[0]) * 1.4,
					Y: float32(fieldRGB[1]) * 1.4,
					Z: float32(fieldRGB[2]) * 1.4,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gravitywell")
	if err := root.AddChild(node); err != nil {
		return nil, mgrwReport{}, fmt.Errorf("gen mesh gravitywell: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gravitywell": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gravitywell",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	cleanMin := mgrwCleanVec3(bMin)
	cleanMax := mgrwCleanVec3(bMax)
	rep := mgrwReport{
		Style:      cfg.style,
		Width:      mgrwRound4(cleanMax[0] - cleanMin[0]),
		Depth:      mgrwRound4(cleanMax[2] - cleanMin[2]),
		Height:     mgrwRound4(cleanMax[1] - cleanMin[1]),
		Rings:      cfg.rings,
		Pylons:     cfg.pylons,
		FieldColor: cfg.fieldHex,
		Active:     cfg.active,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  len(parts),
		BoundsMin:  cleanMin,
		BoundsMax:  cleanMax,
	}
	return built, rep, nil
}

func mgrwWriteGLB(outPath string, opts mgrwOptions) (mgrwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgrwReport{}, errors.New("gen mesh gravitywell: output path is required")
	}
	built, rep, err := mgrwBuild(opts)
	if err != nil {
		return mgrwReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrwReport{}, fmt.Errorf("gen mesh gravitywell: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrwReport{}, fmt.Errorf("gen mesh gravitywell: mkdir: %w", err)
	}
	if err := mgrwWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgrwReport{}, fmt.Errorf("gen mesh gravitywell: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: core — Starship Artificial Gravity Engine Room Generator
// -----------------------------------------------------------------------------

func mgrwBuildCore(cfg mgrwNormalizedOpts, rng *mgrwRNG, b *mgrwBuckets) {
	coreY := 2.60

	// Stepped hexagonal deck base.
	mgrwAddNGonPrism(b.gunmetal, 0, 0.0, 0, 2.30, 2.22, 0.24, 6, 0)
	mgrwAddNGonPrism(b.titanium, 0, 0.24, 0, 1.88, 1.78, 0.20, 6, 0)
	mgrwAddNGonPrism(b.gunmetal, 0, 0.44, 0, 1.48, 1.38, 0.16, 6, 0)

	// Deck floor anchor flanges and hazard caution chevrons at hex vertices.
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
		fx := math.Cos(ang) * 2.06
		fz := math.Sin(ang) * 2.06
		rot := mgrwRotY(-ang)
		mgrwAddOrientedBox(b.gunmetal, [3]float64{fx, 0.13, fz}, rot, 0.34, 0.26, 0.42)
		mgrwAddOrientedBox(b.hazard, [3]float64{math.Cos(ang) * 1.98, 0.26, math.Sin(ang) * 1.98}, rot, 0.16, 0.03, 0.36)
	}

	// Lower graviton emitter pit & copper induction ring.
	mgrwAddLathe(b.gunmetal, 28, [][2]float64{
		{0.0, 0.48},
		{0.92, 0.48},
		{1.05, 0.62},
		{1.18, 0.62},
		{1.24, 0.56},
		{1.24, 0.44},
	})
	mgrwAddTorus(b.copper, [3]float64{0, 0.63, 0}, mgrwMat3Identity(), 1.06, 0.055, 32, 12)
	mgrwAddCylinder(b.obsidian, 0, 0.48, 0, 0.68, 0.64, 0.05, 24)
	if cfg.active {
		mgrwAddTorus(b.emissive, [3]float64{0, 0.58, 0}, mgrwMat3Identity(), 0.80, 0.032, 32, 10)
	}

	// Upper collector crown ring & focal cap tied to the radial stabilizer pylons.
	mgrwAddTorus(b.gunmetal, [3]float64{0, 4.68, 0}, mgrwMat3Identity(), 1.52, 0.13, 30, 12)
	mgrwAddTorus(b.titanium, [3]float64{0, 4.80, 0}, mgrwMat3Identity(), 1.32, 0.07, 30, 10)
	mgrwAddTorus(b.copper, [3]float64{0, 4.55, 0}, mgrwMat3Identity(), 1.24, 0.05, 30, 10)
	// Crown central collector hub.
	mgrwAddLathe(b.gunmetal, 24, [][2]float64{
		{0.0, 5.18},
		{0.58, 5.14},
		{0.76, 4.92},
		{0.62, 4.68},
		{0.34, 4.44},
		{0.0, 4.38},
	})
	if cfg.active {
		mgrwAddTorus(b.emissive, [3]float64{0, 4.52, 0}, mgrwMat3Identity(), 0.52, 0.032, 24, 10)
	}

	// Nested inclined gimbaled gyroscopic graviton rings.
	outerR := 1.32
	innerR := 0.78
	for i := 0; i < cfg.rings; i++ {
		t := 0.0
		if cfg.rings > 1 {
			t = float64(i) / float64(cfg.rings-1)
		}
		rad := outerR - t*(outerR-innerR)
		tube := 0.056 - t*0.014

		// Distinct balanced multi-axis gimbal tilt per ring with seeded micro-offset.
		tiltX := (0.48 + float64(i)*0.56) + (rng.float64()-0.5)*0.16
		tiltY := float64(i)*math.Pi/float64(cfg.rings) + (rng.float64()-0.5)*0.22
		tiltZ := (0.34 - float64(i)*0.44) + (rng.float64()-0.5)*0.14
		rot := mgrwMat3Mul(mgrwRotY(tiltY), mgrwMat3Mul(mgrwRotX(tiltX), mgrwRotZ(tiltZ)))

		// Structural brushed titanium gimbal ring.
		mgrwAddTorus(b.titanium, [3]float64{0, coreY, 0}, rot, rad, tube, 40, 12)
		// Twin copper induction winding ribs offset along ring normal.
		offsetUp := mgrwMat3Vec(rot, [3]float64{0, tube * 0.82, 0})
		offsetDn := mgrwMat3Vec(rot, [3]float64{0, -tube * 0.82, 0})
		mgrwAddTorus(b.copper, [3]float64{offsetUp[0], coreY + offsetUp[1], offsetUp[2]}, rot, rad+tube*0.35, tube*0.34, 36, 8)
		mgrwAddTorus(b.copper, [3]float64{offsetDn[0], coreY + offsetDn[1], offsetDn[2]}, rot, rad+tube*0.35, tube*0.34, 36, 8)

		// Emissive inner graviton rail.
		if cfg.active {
			mgrwAddTorus(b.emissive, [3]float64{0, coreY, 0}, rot, rad-tube*0.92, tube*0.36, 36, 8)
		}

		// Diametric gimbal trunnion pins.
		for _, side := range []float64{-1, 1} {
			pA := mgrwMat3Vec(rot, [3]float64{side * (rad + tube*0.7), 0, 0})
			pB := mgrwMat3Vec(rot, [3]float64{side * (rad + tube*2.5), 0, 0})
			mgrwAddOrientedCylinder(b.gunmetal,
				[3]float64{pA[0], coreY + pA[1], pA[2]},
				[3]float64{pB[0], coreY + pB[1], pB[2]},
				tube*0.68, tube*0.52, 10)
		}
	}

	// Levitating dark-matter core sphere + polar focal caps.
	coreR := 0.45
	mgrwAddSphere(b.obsidian, 0, coreY, 0, coreR, 28, 18)
	mgrwAddTorus(b.copper, [3]float64{0, coreY, 0}, mgrwMat3Identity(), coreR+0.025, 0.026, 28, 10)
	if cfg.active {
		mgrwAddSphere(b.emissive, 0, coreY+coreR+0.04, 0, 0.075, 14, 10)
		mgrwAddSphere(b.emissive, 0, coreY-coreR-0.04, 0, 0.075, 14, 10)
		// Faint vertical graviton containment beam linking emitter pit, core, and crown.
		mgrwAddOpenCylinder(b.beam, 0, 0.58, 0, 0.34, 0.24, 3.92, 24)
	}

	// Radial stabilizer pylons & field emitter conduits.
	for i := 0; i < cfg.pylons; i++ {
		ang := float64(i)*2.0*math.Pi/float64(cfg.pylons) + math.Pi/float64(cfg.pylons)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rot := mgrwRotY(-ang)

		// Base foot socket.
		mgrwAddOrientedBox(b.gunmetal, [3]float64{ca * 1.92, 0.50, sa * 1.92}, rot, 0.56, 0.52, 0.44)
		mgrwAddOrientedBox(b.hazard, [3]float64{ca * 2.02, 0.78, sa * 2.02}, rot, 0.38, 0.06, 0.46)

		// Lower angled buttress climbing outward to mid knee.
		pFoot := [3]float64{ca * 1.92, 0.68, sa * 1.92}
		pKnee := [3]float64{ca * 2.16, coreY, sa * 2.16}
		pCrown := [3]float64{ca * 1.54, 4.66, sa * 1.54}

		mgrwAddTaperedStrut(b.gunmetal, pFoot, pKnee, 0.22, 0.18, 0.28, 0.24)
		mgrwAddTaperedStrut(b.gunmetal, pKnee, pCrown, 0.18, 0.15, 0.24, 0.20)

		// Brushed titanium inner armor ribs along the pylon.
		pFootIn := [3]float64{ca * 1.78, 0.74, sa * 1.78}
		pKneeIn := [3]float64{ca * 1.98, coreY, sa * 1.98}
		pCrownIn := [3]float64{ca * 1.42, 4.58, sa * 1.42}
		mgrwAddTaperedStrut(b.titanium, pFootIn, pKneeIn, 0.08, 0.08, 0.16, 0.14)
		mgrwAddTaperedStrut(b.titanium, pKneeIn, pCrownIn, 0.08, 0.07, 0.14, 0.12)

		// Mid-pylon field emitter head aimed at the dark-matter core.
		pEmitBase := [3]float64{ca * 2.06, coreY, sa * 2.06}
		pEmitTip := [3]float64{ca * 1.56, coreY, sa * 1.56}
		mgrwAddOrientedCylinder(b.titanium, pEmitBase, pEmitTip, 0.16, 0.095, 14)
		mgrwAddTorus(b.copper, [3]float64{ca * 1.76, coreY, sa * 1.76}, mgrwMat3Mul(rot, mgrwRotZ(math.Pi/2)), 0.145, 0.026, 18, 8)
		if cfg.active {
			mgrwAddOrientedCylinder(b.emissive,
				[3]float64{ca * 1.58, coreY, sa * 1.58},
				[3]float64{ca * 1.48, coreY, sa * 1.48},
				0.075, 0.055, 12)
			// Vertical emissive focus strip along inner pylon face.
			mgrwAddOrientedCylinder(b.emissive,
				[3]float64{ca * 1.88, 1.05, sa * 1.88},
				[3]float64{ca * 1.94, coreY - 0.26, sa * 1.94},
				0.028, 0.028, 8)
			mgrwAddOrientedCylinder(b.emissive,
				[3]float64{ca * 1.90, coreY + 0.26, sa * 1.90},
				[3]float64{ca * 1.48, 4.30, sa * 1.48},
				0.028, 0.028, 8)
		}

		// Paired copper field emitter conduits flanking each pylon.
		tx, tz := -sa, ca
		for _, side := range []float64{-0.18, 0.18} {
			c0 := [3]float64{ca*1.90 + tx*side, 0.44, sa*1.90 + tz*side}
			c1 := [3]float64{ca*2.22 + tx*side, coreY, sa*2.22 + tz*side}
			c2 := [3]float64{ca*1.64 + tx*side, 4.58, sa*1.64 + tz*side}
			mgrwAddOrientedCylinder(b.copper, c0, c1, 0.038, 0.038, 10)
			mgrwAddOrientedCylinder(b.copper, c1, c2, 0.038, 0.038, 10)
		}

		// Tie strut from pylon crown to central collector hub.
		mgrwAddTaperedStrut(b.titanium,
			[3]float64{ca * 1.44, 4.74, sa * 1.44},
			[3]float64{ca * 0.64, 4.86, sa * 0.64},
			0.09, 0.08, 0.12, 0.10)
	}
}

// -----------------------------------------------------------------------------
// Style 2: lift — FPS Vertical Anti-Gravity Elevator / Jump-Pad Well
// -----------------------------------------------------------------------------

func mgrwBuildLift(cfg mgrwNormalizedOpts, rng *mgrwRNG, b *mgrwBuckets) {
	// Armored circular floor bezel with sloped outer skirt and inner emitter pit.
	mgrwAddLathe(b.gunmetal, 36, [][2]float64{
		{0.0, 0.0},
		{1.70, 0.0},
		{1.70, 0.10},
		{1.56, 0.34},
		{1.24, 0.38},
		{1.14, 0.26},
		{0.96, 0.16},
		{0.0, 0.16},
	})
	// Brushed titanium upper bezel collar.
	mgrwAddTorus(b.titanium, [3]float64{0, 0.37, 0}, mgrwMat3Identity(), 1.38, 0.065, 36, 12)
	// Central obsidian emitter lens and copper induction coil.
	mgrwAddCylinder(b.obsidian, 0, 0.16, 0, 0.88, 0.84, 0.06, 28)
	mgrwAddTorus(b.copper, [3]float64{0, 0.24, 0}, mgrwMat3Identity(), 0.96, 0.055, 32, 12)
	mgrwAddTorus(b.copper, [3]float64{0, 0.20, 0}, mgrwMat3Identity(), 0.66, 0.038, 28, 10)

	// Radial armored floor louver fins and perimeter hazard plates.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		rot := mgrwRotY(-ang)
		mgrwAddOrientedBox(b.titanium, [3]float64{ca * 1.18, 0.32, sa * 1.18}, rot, 0.30, 0.06, 0.10)
		if i%2 == 0 {
			mgrwAddOrientedBox(b.hazard, [3]float64{ca * 1.56, 0.22, sa * 1.56}, rot, 0.18, 0.05, 0.32)
		}
	}

	// Translucent vertical lift beam column + glowing upward chevron field rings.
	beamTop := 5.90
	if cfg.active {
		// Floor emitter glow ring.
		mgrwAddTorus(b.emissive, [3]float64{0, 0.25, 0}, mgrwMat3Identity(), 0.78, 0.032, 32, 10)
		// Inner and outer translucent lift beam columns.
		mgrwAddOpenCylinder(b.beam, 0, 0.22, 0, 0.86, 0.78, beamTop-0.22, 28)
		mgrwAddOpenCylinder(b.beam, 0, 0.24, 0, 0.56, 0.48, beamTop-0.14, 24)

		// Vertically spaced glowing field rings with upward-pointing 3D chevron indicators.
		tierCount := cfg.rings + 2
		for tier := 0; tier < tierCount; tier++ {
			t := float64(tier) / float64(tierCount-1)
			y := 0.68 + t*(beamTop-1.10)
			ringR := 1.04 - t*0.14
			mgrwAddTorus(b.emissive, [3]float64{0, y, 0}, mgrwMat3Identity(), ringR, 0.028, 32, 10)

			// 4 radial upward-pointing glowing chevrons around each field ring.
			chevOffset := float64(tier%2)*(math.Pi/4.0) + (rng.float64()-0.5)*0.08
			for c := 0; c < 4; c++ {
				ang := float64(c)*math.Pi/2.0 + chevOffset
				ca, sa := math.Cos(ang), math.Sin(ang)
				tx, tz := -sa, ca
				baseR := ringR + 0.05
				apex := [3]float64{ca * baseR, y + 0.22, sa * baseR}
				left := [3]float64{ca*baseR - tx*0.18, y + 0.04, sa*baseR - tz*0.18}
				right := [3]float64{ca*baseR + tx*0.18, y + 0.04, sa*baseR + tz*0.18}
				mgrwAddOrientedCylinder(b.emissive, left, apex, 0.024, 0.020, 8)
				mgrwAddOrientedCylinder(b.emissive, right, apex, 0.024, 0.020, 8)
			}
		}
	}

	// Safety guardrail posts mounted around the armored bezel, leaving open entry corridors along +/-Z.
	postR := 1.52
	postH := 1.18
	postAngles := make([]float64, 0, cfg.pylons)
	for i := 0; i < cfg.pylons; i++ {
		ang := float64(i)*2.0*math.Pi/float64(cfg.pylons) + math.Pi/float64(cfg.pylons)
		postAngles = append(postAngles, ang)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rot := mgrwRotY(-ang)

		// Heavy gunmetal anchor boot.
		mgrwAddOrientedBox(b.gunmetal, [3]float64{ca * postR, 0.42, sa * postR}, rot, 0.22, 0.24, 0.22)
		// Brushed titanium stanchion post.
		mgrwAddCylinder(b.titanium, ca*postR, 0.50, sa*postR, 0.055, 0.048, postH-0.50, 12)
		// Hazard collar near top of post.
		mgrwAddCylinder(b.hazard, ca*postR, postH-0.16, sa*postR, 0.062, 0.062, 0.08, 12)
		// Top beacon cap.
		if cfg.active {
			mgrwAddSphere(b.emissive, ca*postR, postH+0.04, sa*postR, 0.052, 12, 8)
		} else {
			mgrwAddSphere(b.obsidian, ca*postR, postH+0.04, sa*postR, 0.052, 12, 8)
		}

		// Angled field projector pod at base aimed inward into lift well.
		mgrwAddOrientedCylinder(b.copper,
			[3]float64{ca * (postR - 0.08), 0.54, sa * (postR - 0.08)},
			[3]float64{ca * (postR - 0.34), 0.72, sa * (postR - 0.34)},
			0.058, 0.036, 10)
	}

	// Double horizontal guardrail bars connecting posts, leaving two opposite entry arcs open.
	for i := 0; i < len(postAngles); i++ {
		a0 := postAngles[i]
		a1 := postAngles[(i+1)%len(postAngles)]
		mid := a0 + 0.5*(mgrwWrapAnglePos(a1-a0))
		// Leave entry openings near +Z (pi/2) and -Z (3*pi/2) so players can step into the lift pad.
		if math.Abs(math.Sin(mid)) > 0.86 {
			continue
		}
		p0x, p0z := math.Cos(a0)*postR, math.Sin(a0)*postR
		p1x, p1z := math.Cos(a1)*postR, math.Sin(a1)*postR
		for _, railY := range []float64{0.76, 1.04} {
			mgrwAddOrientedCylinder(b.titanium,
				[3]float64{p0x, railY, p0z},
				[3]float64{p1x, railY, p1z},
				0.026, 0.026, 10)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: singularity — Micro-Singularity Containment Chamber
// -----------------------------------------------------------------------------

func mgrwBuildSingularity(cfg mgrwNormalizedOpts, rng *mgrwRNG, b *mgrwBuckets) {
	centerY := 2.82

	// Bottom magnetic trap dish pedestal (y = 0 .. 1.48).
	mgrwAddNGonPrism(b.gunmetal, 0, 0.0, 0, 2.28, 2.12, 0.26, 8, math.Pi/8.0)
	mgrwAddLathe(b.gunmetal, 32, [][2]float64{
		{0.0, 0.26},
		{1.68, 0.26},
		{1.56, 0.52},
		{1.34, 0.78},
		{1.48, 1.06},
		{1.36, 1.12},
		{0.94, 0.84},
		{0.34, 0.76},
		{0.0, 0.76},
	})
	// Bottom dish brushed titanium rim & concentric copper superconducting coils.
	mgrwAddTorus(b.titanium, [3]float64{0, 1.09, 0}, mgrwMat3Identity(), 1.42, 0.068, 36, 12)
	mgrwAddTorus(b.copper, [3]float64{0, 0.94, 0}, mgrwMat3Identity(), 1.12, 0.052, 32, 10)
	mgrwAddTorus(b.copper, [3]float64{0, 0.82, 0}, mgrwMat3Identity(), 0.74, 0.042, 28, 10)
	// Bottom focal emitter spire pointing toward singularity.
	mgrwAddCylinder(b.titanium, 0, 0.76, 0, 0.28, 0.08, 0.64, 18)
	if cfg.active {
		mgrwAddSphere(b.emissive, 0, 1.44, 0, 0.085, 14, 10)
	}

	// Top inverted magnetic trap dish pedestal (y = 4.16 .. 5.60).
	mgrwAddLathe(b.gunmetal, 32, [][2]float64{
		{0.0, 5.60},
		{1.58, 5.54},
		{1.66, 5.26},
		{1.34, 4.92},
		{1.48, 4.56},
		{1.36, 4.50},
		{0.94, 4.78},
		{0.34, 4.86},
		{0.0, 4.86},
	})
	mgrwAddTorus(b.titanium, [3]float64{0, 4.53, 0}, mgrwMat3Identity(), 1.42, 0.068, 36, 12)
	mgrwAddTorus(b.copper, [3]float64{0, 4.68, 0}, mgrwMat3Identity(), 1.12, 0.052, 32, 10)
	mgrwAddTorus(b.copper, [3]float64{0, 4.80, 0}, mgrwMat3Identity(), 0.74, 0.042, 28, 10)
	// Top focal emitter spire pointing downward toward singularity.
	mgrwAddCylinder(b.titanium, 0, 4.22, 0, 0.08, 0.28, 0.64, 18)
	if cfg.active {
		mgrwAddSphere(b.emissive, 0, 4.18, 0, 0.085, 14, 10)
	}

	// Micro-singularity obsidian sphere & inclined glowing accretion halo ring.
	singR := 0.48
	mgrwAddSphere(b.obsidian, 0, centerY, 0, singR, 30, 20)
	haloTilt := mgrwMat3Mul(mgrwRotY(0.35+(rng.float64()-0.5)*0.25), mgrwRotX(0.30))
	if cfg.active {
		// Inner hot photon ring + wider accretion halo ring.
		mgrwAddTorus(b.emissive, [3]float64{0, centerY, 0}, haloTilt, singR+0.24, 0.036, 40, 12)
		mgrwAddTorus(b.emissive, [3]float64{0, centerY, 0}, haloTilt, singR+0.48, 0.022, 40, 10)
		// Translucent flattened accretion disk / gravitational lensing halo.
		mgrwAddFlatRingDisk(b.beam, [3]float64{0, centerY, 0}, haloTilt, singR+0.14, singR+0.86, 40)
		// Polar relativistic magnetic-trap energy jets.
		mgrwAddOpenCylinder(b.beam, 0, 1.44, 0, 0.06, 0.18, centerY-singR-1.44, 16)
		mgrwAddOpenCylinder(b.beam, 0, centerY+singR, 0, 0.18, 0.06, 4.18-(centerY+singR), 16)
	}

	// Orbiting debris / magnetic stabilizer fins arranged in inclined orbital bands.
	finCount := cfg.rings * 3
	for i := 0; i < finCount; i++ {
		band := i % 2
		ang := float64(i)*2.0*math.Pi/float64(finCount) + float64(band)*0.28
		orbitR := 1.24 + float64(band)*0.28 + (rng.float64()-0.5)*0.10
		elev := math.Sin(ang*2.0+float64(band)*1.1)*0.42 + (rng.float64()-0.5)*0.14
		fx := math.Cos(ang) * orbitR
		fy := centerY + elev
		fz := math.Sin(ang) * orbitR

		finRot := mgrwMat3Mul(mgrwRotY(-ang), mgrwRotZ(0.28+float64(band)*0.22))
		// Angular brushed titanium stabilizer fin.
		mgrwAddOrientedBox(b.titanium, [3]float64{fx, fy, fz}, finRot, 0.10, 0.34, 0.22)
		// Dark obsidian core wedge & copper dipole bar.
		offIn := mgrwMat3Vec(finRot, [3]float64{-0.06, 0, 0})
		mgrwAddOrientedBox(b.obsidian, [3]float64{fx + offIn[0], fy + offIn[1], fz + offIn[2]}, finRot, 0.06, 0.22, 0.14)
		offOut := mgrwMat3Vec(finRot, [3]float64{0.07, 0, 0})
		mgrwAddOrientedBox(b.copper, [3]float64{fx + offOut[0], fy + offOut[1], fz + offOut[2]}, finRot, 0.04, 0.26, 0.08)
		if cfg.active {
			offTip := mgrwMat3Vec(finRot, [3]float64{-0.10, 0, 0})
			mgrwAddOrientedBox(b.emissive, [3]float64{fx + offTip[0], fy + offTip[1], fz + offTip[2]}, finRot, 0.025, 0.28, 0.04)
		}
	}

	// Outer containment arches tying top & bottom pedestals + perimeter warning bollards.
	for i := 0; i < cfg.pylons; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(cfg.pylons)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rot := mgrwRotY(-ang)

		// Curved 3-segment containment arch.
		a0 := [3]float64{ca * 1.96, 0.24, sa * 1.96}
		a1 := [3]float64{ca * 2.24, 1.65, sa * 2.24}
		a2 := [3]float64{ca * 2.24, 3.95, sa * 2.24}
		a3 := [3]float64{ca * 1.56, 5.26, sa * 1.56}
		mgrwAddTaperedStrut(b.gunmetal, a0, a1, 0.20, 0.17, 0.26, 0.22)
		mgrwAddTaperedStrut(b.gunmetal, a1, a2, 0.17, 0.17, 0.22, 0.22)
		mgrwAddTaperedStrut(b.gunmetal, a2, a3, 0.17, 0.15, 0.22, 0.18)

		// Copper power conduit running along the outer arch flank.
		mgrwAddOrientedCylinder(b.copper,
			[3]float64{ca * 2.08, 0.30, sa * 2.08},
			[3]float64{ca * 2.34, 1.65, sa * 2.34},
			0.042, 0.042, 10)
		mgrwAddOrientedCylinder(b.copper,
			[3]float64{ca * 2.34, 1.65, sa * 2.34},
			[3]float64{ca * 2.34, 3.95, sa * 2.34},
			0.042, 0.042, 10)
		mgrwAddOrientedCylinder(b.copper,
			[3]float64{ca * 2.34, 3.95, sa * 2.34},
			[3]float64{ca * 1.68, 5.20, sa * 1.68},
			0.042, 0.042, 10)

		// Perimeter warning bollard midway between arches.
		bAng := ang + math.Pi/float64(cfg.pylons)
		bca, bsa := math.Cos(bAng), math.Sin(bAng)
		bRot := mgrwRotY(-bAng)
		br := 2.24
		mgrwAddOrientedBox(b.gunmetal, [3]float64{bca * br, 0.10, bsa * br}, bRot, 0.28, 0.20, 0.28)
		mgrwAddCylinder(b.gunmetal, bca*br, 0.20, bsa*br, 0.095, 0.082, 0.52, 12)
		mgrwAddCylinder(b.hazard, bca*br, 0.72, bsa*br, 0.086, 0.086, 0.14, 12)
		if cfg.active {
			mgrwAddCylinder(b.emissive, bca*br, 0.86, bsa*br, 0.072, 0.056, 0.10, 12)
		} else {
			mgrwAddCylinder(b.obsidian, bca*br, 0.86, bsa*br, 0.072, 0.056, 0.10, 12)
		}
		_ = rot
	}
}

// -----------------------------------------------------------------------------
// Parametric 3D geometry primitives
// -----------------------------------------------------------------------------

func mgrwAddOrientedBox(m *mgrwSubmesh, center [3]float64, rot mgrwMat3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	local := [8][3]float64{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	var pts [8][3]float64
	for i, p := range local {
		rp := mgrwMat3Vec(rot, p)
		pts[i] = [3]float64{center[0] + rp[0], center[1] + rp[1], center[2] + rp[2]}
	}
	faces := [][4]int{
		{0, 3, 2, 1}, // -Z
		{4, 5, 6, 7}, // +Z
		{0, 1, 5, 4}, // -Y
		{3, 7, 6, 2}, // +Y
		{0, 4, 7, 3}, // -X
		{1, 2, 6, 5}, // +X
	}
	uScales := []float64{sx, sx, sx, sx, sz, sz}
	vScales := []float64{sy, sy, sz, sz, sy, sy}
	for fi, f := range faces {
		m.addFlatQuad(pts[f[0]], pts[f[1]], pts[f[2]], pts[f[3]], uScales[fi], vScales[fi])
	}
}

func mgrwAddTaperedStrut(m *mgrwSubmesh, p0, p1 [3]float64, w0, w1, d0, d1 float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	rx, ry, rz := mgrwNormalize3(mgrwCross3(refX, refY, refZ, ux, uy, uz))
	fx, fy, fz := mgrwNormalize3(mgrwCross3(ux, uy, uz, rx, ry, rz))

	corner := func(base [3]float64, hw, hd, sx, sz float64) [3]float64 {
		return [3]float64{
			base[0] + rx*hw*sx + fx*hd*sz,
			base[1] + ry*hw*sx + fy*hd*sz,
			base[2] + rz*hw*sx + fz*hd*sz,
		}
	}
	hw0, hd0 := w0*0.5, d0*0.5
	hw1, hd1 := w1*0.5, d1*0.5

	b0 := corner(p0, hw0, hd0, -1, -1)
	b1 := corner(p0, hw0, hd0, +1, -1)
	b2 := corner(p0, hw0, hd0, +1, +1)
	b3 := corner(p0, hw0, hd0, -1, +1)

	t0 := corner(p1, hw1, hd1, -1, -1)
	t1 := corner(p1, hw1, hd1, +1, -1)
	t2 := corner(p1, hw1, hd1, +1, +1)
	t3 := corner(p1, hw1, hd1, -1, +1)

	m.addFlatQuad(b0, b1, t1, t0, w0, length)
	m.addFlatQuad(b1, b2, t2, t1, d0, length)
	m.addFlatQuad(b2, b3, t3, t2, w0, length)
	m.addFlatQuad(b3, b0, t0, t3, d0, length)
	m.addFlatQuad(b3, b2, b1, b0, w0, d0)
	m.addFlatQuad(t0, t1, t2, t3, w1, d1)
}

func mgrwAddNGonPrism(m *mgrwSubmesh, cx, y0, cz, rBot, rTop, height float64, sides int, phase float64) {
	if sides < 3 || height <= 0 {
		return
	}
	y1 := y0 + height
	for i := 0; i < sides; i++ {
		a0 := phase + float64(i)*2.0*math.Pi/float64(sides)
		a1 := phase + float64(i+1)*2.0*math.Pi/float64(sides)
		p0 := [3]float64{cx + math.Cos(a0)*rBot, y0, cz + math.Sin(a0)*rBot}
		p1 := [3]float64{cx + math.Cos(a1)*rBot, y0, cz + math.Sin(a1)*rBot}
		p2 := [3]float64{cx + math.Cos(a1)*rTop, y1, cz + math.Sin(a1)*rTop}
		p3 := [3]float64{cx + math.Cos(a0)*rTop, y1, cz + math.Sin(a0)*rTop}
		// Outward facing side quad (CCW from outside).
		m.addFlatQuad(p1, p0, p3, p2, 1.0, height)
	}
	// Bottom cap.
	cBot := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	for i := 0; i < sides; i++ {
		a0 := phase + float64(i)*2.0*math.Pi/float64(sides)
		a1 := phase + float64(i+1)*2.0*math.Pi/float64(sides)
		v0 := m.addVertex(cx+math.Cos(a0)*rBot, y0, cz+math.Sin(a0)*rBot, 0, -1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		v1 := m.addVertex(cx+math.Cos(a1)*rBot, y0, cz+math.Sin(a1)*rBot, 0, -1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		m.addTri(cBot, v0, v1)
	}
	// Top cap.
	cTop := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	for i := 0; i < sides; i++ {
		a0 := phase + float64(i)*2.0*math.Pi/float64(sides)
		a1 := phase + float64(i+1)*2.0*math.Pi/float64(sides)
		v0 := m.addVertex(cx+math.Cos(a0)*rTop, y1, cz+math.Sin(a0)*rTop, 0, 1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		v1 := m.addVertex(cx+math.Cos(a1)*rTop, y1, cz+math.Sin(a1)*rTop, 0, 1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		m.addTri(cTop, v1, v0)
	}
}

func mgrwAddCylinder(m *mgrwSubmesh, cx, y0, cz, rBot, rTop, height float64, segs int) {
	mgrwAddCylinderCap(m, cx, y0, cz, rBot, rTop, height, segs, true)
}

func mgrwAddOpenCylinder(m *mgrwSubmesh, cx, y0, cz, rBot, rTop, height float64, segs int) {
	mgrwAddCylinderCap(m, cx, y0, cz, rBot, rTop, height, segs, false)
}

func mgrwAddCylinderCap(m *mgrwSubmesh, cx, y0, cz, rBot, rTop, height float64, segs int, capped bool) {
	if segs < 3 || height <= 0 {
		return
	}
	y1 := y0 + height
	slopeY := (rBot - rTop) / height
	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mgrwNormalize3(ca, slopeY, sa)
		m.addVertex(cx+ca*rBot, y0, cz+sa*rBot, nx, ny, nz, u, 0)
		m.addVertex(cx+ca*rTop, y1, cz+sa*rTop, nx, ny, nz, u, height)
	}
	for i := 0; i < segs; i++ {
		b0 := baseIdx + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		m.addTri(b0, t0, t1)
		m.addTri(b0, t1, b1)
	}
	if !capped {
		return
	}
	if rBot > 1e-6 {
		cBot := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ringBot := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+ca*rBot, y0, cz+sa*rBot, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cBot, ringBot+uint32(i), ringBot+uint32(i+1))
		}
	}
	if rTop > 1e-6 {
		cTop := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ringTop := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+ca*rTop, y1, cz+sa*rTop, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cTop, ringTop+uint32(i+1), ringTop+uint32(i))
		}
	}
}

func mgrwAddOrientedCylinder(m *mgrwSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || segs < 3 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	rx, ry, rz := mgrwNormalize3(mgrwCross3(refX, refY, refZ, ux, uy, uz))
	fx, fy, fz := mgrwNormalize3(mgrwCross3(ux, uy, uz, rx, ry, rz))

	slope := (r0 - r1) / length
	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radX := rx*ca + fx*sa
		radY := ry*ca + fy*sa
		radZ := rz*ca + fz*sa
		nx, ny, nz := mgrwNormalize3(radX+ux*slope, radY+uy*slope, radZ+uz*slope)
		m.addVertex(p0[0]+radX*r0, p0[1]+radY*r0, p0[2]+radZ*r0, nx, ny, nz, u, 0)
		m.addVertex(p1[0]+radX*r1, p1[1]+radY*r1, p1[2]+radZ*r1, nx, ny, nz, u, length)
	}
	for i := 0; i < segs; i++ {
		b0 := baseIdx + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		m.addTri(b0, b1, t1)
		m.addTri(b0, t1, t0)
	}

	// End caps.
	if r0 > 1e-6 {
		c0 := m.addVertex(p0[0], p0[1], p0[2], -ux, -uy, -uz, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radX, radY, radZ := rx*ca+fx*sa, ry*ca+fy*sa, rz*ca+fz*sa
			m.addVertex(p0[0]+radX*r0, p0[1]+radY*r0, p0[2]+radZ*r0, -ux, -uy, -uz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c0, ring+uint32(i+1), ring+uint32(i))
		}
	}
	if r1 > 1e-6 {
		c1 := m.addVertex(p1[0], p1[1], p1[2], ux, uy, uz, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radX, radY, radZ := rx*ca+fx*sa, ry*ca+fy*sa, rz*ca+fz*sa
			m.addVertex(p1[0]+radX*r1, p1[1]+radY*r1, p1[2]+radZ*r1, ux, uy, uz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c1, ring+uint32(i), ring+uint32(i+1))
		}
	}
}

func mgrwAddTorus(m *mgrwSubmesh, center [3]float64, rot mgrwMat3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 3 || minSegs < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	baseIdx := uint32(len(m.positions))
	stride := minSegs + 1
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)

			rr := majorR + minorR*cp
			lp := [3]float64{rr * ct, minorR * sp, rr * st}
			ln := [3]float64{cp * ct, sp, cp * st}

			wp := mgrwMat3Vec(rot, lp)
			wn := mgrwMat3Vec(rot, ln)
			m.addVertex(
				center[0]+wp[0], center[1]+wp[1], center[2]+wp[2],
				wn[0], wn[1], wn[2],
				u*4.0, v,
			)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := baseIdx + uint32(i*stride+j)
			b := baseIdx + uint32((i+1)*stride+j)
			c := baseIdx + uint32((i+1)*stride+j+1)
			d := baseIdx + uint32(i*stride+j+1)
			m.addTri(a, d, c)
			m.addTri(a, c, b)
		}
	}
}

func mgrwAddFlatRingDisk(m *mgrwSubmesh, center [3]float64, rot mgrwMat3, innerR, outerR float64, segs int) {
	if segs < 3 || outerR <= innerR {
		return
	}
	wn := mgrwMat3Vec(rot, [3]float64{0, 1, 0})
	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		pIn := mgrwMat3Vec(rot, [3]float64{ca * innerR, 0, sa * innerR})
		pOut := mgrwMat3Vec(rot, [3]float64{ca * outerR, 0, sa * outerR})
		m.addVertex(center[0]+pIn[0], center[1]+pIn[1], center[2]+pIn[2], wn[0], wn[1], wn[2], u, 0)
		m.addVertex(center[0]+pOut[0], center[1]+pOut[1], center[2]+pOut[2], wn[0], wn[1], wn[2], u, 1)
	}
	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		m.addTri(a, c, d)
		m.addTri(a, d, b)
	}
}

func mgrwAddSphere(m *mgrwSubmesh, cx, cy, cz, r float64, slices, stacks int) {
	if slices < 3 || stacks < 2 || r <= 0 {
		return
	}
	baseIdx := uint32(len(m.positions))
	stride := slices + 1
	for j := 0; j <= stacks; j++ {
		v := float64(j) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= slices; i++ {
			u := float64(i) / float64(slices)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			m.addVertex(cx+nx*r, cy+ny*r, cz+nz*r, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			a := baseIdx + uint32(j*stride+i)
			b := baseIdx + uint32((j+1)*stride+i)
			c := baseIdx + uint32((j+1)*stride+i+1)
			d := baseIdx + uint32(j*stride+i+1)
			if j > 0 {
				m.addTri(a, d, b)
			}
			if j < stacks-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

// mgrwAddLathe revolves a 2D (radius, y) profile around the Y axis.
func mgrwAddLathe(m *mgrwSubmesh, segs int, profile [][2]float64) {
	if segs < 3 || len(profile) < 2 {
		return
	}
	n := len(profile)
	profNormals := make([][2]float64, n)
	for k := 0; k < n; k++ {
		var dr, dy float64
		if k == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if k == n-1 {
			dr = profile[n-1][0] - profile[n-2][0]
			dy = profile[n-1][1] - profile[n-2][1]
		} else {
			dr = profile[k+1][0] - profile[k-1][0]
			dy = profile[k+1][1] - profile[k-1][1]
		}
		nr, ny := dy, -dr
		l := math.Hypot(nr, ny)
		if l < 1e-8 {
			nr, ny = 1, 0
		} else {
			nr /= l
			ny /= l
		}
		profNormals[k] = [2]float64{nr, ny}
	}

	baseIdx := uint32(len(m.positions))
	stride := segs + 1
	for k := 0; k < n; k++ {
		r, y := profile[k][0], profile[k][1]
		nr, ny := profNormals[k][0], profNormals[k][1]
		v := float64(k) / float64(n-1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(ca*r, y, sa*r, ca*nr, ny, sa*nr, u*2.0, v)
		}
	}
	for k := 0; k < n-1; k++ {
		for i := 0; i < segs; i++ {
			a := baseIdx + uint32(k*stride+i)
			b := baseIdx + uint32(k*stride+i+1)
			c := baseIdx + uint32((k+1)*stride+i+1)
			d := baseIdx + uint32((k+1)*stride+i)
			m.addTri(a, d, c)
			m.addTri(a, c, b)
		}
	}
}

// -----------------------------------------------------------------------------
// Math, PRNG, color & file helpers
// -----------------------------------------------------------------------------

type mgrwMat3 [9]float64

func mgrwMat3Identity() mgrwMat3 {
	return mgrwMat3{1, 0, 0, 0, 1, 0, 0, 0, 1}
}

func mgrwRotX(a float64) mgrwMat3 {
	c, s := math.Cos(a), math.Sin(a)
	return mgrwMat3{1, 0, 0, 0, c, -s, 0, s, c}
}

func mgrwRotY(a float64) mgrwMat3 {
	c, s := math.Cos(a), math.Sin(a)
	return mgrwMat3{c, 0, s, 0, 1, 0, -s, 0, c}
}

func mgrwRotZ(a float64) mgrwMat3 {
	c, s := math.Cos(a), math.Sin(a)
	return mgrwMat3{c, -s, 0, s, c, 0, 0, 0, 1}
}

func mgrwMat3Mul(a, b mgrwMat3) mgrwMat3 {
	var out mgrwMat3
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			out[r*3+c] = a[r*3+0]*b[0*3+c] + a[r*3+1]*b[1*3+c] + a[r*3+2]*b[2*3+c]
		}
	}
	return out
}

func mgrwMat3Vec(m mgrwMat3, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2],
		m[3]*v[0] + m[4]*v[1] + m[5]*v[2],
		m[6]*v[0] + m[7]*v[1] + m[8]*v[2],
	}
}

func mgrwCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mgrwNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || !mgrwIsFinite(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mgrwTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	nx, ny, nz := mgrwCross3(ux, uy, uz, vx, vy, vz)
	return mgrwNormalize3(nx, ny, nz)
}

func mgrwWrapAnglePos(a float64) float64 {
	for a < 0 {
		a += 2.0 * math.Pi
	}
	for a >= 2.0*math.Pi {
		a -= 2.0 * math.Pi
	}
	return a
}

func mgrwIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgrwRound4(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

func mgrwCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgrwRound4(v[0]), mgrwRound4(v[1]), mgrwRound4(v[2])}
}

type mgrwRNG struct {
	state uint64
}

func mgrwNewRNG(seed int64) *mgrwRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mgrwRNG{state: s}
}

func (r *mgrwRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgrwRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mgrwSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mgrwParseHexLinear(hex string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected 6-digit hex color, got %q", hex)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", hex, err)
	}
	r := mgrwSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mgrwSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mgrwSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, nil
}

func mgrwMustHexLinear(hex string) [3]float64 {
	rgb, err := mgrwParseHexLinear(hex)
	if err != nil {
		return [3]float64{0.5, 0.5, 0.5}
	}
	return rgb
}

func mgrwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgravitywell-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
