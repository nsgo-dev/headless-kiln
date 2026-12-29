package meshfl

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
	mwbnDefaultStyle  = "heraldic"
	mwbnDefaultWidth  = 1.1
	mwbnDefaultDepth  = 0.55
	mwbnDefaultHeight = 3.0
	mwbnDefaultWind   = 0.45
	mwbnDefaultSeed   = int64(1)
)

// mwbnCommand builds the heraldic, tribal and samurai styles of kiln gen mesh flag, the models kiln gen mesh warbanner made before it was merged into flag.
var mwbnCommand = &clikit.Command{
	Name:   "meshflag",
	Define: mwbnDefine,
}

type mwbnOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Wind   float64
	Seed   int64
}

type mwbnReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Wind      float64    `json:"wind"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwbnResult struct {
	clikit.Result
	mwbnReport
}

func mwbnDefaultOptions() mwbnOptions {
	return mwbnOptions{
		Style:  mwbnDefaultStyle,
		Width:  mwbnDefaultWidth,
		Depth:  mwbnDefaultDepth,
		Height: mwbnDefaultHeight,
		Wind:   mwbnDefaultWind,
		Seed:   mwbnDefaultSeed,
	}
}

func mwbnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mwbnDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		wind    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "war banner `style`: heraldic, tribal, or samurai")
	fs.Float64Var(&width, "width", defaults.Width, "overall banner or crossbar `width` in meters (0.4..3.0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "base stand `depth` in meters (0.25..2.0)")
	fs.Float64Var(&height, "height", defaults.Height, "total standard `height` in meters (1.5..6.0)")
	fs.Float64Var(&wind, "wave", defaults.Wind, "cloth billow and wave `intensity` (0.0..1.0)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for cloth ripples, battle wear, and trophy variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh flag takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh flag needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mwbnValidStyle(styleNorm) {
			return clikit.Usagef("-style must be heraldic, tribal, or samurai, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0.4 || width > 3.0 {
			return clikit.Usagef("-width must be in [0.4, 3.0], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0.25 || depth > 2.0 {
			return clikit.Usagef("-depth must be in [0.25, 2.0], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 1.5 || height > 6.0 {
			return clikit.Usagef("-height must be in [1.5, 6.0], got %v", height)
		}
		if math.IsNaN(wind) || math.IsInf(wind, 0) || wind < 0.0 || wind > 1.0 {
			return clikit.Usagef("-wave must be in [0.0, 1.0], got %v", wind)
		}

		opts := mwbnOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Wind:   wind,
			Seed:   seed,
		}

		rep, err := mwbnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwbnResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshflag"},
			mwbnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2fm, depth=%.2fm, height=%.2fm, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwbnValidStyle(s string) bool {
	switch s {
	case "heraldic", "tribal", "samurai":
		return true
	default:
		return false
	}
}

// =============================================================================
// Materials & Builder State
// =============================================================================

type mwbnSlot int

const (
	mwbnSlotWood mwbnSlot = iota
	mwbnSlotIron
	mwbnSlotGold
	mwbnSlotFabricPrimary
	mwbnSlotFabricAccent
	mwbnSlotLeather
	mwbnSlotStone
	mwbnSlotBone
	mwbnSlotCount
)

type mwbnMatSpec struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
}

func mwbnPaletteForStyle(style string) [mwbnSlotCount]mwbnMatSpec {
	switch style {
	case "tribal":
		return [mwbnSlotCount]mwbnMatSpec{
			mwbnSlotWood:          {name: "warbanner_tribal_timber", color: mwbnHexLinear(0x46, 0x30, 0x20), roughness: 0.86, metallic: 0.02},
			mwbnSlotIron:          {name: "warbanner_forged_iron", color: mwbnHexLinear(0x28, 0x2a, 0x2e), roughness: 0.48, metallic: 0.86},
			mwbnSlotGold:          {name: "warbanner_tarnished_bronze", color: mwbnHexLinear(0x9a, 0x72, 0x34), roughness: 0.38, metallic: 0.82},
			mwbnSlotFabricPrimary: {name: "warbanner_warcloth_crimson", color: mwbnHexLinear(0x6e, 0x1b, 0x18), roughness: 0.90, metallic: 0.02},
			mwbnSlotFabricAccent:  {name: "warbanner_warcloth_ochre", color: mwbnHexLinear(0x8a, 0x56, 0x24), roughness: 0.88, metallic: 0.02},
			mwbnSlotLeather:       {name: "warbanner_rawhide_leather", color: mwbnHexLinear(0x4c, 0x2e, 0x1c), roughness: 0.82, metallic: 0.03},
			mwbnSlotStone:         {name: "warbanner_cairn_basalt", color: mwbnHexLinear(0x3a, 0x3c, 0x40), roughness: 0.92, metallic: 0.02},
			mwbnSlotBone:          {name: "warbanner_weathered_bone", color: mwbnHexLinear(0xd8, 0xc9, 0xaa), roughness: 0.72, metallic: 0.02},
		}
	case "samurai":
		return [mwbnSlotCount]mwbnMatSpec{
			mwbnSlotWood:          {name: "warbanner_seasoned_bamboo", color: mwbnHexLinear(0xa8, 0x86, 0x44), roughness: 0.56, metallic: 0.02},
			mwbnSlotIron:          {name: "warbanner_lacquered_iron", color: mwbnHexLinear(0x1c, 0x1d, 0x22), roughness: 0.34, metallic: 0.72},
			mwbnSlotGold:          {name: "warbanner_burnished_brass", color: mwbnHexLinear(0xdc, 0xb0, 0x3c), roughness: 0.26, metallic: 0.90},
			mwbnSlotFabricPrimary: {name: "warbanner_indigo_silk", color: mwbnHexLinear(0x1c, 0x2d, 0x56), roughness: 0.68, metallic: 0.04},
			mwbnSlotFabricAccent:  {name: "warbanner_vermilion_silk", color: mwbnHexLinear(0xb6, 0x26, 0x20), roughness: 0.66, metallic: 0.04},
			mwbnSlotLeather:       {name: "warbanner_braided_cord", color: mwbnHexLinear(0x3a, 0x24, 0x18), roughness: 0.80, metallic: 0.02},
			mwbnSlotStone:         {name: "warbanner_stand_cedar", color: mwbnHexLinear(0x48, 0x2e, 0x1e), roughness: 0.74, metallic: 0.02},
			mwbnSlotBone:          {name: "warbanner_ivory_trim", color: mwbnHexLinear(0xe2, 0xd8, 0xc2), roughness: 0.64, metallic: 0.02},
		}
	default: // heraldic
		return [mwbnSlotCount]mwbnMatSpec{
			mwbnSlotWood:          {name: "warbanner_aged_oak", color: mwbnHexLinear(0x4e, 0x34, 0x22), roughness: 0.78, metallic: 0.02},
			mwbnSlotIron:          {name: "warbanner_forged_iron", color: mwbnHexLinear(0x2d, 0x31, 0x38), roughness: 0.42, metallic: 0.86},
			mwbnSlotGold:          {name: "warbanner_burnished_gold", color: mwbnHexLinear(0xdc, 0xaa, 0x32), roughness: 0.24, metallic: 0.92},
			mwbnSlotFabricPrimary: {name: "warbanner_royal_crimson", color: mwbnHexLinear(0x8c, 0x16, 0x1e), roughness: 0.84, metallic: 0.02},
			mwbnSlotFabricAccent:  {name: "warbanner_heraldic_navy", color: mwbnHexLinear(0x1a, 0x2b, 0x52), roughness: 0.84, metallic: 0.02},
			mwbnSlotLeather:       {name: "warbanner_grip_leather", color: mwbnHexLinear(0x3c, 0x22, 0x14), roughness: 0.76, metallic: 0.03},
			mwbnSlotStone:         {name: "warbanner_carved_stone", color: mwbnHexLinear(0x6c, 0x6e, 0x72), roughness: 0.90, metallic: 0.02},
			mwbnSlotBone:          {name: "warbanner_ivory_accent", color: mwbnHexLinear(0xe0, 0xd4, 0xbc), roughness: 0.70, metallic: 0.02},
		}
	}
}

type mwbnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mwbnBuilder struct {
	subs [mwbnSlotCount]mwbnSubmesh
	rng  *mwbnRNG
}

func mwbnNewBuilder(seed int64) *mwbnBuilder {
	return &mwbnBuilder{
		rng: mwbnNewRNG(seed),
	}
}

func (b *mwbnBuilder) sub(slot mwbnSlot) *mwbnSubmesh {
	return &b.subs[slot]
}

// =============================================================================
// Top-Level Build & Export
// =============================================================================

func mwbnBuild(opts mwbnOptions) (*scenemodel.Built, mwbnReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if !mwbnValidStyle(style) {
		return nil, mwbnReport{}, fmt.Errorf("gen mesh flag: unsupported style %q", opts.Style)
	}
	if opts.Width <= 0 || opts.Depth <= 0 || opts.Height <= 0 {
		return nil, mwbnReport{}, fmt.Errorf("gen mesh flag: dimensions must be > 0")
	}

	b := mwbnNewBuilder(opts.Seed)
	switch style {
	case "heraldic":
		mwbnBuildHeraldic(b, opts)
	case "tribal":
		mwbnBuildTribal(b, opts)
	case "samurai":
		mwbnBuildSamurai(b, opts)
	}

	// Ground the entire assembly cleanly so minY == 0.
	minY := math.Inf(1)
	for i := range b.subs {
		for _, p := range b.subs[i].positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for i := range b.subs {
			for j := range b.subs[i].positions {
				b.subs[i].positions[j].Y += shift
			}
		}
	}

	palette := mwbnPaletteForStyle(style)
	var parts []scenemodel.Part
	var matNames []string
	for i := mwbnSlot(0); i < mwbnSlotCount; i++ {
		sub := &b.subs[i]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		spec := palette[i]
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name:      spec.name,
			BaseColor: math3d.Vec4{X: float32(spec.color[0]), Y: float32(spec.color[1]), Z: float32(spec.color[2]), W: 1},
			Roughness: spec.roughness,
			Metallic:  spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("warbanner")
	if err := root.AddChild(node); err != nil {
		return nil, mwbnReport{}, fmt.Errorf("gen mesh flag: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"warbanner": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "warbanner",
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

	rep := mwbnReport{
		Style:     style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Wind:      opts.Wind,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mwbnCleanVec3(bMin),
		BoundsMax: mwbnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwbnWriteGLB(outPath string, opts mwbnOptions) (mwbnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwbnReport{}, errors.New("gen mesh flag: output path is required")
	}
	built, rep, err := mwbnBuild(opts)
	if err != nil {
		return mwbnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwbnReport{}, fmt.Errorf("gen mesh flag: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwbnReport{}, fmt.Errorf("gen mesh flag: mkdir: %w", err)
	}
	if err := mwbnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwbnReport{}, fmt.Errorf("gen mesh flag: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// =============================================================================
// Style 1: Heraldic — Medieval Knightly War Standard
// =============================================================================

func mwbnBuildHeraldic(b *mwbnBuilder, opts mwbnOptions) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height
	wind := opts.Wind

	stone := b.sub(mwbnSlotStone)
	iron := b.sub(mwbnSlotIron)
	wood := b.sub(mwbnSlotWood)
	gold := b.sub(mwbnSlotGold)
	leather := b.sub(mwbnSlotLeather)
	fabric := b.sub(mwbnSlotFabricPrimary)
	accent := b.sub(mwbnSlotFabricAccent)

	phase := b.rng.float64() * 2.0 * math.Pi
	gustSkew := (b.rng.float64() - 0.5) * 0.14 * wind

	// 1. Octagonal carved stone plinth & iron floor socket at Y=0.
	baseR := math.Min(D*0.5, W*0.42)
	if baseR < 0.14 {
		baseR = 0.14
	}
	plinthH := math.Min(H*0.075, 0.24)
	stone.addFrustumY(0, 0, 0, plinthH*0.55, baseR, baseR*0.92, 8, true, true)
	stone.addFrustumY(0, plinthH*0.55, 0, plinthH, baseR*0.86, baseR*0.66, 8, true, true)

	// Stepped forged iron socket collar with 4 corner buttress fins and rivets.
	socketTopY := plinthH + math.Min(H*0.065, 0.22)
	poleR := math.Max(0.022, math.Min(H*0.011, 0.042))
	iron.addFrustumY(0, plinthH, 0, plinthH+0.028, baseR*0.54, baseR*0.48, 8, true, true)
	iron.addFrustumY(0, plinthH+0.028, 0, socketTopY, poleR*1.85, poleR*1.45, 12, true, true)
	gold.addTorusRingY(0, socketTopY-0.012, 0, poleR*1.52, poleR*0.26, 14, 8)

	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		x0, z0 := ca*poleR*1.35, sa*poleR*1.35
		x1, z1 := ca*baseR*0.72, sa*baseR*0.72
		iron.addStrut(x0, socketTopY-0.02, z0, x1, plinthH*0.85, z1, poleR*0.52, poleR*0.42, 6)
		iron.addSphere(x1*0.92, plinthH+0.014, z1*0.92, poleR*0.32, poleR*0.22, poleR*0.32, 8, 6)
	}

	// 2. Iron-bound hardwood pike shaft.
	crossY := H * 0.83
	finialBaseY := H * 0.885
	wood.addFrustumY(0, socketTopY-0.02, 0, finialBaseY, poleR, poleR*0.82, 12, false, true)

	// Leather grip wrap near lower-middle shaft.
	gripY0 := H * 0.24
	gripY1 := H * 0.37
	leather.addFrustumY(0, gripY0, 0, gripY1, poleR*1.12, poleR*1.10, 12, true, true)
	for k := 0; k < 5; k++ {
		t := float64(k) / 4.0
		gy := gripY0 + (gripY1-gripY0)*t
		gold.addTorusRingY(0, gy, 0, poleR*1.14, poleR*0.14, 12, 6)
	}

	// Forged iron reinforcing bands with rivets along the pike.
	bandFracs := []float64{0.18, 0.44, 0.62, 0.76}
	for _, f := range bandFracs {
		by := H * f
		rAtY := poleR * (1.0 - 0.18*((by-socketTopY)/(finialBaseY-socketTopY)))
		iron.addFrustumY(0, by-0.024, 0, by+0.024, rAtY*1.20, rAtY*1.20, 12, true, true)
		for s := 0; s < 4; s++ {
			ang := float64(s) * math.Pi * 0.5
			gold.addSphere(math.Cos(ang)*rAtY*1.24, by, math.Sin(ang)*rAtY*1.24, poleR*0.18, poleR*0.18, poleR*0.18, 6, 4)
		}
	}

	// 3. Gold medieval spearhead finial at the pike apex.
	finialH := H - finialBaseY
	if finialH < 0.22 {
		finialH = 0.22
	}
	gold.addFrustumY(0, finialBaseY-0.02, 0, finialBaseY+finialH*0.22, poleR*1.22, poleR*0.88, 12, true, true)
	gold.addSphere(0, finialBaseY+finialH*0.24, 0, poleR*1.42, poleR*1.15, poleR*1.42, 12, 8)
	// Diamond-section spear blade.
	bladeBaseY := finialBaseY + finialH*0.30
	bladeMidY := finialBaseY + finialH*0.56
	bladeTopY := H
	bladeW := poleR * 2.5
	bladeT := poleR * 0.85
	mwbnAddDiamondBlade(gold, 0, bladeBaseY, bladeMidY, bladeTopY, 0, bladeW, bladeT)
	// Flanking curved side lugs at the blade collar.
	for _, side := range []float64{-1, 1} {
		gold.addStrut(side*poleR*0.6, bladeBaseY+0.01, 0, side*bladeW*1.15, bladeBaseY+finialH*0.14, 0, poleR*0.42, poleR*0.16, 6)
	}

	// 4. Ornate crossbar, iron center clamp, gilded end finials, and hanging tassels.
	crossHalfW := W * 0.5
	crossR := poleR * 0.72
	wood.addCylinderAxis([3]float64{-crossHalfW, crossY, 0}, [3]float64{crossHalfW, crossY, 0}, crossR, crossR, 10, true, true)

	// Center forged iron clamp block + cross-bolts.
	clampHalf := poleR * 1.65
	iron.addBox(0, crossY, 0, clampHalf*2.2, clampHalf*2.0, clampHalf*2.0)
	gold.addSphere(0, crossY, clampHalf*1.05, poleR*0.55, poleR*0.55, poleR*0.32, 10, 6)
	gold.addSphere(0, crossY, -clampHalf*1.05, poleR*0.55, poleR*0.55, poleR*0.32, 10, 6)

	// Decorative gold end-caps and hanging tassels.
	tasselDrop := math.Min(H*0.11, 0.34)
	for _, side := range []float64{-1, 1} {
		ex := side * crossHalfW
		gold.addCylinderAxis([3]float64{ex - side*0.03, crossY, 0}, [3]float64{ex + side*0.03, crossY, 0}, crossR*1.38, crossR*1.25, 10, true, true)
		gold.addSphere(ex+side*0.045, crossY, 0, crossR*1.65, crossR*1.65, crossR*1.65, 10, 8)
		gold.addCylinderAxis([3]float64{ex + side*0.06, crossY, 0}, [3]float64{ex + side*0.13, crossY, 0}, crossR*1.1, crossR*0.12, 10, false, true)

		// Hanging cord + bell cap + fluted tassel skirt.
		cordX := ex - side*0.04
		cordTopY := crossY - crossR
		cordBotY := cordTopY - tasselDrop*0.58
		swayZ := wind * 0.045 * math.Sin(phase+side*0.7)
		gold.addStrut(cordX, cordTopY, 0, cordX+side*0.01, cordBotY, swayZ, crossR*0.24, crossR*0.22, 6)
		gold.addSphere(cordX+side*0.01, cordBotY, swayZ, crossR*0.85, crossR*0.85, crossR*0.85, 10, 8)
		gold.addFrustumY(cordX+side*0.01, cordBotY-tasselDrop*0.42, swayZ, cordBotY-crossR*0.4, crossR*1.18, crossR*0.65, 10, true, true)
	}

	// 5. Rippling swallowtail heraldic cloth drape suspended below the crossbar.
	clothW := W * 0.84
	clothTopY := crossY - crossR*2.1
	clothH := math.Min(H*0.56, clothTopY-plinthH-0.18)
	if clothH < 0.45 {
		clothH = 0.45
	}
	clothThick := math.Max(0.008, W*0.010)
	clothZOff := poleR * 1.15 // drape slightly forward of the main pole

	// Hanging cloth loops & iron rings attaching banner to crossbar.
	nLoops := 7
	for i := 0; i < nLoops; i++ {
		u := float64(i) / float64(nLoops-1)
		lx := -clothW*0.46 + u*clothW*0.92
		iron.addTorusRingX(lx, crossY, 0, crossR*1.38, crossR*0.24, 12, 6)
		accent.addBox(lx, crossY-crossR*1.5, clothZOff*0.45, clothW*0.042, crossR*1.6, clothThick*1.6)
	}

	waveFn := func(u, v float64) (float64, float64, float64) {
		// u in [0,1] left->right, v in [0,1] top->bottom
		x := (u - 0.5) * clothW
		// Swallowtail V-notch cutout at bottom center (v approaches 1).
		centerDist := math.Abs(u-0.5) * 2.0 // 0 at center, 1 at outer edges
		notchDepth := 0.24 * (1.0 - centerDist)
		effV := v * (1.0 - notchDepth)
		y := clothTopY - effV*clothH
		// Progressive wind billow increasing smoothly down the banner.
		amp := (0.015 + 0.14*wind) * math.Pow(effV, 1.25)
		z := clothZOff +
			amp*math.Sin(effV*math.Pi*2.2+u*math.Pi*1.1+phase) +
			amp*0.38*math.Cos(u*math.Pi*3.0-effV*math.Pi*1.6+phase*0.7) +
			gustSkew*effV*effV*clothH*0.28
		return x, y, z
	}

	mwbnAddClothSheet(fabric, 18, 22, clothThick, waveFn)

	// Gold trim border along left edge, right edge, top bar, and swallowtail V-hem.
	mwbnAddClothRibbon(gold, 2, 22, clothThick*1.65, func(u, v float64) (float64, float64, float64) {
		return waveFn(u*0.045, v)
	})
	mwbnAddClothRibbon(gold, 2, 22, clothThick*1.65, func(u, v float64) (float64, float64, float64) {
		return waveFn(1.0-u*0.045, v)
	})
	mwbnAddClothRibbon(gold, 18, 2, clothThick*1.75, func(u, v float64) (float64, float64, float64) {
		return waveFn(u, v*0.04)
	})
	mwbnAddClothRibbon(gold, 18, 2, clothThick*1.75, func(u, v float64) (float64, float64, float64) {
		return waveFn(u, 0.945+v*0.055)
	})

	// 6. Raised central heraldic crest medallion on both front and back faces.
	cx, cy, cz := waveFn(0.5, 0.40)
	nx, ny, nz := mwbnClothNormal(waveFn, 0.5, 0.40)
	medR := math.Min(clothW*0.24, clothH*0.18)
	for _, faceSign := range []float64{1, -1} {
		off := faceSign * (clothThick*0.62 + 0.004)
		mx, my, mz := cx+nx*off, cy+ny*off, cz+nz*off
		// Gilded medallion backing disc + outer rim.
		gold.addCylinderAxis(
			[3]float64{mx, my, mz},
			[3]float64{mx + nx*faceSign*0.012, my + ny*faceSign*0.012, mz + nz*faceSign*0.012},
			medR, medR*0.95, 16, true, true,
		)
		// Deep navy heraldic inner field.
		accent.addCylinderAxis(
			[3]float64{mx + nx*faceSign*0.008, my + ny*faceSign*0.008, mz + nz*faceSign*0.008},
			[3]float64{mx + nx*faceSign*0.017, my + ny*faceSign*0.017, mz + nz*faceSign*0.017},
			medR*0.80, medR*0.78, 16, true, true,
		)
		// Raised golden heraldic cross emblem.
		emZ := faceSign * 0.022
		gold.addBox(mx+nx*emZ, my+ny*emZ, mz+nz*emZ, medR*0.26, medR*1.15, 0.012)
		gold.addBox(mx+nx*emZ, my+ny*emZ+medR*0.12, mz+nz*emZ, medR*0.92, medR*0.24, 0.012)
	}
}

// =============================================================================
// Style 2: Tribal — Orc / Barbarian Bone-and-Iron War Totem Standard
// =============================================================================

func mwbnBuildTribal(b *mwbnBuilder, opts mwbnOptions) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height
	wind := opts.Wind

	stone := b.sub(mwbnSlotStone)
	wood := b.sub(mwbnSlotWood)
	iron := b.sub(mwbnSlotIron)
	bronze := b.sub(mwbnSlotGold)
	leather := b.sub(mwbnSlotLeather)
	bone := b.sub(mwbnSlotBone)
	cloth := b.sub(mwbnSlotFabricPrimary)
	ochre := b.sub(mwbnSlotFabricAccent)

	phase := b.rng.float64() * 2.0 * math.Pi
	leanX := (b.rng.float64() - 0.5) * 0.06 * W
	leanZ := (b.rng.float64() - 0.5) * 0.04 * D

	// 1. Rugged stone cairn & spiked iron collar base at Y=0.
	baseR := math.Min(D*0.52, W*0.46)
	if baseR < 0.16 {
		baseR = 0.16
	}
	cairnH := math.Min(H*0.095, 0.28)
	stone.addFrustumY(0, 0, 0, cairnH*0.65, baseR, baseR*0.78, 7, true, true)
	// Clustered cairn rocks around the base perimeter.
	for i := 0; i < 6; i++ {
		ang := float64(i)*2.0*math.Pi/6.0 + b.rng.float64()*0.35
		dist := baseR * (0.58 + b.rng.float64()*0.24)
		rr := baseR * (0.28 + b.rng.float64()*0.14)
		rh := cairnH * (0.42 + b.rng.float64()*0.32)
		stone.addSphere(math.Cos(ang)*dist, rh*0.45, math.Sin(ang)*dist, rr, rh*0.65, rr*0.9, 7, 5)
	}

	// Iron-spiked base collar.
	poleR := math.Max(0.028, math.Min(H*0.015, 0.052))
	iron.addFrustumY(0, cairnH*0.55, 0, cairnH*1.22, poleR*2.0, poleR*1.65, 8, true, true)
	for i := 0; i < 6; i++ {
		ang := float64(i) * 2.0 * math.Pi / 6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		iron.addStrut(ca*poleR*1.5, cairnH*0.95, sa*poleR*1.5, ca*baseR*0.86, cairnH*0.42, sa*baseR*0.86, poleR*0.44, poleR*0.14, 6)
	}

	// 2. Slightly gnarled multi-segment hardwood totem pole.
	polePos := func(t float64) [3]float64 {
		// t in [0, 1] from cairn to top
		y := cairnH*0.6 + t*(H*0.89-cairnH*0.6)
		curve := math.Sin(t*math.Pi) * leanX
		curveZ := math.Sin(t*math.Pi*1.4) * leanZ
		return [3]float64{curve, y, curveZ}
	}
	poleSegs := 7
	for i := 0; i < poleSegs; i++ {
		t0 := float64(i) / float64(poleSegs)
		t1 := float64(i+1) / float64(poleSegs)
		p0 := polePos(t0)
		p1 := polePos(t1)
		r0 := poleR * (1.12 - 0.30*t0)
		r1 := poleR * (1.12 - 0.30*t1)
		wood.addCylinderAxis(p0, p1, r0, r1, 8, i == 0, i == poleSegs-1)
	}

	// Spiked iron rings at intervals along the totem pole.
	for _, tf := range []float64{0.26, 0.52, 0.78} {
		pc := polePos(tf)
		rAt := poleR * (1.12 - 0.30*tf)
		iron.addFrustumY(pc[0], pc[1]-0.028, pc[2], pc[1]+0.028, rAt*1.32, rAt*1.32, 8, true, true)
		for s := 0; s < 6; s++ {
			ang := float64(s)*math.Pi/3.0 + tf*2.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			iron.addStrut(
				pc[0]+ca*rAt*1.22, pc[1], pc[2]+sa*rAt*1.22,
				pc[0]+ca*(rAt*1.22+0.065), pc[1]+0.015, pc[2]+sa*(rAt*1.22+0.065),
				rAt*0.36, rAt*0.06, 5,
			)
		}
	}

	// Jagged iron spear-crest at the totem apex.
	topP := polePos(1.0)
	apexH := H - topP[1]
	if apexH < 0.24 {
		apexH = 0.24
	}
	iron.addFrustumY(topP[0], topP[1]-0.03, topP[2], topP[1]+apexH*0.28, poleR*1.15, poleR*0.75, 8, true, true)
	mwbnAddDiamondBlade(iron, topP[0], topP[1]+apexH*0.24, topP[1]+apexH*0.52, H, topP[2], poleR*2.4, poleR*0.95)

	// 3. Lashed upper yardarm & lower trophy crossbar.
	upperP := polePos(0.84)
	lowerP := polePos(0.64)
	upperHalfW := W * 0.48
	lowerHalfW := W * 0.36
	crossR := poleR * 0.68

	// Slight ferocious tilt on the upper yardarm.
	tilt := (b.rng.float64() - 0.5) * 0.08 * W
	uLeft := [3]float64{upperP[0] - upperHalfW, upperP[1] - tilt, upperP[2]}
	uRight := [3]float64{upperP[0] + upperHalfW, upperP[1] + tilt, upperP[2]}
	wood.addCylinderAxis(uLeft, uRight, crossR, crossR*0.92, 8, true, true)

	lLeft := [3]float64{lowerP[0] - lowerHalfW, lowerP[1], lowerP[2]}
	lRight := [3]float64{lowerP[0] + lowerHalfW, lowerP[1], lowerP[2]}
	wood.addCylinderAxis(lLeft, lRight, crossR*0.84, crossR*0.84, 8, true, true)

	// Crisscrossed rawhide leather lashings at both cross-pole joints.
	for _, jp := range [][3]float64{upperP, lowerP} {
		leather.addStrut(jp[0]-poleR*1.5, jp[1]-poleR*1.5, jp[2]+poleR*0.9, jp[0]+poleR*1.5, jp[1]+poleR*1.5, jp[2]+poleR*0.9, poleR*0.42, poleR*0.42, 6)
		leather.addStrut(jp[0]+poleR*1.5, jp[1]-poleR*1.5, jp[2]+poleR*0.9, jp[0]-poleR*1.5, jp[1]+poleR*1.5, jp[2]+poleR*0.9, poleR*0.42, poleR*0.42, 6)
		leather.addStrut(jp[0]-poleR*1.5, jp[1]-poleR*1.5, jp[2]-poleR*0.9, jp[0]+poleR*1.5, jp[1]+poleR*1.5, jp[2]-poleR*0.9, poleR*0.42, poleR*0.42, 6)
		leather.addStrut(jp[0]+poleR*1.5, jp[1]-poleR*1.5, jp[2]-poleR*0.9, jp[0]-poleR*1.5, jp[1]+poleR*1.5, jp[2]-poleR*0.9, poleR*0.42, poleR*0.42, 6)
	}

	// 4. Curved bone / ivory horn finials arching from the upper yardarm ends and crown.
	hornLen := math.Min(W*0.30, 0.34)
	mwbnAddCurvedHorn(bone, uLeft, -1, hornLen, crossR*1.15)
	mwbnAddCurvedHorn(bone, uRight, 1, hornLen, crossR*1.15)
	// Smaller flanking crown tusks near the apex.
	crownL := [3]float64{topP[0] - poleR*0.8, topP[1] - 0.04, topP[2]}
	crownR := [3]float64{topP[0] + poleR*0.8, topP[1] - 0.04, topP[2]}
	mwbnAddCurvedHorn(bone, crownL, -1, hornLen*0.62, crossR*0.82)
	mwbnAddCurvedHorn(bone, crownR, 1, hornLen*0.62, crossR*0.82)

	// Leather collars binding the horn bases.
	leather.addSphere(uLeft[0], uLeft[1], uLeft[2], crossR*1.32, crossR*1.32, crossR*1.32, 8, 6)
	leather.addSphere(uRight[0], uRight[1], uRight[2], crossR*1.32, crossR*1.32, crossR*1.32, 8, 6)

	// 5. Tattered war-cloth & scarred leather strips hanging from the upper yardarm.
	stripCount := 4
	stripGap := (W * 0.78) / float64(stripCount)
	clothThick := math.Max(0.008, W*0.010)
	for i := 0; i < stripCount; i++ {
		frac := (float64(i)+0.5)/float64(stripCount) - 0.5
		cx := upperP[0] + frac*W*0.78
		topY := upperP[1] + frac*2.0*tilt - crossR*0.9
		sWidth := stripGap * (0.72 + b.rng.float64()*0.14)
		sHeight := H * (0.36 + b.rng.float64()*0.18)
		if topY-sHeight < cairnH+0.12 {
			sHeight = math.Max(0.35, topY-cairnH-0.12)
		}
		stripPhase := phase + float64(i)*1.37
		jaggedSeed := b.rng.float64() * 3.14

		target := cloth
		if i == 1 || i == 2 {
			target = cloth
		} else if i == 0 {
			target = ochre
		} else {
			target = leather
		}

		// Iron hanging ring at crossbar.
		iron.addTorusRingX(cx, topY+crossR*0.9, upperP[2], crossR*1.35, crossR*0.24, 10, 6)

		mwbnAddClothSheet(target, 7, 16, clothThick, func(u, v float64) (float64, float64, float64) {
			// Taper and jagged tattered bottom edge.
			jag := 0.16 * (0.5 + 0.5*math.Sin(u*math.Pi*3.5+jaggedSeed))
			effV := v * (1.0 - jag)
			taper := 1.0 - 0.18*effV
			x := cx + (u-0.5)*sWidth*taper
			y := topY - effV*sHeight
			amp := (0.02 + 0.15*wind) * math.Pow(effV, 1.2)
			z := upperP[2] + poleR*1.15 + amp*math.Sin(effV*math.Pi*2.4+stripPhase) + amp*0.3*math.Cos(u*math.Pi*2.0+stripPhase)
			return x, y, z
		})
	}

	// 6. Central trophy war-shield & stylized skull trophy rack.
	shieldR := math.Min(W*0.20, H*0.095)
	shieldZ := lowerP[2] + poleR*1.55
	// Planked timber shield disc.
	wood.addCylinderAxis(
		[3]float64{lowerP[0], lowerP[1], shieldZ},
		[3]float64{lowerP[0], lowerP[1], shieldZ + 0.028},
		shieldR, shieldR*0.96, 14, true, true,
	)
	// Forged iron rim & domed center boss + studs.
	iron.addTorusRingZ(lowerP[0], lowerP[1], shieldZ+0.014, shieldR*0.97, shieldR*0.09, 16, 6)
	bronze.addSphere(lowerP[0], lowerP[1], shieldZ+0.032, shieldR*0.32, shieldR*0.32, shieldR*0.22, 10, 8)
	for s := 0; s < 8; s++ {
		ang := float64(s) * math.Pi * 0.25
		iron.addSphere(lowerP[0]+math.Cos(ang)*shieldR*0.76, lowerP[1]+math.Sin(ang)*shieldR*0.76, shieldZ+0.030, shieldR*0.06, shieldR*0.06, shieldR*0.05, 6, 4)
	}

	// Stylized war-totem skull mounted at the upper cross joint.
	skullR := math.Min(W*0.10, 0.115)
	skX, skY, skZ := upperP[0], upperP[1]+skullR*0.22, upperP[2]+poleR*1.45+skullR*0.55
	bone.addSphere(skX, skY+skullR*0.25, skZ, skullR*0.95, skullR*1.05, skullR*0.92, 12, 8)
	// Brow ridge & cheekbones.
	bone.addBox(skX, skY+skullR*0.18, skZ+skullR*0.62, skullR*1.45, skullR*0.34, skullR*0.48)
	// Jaw / maxilla block.
	bone.addBox(skX, skY-skullR*0.55, skZ+skullR*0.38, skullR*0.96, skullR*0.62, skullR*0.72)
	// Dark recessed eye sockets & nasal cavity.
	for _, side := range []float64{-1, 1} {
		iron.addSphere(skX+side*skullR*0.38, skY+skullR*0.02, skZ+skullR*0.80, skullR*0.24, skullR*0.22, skullR*0.18, 8, 6)
	}
	iron.addBox(skX, skY-skullR*0.28, skZ+skullR*0.82, skullR*0.20, skullR*0.26, skullR*0.14)

	// Hanging bone talismans dangling from the lower crossbar ends.
	for _, side := range []float64{-1, 1} {
		tx := lowerP[0] + side*lowerHalfW*0.85
		ty := lowerP[1] - crossR
		tz := lowerP[2]
		leather.addStrut(tx, ty, tz, tx, ty-0.14, tz+0.02*wind, 0.007, 0.007, 5)
		bone.addCylinderAxis([3]float64{tx - 0.04, ty - 0.15, tz + 0.02*wind}, [3]float64{tx + 0.04, ty - 0.15, tz + 0.02*wind}, 0.012, 0.012, 6, true, true)
		bone.addSphere(tx-0.042, ty-0.15, tz+0.02*wind, 0.018, 0.018, 0.018, 6, 4)
		bone.addSphere(tx+0.042, ty-0.15, tz+0.02*wind, 0.018, 0.018, 0.018, 6, 4)
	}
}

// =============================================================================
// Style 3: Samurai — Feudal Japanese Nobori / Sashimono Bamboo Battle Flag
// =============================================================================

func mwbnBuildSamurai(b *mwbnBuilder, opts mwbnOptions) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height
	wind := opts.Wind

	bamboo := b.sub(mwbnSlotWood)
	cedar := b.sub(mwbnSlotStone)
	iron := b.sub(mwbnSlotIron)
	gold := b.sub(mwbnSlotGold)
	silk := b.sub(mwbnSlotFabricPrimary)
	vermilion := b.sub(mwbnSlotFabricAccent)
	cord := b.sub(mwbnSlotLeather)

	phase := b.rng.float64() * 2.0 * math.Pi

	// Pole sits slightly off-center (-X) so the vertical nobori pennant extends toward +X
	// while keeping the overall assembly balanced around X=0.
	flagW := W * 0.78
	poleX := -flagW * 0.44
	poleR := math.Max(0.018, math.Min(H*0.009, 0.032))

	// 1. Traditional interlocking Japanese timber base stand (dai) grounded on Y=0.
	footLenX := math.Max(W*0.62, 0.48)
	footLenZ := math.Max(D, 0.42)
	beamH := math.Min(H*0.026, 0.075)
	beamW := math.Min(H*0.032, 0.095)

	// Cross-foot beams centered under the pole X position (shifted slightly toward center for stability).
	standX := poleX * 0.35
	cedar.addBox(standX, beamH*0.5, 0, footLenX, beamH, beamW)
	cedar.addBox(standX, beamH*0.5, 0, beamW, beamH, footLenZ)

	// Central square lacquered socket post & brass corner bands.
	postH := math.Min(H*0.14, 0.42)
	postW := beamW * 1.18
	cedar.addBox(poleX, beamH+postH*0.5, 0, postW, postH, postW)
	iron.addBox(poleX, beamH+postH*0.18, 0, postW*1.08, 0.032, postW*1.08)
	iron.addBox(poleX, beamH+postH*0.86, 0, postW*1.08, 0.032, postW*1.08)
	gold.addBox(poleX, beamH+postH+0.012, 0, postW*1.12, 0.024, postW*1.12)

	// Angled timber knee-braces from stand feet up to the socket post.
	braceTargets := [][2]float64{
		{standX - footLenX*0.38, 0},
		{standX + footLenX*0.38, 0},
		{poleX, -footLenZ * 0.38},
		{poleX, footLenZ * 0.38},
	}
	for _, bt := range braceTargets {
		cedar.addStrut(bt[0], beamH*0.85, bt[1], poleX, beamH+postH*0.72, 0, beamW*0.34, beamW*0.30, 6)
	}

	// 2. Segmented vertical bamboo shaft with nodal rings (fushi) & brass cap.
	armY := H * 0.94
	bamboo.addFrustumY(poleX, beamH+postH*0.6, 0, armY+0.04, poleR, poleR*0.78, 12, false, true)
	// Bamboo nodal rings spaced evenly along the vertical shaft.
	nodeCount := 8
	for i := 1; i <= nodeCount; i++ {
		t := float64(i) / float64(nodeCount+1)
		ny := beamH + postH + t*(armY-beamH-postH)
		rAt := poleR * (1.0 - 0.22*t)
		bamboo.addTorusRingY(poleX, ny, 0, rAt*1.05, rAt*0.18, 12, 6)
	}

	// Brass finial cap atop the bamboo pole.
	finialTop := H
	gold.addFrustumY(poleX, armY+0.02, 0, armY+(finialTop-armY)*0.55, poleR*0.95, poleR*0.82, 12, true, true)
	gold.addSphere(poleX, armY+(finialTop-armY)*0.72, 0, poleR*1.15, (finialTop-armY)*0.28, poleR*1.15, 12, 8)

	// 3. Horizontal L-frame bamboo arm (yokogi) with iron bracket and cord lashing.
	armStartX := poleX - poleR*0.5
	armEndX := poleX + flagW + 0.06
	armR := poleR * 0.68
	bamboo.addCylinderAxis([3]float64{armStartX, armY, 0}, [3]float64{armEndX, armY, 0}, armR, armR*0.72, 10, true, true)
	// Bamboo nodes along horizontal arm.
	for _, f := range []float64{0.32, 0.68} {
		nx := armStartX + f*(armEndX-armStartX)
		bamboo.addTorusRingX(nx, armY, 0, armR*0.95, armR*0.18, 10, 6)
	}
	// Brass tip ferrule on the horizontal arm.
	gold.addCylinderAxis([3]float64{armEndX - 0.02, armY, 0}, [3]float64{armEndX + 0.025, armY, 0}, armR*0.86, armR*0.52, 10, true, true)

	// Forged iron L-bracket & crisscrossed cord lashing at the bamboo junction.
	iron.addBox(poleX+poleR*0.35, armY, 0, poleR*2.4, poleR*2.2, poleR*2.2)
	cord.addStrut(poleX-poleR*1.1, armY-poleR*1.2, poleR*0.9, poleX+poleR*1.2, armY+poleR*1.1, poleR*0.9, poleR*0.32, poleR*0.32, 6)
	cord.addStrut(poleX-poleR*1.1, armY-poleR*1.2, -poleR*0.9, poleX+poleR*1.2, armY+poleR*1.1, -poleR*0.9, poleR*0.32, poleR*0.32, 6)

	// 4. Taut vertical fluttering nobori silk pennant & cloth loops (chichi).
	flagTopY := armY - armR*2.3
	flagH := math.Min(H*0.66, flagTopY-beamH-postH-0.14)
	if flagH < 0.55 {
		flagH = 0.55
	}
	flagStartX := poleX + poleR*2.15
	clothThick := math.Max(0.007, W*0.008)

	// Top cloth loops wrapping around the horizontal bamboo arm.
	nTopLoops := 5
	for i := 0; i < nTopLoops; i++ {
		u := (float64(i) + 0.5) / float64(nTopLoops)
		lx := flagStartX + u*flagW
		vermilion.addTorusRingX(lx, armY, 0, armR*1.25, armR*0.32, 10, 6)
		vermilion.addBox(lx, armY-armR*1.45, 0, flagW*0.045, armR*1.5, clothThick*1.6)
	}

	// Side cloth loops wrapping around the vertical bamboo pole.
	nSideLoops := 7
	for i := 0; i < nSideLoops; i++ {
		v := (float64(i) + 0.5) / float64(nSideLoops)
		ly := flagTopY - v*flagH
		vermilion.addTorusRingY(poleX, ly, 0, poleR*1.25, poleR*0.30, 10, 6)
		vermilion.addBox(poleX+poleR*1.35, ly, 0, poleR*1.5, flagH*0.032, clothThick*1.6)
	}

	// Nobori wave function: anchored at u=0 (vertical pole) and v=0 (horizontal arm),
	// fluttering smoothly toward the free corner (u=1, v=1).
	waveFn := func(u, v float64) (float64, float64, float64) {
		x := flagStartX + u*flagW
		y := flagTopY - v*flagH
		// Zero displacement along u=0 and v=0; increases smoothly toward free edge.
		freedom := math.Pow(u, 1.15) * (0.28 + 0.72*math.Pow(v, 1.1))
		amp := (0.012 + 0.13*wind) * freedom
		z := amp*math.Sin(u*math.Pi*2.1+v*math.Pi*1.7+phase) +
			amp*0.35*math.Cos(v*math.Pi*3.1-u*math.Pi*1.4+phase*0.8)
		return x, y, z
	}

	mwbnAddClothSheet(silk, 16, 22, clothThick, waveFn)

	// Vermilion silk hem bands at top and bottom of the nobori banner.
	mwbnAddClothRibbon(vermilion, 16, 2, clothThick*1.55, func(u, v float64) (float64, float64, float64) {
		return waveFn(u, v*0.055)
	})
	mwbnAddClothRibbon(vermilion, 16, 2, clothThick*1.55, func(u, v float64) (float64, float64, float64) {
		return waveFn(u, 0.945+v*0.055)
	})
	// Thin gold accent stripe inside the top and bottom hem bands.
	mwbnAddClothRibbon(gold, 16, 2, clothThick*1.75, func(u, v float64) (float64, float64, float64) {
		return waveFn(u, 0.058+v*0.018)
	})
	mwbnAddClothRibbon(gold, 16, 2, clothThick*1.75, func(u, v float64) (float64, float64, float64) {
		return waveFn(u, 0.924+v*0.018)
	})

	// 5. Traditional Japanese samurai mon crest on both faces of the banner.
	monU, monV := 0.50, 0.34
	mx, my, mz := waveFn(monU, monV)
	nx, ny, nz := mwbnClothNormal(waveFn, monU, monV)
	monR := math.Min(flagW*0.30, flagH*0.14)
	for _, faceSign := range []float64{1, -1} {
		off := faceSign * (clothThick*0.62 + 0.004)
		cx, cy, cz := mx+nx*off, my+ny*off, mz+nz*off
		// Outer golden circular ring of the mon crest.
		gold.addTorusRingZ(cx, cy, cz, monR, monR*0.11, 20, 6)
		// Inner center boss + 3 radial crest petals (mitsu-domoe / clan motif).
		gold.addCylinderAxis(
			[3]float64{cx, cy, cz},
			[3]float64{cx + nx*faceSign*0.008, cy + ny*faceSign*0.008, cz + nz*faceSign*0.008},
			monR*0.24, monR*0.22, 12, true, true,
		)
		for k := 0; k < 3; k++ {
			ang := float64(k)*2.0*math.Pi/3.0 + math.Pi*0.5
			px := cx + math.Cos(ang)*monR*0.48
			py := cy + math.Sin(ang)*monR*0.48
			gold.addSphere(px, py, cz+nz*faceSign*0.004, monR*0.22, monR*0.22, 0.009, 10, 6)
		}
	}
}

// =============================================================================
// Specialized Decorative Helpers (Cloth, Horns, Spear Blade)
// =============================================================================

func mwbnClothNormal(fn func(u, v float64) (float64, float64, float64), u, v float64) (float64, float64, float64) {
	eps := 1e-3
	u0, u1 := math.Max(0, u-eps), math.Min(1, u+eps)
	v0, v1 := math.Max(0, v-eps), math.Min(1, v+eps)
	ax, ay, az := fn(u0, v)
	bx, by, bz := fn(u1, v)
	cx, cy, cz := fn(u, v0)
	dx, dy, dz := fn(u, v1)
	// Tangent along +u (right) and +v (down); du x (-dv) points toward +Z.
	dux, duy, duz := bx-ax, by-ay, bz-az
	dvx, dvy, dvz := cx-dx, cy-dy, cz-dz
	nx, ny, nz := mwbnCross3(dux, duy, duz, dvx, dvy, dvz)
	return mwbnNormalize3(nx, ny, nz)
}

// mwbnAddClothSheet creates a solid double-sided wavy cloth mesh (front face,
// back face, and closed perimeter edge quads) with smooth outward unit normals.
func mwbnAddClothSheet(s *mwbnSubmesh, segsU, segsV int, thickness float64, fn func(u, v float64) (float64, float64, float64)) {
	if segsU < 1 || segsV < 1 {
		return
	}
	cols := segsU + 1
	rows := segsV + 1
	halfT := thickness * 0.5

	frontPos := make([][3]float64, cols*rows)
	backPos := make([][3]float64, cols*rows)
	frontIdx := make([]uint32, cols*rows)
	backIdx := make([]uint32, cols*rows)

	for r := 0; r < rows; r++ {
		v := float64(r) / float64(segsV)
		for c := 0; c < cols; c++ {
			u := float64(c) / float64(segsU)
			x, y, z := fn(u, v)
			nx, ny, nz := mwbnClothNormal(fn, u, v)
			idx := r*cols + c
			fx, fy, fz := x+nx*halfT, y+ny*halfT, z+nz*halfT
			bx, by, bz := x-nx*halfT, y-ny*halfT, z-nz*halfT
			frontPos[idx] = [3]float64{fx, fy, fz}
			backPos[idx] = [3]float64{bx, by, bz}
			frontIdx[idx] = s.addVertex(fx, fy, fz, nx, ny, nz, u, v)
			backIdx[idx] = s.addVertex(bx, by, bz, -nx, -ny, -nz, u, v)
		}
	}

	// Front and back grid triangles.
	for r := 0; r < segsV; r++ {
		for c := 0; c < segsU; c++ {
			i00 := r*cols + c
			i10 := r*cols + (c + 1)
			i01 := (r+1)*cols + c
			i11 := (r+1)*cols + (c + 1)

			// Front (+Z facing, CCW: i00 -> i01 -> i11 -> i10).
			s.addTri(frontIdx[i00], frontIdx[i01], frontIdx[i11])
			s.addTri(frontIdx[i00], frontIdx[i11], frontIdx[i10])

			// Back (-Z facing, reverse winding).
			s.addTri(backIdx[i00], backIdx[i11], backIdx[i01])
			s.addTri(backIdx[i00], backIdx[i10], backIdx[i11])
		}
	}

	// Stitch the 4 perimeter edges for a closed manifold cloth volume.
	// Top edge (r = 0).
	for c := 0; c < segsU; c++ {
		a, b := c, c+1
		s.addQuadFlat(frontPos[a], frontPos[b], backPos[b], backPos[a])
	}
	// Bottom edge (r = segsV).
	for c := 0; c < segsU; c++ {
		a, b := segsV*cols+c, segsV*cols+c+1
		s.addQuadFlat(backPos[a], backPos[b], frontPos[b], frontPos[a])
	}
	// Left edge (c = 0).
	for r := 0; r < segsV; r++ {
		a, b := r*cols, (r+1)*cols
		s.addQuadFlat(backPos[a], frontPos[a], frontPos[b], backPos[b])
	}
	// Right edge (c = segsU).
	for r := 0; r < segsV; r++ {
		a, b := r*cols+segsU, (r+1)*cols+segsU
		s.addQuadFlat(frontPos[a], frontPos[b], backPos[b], backPos[a])
	}
}

func mwbnAddClothRibbon(s *mwbnSubmesh, segsU, segsV int, thickness float64, fn func(u, v float64) (float64, float64, float64)) {
	mwbnAddClothSheet(s, segsU, segsV, thickness, fn)
}

func mwbnAddDiamondBlade(s *mwbnSubmesh, cx, baseY, midY, topY, cz, halfW, halfT float64) {
	bot := [3]float64{cx, baseY, cz}
	top := [3]float64{cx, topY, cz}
	ring := [4][3]float64{
		{cx + halfW, midY, cz},
		{cx, midY, cz + halfT},
		{cx - halfW, midY, cz},
		{cx, midY, cz - halfT},
	}
	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		s.addTriFlat(top, ring[i], ring[ni])
		s.addTriFlat(bot, ring[ni], ring[i])
	}
}

func mwbnAddCurvedHorn(s *mwbnSubmesh, base [3]float64, side float64, length, baseR float64) {
	segs := 7
	prev := base
	prevR := baseR
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		// Sweeps outward along side*X, curves upward along +Y, and gently forward along +Z.
		dx := side * length * math.Sin(t*math.Pi*0.58)
		dy := length * (0.85 * t * t)
		dz := length * 0.24 * math.Sin(t*math.Pi*0.85)
		curr := [3]float64{base[0] + dx, base[1] + dy, base[2] + dz}
		currR := baseR * (1.0 - 0.88*math.Pow(t, 0.9))
		s.addCylinderAxis(prev, curr, prevR, currR, 8, i == 1, i == segs)
		prev = curr
		prevR = currR
	}
}

// =============================================================================
// Primitive Mesh Helpers
// =============================================================================

func (s *mwbnSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mwbnNormalize3(nx, ny, nz)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mwbnSubmesh) addTri(i0, i1, i2 uint32) {
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mwbnSubmesh) addTriFlat(a, b, c [3]float64) {
	nx, ny, nz := mwbnCross3(b[0]-a[0], b[1]-a[1], b[2]-a[2], c[0]-a[0], c[1]-a[1], c[2]-a[2])
	nx, ny, nz = mwbnNormalize3(nx, ny, nz)
	i0 := s.addVertex(a[0], a[1], a[2], nx, ny, nz, 0, 0)
	i1 := s.addVertex(b[0], b[1], b[2], nx, ny, nz, 1, 0)
	i2 := s.addVertex(c[0], c[1], c[2], nx, ny, nz, 0.5, 1)
	s.addTri(i0, i1, i2)
}

func (s *mwbnSubmesh) addQuadFlat(a, b, c, d [3]float64) {
	nx, ny, nz := mwbnCross3(b[0]-a[0], b[1]-a[1], b[2]-a[2], c[0]-a[0], c[1]-a[1], c[2]-a[2])
	nx, ny, nz = mwbnNormalize3(nx, ny, nz)
	i0 := s.addVertex(a[0], a[1], a[2], nx, ny, nz, 0, 0)
	i1 := s.addVertex(b[0], b[1], b[2], nx, ny, nz, 1, 0)
	i2 := s.addVertex(c[0], c[1], c[2], nx, ny, nz, 1, 1)
	i3 := s.addVertex(d[0], d[1], d[2], nx, ny, nz, 0, 1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mwbnSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz
	// +Z
	s.addQuadFlat([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1})
	// -Z
	s.addQuadFlat([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0})
	// +X
	s.addQuadFlat([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1})
	// -X
	s.addQuadFlat([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0})
	// +Y
	s.addQuadFlat([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0})
	// -Y
	s.addQuadFlat([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1})
}

func (s *mwbnSubmesh) addFrustumY(cx, y0, cz, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	s.addCylinderAxis([3]float64{cx, y0, cz}, [3]float64{cx, y1, cz}, r0, r1, segs, capBot, capTop)
}

func (s *mwbnSubmesh) addStrut(x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int) {
	s.addCylinderAxis([3]float64{x0, y0, z0}, [3]float64{x1, y1, z1}, r0, r1, segs, true, true)
}

func (s *mwbnSubmesh) addCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-8 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	var refX, refY, refZ float64
	if math.Abs(ay) < 0.9 {
		refY = 1
	} else {
		refX = 1
	}
	ux, uy, uz := mwbnCross3(ax, ay, az, refX, refY, refZ)
	ux, uy, uz = mwbnNormalize3(ux, uy, uz)
	vx, vy, vz := mwbnCross3(ax, ay, az, ux, uy, uz)
	vx, vy, vz = mwbnNormalize3(vx, vy, vz)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	radDir := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		radDir[i] = [3]float64{rx, ry, rz}
		ring0[i] = [3]float64{p0[0] + rx*r0, p0[1] + ry*r0, p0[2] + rz*r0}
		ring1[i] = [3]float64{p1[0] + rx*r1, p1[1] + ry*r1, p1[2] + rz*r1}
	}

	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		n0x, n0y, n0z := mwbnNormalize3(radDir[i][0]+ax*slope, radDir[i][1]+ay*slope, radDir[i][2]+az*slope)
		n1x, n1y, n1z := mwbnNormalize3(radDir[ni][0]+ax*slope, radDir[ni][1]+ay*slope, radDir[ni][2]+az*slope)
		v0 := s.addVertex(ring0[i][0], ring0[i][1], ring0[i][2], n0x, n0y, n0z, u0, 0)
		v1 := s.addVertex(ring0[ni][0], ring0[ni][1], ring0[ni][2], n1x, n1y, n1z, u1, 0)
		v2 := s.addVertex(ring1[ni][0], ring1[ni][1], ring1[ni][2], n1x, n1y, n1z, u1, 1)
		v3 := s.addVertex(ring1[i][0], ring1[i][1], ring1[i][2], n0x, n0y, n0z, u0, 1)
		s.addTri(v0, v1, v2)
		s.addTri(v0, v2, v3)
	}

	if cap0 && r0 > 1e-7 {
		cIdx := s.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			capVerts[i] = s.addVertex(ring0[i][0], ring0[i][1], ring0[i][2], -ax, -ay, -az, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			s.addTri(cIdx, capVerts[ni], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		cIdx := s.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			capVerts[i] = s.addVertex(ring1[i][0], ring1[i][1], ring1[i][2], ax, ay, az, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			s.addTri(cIdx, capVerts[i], capVerts[ni])
		}
	}
}

func (s *mwbnSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 4 {
		uSegs = 4
	}
	if vSegs < 3 {
		vSegs = 3
	}
	ringVerts := make([][]uint32, vSegs+1)
	for j := 0; j <= vSegs; j++ {
		v := float64(j) / float64(vSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		ringVerts[j] = make([]uint32, uSegs+1)
		for i := 0; i <= uSegs; i++ {
			u := float64(i) / float64(uSegs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			nx, ny, nz := mwbnNormalize3(dx/math.Max(rx, 1e-6), dy/math.Max(ry, 1e-6), dz/math.Max(rz, 1e-6))
			ringVerts[j][i] = s.addVertex(cx+dx*rx, cy+dy*ry, cz+dz*rz, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < vSegs; j++ {
		for i := 0; i < uSegs; i++ {
			a := ringVerts[j][i]
			b := ringVerts[j+1][i]
			c := ringVerts[j+1][i+1]
			d := ringVerts[j][i+1]
			if j > 0 {
				s.addTri(a, d, b)
			}
			if j < vSegs-1 {
				s.addTri(b, d, c)
			}
		}
	}
}

func (s *mwbnSubmesh) addTorusRingY(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	s.addTorusRingBasis(cx, cy, cz, majorR, minorR, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, majSegs, minSegs)
}

func (s *mwbnSubmesh) addTorusRingX(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	s.addTorusRingBasis(cx, cy, cz, majorR, minorR, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, majSegs, minSegs)
}

func (s *mwbnSubmesh) addTorusRingZ(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	s.addTorusRingBasis(cx, cy, cz, majorR, minorR, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, majSegs, minSegs)
}

func (s *mwbnSubmesh) addTorusRingBasis(cx, cy, cz, majorR, minorR float64, uAxis, vAxis, wAxis [3]float64, majSegs, minSegs int) {
	if majSegs < 6 {
		majSegs = 6
	}
	if minSegs < 4 {
		minSegs = 4
	}
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radX := uAxis[0]*ct + vAxis[0]*st
		radY := uAxis[1]*ct + vAxis[1]*st
		radZ := uAxis[2]*ct + vAxis[2]*st
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx := radX*cp + wAxis[0]*sp
			ny := radY*cp + wAxis[1]*sp
			nz := radZ*cp + wAxis[2]*sp
			px := cx + radX*majorR + nx*minorR
			py := cy + radY*majorR + ny*minorR
			pz := cz + radZ*majorR + nz*minorR
			grid[i][j] = s.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

// =============================================================================
// Math, Color, PRNG & Atomic IO Utilities
// =============================================================================

func mwbnCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mwbnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mwbnSRGBToLinear(c float64) float64 {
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

func mwbnHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mwbnSRGBToLinear(float64(r) / 255.0),
		mwbnSRGBToLinear(float64(g) / 255.0),
		mwbnSRGBToLinear(float64(b) / 255.0),
	}
}

func mwbnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mwbnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwbnCleanZero(v[0]), mwbnCleanZero(v[1]), mwbnCleanZero(v[2])}
}

type mwbnRNG struct {
	state uint64
}

func mwbnNewRNG(seed int64) *mwbnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwbnRNG{state: s}
}

func (r *mwbnRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwbnRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mwbnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshflag-*.tmp")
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
