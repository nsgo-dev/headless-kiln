package meshcr

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcrtbDefaultStyle = "sleeper"
	mcrtbDefaultTiers = 2
	mcrtbDefaultSeed  = int64(1)
)

// CryotubeCommand builds the sleeper-tube and specimen-tube styles of kiln gen mesh stasis, the models kiln gen mesh cryotube made before it was merged into stasis.
var CryotubeCommand = &clikit.Command{
	Name:   "meshstasis",
	Define: mcrtbDefine,
}

type mcrtbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Tiers  int
	Open   bool
	Glow   bool
	Seed   int64
}

type mcrtbReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Tiers       int        `json:"tiers"`
	Open        bool       `json:"open"`
	Glow        bool       `json:"glow"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mcrtbResult struct {
	clikit.Result
	mcrtbReport
}

func mcrtbDefaultOptions() mcrtbOptions {
	return mcrtbOptions{
		Style:  mcrtbDefaultStyle,
		Width:  0,
		Depth:  0,
		Height: 0,
		Tiers:  mcrtbDefaultTiers,
		Open:   false,
		Glow:   true,
		Seed:   mcrtbDefaultSeed,
	}
}

func mcrtbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mcrtbDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    bool
		glow    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "cryotube `style`: sleeper or specimen")
	fs.Float64Var(&width, "width", defaults.Width, "optional overall width along X in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "optional overall depth along Z in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", defaults.Height, "optional overall height along Y in `metres` (0 uses style default)")
	clikit.OpenSwitchVar(fs, &open, "open", defaults.Open, "open `fraction`, 0 or 1: open canopy lid, extend a cryo-drawer, or raise the specimen flange")
	fs.BoolVar(&glow, "lit", defaults.Glow, "enable emissive ice-blue displays, status LEDs, and bioluminescent core glow")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle valve and berth detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh stasis takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh stasis needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "sleeper", "specimen":
		default:
			return clikit.Usagef("-style must be sleeper or specimen, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := mcrtbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Tiers:  defaults.Tiers,
			Open:   open,
			Glow:   glow,
			Seed:   seed,
		}

		rep, err := mcrtbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrtbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshstasis"},
			mcrtbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.3gx%.3gx%.3gm, open=%v, glow=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Glow,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Material buckets & scene assembly ---

type mcrtbMaterials struct {
	composite *mcrtbSubmesh
	frame     *mcrtbSubmesh
	steel     *mcrtbSubmesh
	glass     *mcrtbSubmesh
	rubber    *mcrtbSubmesh
	pad       *mcrtbSubmesh
	tank      *mcrtbSubmesh
	display   *mcrtbSubmesh
	led       *mcrtbSubmesh
}

func mcrtbNewMaterials() *mcrtbMaterials {
	return &mcrtbMaterials{
		composite: &mcrtbSubmesh{},
		frame:     &mcrtbSubmesh{},
		steel:     &mcrtbSubmesh{},
		glass:     &mcrtbSubmesh{},
		rubber:    &mcrtbSubmesh{},
		pad:       &mcrtbSubmesh{},
		tank:      &mcrtbSubmesh{},
		display:   &mcrtbSubmesh{},
		led:       &mcrtbSubmesh{},
	}
}

func mcrtbBuild(opts mcrtbOptions) (*scenemodel.Built, mcrtbReport, error) {
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 0 ||
		math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < 0 ||
		math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 {
		return nil, mcrtbReport{}, errors.New("gen mesh stasis: dimensions must be finite and >= 0")
	}
	if opts.Tiers < 1 || opts.Tiers > 3 {
		return nil, mcrtbReport{}, fmt.Errorf("gen mesh stasis: tiers must be in [1, 3], got %d", opts.Tiers)
	}

	rng := mcrtbNewRNG(opts.Seed)
	mats := mcrtbNewMaterials()

	switch opts.Style {
	case "sleeper":
		mcrtbBuildSleeper(mats, opts, rng)
	case "rack":
		mcrtbBuildRack(mats, opts, rng)
	case "specimen":
		mcrtbBuildSpecimen(mats, opts, rng)
	default:
		return nil, mcrtbReport{}, fmt.Errorf("gen mesh stasis: unknown style %q", opts.Style)
	}

	displayEmissive := math3d.Vec3{}
	ledEmissive := math3d.Vec3{}
	if opts.Glow {
		displayEmissive = math3d.Vec3{X: 0.25, Y: 1.35, Z: 2.15}
		ledEmissive = math3d.Vec3{X: 0.20, Y: 1.65, Z: 0.85}
	}

	type mcrtbMatEntry struct {
		sub *mcrtbSubmesh
		mat scenemodel.Material
	}
	entries := []mcrtbMatEntry{
		{
			sub: mats.composite,
			mat: scenemodel.Material{
				Name:      "cryotube_composite",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.89, Z: 0.92, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.12,
			},
		},
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "cryotube_frame",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.21, Z: 0.26, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.78,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "cryotube_steel",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.80, Z: 0.84, W: 1.0},
				Roughness: 0.24,
				Metallic:  0.92,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:        "cryotube_glass",
				BaseColor:   math3d.Vec4{X: 0.66, Y: 0.88, Z: 0.98, W: 0.42},
				Roughness:   0.24,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "cryotube_rubber",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.12, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.pad,
			mat: scenemodel.Material{
				Name:      "cryotube_pad",
				BaseColor: math3d.Vec4{X: 0.20, Y: 0.27, Z: 0.35, W: 1.0},
				Roughness: 0.68,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.tank,
			mat: scenemodel.Material{
				Name:      "cryotube_tank",
				BaseColor: math3d.Vec4{X: 0.58, Y: 0.70, Z: 0.78, W: 1.0},
				Roughness: 0.30,
				Metallic:  0.72,
			},
		},
		{
			sub: mats.display,
			mat: scenemodel.Material{
				Name:      "cryotube_display",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.82, Z: 1.0, W: 1.0},
				Emissive:  displayEmissive,
				Roughness: 0.16,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.led,
			mat: scenemodel.Material{
				Name:      "cryotube_led",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.92, Z: 0.56, W: 1.0},
				Emissive:  ledEmissive,
				Roughness: 0.14,
				Metallic:  0.05,
			},
		},
	}

	// Measure natural bounds so optional -width/-depth/-height overrides scale cleanly.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, e := range entries {
		for _, v := range e.sub.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}

	sx, sy, sz := 1.0, 1.0, 1.0
	if natW := rawMax[0] - rawMin[0]; opts.Width > 0 && natW > 1e-6 {
		sx = opts.Width / natW
	}
	if natH := rawMax[1] - rawMin[1]; opts.Height > 0 && natH > 1e-6 {
		sy = opts.Height / natH
	}
	if natD := rawMax[2] - rawMin[2]; opts.Depth > 0 && natD > 1e-6 {
		sz = opts.Depth / natD
	}

	// Apply per-axis scale with inverse-transpose normal re-normalization, then ground onto Y=0.
	minY := math.Inf(1)
	scaled := sx != 1.0 || sy != 1.0 || sz != 1.0
	for _, e := range entries {
		for i := range e.sub.positions {
			v := e.sub.positions[i]
			if scaled {
				v.X = float32(float64(v.X) * sx)
				v.Y = float32(float64(v.Y) * sy)
				v.Z = float32(float64(v.Z) * sz)
				e.sub.positions[i] = v

				n := e.sub.normals[i]
				nv := mcrtbUnit(mcrtbVec3{float64(n.X) / sx, float64(n.Y) / sy, float64(n.Z) / sz})
				e.sub.normals[i] = math3d.Vec3{X: float32(nv.x), Y: float32(nv.y), Z: float32(nv.z)}
			}
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		shift := float32(-minY)
		for _, e := range entries {
			for i := range e.sub.positions {
				e.sub.positions[i].Y += shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	hasEmissive := false
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		if e.mat.Emissive.X > 0 || e.mat.Emissive.Y > 0 || e.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "cryotube_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mcrtbReport{}, fmt.Errorf("gen mesh stasis: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	cleanMin := mcrtbCleanVec3(bMin)
	cleanMax := mcrtbCleanVec3(bMax)
	rep := mcrtbReport{
		Style:       opts.Style,
		Width:       mcrtbRound6(cleanMax[0] - cleanMin[0]),
		Depth:       mcrtbRound6(cleanMax[2] - cleanMin[2]),
		Height:      mcrtbRound6(cleanMax[1] - cleanMin[1]),
		Tiers:       opts.Tiers,
		Open:        opts.Open,
		Glow:        opts.Glow,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   cleanMin,
		BoundsMax:   cleanMax,
	}
	return built, rep, nil
}

func mcrtbWriteGLB(outPath string, opts mcrtbOptions) (mcrtbReport, error) {
	built, rep, err := mcrtbBuild(opts)
	if err != nil {
		return mcrtbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrtbReport{}, fmt.Errorf("gen mesh stasis: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcrtbReport{}, fmt.Errorf("gen mesh stasis: mkdir: %w", err)
	}
	if err := mcrtbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcrtbReport{}, fmt.Errorf("gen mesh stasis: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcrtbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshstasis-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}

// --- Style 1: Deep-space starship horizontal/angled cryosleep tube ("sleeper") ---

func mcrtbBuildSleeper(mats *mcrtbMaterials, opts mcrtbOptions, rng *mcrtbRNG) {
	// Heavy beveled floor plinth and shock-absorber stabilizer outriggers.
	mcrtbAddBeveledBox(mats.frame, mcrtbVec3{0, 0.16, -0.04}, mcrtbVec3{1.06, 0.24, 2.18}, 0.035)
	mcrtbAddBeveledBox(mats.composite, mcrtbVec3{0, 0.34, -0.04}, mcrtbVec3{1.12, 0.16, 2.24}, 0.03)

	// Four corner stabilizer feet with rubber pads and steel hydraulic struts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-0.88, 0.80} {
			footX := sx * 0.62
			mcrtbAddBeveledBox(mats.rubber, mcrtbVec3{footX, 0.025, sz}, mcrtbVec3{0.18, 0.05, 0.24}, 0.01)
			mcrtbAddBeveledBox(mats.frame, mcrtbVec3{footX, 0.085, sz}, mcrtbVec3{0.15, 0.08, 0.20}, 0.015)
			mcrtbAddCylinder(mats.steel, mcrtbVec3{footX, 0.12, sz}, mcrtbVec3{sx * 0.50, 0.32, sz}, 0.028, 0.028, 12, true, true)
		}
	}

	// Recessed under-chassis umbilical coolant pipes.
	for _, sx := range []float64{-0.18, 0.18} {
		mcrtbAddCylinder(mats.steel, mcrtbVec3{sx, 0.06, -1.16}, mcrtbVec3{sx, 0.06, 1.06}, 0.022, 0.022, 10, true, true)
	}

	// Lower skirt frost vents (louvered cryogenic exhaust grilles on both flanks).
	for _, sx := range []float64{-1, 1} {
		ventX := sx * 0.545
		for _, vz := range []float64{-0.42, 0.26} {
			mcrtbAddBox(mats.frame, mcrtbVec3{ventX, 0.20, vz}, mcrtbVec3{0.04, 0.14, 0.44})
			// Subtle frosted core behind louvers.
			mcrtbAddBox(mats.glass, mcrtbVec3{ventX + sx*0.008, 0.20, vz}, mcrtbVec3{0.012, 0.11, 0.40})
			// Angled steel louver slats.
			for k := 0; k < 5; k++ {
				ly := 0.155 + float64(k)*0.022
				u := mcrtbVec3{sx, 0, 0}
				v := mcrtbUnit(mcrtbVec3{-sx * 0.35, 0.94, 0})
				w := mcrtbVec3{0, 0, 1}
				mcrtbAddOrientedBox(mats.steel, mcrtbVec3{ventX + sx*0.018, ly, vz}, u, v, w, mcrtbVec3{0.012, 0.016, 0.38})
			}
		}
	}

	// Main stasis hull cradle with ergonomic 5-degree head-up tilt (head at -Z, foot at +Z).
	tilt := 5.0 * math.Pi / 180.0
	cradlePivot := mcrtbVec3{0, 0.56, 0.0}
	toCradle := func(p mcrtbVec3) mcrtbVec3 {
		rel := mcrtbSub(p, cradlePivot)
		rot := mcrtbRotX(rel, -tilt) // raises -Z (head) and slightly lowers +Z (foot)
		return mcrtbAdd(cradlePivot, rot)
	}
	cradleU := mcrtbVec3{1, 0, 0}
	cradleV := mcrtbRotX(mcrtbVec3{0, 1, 0}, -tilt)
	cradleW := mcrtbRotX(mcrtbVec3{0, 0, 1}, -tilt)

	// Lower composite tub & structural dark-titanium side bolsters.
	mcrtbAddOrientedBox(mats.composite, toCradle(mcrtbVec3{0, 0.52, -0.05}), cradleU, cradleV, cradleW, mcrtbVec3{1.02, 0.24, 2.16})
	for _, sx := range []float64{-1, 1} {
		// Raised sculpted composite side walls framing the interior cryo-bed.
		mcrtbAddOrientedBox(mats.composite, toCradle(mcrtbVec3{sx * 0.46, 0.68, -0.05}), cradleU, cradleV, cradleW, mcrtbVec3{0.12, 0.14, 2.08})
		// Dark rubber vacuum gasket rim along top of side walls.
		mcrtbAddOrientedBox(mats.rubber, toCradle(mcrtbVec3{sx * 0.44, 0.76, -0.05}), cradleU, cradleV, cradleW, mcrtbVec3{0.06, 0.03, 1.98})
		// Inner recessed ice-blue cryo-illumination rail.
		mcrtbAddOrientedBox(mats.display, toCradle(mcrtbVec3{sx * 0.385, 0.69, -0.05}), cradleU, cradleV, cradleW, mcrtbVec3{0.018, 0.022, 1.76})
	}

	// Head bulkhead shroud (-Z) and foot bulkhead collar (+Z).
	mcrtbAddOrientedBox(mats.composite, toCradle(mcrtbVec3{0, 0.76, -1.08}), cradleU, cradleV, cradleW, mcrtbVec3{1.04, 0.34, 0.16})
	mcrtbAddOrientedBox(mats.frame, toCradle(mcrtbVec3{0, 0.78, -1.16}), cradleU, cradleV, cradleW, mcrtbVec3{0.88, 0.28, 0.08})
	mcrtbAddOrientedBox(mats.rubber, toCradle(mcrtbVec3{0, 0.76, -0.99}), cradleU, cradleV, cradleW, mcrtbVec3{0.86, 0.04, 0.05})
	mcrtbAddOrientedBox(mats.composite, toCradle(mcrtbVec3{0, 0.70, 0.98}), cradleU, cradleV, cradleW, mcrtbVec3{1.02, 0.22, 0.14})
	mcrtbAddOrientedBox(mats.rubber, toCradle(mcrtbVec3{0, 0.76, 0.90}), cradleU, cradleV, cradleW, mcrtbVec3{0.86, 0.04, 0.05})

	// Head-end rear heat-exchanger radiator grille with vertical steel cooling fins.
	for i := -5; i <= 5; i++ {
		fx := float64(i) * 0.068
		mcrtbAddOrientedBox(mats.steel, toCradle(mcrtbVec3{fx, 0.76, -1.21}), cradleU, cradleV, cradleW, mcrtbVec3{0.012, 0.22, 0.05})
	}
	mcrtbAddCylinder(mats.frame, toCradle(mcrtbVec3{0, 0.62, -1.15}), toCradle(mcrtbVec3{0, 0.62, -1.27}), 0.11, 0.10, 16, true, true)
	mcrtbAddCylinder(mats.steel, toCradle(mcrtbVec3{0, 0.62, -1.24}), toCradle(mcrtbVec3{0, 0.62, -1.28}), 0.085, 0.085, 16, true, true)

	// Padded interior cryo-bed: segmented ergonomic stasis cushions + headrest bolster + restraint straps.
	for i := 0; i < 6; i++ {
		cz := -0.68 + float64(i)*0.275
		cH := 0.075
		if i == 1 || i == 2 {
			cH = 0.088 // gentle lumbar contour
		}
		mcrtbAddOrientedBox(mats.pad, toCradle(mcrtbVec3{0, 0.64 + cH*0.5, cz}), cradleU, cradleV, cradleW, mcrtbVec3{0.74, cH, 0.24})
	}
	// Contoured headrest bolster.
	mcrtbAddOrientedBox(mats.pad, toCradle(mcrtbVec3{0, 0.70, -0.88}), cradleU, cradleV, cradleW, mcrtbVec3{0.48, 0.11, 0.18})
	mcrtbAddOrientedBox(mats.frame, toCradle(mcrtbVec3{0, 0.70, -0.96}), cradleU, cradleV, cradleW, mcrtbVec3{0.52, 0.08, 0.04})

	// Twin chest/waist stasis restraint straps with steel buckle clasps.
	for _, sz := range []float64{-0.36, 0.16} {
		mcrtbAddOrientedBox(mats.rubber, toCradle(mcrtbVec3{0, 0.735, sz}), cradleU, cradleV, cradleW, mcrtbVec3{0.76, 0.018, 0.055})
		mcrtbAddOrientedBox(mats.steel, toCradle(mcrtbVec3{0, 0.746, sz}), cradleU, cradleV, cradleW, mcrtbVec3{0.11, 0.022, 0.068})
	}

	// Curved ribbed frosted glass canopy lid (hinged along left rim X = -0.45).
	hingeLocal := mcrtbVec3{-0.45, 0.77, -0.05}
	openAng := 0.0
	if opts.Open {
		openAng = 38.0 * math.Pi / 180.0
	}
	toLid := func(p mcrtbVec3) mcrtbVec3 {
		if openAng != 0 {
			rel := mcrtbSub(p, hingeLocal)
			rot := mcrtbRotZ(rel, openAng)
			p = mcrtbAdd(hingeLocal, rot)
		}
		return toCradle(p)
	}

	// Translucent barrel-vault glass shell (inner + outer surface + end rims).
	mcrtbAddMappedArchShell(mats.glass, mcrtbVec3{0, 0.77, -0.05}, 1.84, 0.44, 0.34, 0.022, 0.08, math.Pi-0.08, 20, 8, toLid)

	// Five structural curved composite & frame canopy ribs.
	for i := 0; i < 5; i++ {
		rz := -0.94 + float64(i)*0.445
		mcrtbAddMappedArchShell(mats.composite, mcrtbVec3{0, 0.77, rz}, 0.055, 0.468, 0.368, 0.032, 0.02, math.Pi-0.02, 20, 1, toLid)
		mcrtbAddMappedArchShell(mats.frame, mcrtbVec3{0, 0.77, rz}, 0.072, 0.450, 0.350, 0.014, 0.04, math.Pi-0.04, 20, 1, toLid)
	}
	// Crown spine rail along top of canopy.
	lidU := cradleU
	lidV := cradleV
	lidW := cradleW
	if openAng != 0 {
		lidU = mcrtbRotX(mcrtbRotZ(mcrtbVec3{1, 0, 0}, openAng), -tilt)
		lidV = mcrtbRotX(mcrtbRotZ(mcrtbVec3{0, 1, 0}, openAng), -tilt)
	}
	mcrtbAddOrientedBox(mats.composite, toLid(mcrtbVec3{0, 1.13, -0.05}), lidU, lidV, lidW, mcrtbVec3{0.10, 0.036, 1.88})
	mcrtbAddOrientedBox(mats.frame, toLid(mcrtbVec3{0, 1.152, -0.05}), lidU, lidV, lidW, mcrtbVec3{0.05, 0.014, 1.76})

	// Left-side hinge knuckles (-X) and right-side locking toggle clamps (+X).
	for _, hz := range []float64{-0.70, -0.05, 0.60} {
		mcrtbAddCylinder(mats.steel, toCradle(mcrtbVec3{-0.47, 0.77, hz - 0.06}), toCradle(mcrtbVec3{-0.47, 0.77, hz + 0.06}), 0.026, 0.026, 10, true, true)
		mcrtbAddOrientedBox(mats.frame, toCradle(mcrtbVec3{-0.49, 0.74, hz}), cradleU, cradleV, cradleW, mcrtbVec3{0.05, 0.06, 0.14})
		// Right-side latch housing on hull + latch striker on lid.
		mcrtbAddOrientedBox(mats.frame, toCradle(mcrtbVec3{0.51, 0.72, hz}), cradleU, cradleV, cradleW, mcrtbVec3{0.05, 0.08, 0.10})
		mcrtbAddOrientedBox(mats.steel, toLid(mcrtbVec3{0.47, 0.79, hz}), lidU, lidV, lidW, mcrtbVec3{0.04, 0.05, 0.08})
	}

	// Twin side liquid-nitrogen (LN2) pressurized tanks with saddle brackets, pipes & rotary valves.
	for _, sx := range []float64{-1, 1} {
		tx := sx * 0.61
		ty := 0.56
		tCenter := mcrtbVec3{tx, ty, -0.22}
		tProfile := []mcrtbProfPt{
			{-0.62, 0.0},
			{-0.60, 0.065},
			{-0.54, 0.105},
			{-0.48, 0.115},
			{0.48, 0.115},
			{0.54, 0.105},
			{0.60, 0.065},
			{0.62, 0.0},
		}
		mcrtbAddLathe(mats.tank, tCenter, mcrtbVec3{0, 0, 1}, tProfile, 18, 0)

		// Steel pressure collar bands & saddle brackets bolted to hull.
		for _, bz := range []float64{-0.54, 0.10} {
			mcrtbAddCylinder(mats.steel, mcrtbVec3{tx, ty, bz - 0.025}, mcrtbVec3{tx, ty, bz + 0.025}, 0.123, 0.123, 18, true, true)
			mcrtbAddBox(mats.frame, mcrtbVec3{sx * 0.52, ty - 0.05, bz}, mcrtbVec3{0.16, 0.10, 0.06})
		}

		// Head-end valve boss, rotary shutoff handwheel, and curved stainless coolant pipe into manifold.
		bossPos := mcrtbVec3{tx, ty, -0.86}
		mcrtbAddCylinder(mats.steel, mcrtbVec3{tx, ty, -0.82}, mcrtbVec3{tx, ty, -0.92}, 0.036, 0.032, 12, true, true)
		mcrtbAddValveWheel(mats.frame, mats.steel, mcrtbVec3{tx + sx*0.07, ty, -0.88}, mcrtbVec3{sx, 0, 0}, 0.055, rng.rangeF(0, math.Pi))

		pipePts := []mcrtbVec3{
			bossPos,
			{tx, ty, -1.04},
			{tx * 0.84, ty + 0.08, -1.16},
			{sx * 0.34, ty + 0.10, -1.18},
		}
		mcrtbAddTube(mats.steel, pipePts, 0.020, 10, false)

		// Foot-end pressure gauge on tank neck.
		mcrtbAddPressureGauge(mats, mcrtbVec3{tx, ty + 0.115, 0.18}, mcrtbVec3{0, 1, 0}, mcrtbVec3{sx, 0, 0}, 0.048)
	}

	// Foot-end vitals monitor console pedestal (+Z).
	consoleZ := 1.15
	mcrtbAddBeveledBox(mats.frame, mcrtbVec3{0, 0.46, consoleZ}, mcrtbVec3{0.58, 0.84, 0.24}, 0.025)
	mcrtbAddBeveledBox(mats.composite, mcrtbVec3{0, 0.56, consoleZ + 0.04}, mcrtbVec3{0.54, 0.56, 0.20}, 0.025)

	// Angled monitor bezel and glowing ice-blue telemetry display.
	monPitch := 28.0 * math.Pi / 180.0
	monU := mcrtbVec3{1, 0, 0}
	monV := mcrtbRotX(mcrtbVec3{0, 1, 0}, monPitch)
	monW := mcrtbRotX(mcrtbVec3{0, 0, 1}, monPitch)
	monCenter := mcrtbVec3{0, 0.96, consoleZ + 0.02}
	mcrtbAddOrientedBox(mats.frame, monCenter, monU, monV, monW, mcrtbVec3{0.62, 0.34, 0.08})
	mcrtbAddOrientedBox(mats.composite, mcrtbAdd(monCenter, mcrtbScale(monW, -0.02)), monU, monV, monW, mcrtbVec3{0.66, 0.38, 0.05})
	mcrtbAddOrientedBox(mats.display, mcrtbAdd(monCenter, mcrtbScale(monW, 0.042)), monU, monV, monW, mcrtbVec3{0.52, 0.22, 0.012})

	// Biometric status LED strip and tactile keypad below screen.
	for i := 0; i < 4; i++ {
		lx := -0.18 + float64(i)*0.12
		ledSub := mats.led
		if i == 3 && rng.nextF64() < 0.35 {
			ledSub = mats.display
		}
		pos := mcrtbAdd(monCenter, mcrtbAdd(mcrtbScale(monU, lx), mcrtbAdd(mcrtbScale(monV, -0.135), mcrtbScale(monW, 0.044))))
		mcrtbAddOrientedBox(ledSub, pos, monU, monV, monW, mcrtbVec3{0.075, 0.018, 0.012})
	}
	for r := 0; r < 2; r++ {
		for c := 0; c < 5; c++ {
			kx := -0.16 + float64(c)*0.08
			ky := 0.72 - float64(r)*0.045
			mcrtbAddBox(mats.steel, mcrtbVec3{kx, ky, consoleZ + 0.145}, mcrtbVec3{0.052, 0.026, 0.018})
		}
	}
	// Side grab bars on the monitor console.
	for _, sx := range []float64{-1, 1} {
		barPts := []mcrtbVec3{
			{sx * 0.29, 0.84, consoleZ + 0.04},
			{sx * 0.37, 0.84, consoleZ + 0.06},
			{sx * 0.37, 0.62, consoleZ + 0.06},
			{sx * 0.29, 0.62, consoleZ + 0.04},
		}
		mcrtbAddTube(mats.steel, barPts, 0.014, 8, false)
	}
}

// --- Style 2: Colony ship stacked modular cryo-berth rack ("rack") ---

func mcrtbBuildRack(mats *mcrtbMaterials, opts mcrtbOptions, rng *mcrtbRNG) {
	tiers := opts.Tiers
	rackW := 2.08
	rackD := 2.26
	tierH := 0.92
	baseY := 0.14
	rackH := baseY + float64(tiers)*tierH + 0.24

	// Heavy industrial base skid and rubber leveling feet.
	mcrtbAddBeveledBox(mats.frame, mcrtbVec3{0, 0.08, 0}, mcrtbVec3{rackW + 0.08, 0.10, rackD + 0.06}, 0.015)
	for _, sx := range []float64{-rackW * 0.48, 0, rackW * 0.48} {
		for _, sz := range []float64{-rackD * 0.46, rackD * 0.46} {
			mcrtbAddBox(mats.rubber, mcrtbVec3{sx, 0.018, sz}, mcrtbVec3{0.14, 0.036, 0.16})
		}
	}

	// Six vertical structural stanchions (left, center divider, right; front & rear).
	for _, sx := range []float64{-rackW * 0.5, 0, rackW * 0.5} {
		for _, sz := range []float64{-rackD * 0.5, rackD * 0.5} {
			mcrtbAddBox(mats.frame, mcrtbVec3{sx, rackH * 0.5, sz}, mcrtbVec3{0.08, rackH, 0.08})
			mcrtbAddBox(mats.steel, mcrtbVec3{sx, 0.06, sz}, mcrtbVec3{0.12, 0.04, 0.12})
		}
	}

	// Top header fascia beam with master status beacon bar & rear backing bulkhead.
	headerY := rackH - 0.10
	mcrtbAddBeveledBox(mats.composite, mcrtbVec3{0, headerY, rackD * 0.5}, mcrtbVec3{rackW + 0.10, 0.16, 0.12}, 0.018)
	mcrtbAddBox(mats.frame, mcrtbVec3{0, headerY, -rackD * 0.5}, mcrtbVec3{rackW + 0.08, 0.16, 0.10})
	mcrtbAddBox(mats.frame, mcrtbVec3{0, rackH * 0.5, -rackD*0.5 - 0.02}, mcrtbVec3{rackW, rackH - 0.12, 0.05})

	// Master status beacon bar on front header fascia.
	mcrtbAddBox(mats.frame, mcrtbVec3{0, headerY, rackD*0.5 + 0.058}, mcrtbVec3{0.78, 0.065, 0.024})
	mcrtbAddBox(mats.display, mcrtbVec3{-0.18, headerY, rackD*0.5 + 0.070}, mcrtbVec3{0.34, 0.032, 0.010})
	for i := 0; i < 4; i++ {
		mcrtbAddBox(mats.led, mcrtbVec3{0.08 + float64(i)*0.075, headerY, rackD*0.5 + 0.070}, mcrtbVec3{0.045, 0.032, 0.010})
	}

	// Side horizontal rails and diagonal structural cross-braces on outer flanks.
	for _, sx := range []float64{-rackW * 0.5, rackW * 0.5} {
		for t := 0; t <= tiers; t++ {
			ry := baseY + float64(t)*tierH
			mcrtbAddBox(mats.frame, mcrtbVec3{sx, ry, 0}, mcrtbVec3{0.07, 0.07, rackD})
		}
		for t := 0; t < tiers; t++ {
			y0 := baseY + float64(t)*tierH + 0.06
			y1 := baseY + float64(t+1)*tierH - 0.06
			mcrtbAddCylinder(mats.frame, mcrtbVec3{sx, y0, -rackD * 0.44}, mcrtbVec3{sx, y1, rackD * 0.44}, 0.022, 0.022, 8, true, true)
			mcrtbAddCylinder(mats.frame, mcrtbVec3{sx, y1, -rackD * 0.44}, mcrtbVec3{sx, y0, rackD * 0.44}, 0.022, 0.022, 8, true, true)
		}
	}

	// Choose which berth drawer slides out when -open is set (deterministic from seed).
	openCol := int(rng.nextU64() % 2)
	openTier := 0

	// Build 2 columns x tiers rows of modular slide-out cryo-berth drawers.
	bayW := 0.90
	bayH := tierH - 0.10
	for t := 0; t < tiers; t++ {
		tierY := baseY + float64(t)*tierH
		// Horizontal front & rear deck crossbeams.
		mcrtbAddBox(mats.frame, mcrtbVec3{0, tierY, rackD * 0.5}, mcrtbVec3{rackW + 0.06, 0.065, 0.08})
		mcrtbAddBox(mats.frame, mcrtbVec3{0, tierY, -rackD * 0.5}, mcrtbVec3{rackW + 0.06, 0.065, 0.08})

		for c := 0; c < 2; c++ {
			cx := -rackW*0.25 + float64(c)*rackW*0.5
			bayFloorY := tierY + 0.04

			// Outer armored berth sleeve & perimeter rubber gasket.
			mcrtbAddBox(mats.composite, mcrtbVec3{cx, bayFloorY + bayH*0.5, -0.02}, mcrtbVec3{bayW + 0.06, bayH, rackD - 0.14})
			mcrtbAddBox(mats.frame, mcrtbVec3{cx, bayFloorY + 0.02, 0}, mcrtbVec3{bayW, 0.04, rackD - 0.08})

			// Front perimeter rubber vacuum gasket frame (4 strips).
			gz := rackD*0.5 - 0.05
			mcrtbAddBox(mats.rubber, mcrtbVec3{cx, bayFloorY + bayH - 0.02, gz}, mcrtbVec3{bayW + 0.02, 0.03, 0.03})
			mcrtbAddBox(mats.rubber, mcrtbVec3{cx, bayFloorY + 0.02, gz}, mcrtbVec3{bayW + 0.02, 0.03, 0.03})
			mcrtbAddBox(mats.rubber, mcrtbVec3{cx - bayW*0.5, bayFloorY + bayH*0.5, gz}, mcrtbVec3{0.03, bayH, 0.03})
			mcrtbAddBox(mats.rubber, mcrtbVec3{cx + bayW*0.5, bayFloorY + bayH*0.5, gz}, mcrtbVec3{0.03, bayH, 0.03})

			// Slide-out offset along +Z.
			slideZ := 0.0
			if opts.Open && t == openTier && c == openCol {
				slideZ = 0.86
			}

			// Brushed steel telescoping slide rails on left & right of drawer.
			railLen := rackD - 0.18 + slideZ*0.85
			railZ := slideZ * 0.42
			for _, side := range []float64{-1, 1} {
				mcrtbAddBox(mats.steel, mcrtbVec3{cx + side*(bayW*0.46), bayFloorY + 0.14, railZ}, mcrtbVec3{0.028, 0.042, railLen})
			}

			// Cryo-drawer capsule body.
			drawerZ := slideZ
			mcrtbAddBeveledBox(mats.composite, mcrtbVec3{cx, bayFloorY + 0.16, drawerZ}, mcrtbVec3{bayW - 0.08, 0.22, rackD - 0.18}, 0.022)
			// Padded sleeper mattress & headrest bolster inside drawer.
			mcrtbAddBeveledBox(mats.pad, mcrtbVec3{cx, bayFloorY + 0.29, drawerZ - 0.04}, mcrtbVec3{bayW - 0.18, 0.07, rackD - 0.36}, 0.015)
			mcrtbAddBeveledBox(mats.pad, mcrtbVec3{cx, bayFloorY + 0.34, drawerZ - 0.78}, mcrtbVec3{0.42, 0.08, 0.18}, 0.015)

			// Curved frosted glass viewport dome over the cryo-drawer.
			mcrtbAddMappedArchShell(mats.glass, mcrtbVec3{cx, bayFloorY + 0.27, drawerZ}, rackD-0.28, (bayW-0.14)*0.5, 0.26, 0.018, 0.08, math.Pi-0.08, 16, 4, mcrtbIdentityVec)
			// Structural arch ribs across drawer canopy.
			for _, rz := range []float64{-0.58, 0.0, 0.58} {
				mcrtbAddMappedArchShell(mats.frame, mcrtbVec3{cx, bayFloorY + 0.27, drawerZ + rz}, 0.042, (bayW-0.11)*0.5, 0.275, 0.020, 0.04, math.Pi-0.04, 16, 1, mcrtbIdentityVec)
			}

			// Front armored bulkhead plate on drawer face (+Z).
			faceZ := drawerZ + rackD*0.5 - 0.06
			mcrtbAddBeveledBox(mats.composite, mcrtbVec3{cx, bayFloorY + bayH*0.46, faceZ}, mcrtbVec3{bayW - 0.04, bayH - 0.08, 0.075}, 0.018)
			mcrtbAddBox(mats.frame, mcrtbVec3{cx, bayFloorY + bayH*0.56, faceZ + 0.036}, mcrtbVec3{bayW - 0.22, 0.24, 0.022})
			// Small frosted observation window in front bulkhead.
			mcrtbAddBox(mats.glass, mcrtbVec3{cx - 0.08, bayFloorY + bayH*0.56, faceZ + 0.044}, mcrtbVec3{0.34, 0.16, 0.012})
			// Individual vitals readout screen & status LED beside window.
			mcrtbAddBox(mats.display, mcrtbVec3{cx + 0.21, bayFloorY + bayH*0.58, faceZ + 0.048}, mcrtbVec3{0.16, 0.11, 0.010})
			mcrtbAddBox(mats.led, mcrtbVec3{cx + 0.21, bayFloorY + bayH*0.46, faceZ + 0.048}, mcrtbVec3{0.14, 0.024, 0.010})

			// Front D-ring brushed-steel pull handle.
			handleY := bayFloorY + 0.22
			hPts := []mcrtbVec3{
				{cx - 0.16, handleY, faceZ + 0.03},
				{cx - 0.16, handleY, faceZ + 0.10},
				{cx + 0.16, handleY, faceZ + 0.10},
				{cx + 0.16, handleY, faceZ + 0.03},
			}
			mcrtbAddTube(mats.steel, hPts, 0.015, 8, false)
		}
	}

	// Overhead coolant manifold pipes, accumulator canisters & vertical drop risers.
	pipeY := rackH + 0.11
	for _, pz := range []float64{-0.52, 0.44} {
		mcrtbAddCylinder(mats.steel, mcrtbVec3{-rackW * 0.54, pipeY, pz}, mcrtbVec3{rackW * 0.54, pipeY, pz}, 0.042, 0.042, 14, true, true)
		// Flange couplings along header pipe.
		for _, fx := range []float64{-rackW * 0.45, 0, rackW * 0.45} {
			mcrtbAddCylinder(mats.frame, mcrtbVec3{fx - 0.03, pipeY, pz}, mcrtbVec3{fx + 0.03, pipeY, pz}, 0.062, 0.062, 12, true, true)
			// Standoff bracket down to rack roof.
			mcrtbAddBox(mats.frame, mcrtbVec3{fx, rackH + 0.04, pz}, mcrtbVec3{0.05, 0.09, 0.06})
		}
	}

	// Overhead horizontal LN2 accumulator canisters sitting between header pipes.
	for _, cx := range []float64{-0.52, 0.52} {
		accProfile := []mcrtbProfPt{
			{-0.36, 0.0},
			{-0.34, 0.065},
			{-0.28, 0.095},
			{0.28, 0.095},
			{0.34, 0.065},
			{0.36, 0.0},
		}
		mcrtbAddLathe(mats.tank, mcrtbVec3{cx, rackH + 0.12, -0.04}, mcrtbVec3{1, 0, 0}, accProfile, 16, 0)
		// Cross-connect bridge pipes to front and rear headers.
		mcrtbAddCylinder(mats.steel, mcrtbVec3{cx, pipeY, -0.52}, mcrtbVec3{cx, pipeY, 0.44}, 0.022, 0.022, 10, true, true)
		mcrtbAddValveWheel(mats.frame, mats.steel, mcrtbVec3{cx, pipeY + 0.08, 0.44}, mcrtbVec3{0, 1, 0}, 0.052, rng.rangeF(0, math.Pi))
	}

	// Rear vertical coolant drop-risers feeding each column of berths.
	for _, cx := range []float64{-rackW * 0.25, rackW * 0.25} {
		dropPts := []mcrtbVec3{
			{cx, pipeY, -0.52},
			{cx, pipeY, -rackD*0.5 - 0.10},
			{cx, baseY + 0.25, -rackD*0.5 - 0.10},
		}
		mcrtbAddTube(mats.steel, dropPts, 0.026, 10, false)
		for t := 0; t < tiers; t++ {
			ty := baseY + float64(t)*tierH + 0.42
			mcrtbAddCylinder(mats.steel, mcrtbVec3{cx, ty, -rackD*0.5 - 0.10}, mcrtbVec3{cx, ty, -rackD*0.5 + 0.02}, 0.020, 0.020, 8, true, true)
			mcrtbAddCylinder(mats.frame, mcrtbVec3{cx, ty, -rackD*0.5 - 0.12}, mcrtbVec3{cx, ty, -rackD*0.5 - 0.08}, 0.036, 0.036, 10, true, true)
		}
	}

	// Side-mounted tubular stainless-steel access ladder on +X flank.
	ladX := rackW*0.5 + 0.13
	for _, lz := range []float64{0.46, 0.84} {
		railPts := []mcrtbVec3{
			{ladX, 0.04, lz},
			{ladX, rackH + 0.22, lz},
			{ladX - 0.08, rackH + 0.30, lz},
			{ladX - 0.20, rackH + 0.26, lz},
			{ladX - 0.20, rackH, lz},
		}
		mcrtbAddTube(mats.steel, railPts, 0.018, 10, false)
		// Standoff brackets attaching rail to rack stanchion.
		for _, by := range []float64{0.34, rackH * 0.52, rackH - 0.12} {
			mcrtbAddBox(mats.frame, mcrtbVec3{rackW*0.5 + 0.065, by, lz}, mcrtbVec3{0.13, 0.032, 0.036})
		}
	}
	// Ladder rungs spaced evenly up the rack.
	rungCount := int(math.Floor((rackH - 0.25) / 0.28))
	if rungCount < 4 {
		rungCount = 4
	}
	for r := 0; r < rungCount; r++ {
		ry := 0.26 + float64(r)*0.28
		mcrtbAddCylinder(mats.steel, mcrtbVec3{ladX, ry, 0.46}, mcrtbVec3{ladX, ry, 0.84}, 0.013, 0.013, 8, true, true)
	}
}

// --- Style 3: Laboratory vertical bioluminescent cryo-cylinder ("specimen") ---

func mcrtbBuildSpecimen(mats *mcrtbMaterials, opts mcrtbOptions, rng *mcrtbRNG) {
	openLift := 0.0
	if opts.Open {
		openLift = 0.22
	}

	// Stepped circular/octagonal armored base plinth.
	baseProfile := []mcrtbProfPt{
		{0.02, 0.60},
		{0.08, 0.62},
		{0.12, 0.58},
		{0.24, 0.56},
		{0.28, 0.50},
		{0.34, 0.50},
		{0.38, 0.46},
		{0.38, 0.0},
	}
	mcrtbAddLathe(mats.frame, mcrtbVec3{0, 0, 0}, mcrtbVec3{0, 1, 0}, baseProfile, 24, 0)

	// Four rubber leveling feet pads and 8 radial plinth gusset ribs.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		fx, fz := math.Cos(ang)*0.56, math.Sin(ang)*0.56
		mcrtbAddCylinder(mats.rubber, mcrtbVec3{fx, 0, fz}, mcrtbVec3{fx, 0.04, fz}, 0.09, 0.08, 12, true, true)
	}
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		u := mcrtbVec3{math.Cos(ang), 0, math.Sin(ang)}
		v := mcrtbVec3{0, 1, 0}
		w := mcrtbVec3{-math.Sin(ang), 0, math.Cos(ang)}
		mcrtbAddOrientedBox(mats.composite, mcrtbScale(u, 0.55), u, v, w, mcrtbVec3{0.12, 0.22, 0.055})
	}

	// Bottom armored flange endcap collar with radial bolt ring and dark rubber O-ring vacuum seal.
	botFlangeY := 0.38
	flangeProfile := []mcrtbProfPt{
		{0.00, 0.52},
		{0.03, 0.54},
		{0.10, 0.54},
		{0.13, 0.48},
		{0.13, 0.36},
		{0.00, 0.36},
	}
	mcrtbAddLathe(mats.composite, mcrtbVec3{0, botFlangeY, 0}, mcrtbVec3{0, 1, 0}, flangeProfile, 28, 0)
	mcrtbAddTorus(mats.rubber, mcrtbVec3{0, botFlangeY + 0.13, 0}, mcrtbVec3{0, 1, 0}, 0.425, 0.020, 28, 10)

	// Radial stainless-steel hex bolts around bottom flange.
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2.0 * math.Pi / 12.0
		bx, bz := math.Cos(ang)*0.49, math.Sin(ang)*0.49
		mcrtbAddCylinder(mats.steel, mcrtbVec3{bx, botFlangeY + 0.10, bz}, mcrtbVec3{bx, botFlangeY + 0.135, bz}, 0.016, 0.016, 6, true, true)
	}

	// Lower internal containment grate & floor bioluminescent emitter ring.
	mcrtbAddCylinder(mats.frame, mcrtbVec3{0, botFlangeY + 0.04, 0}, mcrtbVec3{0, botFlangeY + 0.10, 0}, 0.36, 0.36, 20, true, true)
	for i := -3; i <= 3; i++ {
		off := float64(i) * 0.085
		halfChord := math.Sqrt(math.Max(0.01, 0.34*0.34-off*off))
		mcrtbAddBox(mats.steel, mcrtbVec3{off, botFlangeY + 0.11, 0}, mcrtbVec3{0.018, 0.018, halfChord * 2})
	}
	mcrtbAddTorus(mats.display, mcrtbVec3{0, botFlangeY + 0.125, 0}, mcrtbVec3{0, 1, 0}, 0.34, 0.016, 24, 8)

	// Top armored flange endcap & crown dome (elevates cleanly when -open is set).
	chamberBotY := botFlangeY + 0.13
	chamberH := 1.56
	topFlangeY := chamberBotY + chamberH + openLift

	topFlangeProfile := []mcrtbProfPt{
		{0.00, 0.36},
		{0.00, 0.48},
		{0.03, 0.54},
		{0.11, 0.54},
		{0.14, 0.50},
		{0.24, 0.46},
		{0.32, 0.34},
		{0.36, 0.20},
		{0.36, 0.0},
	}
	mcrtbAddLathe(mats.composite, mcrtbVec3{0, topFlangeY, 0}, mcrtbVec3{0, 1, 0}, topFlangeProfile, 28, 0)
	mcrtbAddTorus(mats.rubber, mcrtbVec3{0, topFlangeY, 0}, mcrtbVec3{0, 1, 0}, 0.425, 0.020, 28, 10)
	mcrtbAddTorus(mats.led, mcrtbVec3{0, topFlangeY + 0.16, 0}, mcrtbVec3{0, 1, 0}, 0.495, 0.014, 28, 8)

	// Top flange bolts and 4 overhead crane lifting lugs.
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2.0 * math.Pi / 12.0
		bx, bz := math.Cos(ang)*0.49, math.Sin(ang)*0.49
		mcrtbAddCylinder(mats.steel, mcrtbVec3{bx, topFlangeY + 0.11, bz}, mcrtbVec3{bx, topFlangeY + 0.148, bz}, 0.016, 0.016, 6, true, true)
	}
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		lx, lz := math.Cos(ang)*0.34, math.Sin(ang)*0.34
		lugPts := []mcrtbVec3{
			{lx * 0.85, topFlangeY + 0.24, lz * 0.85},
			{lx * 1.05, topFlangeY + 0.38, lz * 1.05},
			{lx * 1.18, topFlangeY + 0.34, lz * 1.18},
			{lx * 1.10, topFlangeY + 0.20, lz * 1.10},
		}
		mcrtbAddTube(mats.steel, lugPts, 0.018, 8, false)
	}

	// Tall vertical translucent cryo-frosted blue glass cylinder.
	glassBotY := chamberBotY + openLift*0.65
	glassTopY := topFlangeY
	mcrtbAddHollowCylinder(mats.glass, mcrtbVec3{0, glassBotY, 0}, glassTopY-glassBotY, 0.405, 0.432, 32)

	// Inner bioluminescent cryo-core column and suspended specimen containment armature.
	coreBotY := chamberBotY + 0.12
	coreTopY := chamberBotY + chamberH - 0.16
	mcrtbAddCylinder(mats.display, mcrtbVec3{0, coreBotY, 0}, mcrtbVec3{0, coreTopY, 0}, 0.036, 0.036, 14, true, true)

	// Stylized suspended bioluminescent specimen core & containment rings.
	specY := (coreBotY + coreTopY) * 0.5
	specProfile := []mcrtbProfPt{
		{-0.38, 0.0},
		{-0.34, 0.075},
		{-0.20, 0.135},
		{0.00, 0.155},
		{0.20, 0.130},
		{0.34, 0.080},
		{0.40, 0.0},
	}
	mcrtbAddLathe(mats.led, mcrtbVec3{0, specY, 0}, mcrtbVec3{0, 1, 0}, specProfile, 20, 0)
	for _, ry := range []float64{specY - 0.24, specY, specY + 0.24} {
		mcrtbAddTorus(mats.steel, mcrtbVec3{0, ry, 0}, mcrtbVec3{0, 1, 0}, 0.20, 0.012, 20, 8)
	}

	// Internal suspension hooks hanging from overhead ceiling carousel ring inside top cap.
	carouselY := topFlangeY - 0.06
	mcrtbAddTorus(mats.steel, mcrtbVec3{0, carouselY, 0}, mcrtbVec3{0, 1, 0}, 0.25, 0.014, 24, 8)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + rng.rangeF(-0.08, 0.08)
		ca, sa := math.Cos(ang), math.Sin(ang)
		hookPts := []mcrtbVec3{
			{ca * 0.25, carouselY, sa * 0.25},
			{ca * 0.25, carouselY - 0.18, sa * 0.25},
			{ca * 0.21, specY + 0.28, sa * 0.21},
			{ca * 0.17, specY + 0.24, sa * 0.17},
			{ca * 0.21, specY + 0.21, sa * 0.21},
		}
		mcrtbAddTube(mats.steel, hookPts, 0.011, 8, false)
	}

	// Four external armored vertical structural cage struts at 45/135/225/315 deg.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		u := mcrtbVec3{ca, 0, sa}
		v := mcrtbVec3{0, 1, 0}
		w := mcrtbVec3{-sa, 0, ca}
		strutMidY := (botFlangeY + topFlangeY + 0.12) * 0.5
		strutH := (topFlangeY + 0.12) - botFlangeY
		mcrtbAddOrientedBox(mats.frame, mcrtbVec3{ca * 0.52, strutMidY, sa * 0.52}, u, v, w, mcrtbVec3{0.055, strutH, 0.065})
		mcrtbAddOrientedBox(mats.composite, mcrtbVec3{ca * 0.55, strutMidY, sa * 0.55}, u, v, w, mcrtbVec3{0.025, strutH * 0.82, 0.045})
		// Telescoping guide piston rod visible when raised.
		mcrtbAddCylinder(mats.steel, mcrtbVec3{ca * 0.49, botFlangeY + 0.10, sa * 0.49}, mcrtbVec3{ca * 0.49, topFlangeY + 0.02, sa * 0.49}, 0.014, 0.014, 8, true, true)
	}
	// Mid-height reinforcement collar ring around cage struts.
	mcrtbAddTorus(mats.frame, mcrtbVec3{0, chamberBotY + chamberH*0.5, 0}, mcrtbVec3{0, 1, 0}, 0.515, 0.022, 28, 8)

	// External cryogenic feed pipes, auxiliary LN2 canisters, spoked feed valves & pressure gauges.
	for _, sx := range []float64{-1, 1} {
		px := sx * 0.58
		feedPts := []mcrtbVec3{
			{sx * 0.48, botFlangeY + 0.05, 0},
			{px, botFlangeY + 0.08, 0},
			{px, topFlangeY + 0.06, 0},
			{sx * 0.46, topFlangeY + 0.08, 0},
		}
		mcrtbAddTube(mats.steel, feedPts, 0.024, 10, false)

		// Auxiliary vertical LN2 canister clipped beside the feed pipe.
		canProfile := []mcrtbProfPt{
			{-0.30, 0.0},
			{-0.28, 0.05},
			{-0.22, 0.075},
			{0.22, 0.075},
			{0.28, 0.05},
			{0.30, 0.0},
		}
		mcrtbAddLathe(mats.tank, mcrtbVec3{sx * 0.58, 0.72, -0.14}, mcrtbVec3{0, 1, 0}, canProfile, 14, 0)
		mcrtbAddBox(mats.frame, mcrtbVec3{sx * 0.52, 0.72, -0.14}, mcrtbVec3{0.12, 0.05, 0.05})

		// Spoked rotary cryogenic feed valve handwheel.
		valveY := 1.18
		mcrtbAddCylinder(mats.frame, mcrtbVec3{px, valveY, 0}, mcrtbVec3{px + sx*0.08, valveY, 0}, 0.032, 0.028, 10, true, true)
		mcrtbAddValveWheel(mats.frame, mats.steel, mcrtbVec3{px + sx*0.09, valveY, 0}, mcrtbVec3{sx, 0, 0}, 0.068, rng.rangeF(0, math.Pi))

		// External circular pressure gauge mounted above the valve.
		mcrtbAddPressureGauge(mats, mcrtbVec3{px, 1.56, 0.06}, mcrtbVec3{0, 0, 1}, mcrtbVec3{sx, 0, 0}, 0.062)
	}

	// Front laboratory containment diagnostics console on +Z plinth.
	cz := 0.56
	mcrtbAddBeveledBox(mats.frame, mcrtbVec3{0, 0.48, cz}, mcrtbVec3{0.42, 0.78, 0.18}, 0.02)
	cPitch := 32.0 * math.Pi / 180.0
	cU := mcrtbVec3{1, 0, 0}
	cV := mcrtbRotX(mcrtbVec3{0, 1, 0}, cPitch)
	cW := mcrtbRotX(mcrtbVec3{0, 0, 1}, cPitch)
	cCenter := mcrtbVec3{0, 0.92, cz + 0.04}
	mcrtbAddOrientedBox(mats.composite, cCenter, cU, cV, cW, mcrtbVec3{0.48, 0.28, 0.07})
	mcrtbAddOrientedBox(mats.display, mcrtbAdd(cCenter, mcrtbScale(cW, 0.038)), cU, cV, cW, mcrtbVec3{0.38, 0.16, 0.010})
	for i := 0; i < 3; i++ {
		lx := -0.12 + float64(i)*0.12
		pos := mcrtbAdd(cCenter, mcrtbAdd(mcrtbScale(cU, lx), mcrtbAdd(mcrtbScale(cV, -0.105), mcrtbScale(cW, 0.040))))
		mcrtbAddOrientedBox(mats.led, pos, cU, cV, cW, mcrtbVec3{0.065, 0.016, 0.010})
	}
}

// --- Shared Sci-Fi Detail Sub-Assemblies ---

func mcrtbAddValveWheel(subHub, subRim *mcrtbSubmesh, center, axis mcrtbVec3, radius, angleOffset float64) {
	w := mcrtbUnit(axis)
	u, v := mcrtbOrthoBasis(w)
	// Outer wheel rim torus.
	mcrtbAddTorus(subRim, center, w, radius, radius*0.18, 16, 8)
	// Center hub boss.
	mcrtbAddCylinder(subHub, mcrtbSub(center, mcrtbScale(w, radius*0.28)), mcrtbAdd(center, mcrtbScale(w, radius*0.24)), radius*0.28, radius*0.24, 10, true, true)
	// Four radial spokes.
	for i := 0; i < 4; i++ {
		ang := angleOffset + float64(i)*math.Pi*0.5
		dir := mcrtbAdd(mcrtbScale(u, math.Cos(ang)), mcrtbScale(v, math.Sin(ang)))
		p1 := mcrtbAdd(center, mcrtbScale(dir, radius*0.92))
		mcrtbAddCylinder(subRim, center, p1, radius*0.11, radius*0.11, 6, true, true)
	}
}

func mcrtbAddPressureGauge(mats *mcrtbMaterials, base, stemDir, faceNormal mcrtbVec3, radius float64) {
	sDir := mcrtbUnit(stemDir)
	fNorm := mcrtbUnit(faceNormal)
	dialCenter := mcrtbAdd(base, mcrtbScale(sDir, radius*1.35))

	// Mounting stem.
	mcrtbAddCylinder(mats.steel, base, dialCenter, radius*0.22, radius*0.22, 8, true, true)
	// Metallic bezel drum.
	back := mcrtbSub(dialCenter, mcrtbScale(fNorm, radius*0.32))
	front := mcrtbAdd(dialCenter, mcrtbScale(fNorm, radius*0.24))
	mcrtbAddCylinder(mats.steel, back, front, radius, radius, 16, true, true)
	// Emissive status ring / face inside bezel.
	facePos := mcrtbAdd(dialCenter, mcrtbScale(fNorm, radius*0.25))
	mcrtbAddCylinder(mats.display, dialCenter, facePos, radius*0.78, radius*0.78, 16, false, true)
	// Center needle hub.
	mcrtbAddCylinder(mats.frame, facePos, mcrtbAdd(facePos, mcrtbScale(fNorm, radius*0.08)), radius*0.16, radius*0.12, 8, false, true)
}

// --- Geometry Primitives & Submesh Builder ---

type mcrtbVec3 struct {
	x, y, z float64
}

func mcrtbAdd(a, b mcrtbVec3) mcrtbVec3           { return mcrtbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mcrtbSub(a, b mcrtbVec3) mcrtbVec3           { return mcrtbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mcrtbScale(a mcrtbVec3, s float64) mcrtbVec3 { return mcrtbVec3{a.x * s, a.y * s, a.z * s} }
func mcrtbDot(a, b mcrtbVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }
func mcrtbLen(a mcrtbVec3) float64                { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mcrtbIdentityVec(p mcrtbVec3) mcrtbVec3      { return p }

func mcrtbCross(a, b mcrtbVec3) mcrtbVec3 {
	return mcrtbVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mcrtbUnit(a mcrtbVec3) mcrtbVec3 {
	l := mcrtbLen(a)
	if l < 1e-12 {
		return mcrtbVec3{0, 1, 0}
	}
	return mcrtbVec3{a.x / l, a.y / l, a.z / l}
}

func mcrtbOrthoBasis(w mcrtbVec3) (mcrtbVec3, mcrtbVec3) {
	w = mcrtbUnit(w)
	ref := mcrtbVec3{0, 1, 0}
	if math.Abs(mcrtbDot(w, ref)) > 0.92 {
		ref = mcrtbVec3{1, 0, 0}
	}
	u := mcrtbUnit(mcrtbCross(ref, w))
	v := mcrtbUnit(mcrtbCross(w, u))
	return u, v
}

func mcrtbRotX(p mcrtbVec3, rad float64) mcrtbVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcrtbVec3{p.x, p.y*c - p.z*s, p.y*s + p.z*c}
}

func mcrtbRotZ(p mcrtbVec3, rad float64) mcrtbVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcrtbVec3{p.x*c - p.y*s, p.x*s + p.y*c, p.z}
}

type mcrtbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcrtbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	n := mcrtbUnit(mcrtbVec3{nx, ny, nz})
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mcrtbSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mcrtbSubmesh) addQuad(p0, p1, p2, p3, n mcrtbVec3) {
	n = mcrtbUnit(n)
	i0 := s.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
	i1 := s.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
	i2 := s.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 1, 1)
	i3 := s.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, 1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func mcrtbAddBox(sub *mcrtbSubmesh, center, size mcrtbVec3) {
	mcrtbAddOrientedBox(sub, center, mcrtbVec3{1, 0, 0}, mcrtbVec3{0, 1, 0}, mcrtbVec3{0, 0, 1}, size)
}

func mcrtbAddOrientedBox(sub *mcrtbSubmesh, center, u, v, w, size mcrtbVec3) {
	u = mcrtbUnit(u)
	v = mcrtbUnit(v)
	w = mcrtbUnit(w)
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	pt := func(sx, sy, sz float64) mcrtbVec3 {
		return mcrtbAdd(center, mcrtbAdd(mcrtbScale(u, sx*hx), mcrtbAdd(mcrtbScale(v, sy*hy), mcrtbScale(w, sz*hz))))
	}
	// +X, -X, +Y, -Y, +Z, -Z faces (CCW outward).
	sub.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), u)
	sub.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mcrtbScale(u, -1))
	sub.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), v)
	sub.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mcrtbScale(v, -1))
	sub.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), w)
	sub.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mcrtbScale(w, -1))
}

func mcrtbAddBeveledBox(sub *mcrtbSubmesh, center, size mcrtbVec3, bevel float64) {
	b := math.Min(bevel, math.Min(size.x, math.Min(size.y, size.z))*0.28)
	if b <= 1e-5 {
		mcrtbAddBox(sub, center, size)
		return
	}
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	ix, iy, iz := hx-b, hy-b, hz-b
	p := func(x, y, z float64) mcrtbVec3 { return mcrtbVec3{center.x + x, center.y + y, center.z + z} }

	// 6 main inset faces.
	sub.addQuad(p(hx, -iy, iz), p(hx, -iy, -iz), p(hx, iy, -iz), p(hx, iy, iz), mcrtbVec3{1, 0, 0})
	sub.addQuad(p(-hx, -iy, -iz), p(-hx, -iy, iz), p(-hx, iy, iz), p(-hx, iy, -iz), mcrtbVec3{-1, 0, 0})
	sub.addQuad(p(-ix, hy, iz), p(ix, hy, iz), p(ix, hy, -iz), p(-ix, hy, -iz), mcrtbVec3{0, 1, 0})
	sub.addQuad(p(-ix, -hy, -iz), p(ix, -hy, -iz), p(ix, -hy, iz), p(-ix, -hy, iz), mcrtbVec3{0, -1, 0})
	sub.addQuad(p(-ix, -iy, hz), p(ix, -iy, hz), p(ix, iy, hz), p(-ix, iy, hz), mcrtbVec3{0, 0, 1})
	sub.addQuad(p(ix, -iy, -hz), p(-ix, -iy, -hz), p(-ix, iy, -hz), p(ix, iy, -hz), mcrtbVec3{0, 0, -1})

	// 12 beveled edge strips.
	sub.addQuad(p(-ix, hy, iz), p(-ix, iy, hz), p(ix, iy, hz), p(ix, hy, iz), mcrtbVec3{0, 1, 1})
	sub.addQuad(p(ix, hy, -iz), p(ix, iy, -hz), p(-ix, iy, -hz), p(-ix, hy, -iz), mcrtbVec3{0, 1, -1})
	sub.addQuad(p(-ix, -iy, hz), p(-ix, -hy, iz), p(ix, -hy, iz), p(ix, -iy, hz), mcrtbVec3{0, -1, 1})
	sub.addQuad(p(ix, -iy, -hz), p(ix, -hy, -iz), p(-ix, -hy, -iz), p(-ix, -iy, -hz), mcrtbVec3{0, -1, -1})

	sub.addQuad(p(ix, hy, iz), p(hx, iy, iz), p(hx, iy, -iz), p(ix, hy, -iz), mcrtbVec3{1, 1, 0})
	sub.addQuad(p(-ix, hy, -iz), p(-hx, iy, -iz), p(-hx, iy, iz), p(-ix, hy, iz), mcrtbVec3{-1, 1, 0})
	sub.addQuad(p(hx, -iy, iz), p(ix, -hy, iz), p(ix, -hy, -iz), p(hx, -iy, -iz), mcrtbVec3{1, -1, 0})
	sub.addQuad(p(-hx, -iy, -iz), p(-ix, -hy, -iz), p(-ix, -hy, iz), p(-hx, -iy, iz), mcrtbVec3{-1, -1, 0})

	sub.addQuad(p(ix, -iy, hz), p(hx, -iy, iz), p(hx, iy, iz), p(ix, iy, hz), mcrtbVec3{1, 0, 1})
	sub.addQuad(p(-hx, -iy, iz), p(-ix, -iy, hz), p(-ix, iy, hz), p(-hx, iy, iz), mcrtbVec3{-1, 0, 1})
	sub.addQuad(p(hx, -iy, -iz), p(ix, -iy, -hz), p(ix, iy, -hz), p(hx, iy, -iz), mcrtbVec3{1, 0, -1})
	sub.addQuad(p(-ix, -iy, -hz), p(-hx, -iy, -iz), p(-hx, iy, -iz), p(-ix, iy, -hz), mcrtbVec3{-1, 0, -1})

	// 8 corner triangles.
	addCorner := func(sx, sy, sz float64) {
		n := mcrtbUnit(mcrtbVec3{sx, sy, sz})
		vx := p(sx*hx, sy*iy, sz*iz)
		vy := p(sx*ix, sy*hy, sz*iz)
		vz := p(sx*ix, sy*iy, sz*hz)
		a := sub.addVertex(vx.x, vx.y, vx.z, n.x, n.y, n.z, 0, 0)
		bIdx := sub.addVertex(vy.x, vy.y, vy.z, n.x, n.y, n.z, 1, 0)
		c := sub.addVertex(vz.x, vz.y, vz.z, n.x, n.y, n.z, 0.5, 1)
		if sx*sy*sz > 0 {
			sub.addTri(a, bIdx, c)
		} else {
			sub.addTri(a, c, bIdx)
		}
	}
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				addCorner(sx, sy, sz)
			}
		}
	}
}

type mcrtbProfPt struct {
	ax float64
	r  float64
}

func mcrtbAddLathe(sub *mcrtbSubmesh, center, axis mcrtbVec3, profile []mcrtbProfPt, segs int, angleOffset float64) {
	w := mcrtbUnit(axis)
	u, v := mcrtbOrthoBasis(w)
	for s := 0; s < len(profile)-1; s++ {
		pA := profile[s]
		pB := profile[s+1]
		dAx := pB.ax - pA.ax
		dR := pB.r - pA.r
		segLen := math.Hypot(dAx, dR)
		if segLen < 1e-7 {
			continue
		}
		nAx := -dR / segLen
		nR := dAx / segLen

		rowA := make([]uint32, segs+1)
		rowB := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := angleOffset + 2*math.Pi*t
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mcrtbAdd(mcrtbScale(u, ca), mcrtbScale(v, sa))
			n := mcrtbUnit(mcrtbAdd(mcrtbScale(w, nAx), mcrtbScale(rad, nR)))
			qA := mcrtbAdd(center, mcrtbAdd(mcrtbScale(w, pA.ax), mcrtbScale(rad, pA.r)))
			qB := mcrtbAdd(center, mcrtbAdd(mcrtbScale(w, pB.ax), mcrtbScale(rad, pB.r)))
			rowA[i] = sub.addVertex(qA.x, qA.y, qA.z, n.x, n.y, n.z, t, 0)
			rowB[i] = sub.addVertex(qB.x, qB.y, qB.z, n.x, n.y, n.z, t, 1)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(rowA[i], rowA[i+1], rowB[i+1])
			sub.addTri(rowA[i], rowB[i+1], rowB[i])
		}
	}
}

func mcrtbAddCylinder(sub *mcrtbSubmesh, p0, p1 mcrtbVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	d := mcrtbSub(p1, p0)
	l := mcrtbLen(d)
	if l < 1e-7 || segs < 3 {
		return
	}
	w := mcrtbScale(d, 1.0/l)
	u, v := mcrtbOrthoBasis(w)
	slope := (r0 - r1) / l

	row0 := make([]uint32, segs+1)
	row1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mcrtbAdd(mcrtbScale(u, ca), mcrtbScale(v, sa))
		n := mcrtbUnit(mcrtbAdd(rad, mcrtbScale(w, slope)))
		q0 := mcrtbAdd(p0, mcrtbScale(rad, r0))
		q1 := mcrtbAdd(p1, mcrtbScale(rad, r1))
		row0[i] = sub.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, t, 0)
		row1[i] = sub.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(row0[i], row0[i+1], row1[i+1])
		sub.addTri(row0[i], row1[i+1], row1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := mcrtbScale(w, -1)
		ci := sub.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mcrtbAdd(mcrtbScale(u, ca), mcrtbScale(v, sa))
			q := mcrtbAdd(p0, mcrtbScale(rad, r0))
			rim[i] = sub.addVertex(q.x, q.y, q.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(ci, rim[i+1], rim[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		ci := sub.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mcrtbAdd(mcrtbScale(u, ca), mcrtbScale(v, sa))
			q := mcrtbAdd(p1, mcrtbScale(rad, r1))
			rim[i] = sub.addVertex(q.x, q.y, q.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(ci, rim[i], rim[i+1])
		}
	}
}

func mcrtbAddHollowCylinder(sub *mcrtbSubmesh, base mcrtbVec3, height, innerR, outerR float64, segs int) {
	if height <= 1e-6 || outerR <= innerR || segs < 6 {
		return
	}
	profile := []mcrtbProfPt{
		{0, innerR},
		{0, outerR},
		{height, outerR},
		{height, innerR},
		{0, innerR},
	}
	mcrtbAddLathe(sub, base, mcrtbVec3{0, 1, 0}, profile, segs, 0)
}

func mcrtbAddTorus(sub *mcrtbSubmesh, center, axis mcrtbVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	w := mcrtbUnit(axis)
	u, v := mcrtbOrthoBasis(w)

	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		tu := float64(i) / float64(majSegs)
		theta := 2 * math.Pi * tu
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := mcrtbAdd(mcrtbScale(u, ct), mcrtbScale(v, st))
		ringCenter := mcrtbAdd(center, mcrtbScale(rad, majorR))

		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			tv := float64(j) / float64(minSegs)
			phi := 2 * math.Pi * tv
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mcrtbUnit(mcrtbAdd(mcrtbScale(rad, cp), mcrtbScale(w, sp)))
			q := mcrtbAdd(ringCenter, mcrtbScale(n, minorR))
			grid[i][j] = sub.addVertex(q.x, q.y, q.z, n.x, n.y, n.z, tu, tv)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			sub.addTri(grid[i][j], grid[i+1][j], grid[i+1][j+1])
			sub.addTri(grid[i][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// mcrtbAddMappedArchShell generates a thick arched barrel-vault canopy along Z, mapped through xform.
func mcrtbAddMappedArchShell(sub *mcrtbSubmesh, center mcrtbVec3, lengthZ, radiusX, radiusY, thickness, startAng, endAng float64, arcSegs, zSegs int, xform func(mcrtbVec3) mcrtbVec3) {
	if arcSegs < 4 || zSegs < 1 || lengthZ <= 1e-6 || thickness <= 1e-6 {
		return
	}
	inRX := math.Max(0.01, radiusX-thickness)
	inRY := math.Max(0.01, radiusY-thickness)

	outerGrid := make([][]mcrtbVec3, zSegs+1)
	innerGrid := make([][]mcrtbVec3, zSegs+1)
	for iz := 0; iz <= zSegs; iz++ {
		fz := float64(iz)/float64(zSegs) - 0.5
		z := center.z + fz*lengthZ
		outerGrid[iz] = make([]mcrtbVec3, arcSegs+1)
		innerGrid[iz] = make([]mcrtbVec3, arcSegs+1)
		for ia := 0; ia <= arcSegs; ia++ {
			fa := float64(ia) / float64(arcSegs)
			ang := startAng + (endAng-startAng)*fa
			ca, sa := math.Cos(ang), math.Sin(ang)
			outerGrid[iz][ia] = xform(mcrtbVec3{center.x + ca*radiusX, center.y + sa*radiusY, z})
			innerGrid[iz][ia] = xform(mcrtbVec3{center.x + ca*inRX, center.y + sa*inRY, z})
		}
	}

	addMappedQuad := func(p0, p1, p2, p3 mcrtbVec3) {
		n := mcrtbUnit(mcrtbCross(mcrtbSub(p1, p0), mcrtbSub(p2, p0)))
		sub.addQuad(p0, p1, p2, p3, n)
	}

	// Outer & inner barrel surfaces.
	for iz := 0; iz < zSegs; iz++ {
		for ia := 0; ia < arcSegs; ia++ {
			addMappedQuad(outerGrid[iz][ia], outerGrid[iz+1][ia], outerGrid[iz+1][ia+1], outerGrid[iz][ia+1])
			addMappedQuad(innerGrid[iz][ia], innerGrid[iz][ia+1], innerGrid[iz+1][ia+1], innerGrid[iz+1][ia])
		}
	}
	// Front (+Z) and back (-Z) arch end rims.
	for ia := 0; ia < arcSegs; ia++ {
		addMappedQuad(outerGrid[0][ia], outerGrid[0][ia+1], innerGrid[0][ia+1], innerGrid[0][ia])
		addMappedQuad(outerGrid[zSegs][ia], innerGrid[zSegs][ia], innerGrid[zSegs][ia+1], outerGrid[zSegs][ia+1])
	}
	// Left & right longitudinal bottom edges.
	for iz := 0; iz < zSegs; iz++ {
		addMappedQuad(innerGrid[iz][0], outerGrid[iz][0], outerGrid[iz+1][0], innerGrid[iz+1][0])
		addMappedQuad(outerGrid[iz][arcSegs], innerGrid[iz][arcSegs], innerGrid[iz+1][arcSegs], outerGrid[iz+1][arcSegs])
	}
}

// mcrtbAddTube sweeps a circular cross-section along points using parallel-transport frames.
func mcrtbAddTube(sub *mcrtbSubmesh, points []mcrtbVec3, radius float64, segs int, closed bool) {
	n := len(points)
	if n < 2 || segs < 4 || radius <= 0 {
		return
	}
	ringCount := n
	if closed {
		ringCount = n + 1
	}

	tangents := make([]mcrtbVec3, ringCount)
	for i := 0; i < ringCount; i++ {
		idx := i % n
		var prev, next mcrtbVec3
		if closed {
			prev = points[(idx-1+n)%n]
			next = points[(idx+1)%n]
		} else {
			if idx == 0 {
				prev = points[0]
				next = points[1]
			} else if idx == n-1 {
				prev = points[n-2]
				next = points[n-1]
			} else {
				prev = points[idx-1]
				next = points[idx+1]
			}
		}
		tangents[i] = mcrtbUnit(mcrtbSub(next, prev))
	}

	us := make([]mcrtbVec3, ringCount)
	vs := make([]mcrtbVec3, ringCount)
	us[0], vs[0] = mcrtbOrthoBasis(tangents[0])
	for i := 1; i < ringCount; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		uProj := mcrtbSub(us[i-1], mcrtbScale(tCur, mcrtbDot(us[i-1], tCur)))
		if mcrtbLen(uProj) < 1e-6 {
			us[i], vs[i] = mcrtbOrthoBasis(tCur)
		} else {
			us[i] = mcrtbUnit(uProj)
			vs[i] = mcrtbUnit(mcrtbCross(tCur, us[i]))
			if mcrtbDot(mcrtbCross(us[i], vs[i]), tPrev) < -0.99 {
				vs[i] = mcrtbScale(vs[i], -1)
			}
		}
	}

	rings := make([][]uint32, ringCount)
	for i := 0; i < ringCount; i++ {
		p := points[i%n]
		vCoord := float64(i) / float64(ringCount-1)
		rings[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := 2 * math.Pi * uCoord
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mcrtbAdd(mcrtbScale(us[i], ca), mcrtbScale(vs[i], sa))
			q := mcrtbAdd(p, mcrtbScale(rad, radius))
			rings[i][s] = sub.addVertex(q.x, q.y, q.z, rad.x, rad.y, rad.z, uCoord, vCoord)
		}
	}

	for i := 0; i < ringCount-1; i++ {
		for s := 0; s < segs; s++ {
			sub.addTri(rings[i][s], rings[i][s+1], rings[i+1][s+1])
			sub.addTri(rings[i][s], rings[i+1][s+1], rings[i+1][s])
		}
	}
}

// --- Deterministic PRNG & numeric helpers ---

type mcrtbRNG struct {
	state uint64
}

func mcrtbNewRNG(seed int64) *mcrtbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcrtbRNG{state: s}
}

func (r *mcrtbRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mcrtbRNG) nextF64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mcrtbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF64()
}

func mcrtbRound6(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mcrtbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = mcrtbRound6(v[i])
	}
	return v
}
