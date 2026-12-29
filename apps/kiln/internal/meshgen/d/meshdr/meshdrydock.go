package meshdr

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
	mdrdDefaultStyle  = "graving"
	mdrdDefaultWidth  = 18.0
	mdrdDefaultDepth  = 36.0
	mdrdDefaultHeight = 10.0
	mdrdDefaultBlocks = 9
	mdrdDefaultGate   = true
	mdrdDefaultSeed   = int64(1)

	mdrdMinWidth  = 6.0
	mdrdMaxWidth  = 60.0
	mdrdMinDepth  = 12.0
	mdrdMaxDepth  = 120.0
	mdrdMinHeight = 4.0
	mdrdMaxHeight = 40.0
	mdrdMinBlocks = 3
	mdrdMaxBlocks = 32
)

var MeshdrydockCommand = &clikit.Command{
	Name:    "meshdrydock",
	Summary: "Generate procedural naval graving drydock basin, timber slipway, and sci-fi orbital drydock cradle GLBs",
	Define:  mdrdDefine,
}

type mdrdOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Blocks int
	Gate   bool
	Seed   int64
}

type mdrdReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Blocks    int        `json:"blocks"`
	Gate      bool       `json:"gate"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	Bytes     int        `json:"bytes,omitempty"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdrdResult struct {
	clikit.Result
	mdrdReport
}

func mdrdStyles() []string {
	return []string{"graving", "slipway", "orbital"}
}

func mdrdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		blocks  int
		gate    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdrdDefaultStyle,
		fmt.Sprintf("drydock `style`: %s", strings.Join(mdrdStyles(), ", ")))
	fs.Float64Var(&width, "width", mdrdDefaultWidth, "overall drydock `width` in meters (6..60)")
	fs.Float64Var(&depth, "depth", mdrdDefaultDepth, "overall drydock `depth` (length along Z) in meters (12..120)")
	fs.Float64Var(&height, "height", mdrdDefaultHeight, "overall drydock `height` in meters (4..40)")
	fs.IntVar(&blocks, "blocks", mdrdDefaultBlocks, "number of keel `blocks`, slipway sleepers, or orbital lattice ribs (3..32)")
	fs.BoolVar(&gate, "gate", mdrdDefaultGate, "include sea-gate caisson, winch house, or forward docking collar")
	fs.Int64Var(&seed, "seed", mdrdDefaultSeed, "deterministic PRNG `seed` for weathering and articulation variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh drydock takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh drydock needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "graving", "slipway", "orbital":
		default:
			return clikit.Usagef("-style must be graving, slipway, or orbital, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mdrdMinWidth || width > mdrdMaxWidth {
			return clikit.Usagef("-width must be in [%.0f, %.0f], got %v", mdrdMinWidth, mdrdMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mdrdMinDepth || depth > mdrdMaxDepth {
			return clikit.Usagef("-depth must be in [%.0f, %.0f], got %v", mdrdMinDepth, mdrdMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mdrdMinHeight || height > mdrdMaxHeight {
			return clikit.Usagef("-height must be in [%.0f, %.0f], got %v", mdrdMinHeight, mdrdMaxHeight, height)
		}
		if blocks < mdrdMinBlocks || blocks > mdrdMaxBlocks {
			return clikit.Usagef("-blocks must be in [%d, %d], got %d", mdrdMinBlocks, mdrdMaxBlocks, blocks)
		}

		opts := mdrdOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Blocks: blocks,
			Gate:   gate,
			Seed:   seed,
		}

		rep, err := mdrdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdrdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdrydock"},
			mdrdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, blocks=%d, gate=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Blocks, rep.Gate, rep.Vertices, rep.Triangles, rep.Materials)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Deterministic PRNG ---

type mdrdRNG struct {
	state uint64
}

func mdrdNewRNG(seed int64) *mdrdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mdrdRNG{state: s}
}

func (r *mdrdRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mdrdRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mdrdRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// --- Material palette and submesh accumulator ---

type mdrdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mdrdMaterialSlot struct {
	name      string
	color     [3]float64
	emissive  [3]float64
	roughness float32
	metallic  float32
	sub       *mdrdSubmesh
}

type mdrdMats struct {
	concrete   *mdrdSubmesh
	steel      *mdrdSubmesh
	oak        *mdrdSubmesh
	hazard     *mdrdSubmesh
	titanium   *mdrdSubmesh
	floodlight *mdrdSubmesh
	beacon     *mdrdSubmesh
	slots      []mdrdMaterialSlot
}

func mdrdNewMats(style string) *mdrdMats {
	beaconCol := [3]float64{0.96, 0.34, 0.12}
	beaconEmissive := [3]float64{2.30, 0.72, 0.22}
	floodEmissive := [3]float64{2.35, 2.20, 1.85}
	if style == "orbital" {
		beaconCol = [3]float64{0.18, 0.86, 0.98}
		beaconEmissive = [3]float64{0.45, 2.25, 2.65}
		floodEmissive = [3]float64{2.10, 2.35, 2.55}
	}

	m := &mdrdMats{
		concrete:   &mdrdSubmesh{},
		steel:      &mdrdSubmesh{},
		oak:        &mdrdSubmesh{},
		hazard:     &mdrdSubmesh{},
		titanium:   &mdrdSubmesh{},
		floodlight: &mdrdSubmesh{},
		beacon:     &mdrdSubmesh{},
	}
	m.slots = []mdrdMaterialSlot{
		{
			name:      "weathered_concrete",
			color:     [3]float64{0.54, 0.53, 0.50},
			roughness: 0.90,
			metallic:  0.02,
			sub:       m.concrete,
		},
		{
			name:      "naval_steel",
			color:     [3]float64{0.21, 0.24, 0.27},
			roughness: 0.46,
			metallic:  0.84,
			sub:       m.steel,
		},
		{
			name:      "aged_oak",
			color:     [3]float64{0.40, 0.28, 0.18},
			roughness: 0.80,
			metallic:  0.02,
			sub:       m.oak,
		},
		{
			name:      "hazard_yellow",
			color:     [3]float64{0.86, 0.66, 0.11},
			roughness: 0.42,
			metallic:  0.18,
			sub:       m.hazard,
		},
		{
			name:      "brushed_titanium",
			color:     [3]float64{0.62, 0.66, 0.71},
			roughness: 0.32,
			metallic:  0.88,
			sub:       m.titanium,
		},
		{
			name:      "emissive_floodlight",
			color:     [3]float64{0.98, 0.96, 0.90},
			emissive:  floodEmissive,
			roughness: 0.18,
			metallic:  0.05,
			sub:       m.floodlight,
		},
		{
			name:      "emissive_beacon",
			color:     beaconCol,
			emissive:  beaconEmissive,
			roughness: 0.15,
			metallic:  0.05,
			sub:       m.beacon,
		},
	}
	return m
}

// --- Build and GLB export pipeline ---

func mdrdBuild(opts mdrdOptions) (*scenemodel.Built, mdrdReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mdrdDefaultStyle
	}
	switch style {
	case "graving", "slipway", "orbital":
	default:
		return nil, mdrdReport{}, fmt.Errorf("gen mesh drydock: unsupported style %q", style)
	}

	width := opts.Width
	if width == 0 {
		width = mdrdDefaultWidth
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mdrdMinWidth || width > mdrdMaxWidth {
		return nil, mdrdReport{}, fmt.Errorf("gen mesh drydock: invalid width %v", width)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = mdrdDefaultDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mdrdMinDepth || depth > mdrdMaxDepth {
		return nil, mdrdReport{}, fmt.Errorf("gen mesh drydock: invalid depth %v", depth)
	}

	height := opts.Height
	if height == 0 {
		height = mdrdDefaultHeight
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mdrdMinHeight || height > mdrdMaxHeight {
		return nil, mdrdReport{}, fmt.Errorf("gen mesh drydock: invalid height %v", height)
	}

	blocks := opts.Blocks
	if blocks == 0 {
		blocks = mdrdDefaultBlocks
	}
	if blocks < mdrdMinBlocks || blocks > mdrdMaxBlocks {
		return nil, mdrdReport{}, fmt.Errorf("gen mesh drydock: blocks must be in [%d, %d], got %d", mdrdMinBlocks, mdrdMaxBlocks, blocks)
	}

	rng := mdrdNewRNG(opts.Seed)
	mats := mdrdNewMats(style)

	switch style {
	case "graving":
		mdrdBuildGraving(mats, rng, width, depth, height, blocks, opts.Gate)
	case "slipway":
		mdrdBuildSlipway(mats, rng, width, depth, height, blocks, opts.Gate)
	case "orbital":
		mdrdBuildOrbital(mats, rng, width, depth, height, blocks, opts.Gate)
	}

	// Ground cleanly on y=0.
	minY := math.Inf(1)
	for _, sl := range mats.slots {
		for _, v := range sl.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sl := range mats.slots {
			for i, v := range sl.sub.positions {
				sl.sub.positions[i].Y = v.Y + shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(mats.slots))
	for _, sl := range mats.slots {
		if len(sl.sub.indices) == 0 || len(sl.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name: sl.name,
				BaseColor: math3d.Vec4{
					X: float32(sl.color[0]),
					Y: float32(sl.color[1]),
					Z: float32(sl.color[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(sl.emissive[0]),
					Y: float32(sl.emissive[1]),
					Z: float32(sl.emissive[2]),
				},
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
			},
		})
	}
	if len(parts) == 0 {
		return nil, mdrdReport{}, errors.New("gen mesh drydock: generated empty mesh")
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("drydock")
	if err := root.AddChild(node); err != nil {
		return nil, mdrdReport{}, fmt.Errorf("gen mesh drydock: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"drydock": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "drydock",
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

	rep := mdrdReport{
		Style:     style,
		Width:     width,
		Depth:     depth,
		Height:    height,
		Blocks:    blocks,
		Gate:      opts.Gate,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: len(parts),
		BoundsMin: mdrdCleanVec3(bMin),
		BoundsMax: mdrdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdrdWriteGLB(outPath string, opts mdrdOptions) (mdrdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdrdReport{}, errors.New("gen mesh drydock: output path is required")
	}

	built, rep, err := mdrdBuild(opts)
	if err != nil {
		return mdrdReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdrdReport{}, fmt.Errorf("gen mesh drydock: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdrdReport{}, fmt.Errorf("gen mesh drydock: mkdir: %w", err)
	}
	if err := mdrdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdrdReport{}, fmt.Errorf("gen mesh drydock: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mdrdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdrydock-*.tmp")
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

func mdrdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}

// --- Style 1: Naval Stepped-Concrete Graving Drydock Basin ---

func mdrdBuildGraving(m *mdrdMats, rng *mdrdRNG, width, depth, height float64, blocks int, gate bool) {
	halfW := width * 0.5
	halfD := depth * 0.5

	floorThick := math.Max(0.8, height*0.11)
	basinH := height - floorThick
	if basinH < 2.2 {
		basinH = 2.2
	}

	// Main basin floor slab with recessed drainage channels along the sides.
	mdrdAddBox(m.concrete, 0, floorThick*0.5, 0, width, floorThick, depth)
	// Raised central keel plinth runway between drainage gutters.
	runwayW := math.Max(2.2, width*0.28)
	gutterH := 0.22
	mdrdAddBox(m.concrete, 0, floorThick+gutterH*0.5, -depth*0.03, runwayW, gutterH, depth*0.86)
	// Steel drainage grates along both gutter channels.
	gutterX := runwayW*0.5 + 0.35
	grateCount := blocks + 2
	for i := 0; i < grateCount; i++ {
		gz := -halfD*0.78 + (float64(i)+0.5)*(depth*0.78)/float64(grateCount)
		mdrdAddBox(m.steel, -gutterX, floorThick+0.04, gz, 0.48, 0.08, 0.72)
		mdrdAddBox(m.steel, gutterX, floorThick+0.04, gz, 0.48, 0.08, 0.72)
	}

	// Terraced stepped-concrete altar walls on port (-X) and starboard (+X).
	tiers := 4
	innerHalfFloor := width * 0.24
	copingDeckW := math.Max(1.6, width*0.14)
	outerHalf := halfW
	tierStepW := (outerHalf - copingDeckW - innerHalfFloor) / float64(tiers)
	tierH := basinH / float64(tiers)

	for _, side := range []float64{-1, 1} {
		for t := 0; t < tiers; t++ {
			innerX := innerHalfFloor + float64(t)*tierStepW
			wallW := outerHalf - innerX
			cx := side * (innerX + wallW*0.5)
			y0 := floorThick + float64(t)*tierH
			mdrdAddBox(m.concrete, cx, y0+tierH*0.5, 0, wallW, tierH, depth)
			// Subtle stepped coping lip on each altar tread.
			lipX := side * (innerX + 0.08)
			mdrdAddBox(m.concrete, lipX, y0+tierH-0.06, 0, 0.16, 0.12, depth*0.99)
		}

		// Coping deck cap slab along the top of the quay wall.
		deckX := side * (outerHalf - copingDeckW*0.5)
		mdrdAddBox(m.concrete, deckX, floorThick+basinH+0.12, 0, copingDeckW+0.25, 0.24, depth+0.2)

		// Outer concrete buttress pilasters along the exterior wall.
		pilasterCount := blocks
		for i := 0; i < pilasterCount; i++ {
			pz := -halfD + (float64(i)+0.5)*depth/float64(pilasterCount)
			mdrdAddBox(m.concrete, side*(outerHalf+0.18), floorThick+basinH*0.5, pz, 0.36, basinH, 0.55)
		}
	}

	// Closed stepped concrete headwall at the -Z end.
	headThick := math.Max(1.8, depth*0.09)
	headZ := -halfD + headThick*0.5
	mdrdAddBox(m.concrete, 0, floorThick+basinH*0.5, headZ, width, basinH, headThick)
	for t := 0; t < tiers; t++ {
		stepDepth := float64(tiers-t) * math.Max(0.45, depth*0.022)
		y0 := floorThick + float64(t)*tierH
		spanW := 2.0 * (innerHalfFloor + float64(t+1)*tierStepW)
		mdrdAddBox(m.concrete, 0, y0+tierH*0.5, -halfD+headThick+stepDepth*0.5, spanW, tierH, stepDepth)
	}
	// Headwall coping cap.
	mdrdAddBox(m.concrete, 0, floorThick+basinH+0.12, headZ, width, 0.24, headThick+0.2)

	// Access staircases descending the terraced altar walls on both sides near mid-aft.
	for _, side := range []float64{-1, 1} {
		stairZ := halfD * 0.28
		stairW := 1.15
		steps := 14
		topX := side * (outerHalf - copingDeckW)
		botX := side * (innerHalfFloor + 0.15)
		for s := 0; s < steps; s++ {
			f := float64(s) / float64(steps-1)
			sx := botX + (topX-botX)*f
			sy := floorThick + 0.15 + (basinH-0.25)*f
			treadW := math.Abs(topX-botX)/float64(steps) + 0.18
			mdrdAddBox(m.concrete, sx, sy, stairZ, treadW, 0.18, stairW)
		}
		// Diagonal steel handrails flanking the stair flight.
		for _, dz := range []float64{-stairW * 0.46, stairW * 0.46} {
			p0 := math3d.Vec3{X: float32(botX), Y: float32(floorThick + 1.05), Z: float32(stairZ + dz)}
			p1 := math3d.Vec3{X: float32(topX), Y: float32(floorThick + basinH + 0.95), Z: float32(stairZ + dz)}
			mdrdAddStrut(m.hazard, p0, p1, 0.045)
			// Vertical stanchions along the stair rail.
			for k := 0; k <= 3; k++ {
				u := float64(k) / 3.0
				px := botX + (topX-botX)*u
				py := floorThick + 0.15 + (basinH-0.25)*u
				mdrdAddBox(m.steel, px, py+0.48, stairZ+dz, 0.06, 0.96, 0.06)
			}
		}
	}

	// Recessed center row of oak-and-concrete keel support blocks & flanking bilge blocks.
	keelStartZ := -halfD + headThick + float64(tiers)*math.Max(0.45, depth*0.022) + 1.2
	keelEndZ := halfD - 3.0
	if keelEndZ <= keelStartZ+1.0 {
		keelEndZ = halfD - 1.5
	}
	keelBaseY := floorThick + gutterH
	for i := 0; i < blocks; i++ {
		t := 0.5
		if blocks > 1 {
			t = float64(i) / float64(blocks-1)
		}
		kz := keelStartZ + t*(keelEndZ-keelStartZ)
		jitterX := rng.rangeFloat(-0.04, 0.04)
		blockW := math.Max(1.0, runwayW*0.52)
		blockD := math.Min(1.05, (keelEndZ-keelStartZ)/float64(blocks)*0.55)
		if blockD < 0.45 {
			blockD = 0.45
		}
		// Concrete plinth base.
		mdrdAddBox(m.concrete, jitterX, keelBaseY+0.26, kz, blockW*1.12, 0.52, blockD*1.1)
		// Lower aged oak cribbing beam.
		mdrdAddBox(m.oak, jitterX, keelBaseY+0.72, kz, blockW*0.95, 0.40, blockD*0.95)
		// Upper oak wedge cap block.
		mdrdAddBox(m.oak, jitterX, keelBaseY+1.06, kz, blockW*0.76, 0.28, blockD*0.80)
		// Steel clamping straps around the oak block.
		mdrdAddBox(m.steel, jitterX-blockW*0.36, keelBaseY+0.88, kz, 0.06, 0.62, blockD*0.86)
		mdrdAddBox(m.steel, jitterX+blockW*0.36, keelBaseY+0.88, kz, 0.06, 0.62, blockD*0.86)

		// Alternating bilge-block support pairs on port and starboard.
		if i%2 == 1 {
			bilgeX := innerHalfFloor * 0.72
			for _, side := range []float64{-1, 1} {
				bx := side * (bilgeX + rng.rangeFloat(-0.06, 0.06))
				mdrdAddBox(m.concrete, bx, floorThick+0.22, kz, 0.85, 0.44, blockD*0.9)
				mdrdAddBox(m.oak, bx, floorThick+0.64, kz, 0.72, 0.40, blockD*0.78)
				mdrdAddBoxRot(m.oak, bx-side*0.04, floorThick+0.96, kz, 0.62, 0.22, blockD*0.70, 0, 0, -side*0.18)
			}
		}
	}

	// Heavy naval steel caisson sea-gate at the +Z seaward end.
	if gate {
		gateZ := halfD - 1.15
		gateSpan := width - copingDeckW*1.4
		gateThick := math.Max(1.05, depth*0.038)
		// Recessed concrete sill & jamb abutments.
		mdrdAddBox(m.concrete, 0, floorThick+0.25, gateZ, gateSpan+0.6, 0.50, gateThick+0.55)
		// Main riveted/plated steel caisson hull.
		mdrdAddBox(m.steel, 0, floorThick+0.45+basinH*0.48, gateZ, gateSpan, basinH*0.96, gateThick)
		// Vertical exterior & interior stiffener ribs.
		ribCount := 7
		for r := 0; r < ribCount; r++ {
			rx := -gateSpan*0.44 + float64(r)*(gateSpan*0.88)/float64(ribCount-1)
			mdrdAddBox(m.steel, rx, floorThick+0.45+basinH*0.48, gateZ+gateThick*0.5+0.09, 0.18, basinH*0.92, 0.18)
			mdrdAddBox(m.steel, rx, floorThick+0.45+basinH*0.48, gateZ-gateThick*0.5-0.09, 0.18, basinH*0.92, 0.18)
		}
		// Horizontal stiffening stringers across the caisson face.
		for _, frac := range []float64{0.25, 0.55, 0.82} {
			sy := floorThick + basinH*frac
			mdrdAddBox(m.steel, 0, sy, gateZ+gateThick*0.5+0.07, gateSpan*0.98, 0.22, 0.14)
		}
		// Upper bridge deck roadway across the caisson top.
		deckY := floorThick + basinH + 0.16
		mdrdAddBox(m.steel, 0, deckY, gateZ, gateSpan+0.8, 0.24, gateThick+0.55)
		// Sluice valve handwheel pedestals on the caisson bridge.
		for _, vx := range []float64{-gateSpan * 0.22, gateSpan * 0.22} {
			mdrdAddCylinder(m.steel,
				math3d.Vec3{X: float32(vx), Y: float32(deckY + 0.12), Z: float32(gateZ)},
				math3d.Vec3{X: float32(vx), Y: float32(deckY + 1.05), Z: float32(gateZ)},
				0.10, 0.08, 10)
			mdrdAddCylinder(m.hazard,
				math3d.Vec3{X: float32(vx), Y: float32(deckY + 1.04), Z: float32(gateZ)},
				math3d.Vec3{X: float32(vx), Y: float32(deckY + 1.12), Z: float32(gateZ)},
				0.28, 0.28, 12)
		}
		// Hazard-yellow handrails across the caisson bridge.
		mdrdAddRailingRun(m.hazard, m.steel,
			math3d.Vec3{X: float32(-gateSpan * 0.48), Y: float32(deckY + 0.12), Z: float32(gateZ + gateThick*0.5 + 0.18)},
			math3d.Vec3{X: float32(gateSpan * 0.48), Y: float32(deckY + 0.12), Z: float32(gateZ + gateThick*0.5 + 0.18)},
			1.05, 6)
		mdrdAddRailingRun(m.hazard, m.steel,
			math3d.Vec3{X: float32(-gateSpan * 0.48), Y: float32(deckY + 0.12), Z: float32(gateZ - gateThick*0.5 - 0.18)},
			math3d.Vec3{X: float32(gateSpan * 0.48), Y: float32(deckY + 0.12), Z: float32(gateZ - gateThick*0.5 - 0.18)},
			1.05, 6)
	}

	// Coping deck hardware: dockside crane rails, heavy mooring bollards, perimeter railings, and floodlight masts.
	copingY := floorThick + basinH + 0.24
	for _, side := range []float64{-1, 1} {
		edgeX := side * (outerHalf - copingDeckW + 0.12)
		// Twin steel dockside crane rails along the outer coping deck.
		railInnerX := side * (outerHalf - copingDeckW*0.58)
		railOuterX := side * (outerHalf - copingDeckW*0.18)
		mdrdAddBox(m.steel, railInnerX, copingY+0.07, 0, 0.12, 0.14, depth*0.96)
		mdrdAddBox(m.steel, railOuterX, copingY+0.07, 0, 0.12, 0.14, depth*0.96)

		// Perimeter hazard-yellow safety railings along the basin coping edge.
		mdrdAddRailingRun(m.hazard, m.steel,
			math3d.Vec3{X: float32(edgeX), Y: float32(copingY), Z: float32(-halfD + 0.6)},
			math3d.Vec3{X: float32(edgeX), Y: float32(copingY), Z: float32(halfD - 1.8)},
			1.05, blocks+1)

		// Heavy cast-iron mooring bollards along the quay.
		bollardX := side * (outerHalf - copingDeckW*0.80)
		bollardCount := 5
		for b := 0; b < bollardCount; b++ {
			bz := -halfD*0.78 + float64(b)*(depth*0.76)/float64(bollardCount-1)
			mdrdAddBox(m.steel, bollardX, copingY+0.06, bz, 0.52, 0.12, 0.52)
			mdrdAddCylinder(m.steel,
				math3d.Vec3{X: float32(bollardX), Y: float32(copingY + 0.12), Z: float32(bz)},
				math3d.Vec3{X: float32(bollardX), Y: float32(copingY + 0.68), Z: float32(bz)},
				0.18, 0.16, 10)
			mdrdAddCylinder(m.steel,
				math3d.Vec3{X: float32(bollardX), Y: float32(copingY + 0.68), Z: float32(bz)},
				math3d.Vec3{X: float32(bollardX), Y: float32(copingY + 0.78), Z: float32(bz)},
				0.24, 0.22, 10)
		}

		// Dockside floodlight stanchion towers with emissive floodlight pods & warning beacons.
		mastX := side * (outerHalf - 0.32)
		for _, mz := range []float64{-halfD * 0.55, 0, halfD * 0.55} {
			mastH := math.Max(3.2, height*0.36)
			mdrdAddCylinder(m.steel,
				math3d.Vec3{X: float32(mastX), Y: float32(copingY), Z: float32(mz)},
				math3d.Vec3{X: float32(mastX), Y: float32(copingY + mastH), Z: float32(mz)},
				0.12, 0.08, 8)
			// Angled floodlight housing facing inward into the basin.
			headX := mastX - side*0.28
			headY := copingY + mastH - 0.12
			mdrdAddBoxRot(m.steel, headX, headY, mz, 0.34, 0.28, 0.62, 0, 0, side*0.42)
			mdrdAddBoxRot(m.floodlight, headX-side*0.14, headY-0.08, mz, 0.08, 0.22, 0.52, 0, 0, side*0.42)
			// Top obstruction beacon.
			mdrdAddCylinder(m.beacon,
				math3d.Vec3{X: float32(mastX), Y: float32(copingY + mastH), Z: float32(mz)},
				math3d.Vec3{X: float32(mastX), Y: float32(copingY + mastH + 0.22), Z: float32(mz)},
				0.08, 0.06, 8)
		}
	}

	// Headwall perimeter safety rail.
	mdrdAddRailingRun(m.hazard, m.steel,
		math3d.Vec3{X: float32(-(outerHalf - copingDeckW + 0.12)), Y: float32(copingY), Z: float32(-halfD + headThick - 0.15)},
		math3d.Vec3{X: float32(outerHalf - copingDeckW + 0.12), Y: float32(copingY), Z: float32(-halfD + headThick - 0.15)},
		1.05, 5)
}

// --- Style 2: Historic Wooden Coastal Shipyard Marine Railway Slipway ---

func mdrdBuildSlipway(m *mdrdMats, rng *mdrdRNG, width, depth, height float64, blocks int, gate bool) {
	halfW := width * 0.5
	halfD := depth * 0.5

	// Inclined masonry/concrete ramp sloping up from seaward (+Z) to upland yard (-Z).
	rampLowY := 0.55
	rampHighY := math.Max(2.2, height*0.36)
	rampSlopeAt := func(z float64) float64 {
		// z = +halfD -> t = 0 (low), z = -halfD -> t = 1 (high)
		t := (halfD - z) / depth
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		return rampLowY + t*(rampHighY-rampLowY)
	}
	slopeAngle := math.Atan2(rampHighY-rampLowY, depth)

	// Stepped masonry foundation under the inclined slipway ways.
	apronSegs := 10
	segD := depth / float64(apronSegs)
	waysW := width * 0.62
	for i := 0; i < apronSegs; i++ {
		zCenter := -halfD + (float64(i)+0.5)*segD
		topY := rampSlopeAt(zCenter)
		mdrdAddBox(m.concrete, 0, topY*0.5, zCenter, waysW, topY, segD+0.04)
	}

	// Heavy parallel timber groundways and iron railway guide rails.
	railOffset := waysW * 0.30
	centerWayY := (rampLowY + rampHighY) * 0.5
	wayLen := math.Hypot(depth, rampHighY-rampLowY)
	for _, rx := range []float64{-railOffset, 0, railOffset} {
		// Longitudinal oak timber way beam.
		mdrdAddBoxRot(m.oak, rx, centerWayY+0.18, 0, 0.42, 0.36, wayLen, slopeAngle, 0, 0)
		// Forged iron rail bar mounted on top of the timber way.
		mdrdAddBoxRot(m.steel, rx, centerWayY+0.42, 0, 0.14, 0.14, wayLen, slopeAngle, 0, 0)
	}

	// Transverse timber cross-ties / sleepers spaced along the slipway.
	sleeperCount := blocks + 4
	for i := 0; i < sleeperCount; i++ {
		f := (float64(i) + 0.5) / float64(sleeperCount)
		sz := -halfD + f*depth
		sy := rampSlopeAt(sz)
		mdrdAddBoxRot(m.oak, 0, sy+0.08, sz, waysW*0.92, 0.18, 0.32, slopeAngle, 0, 0)
	}

	// Iron-wheeled ship-cradle carriage positioned along the middle of the slipway.
	cradleLen := depth * 0.46
	cradleW := waysW * 0.86
	cradleCenterZ := depth * 0.04
	cradleBaseY := rampSlopeAt(cradleCenterZ) + 0.50

	// Carriage flanged iron wheels & axles riding on the three rails.
	axleCount := blocks
	if axleCount > 12 {
		axleCount = 12
	}
	for i := 0; i < axleCount; i++ {
		f := 0.5
		if axleCount > 1 {
			f = float64(i)/float64(axleCount-1) - 0.5
		}
		az := cradleCenterZ + f*(cradleLen*0.88)
		ay := rampSlopeAt(az) + 0.72
		// Transverse iron axle bar.
		mdrdAddCylinder(m.steel,
			math3d.Vec3{X: float32(-railOffset - 0.25), Y: float32(ay), Z: float32(az)},
			math3d.Vec3{X: float32(railOffset + 0.25), Y: float32(ay), Z: float32(az)},
			0.07, 0.07, 8)
		for _, rx := range []float64{-railOffset, 0, railOffset} {
			// Flanged iron rail wheel.
			mdrdAddCylinder(m.steel,
				math3d.Vec3{X: float32(rx - 0.10), Y: float32(ay), Z: float32(az)},
				math3d.Vec3{X: float32(rx + 0.10), Y: float32(ay), Z: float32(az)},
				0.26, 0.26, 12)
		}
	}

	// Longitudinal oak cradle runners & transverse cross-beams.
	cradleDeckY := cradleBaseY + 0.56
	for _, rx := range []float64{-railOffset, 0, railOffset} {
		mdrdAddBoxRot(m.oak, rx, cradleDeckY, cradleCenterZ, 0.44, 0.42, cradleLen, slopeAngle, 0, 0)
	}
	for i := 0; i < blocks; i++ {
		f := 0.5
		if blocks > 1 {
			f = float64(i)/float64(blocks-1) - 0.5
		}
		bz := cradleCenterZ + f*(cradleLen*0.90)
		by := rampSlopeAt(bz) + 1.24
		// Transverse timber cross-beam.
		mdrdAddBoxRot(m.oak, 0, by, bz, cradleW, 0.34, 0.42, slopeAngle, 0, 0)
		// Central oak keel-block cribbing on the cradle.
		jitter := rng.rangeFloat(-0.03, 0.03)
		mdrdAddBoxRot(m.oak, jitter, by+0.36, bz, 0.95, 0.40, 0.46, slopeAngle, 0, 0)
		mdrdAddBoxRot(m.oak, jitter, by+0.68, bz, 0.72, 0.26, 0.38, slopeAngle, 0, 0)
		// Angled timber bilge-shoring props / poppets on both sides.
		propH := math.Max(2.2, height*0.34)
		for _, side := range []float64{-1, 1} {
			footX := side * (cradleW * 0.44)
			topX := side * (cradleW * 0.26)
			pFoot := math3d.Vec3{X: float32(footX), Y: float32(by + 0.16), Z: float32(bz)}
			pTop := math3d.Vec3{X: float32(topX), Y: float32(by + propH), Z: float32(bz)}
			mdrdAddStrut(m.oak, pFoot, pTop, 0.12)
			// Outer diagonal brace strut.
			pBraceFoot := math3d.Vec3{X: float32(side * (cradleW * 0.48)), Y: float32(by + 0.14), Z: float32(bz)}
			pBraceMid := math3d.Vec3{X: float32(side * (cradleW * 0.34)), Y: float32(by + propH*0.62), Z: float32(bz)}
			mdrdAddStrut(m.oak, pBraceFoot, pBraceMid, 0.08)
			// Iron shoring bracket & timber pad at top of prop.
			mdrdAddBoxRot(m.steel, topX, by+propH, bz, 0.28, 0.24, 0.36, 0, 0, -side*0.32)
		}
	}

	// Flanking wooden catwalk piers on port and starboard with pilings, bollards, and floodlight posts.
	pierW := (width - waysW) * 0.44
	if pierW < 1.3 {
		pierW = 1.3
	}
	pierDeckY := rampHighY * 0.72
	for _, side := range []float64{-1, 1} {
		pierX := side * (halfW - pierW*0.5)
		// Planked timber pier deck.
		mdrdAddBox(m.oak, pierX, pierDeckY, 0, pierW, 0.24, depth*0.94)
		// Timber pilings supporting the pier down to y=0.
		pileCount := 6
		for p := 0; p < pileCount; p++ {
			pz := -halfD*0.86 + float64(p)*(depth*0.86)/float64(pileCount-1)
			for _, dx := range []float64{-pierW * 0.36, pierW * 0.36} {
				mdrdAddCylinder(m.oak,
					math3d.Vec3{X: float32(pierX + dx), Y: 0, Z: float32(pz)},
					math3d.Vec3{X: float32(pierX + dx), Y: float32(pierDeckY + 0.35), Z: float32(pz)},
					0.16, 0.15, 8)
			}
			// Cross-bracing timber stringer.
			mdrdAddBox(m.oak, pierX, pierDeckY-0.25, pz, pierW*0.92, 0.22, 0.22)
		}
		// Outer safety railing along the catwalk pier.
		railX := side * (halfW - 0.14)
		mdrdAddRailingRun(m.hazard, m.steel,
			math3d.Vec3{X: float32(railX), Y: float32(pierDeckY + 0.12), Z: float32(-halfD * 0.88)},
			math3d.Vec3{X: float32(railX), Y: float32(pierDeckY + 0.12), Z: float32(halfD * 0.88)},
			1.0, 7)

		// Shipyard lamp posts with emissive warm floodlights.
		for _, lz := range []float64{-halfD * 0.45, halfD * 0.45} {
			postH := math.Max(2.8, height*0.35)
			postX := side * (halfW - pierW*0.25)
			mdrdAddCylinder(m.oak,
				math3d.Vec3{X: float32(postX), Y: float32(pierDeckY + 0.12), Z: float32(lz)},
				math3d.Vec3{X: float32(postX), Y: float32(pierDeckY + postH), Z: float32(lz)},
				0.10, 0.08, 8)
			mdrdAddBox(m.steel, postX-side*0.32, pierDeckY+postH-0.12, lz, 0.52, 0.14, 0.24)
			mdrdAddBox(m.floodlight, postX-side*0.44, pierDeckY+postH-0.24, lz, 0.28, 0.14, 0.22)
		}
	}

	// Upland timber-and-steel winch house & heavy haul chains at -Z.
	if gate {
		houseW := math.Min(waysW*0.78, 7.2)
		houseD := math.Max(3.2, depth*0.13)
		houseH := math.Max(3.2, height*0.42)
		houseZ := -halfD + houseD*0.52
		baseY := rampHighY
		// Masonry foundation plinth.
		mdrdAddBox(m.concrete, 0, baseY*0.5, houseZ, houseW+0.6, baseY, houseD+0.5)
		// Timber winch house walls (open-fronted towards the slipway).
		wallT := 0.24
		mdrdAddBox(m.oak, 0, baseY+houseH*0.5, houseZ-houseD*0.5+wallT*0.5, houseW, houseH, wallT)
		mdrdAddBox(m.oak, -houseW*0.5+wallT*0.5, baseY+houseH*0.5, houseZ, wallT, houseH, houseD)
		mdrdAddBox(m.oak, houseW*0.5-wallT*0.5, baseY+houseH*0.5, houseZ, wallT, houseH, houseD)
		// Pitched naval-steel corrugated roof.
		roofPitch := 0.34
		roofSlopeW := houseW*0.56 + 0.35
		mdrdAddBoxRot(m.steel, -houseW*0.26, baseY+houseH+0.42, houseZ, roofSlopeW, 0.16, houseD+0.5, 0, 0, roofPitch)
		mdrdAddBoxRot(m.steel, houseW*0.26, baseY+houseH+0.42, houseZ, roofSlopeW, 0.16, houseD+0.5, 0, 0, -roofPitch)

		// Heavy iron winding drum & twin gearwheels inside the winch house.
		drumY := baseY + 1.15
		drumZ := houseZ + houseD*0.12
		mdrdAddCylinder(m.steel,
			math3d.Vec3{X: float32(-houseW * 0.28), Y: float32(drumY), Z: float32(drumZ)},
			math3d.Vec3{X: float32(houseW * 0.28), Y: float32(drumY), Z: float32(drumZ)},
			0.55, 0.55, 14)
		for _, gx := range []float64{-houseW * 0.31, houseW * 0.31} {
			mdrdAddCylinder(m.steel,
				math3d.Vec3{X: float32(gx - 0.08), Y: float32(drumY), Z: float32(drumZ)},
				math3d.Vec3{X: float32(gx + 0.08), Y: float32(drumY), Z: float32(drumZ)},
				0.88, 0.88, 16)
		}
		// Warning beacon on roof peak.
		mdrdAddCylinder(m.beacon,
			math3d.Vec3{X: 0, Y: float32(baseY + houseH + 0.92), Z: float32(houseZ + houseD*0.42)},
			math3d.Vec3{X: 0, Y: float32(baseY + houseH + 1.22), Z: float32(houseZ + houseD*0.42)},
			0.11, 0.09, 8)

		// Twin taut heavy haul chains running from the winch drum down to the cradle drawbar.
		cradleFrontZ := cradleCenterZ - cradleLen*0.46
		cradleFrontY := rampSlopeAt(cradleFrontZ) + 1.15
		for _, cx := range []float64{-0.42, 0.42} {
			pStart := math3d.Vec3{X: float32(cx), Y: float32(drumY - 0.25), Z: float32(drumZ + 0.4)}
			pEnd := math3d.Vec3{X: float32(cx), Y: float32(cradleFrontY), Z: float32(cradleFrontZ)}
			mdrdAddStrut(m.steel, pStart, pEnd, 0.07)
		}
		// Cradle drawbar yoke.
		mdrdAddBox(m.steel, 0, cradleFrontY, cradleFrontZ, 1.2, 0.22, 0.28)
	}
}

// --- Style 3: Sci-Fi Orbital Starship Repair Drydock Truss Gantry Frame ---

func mdrdBuildOrbital(m *mdrdMats, rng *mdrdRNG, width, depth, height float64, blocks int, gate bool) {
	halfW := width * 0.5
	halfD := depth * 0.5
	cy := height * 0.52

	// Octagonal ring geometry parameters (outer & inner structural truss chords).
	rxOut := halfW * 0.96
	ryOut := height * 0.46
	trussThick := math.Max(0.85, math.Min(width, height)*0.11)
	rxIn := rxOut - trussThick
	ryIn := ryOut - trussThick

	octPt := func(idx int, rx, ry, z float64) math3d.Vec3 {
		// 8 vertices oriented with flat top, flat bottom, and flat vertical sides.
		ang := (float64(idx) + 0.5) * (2.0 * math.Pi / 8.0)
		return math3d.Vec3{
			X: float32(math.Cos(ang) * rx),
			Y: float32(cy + math.Sin(ang)*ry),
			Z: float32(z),
		}
	}

	// Open octagonal structural lattice ribs spaced along Z.
	ribCount := blocks
	ribZs := make([]float64, ribCount)
	for i := 0; i < ribCount; i++ {
		t := 0.5
		if ribCount > 1 {
			t = float64(i) / float64(ribCount-1)
		}
		rz := -halfD*0.92 + t*(depth*0.92)
		ribZs[i] = rz

		for v := 0; v < 8; v++ {
			nv := (v + 1) % 8
			o0 := octPt(v, rxOut, ryOut, rz)
			o1 := octPt(nv, rxOut, ryOut, rz)
			i0 := octPt(v, rxIn, ryIn, rz)
			i1 := octPt(nv, rxIn, ryIn, rz)

			// Outer & inner titanium truss chords.
			mdrdAddStrut(m.titanium, o0, o1, 0.18)
			mdrdAddStrut(m.titanium, i0, i1, 0.14)
			// Radial bulkhead web struts and diagonal Warren-truss bracing.
			mdrdAddStrut(m.steel, i0, o0, 0.12)
			mdrdAddStrut(m.steel, i0, o1, 0.085)
			mdrdAddStrut(m.steel, o0, i1, 0.085)

			// Armored corner gusset node plates.
			mdrdAddBox(m.titanium, float64(o0.X), float64(o0.Y), rz, 0.44, 0.44, 0.44)
		}

		// Emissive alignment beacon pods on the entry (+Z) and exit (-Z) ribs and every third rib.
		if i == 0 || i == ribCount-1 || i%3 == 0 {
			for _, v := range []int{0, 3, 4, 7} {
				p := octPt(v, rxIn*0.95, ryIn*0.95, rz)
				mdrdAddBox(m.beacon, float64(p.X), float64(p.Y), rz, 0.24, 0.24, 0.52)
			}
		}

		// High-intensity floodlight pods mounted along the upper inner chords.
		for _, v := range []int{1, 2} {
			p := octPt(v, rxIn*0.94, ryIn*0.94, rz)
			mdrdAddBox(m.steel, float64(p.X), float64(p.Y), rz, 0.58, 0.26, 0.42)
			mdrdAddBox(m.floodlight, float64(p.X), float64(p.Y)-0.15, rz, 0.46, 0.10, 0.34)
		}
	}

	// Longitudinal spine girders connecting all octagonal ribs at each of the 8 corners.
	for v := 0; v < 8; v++ {
		pStartOut := octPt(v, rxOut, ryOut, ribZs[0])
		pEndOut := octPt(v, rxOut, ryOut, ribZs[ribCount-1])
		mdrdAddStrut(m.titanium, pStartOut, pEndOut, 0.20)

		pStartIn := octPt(v, rxIn, ryIn, ribZs[0])
		pEndIn := octPt(v, rxIn, ryIn, ribZs[ribCount-1])
		mdrdAddStrut(m.steel, pStartIn, pEndIn, 0.13)

		// Longitudinal X-bracing between adjacent ribs on alternate facets.
		for i := 0; i < ribCount-1; i++ {
			if (i+v)%2 == 0 {
				a := octPt(v, rxOut, ryOut, ribZs[i])
				b := octPt(v, rxIn, ryIn, ribZs[i+1])
				mdrdAddStrut(m.steel, a, b, 0.075)
			}
		}
	}

	// Heavy lower keel-docking spine deck & glowing alignment strips along the bottom bay floor.
	bottomY := cy - ryOut*math.Cos(math.Pi/8.0)
	spineW := rxIn * 0.72
	mdrdAddBox(m.titanium, 0, bottomY+0.28, 0, spineW, 0.56, depth*0.95)
	// Hazard-yellow safety bumper strips flanking the docking spine.
	mdrdAddBox(m.hazard, -spineW*0.46, bottomY+0.60, 0, 0.22, 0.14, depth*0.92)
	mdrdAddBox(m.hazard, spineW*0.46, bottomY+0.60, 0, 0.22, 0.14, depth*0.92)
	// Center glowing docking guideway light strip.
	mdrdAddBox(m.beacon, 0, bottomY+0.60, 0, 0.26, 0.10, depth*0.90)

	// Exterior radiator / sensor fins protruding from the upper outer shoulders.
	finCount := 4
	for f := 0; f < finCount; f++ {
		fz := -halfD*0.65 + float64(f)*(depth*1.30/float64(finCount-1))*0.5
		for _, side := range []float64{-1, 1} {
			mdrdAddBoxRot(m.steel, side*(rxOut+0.65), cy+ryOut*0.35, fz, 1.35, 0.10, 1.85, 0, 0, side*0.28)
		}
	}

	// Articulated robotic welding / umbilical service arms along both interior side rails.
	armPairs := (blocks + 1) / 2
	if armPairs < 2 {
		armPairs = 2
	}
	if armPairs > 8 {
		armPairs = 8
	}
	for i := 0; i < armPairs; i++ {
		f := (float64(i) + 0.5) / float64(armPairs)
		az := -halfD*0.76 + f*(depth*0.76)
		for _, side := range []float64{-1, 1} {
			mountX := side * (rxIn * 0.90)
			mountY := cy + rng.rangeFloat(-ryIn*0.28, ryIn*0.28)
			// Shoulder swivel carriage on the inner rail.
			mdrdAddBox(m.hazard, mountX, mountY, az, 0.45, 0.52, 0.58)
			// Upper boom angled inward and slightly up/down.
			elbowX := mountX - side*rng.rangeFloat(rxIn*0.28, rxIn*0.42)
			elbowY := mountY + rng.rangeFloat(-0.65, 0.85)
			elbowZ := az + rng.rangeFloat(-0.45, 0.45)
			p0 := math3d.Vec3{X: float32(mountX), Y: float32(mountY), Z: float32(az)}
			p1 := math3d.Vec3{X: float32(elbowX), Y: float32(elbowY), Z: float32(elbowZ)}
			mdrdAddStrut(m.titanium, p0, p1, 0.11)
			mdrdAddCylinder(m.hazard,
				math3d.Vec3{X: float32(elbowX), Y: float32(elbowY - 0.16), Z: float32(elbowZ)},
				math3d.Vec3{X: float32(elbowX), Y: float32(elbowY + 0.16), Z: float32(elbowZ)},
				0.18, 0.18, 10)
			// Forearm reaching toward the central starship repair volume.
			tipX := elbowX - side*rng.rangeFloat(rxIn*0.18, rxIn*0.30)
			tipY := elbowY + rng.rangeFloat(-0.55, 0.45)
			tipZ := elbowZ + rng.rangeFloat(-0.35, 0.35)
			p2 := math3d.Vec3{X: float32(tipX), Y: float32(tipY), Z: float32(tipZ)}
			mdrdAddStrut(m.steel, p1, p2, 0.08)
			// Glowing plasma welding emitter tip.
			mdrdAddBox(m.beacon, tipX, tipY, tipZ, 0.18, 0.18, 0.22)
		}
	}

	// Forward armored docking collar & crown command observation pod at -Z.
	if gate {
		collarZ := -halfD * 0.96
		// Heavy armored bulkhead ring around the forward aperture.
		for v := 0; v < 8; v++ {
			nv := (v + 1) % 8
			o0 := octPt(v, rxOut*1.04, ryOut*1.04, collarZ)
			o1 := octPt(nv, rxOut*1.04, ryOut*1.04, collarZ)
			mdrdAddStrut(m.titanium, o0, o1, 0.38)
		}
		// Central docking ring & radial pressure-lock arms.
		ringR := math.Min(rxIn, ryIn) * 0.34
		ringSegs := 12
		for s := 0; s < ringSegs; s++ {
			a0 := float64(s) * 2.0 * math.Pi / float64(ringSegs)
			a1 := float64(s+1) * 2.0 * math.Pi / float64(ringSegs)
			q0 := math3d.Vec3{X: float32(math.Cos(a0) * ringR), Y: float32(cy + math.Sin(a0)*ringR), Z: float32(collarZ)}
			q1 := math3d.Vec3{X: float32(math.Cos(a1) * ringR), Y: float32(cy + math.Sin(a1)*ringR), Z: float32(collarZ)}
			mdrdAddStrut(m.steel, q0, q1, 0.22)
		}
		for _, v := range []int{0, 2, 4, 6} {
			outer := octPt(v, rxIn, ryIn, collarZ)
			ang := (float64(v) + 0.5) * (2.0 * math.Pi / 8.0)
			inner := math3d.Vec3{
				X: float32(math.Cos(ang) * ringR),
				Y: float32(cy + math.Sin(ang)*ringR),
				Z: float32(collarZ),
			}
			mdrdAddStrut(m.titanium, inner, outer, 0.20)
		}
		// Glowing docking bullseye ring beacon.
		mdrdAddBox(m.beacon, 0, cy, collarZ+0.24, ringR*0.65, 0.16, 0.16)
		mdrdAddBox(m.beacon, 0, cy, collarZ+0.24, 0.16, ringR*0.65, 0.16)

		// Command observation pod mounted atop the crown spine.
		crownY := cy + ryOut*math.Cos(math.Pi/8.0)
		podW := math.Max(2.6, width*0.20)
		podH := math.Max(1.6, height*0.16)
		podD := math.Max(3.6, depth*0.14)
		mdrdAddBox(m.titanium, 0, crownY+podH*0.5+0.2, collarZ+podD*0.55, podW, podH, podD)
		// Illuminated observation viewport facing down the bay (+Z).
		mdrdAddBox(m.floodlight, 0, crownY+podH*0.55+0.2, collarZ+podD*1.05+0.02, podW*0.76, podH*0.36, 0.10)
		// Twin comms antenna masts atop the command pod.
		for _, ax := range []float64{-podW * 0.32, podW * 0.32} {
			mdrdAddCylinder(m.steel,
				math3d.Vec3{X: float32(ax), Y: float32(crownY + podH + 0.2), Z: float32(collarZ + podD*0.4)},
				math3d.Vec3{X: float32(ax), Y: float32(crownY + podH + 1.8), Z: float32(collarZ + podD*0.4)},
				0.06, 0.03, 6)
			mdrdAddBox(m.beacon, ax, crownY+podH+1.85, collarZ+podD*0.4, 0.14, 0.14, 0.14)
		}
	}
}

// --- Shared architectural helpers ---

func mdrdAddRailingRun(railSub, postSub *mdrdSubmesh, p0, p1 math3d.Vec3, height float64, posts int) {
	if posts < 2 {
		posts = 2
	}
	for i := 0; i < posts; i++ {
		t := float64(i) / float64(posts-1)
		px := float64(p0.X) + (float64(p1.X)-float64(p0.X))*t
		py := float64(p0.Y) + (float64(p1.Y)-float64(p0.Y))*t
		pz := float64(p0.Z) + (float64(p1.Z)-float64(p0.Z))*t
		mdrdAddBox(postSub, px, py+height*0.5, pz, 0.06, height, 0.06)
	}
	top0 := math3d.Vec3{X: p0.X, Y: p0.Y + float32(height), Z: p0.Z}
	top1 := math3d.Vec3{X: p1.X, Y: p1.Y + float32(height), Z: p1.Z}
	mid0 := math3d.Vec3{X: p0.X, Y: p0.Y + float32(height*0.52), Z: p0.Z}
	mid1 := math3d.Vec3{X: p1.X, Y: p1.Y + float32(height*0.52), Z: p1.Z}
	mdrdAddStrut(railSub, top0, top1, 0.038)
	mdrdAddStrut(railSub, mid0, mid1, 0.028)
}

// --- Low-level geometry primitives ---

func mdrdAddTri(sub *mdrdSubmesh, a, b, c math3d.Vec3, ua, ub, uc math3d.Vec2) {
	abx, aby, abz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
	acx, acy, acz := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
	nx := aby*acz - abz*acy
	ny := abz*acx - abx*acz
	nz := abx*acy - aby*acx
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-8 || math.IsNaN(l) || math.IsInf(l, 0) {
		return
	}
	n := math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)}

	base := uint32(len(sub.positions))
	sub.positions = append(sub.positions, a, b, c)
	sub.normals = append(sub.normals, n, n, n)
	sub.uvs = append(sub.uvs, ua, ub, uc)
	sub.indices = append(sub.indices, base, base+1, base+2)
}

func mdrdAddQuad(sub *mdrdSubmesh, a, b, c, d math3d.Vec3, uScale, vScale float32) {
	ua := math3d.Vec2{X: 0, Y: 0}
	ub := math3d.Vec2{X: uScale, Y: 0}
	uc := math3d.Vec2{X: uScale, Y: vScale}
	ud := math3d.Vec2{X: 0, Y: vScale}
	mdrdAddTri(sub, a, b, c, ua, ub, uc)
	mdrdAddTri(sub, a, c, d, ua, uc, ud)
}

func mdrdAddBox(sub *mdrdSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mdrdAddBoxRot(sub, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mdrdAddBoxRot(sub *mdrdSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cxr, sxr := math.Cos(rx), math.Sin(rx)
	cyr, syr := math.Cos(ry), math.Sin(ry)
	czr, szr := math.Cos(rz), math.Sin(rz)

	pt := func(x, y, z float64) math3d.Vec3 {
		// Z -> X -> Y Euler rotation.
		x1 := x*czr - y*szr
		y1 := x*szr + y*czr
		z1 := z

		y2 := y1*cxr - z1*sxr
		z2 := y1*sxr + z1*cxr
		x2 := x1

		x3 := x2*cyr + z2*syr
		z3 := -x2*syr + z2*cyr
		y3 := y2

		return math3d.Vec3{X: float32(cx + x3), Y: float32(cy + y3), Z: float32(cz + z3)}
	}

	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	mdrdAddQuad(sub, p001, p101, p111, p011, float32(sx), float32(sy)) // +Z
	mdrdAddQuad(sub, p100, p000, p010, p110, float32(sx), float32(sy)) // -Z
	mdrdAddQuad(sub, p101, p100, p110, p111, float32(sz), float32(sy)) // +X
	mdrdAddQuad(sub, p000, p001, p011, p010, float32(sz), float32(sy)) // -X
	mdrdAddQuad(sub, p011, p111, p110, p010, float32(sx), float32(sz)) // +Y
	mdrdAddQuad(sub, p000, p100, p101, p001, float32(sx), float32(sz)) // -Y
}

func mdrdAddStrut(sub *mdrdSubmesh, p0, p1 math3d.Vec3, halfWidth float64) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-5 || halfWidth <= 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	var ux, uy, uz float64
	if math.Abs(ay) < 0.9 {
		ux, uy, uz = -az, 0, ax
	} else {
		ux, uy, uz = 1, 0, 0
	}
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	corner := func(base math3d.Vec3, su, sv float64) math3d.Vec3 {
		return math3d.Vec3{
			X: base.X + float32(halfWidth*(su*ux+sv*vx)),
			Y: base.Y + float32(halfWidth*(su*uy+sv*vy)),
			Z: base.Z + float32(halfWidth*(su*uz+sv*vz)),
		}
	}

	b0 := corner(p0, -1, -1)
	b1 := corner(p0, 1, -1)
	b2 := corner(p0, 1, 1)
	b3 := corner(p0, -1, 1)

	t0 := corner(p1, -1, -1)
	t1 := corner(p1, 1, -1)
	t2 := corner(p1, 1, 1)
	t3 := corner(p1, -1, 1)

	uvLen := float32(length)
	uvW := float32(halfWidth * 2)
	mdrdAddQuad(sub, b0, b1, t1, t0, uvW, uvLen)
	mdrdAddQuad(sub, b1, b2, t2, t1, uvW, uvLen)
	mdrdAddQuad(sub, b2, b3, t3, t2, uvW, uvLen)
	mdrdAddQuad(sub, b3, b0, t0, t3, uvW, uvLen)
	mdrdAddQuad(sub, b3, b2, b1, b0, uvW, uvW)
	mdrdAddQuad(sub, t0, t1, t2, t3, uvW, uvW)
}

func mdrdAddCylinder(sub *mdrdSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	var ux, uy, uz float64
	if math.Abs(ay) < 0.9 {
		ux, uy, uz = -az, 0, ax
	} else {
		ux, uy, uz = 1, 0, 0
	}
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	ringPt := func(base math3d.Vec3, r, ang float64) math3d.Vec3 {
		c, s := math.Cos(ang), math.Sin(ang)
		return math3d.Vec3{
			X: base.X + float32(r*(c*ux+s*vx)),
			Y: base.Y + float32(r*(c*uy+s*vy)),
			Z: base.Z + float32(r*(c*uz+s*vz)),
		}
	}

	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		b0 := ringPt(p0, r0, a0)
		b1 := ringPt(p0, r0, a1)
		t0 := ringPt(p1, r1, a0)
		t1 := ringPt(p1, r1, a1)

		mdrdAddQuad(sub, b1, b0, t0, t1, 1, 1)
		if r0 > 1e-5 {
			mdrdAddTri(sub, b0, b1, p0, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 0.5})
		}
		if r1 > 1e-5 {
			mdrdAddTri(sub, t1, t0, p1, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 0.5})
		}
	}
}
