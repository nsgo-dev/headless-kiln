package meshtr

import (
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
	mtdrDefaultStyle  = "cellar"
	mtdrDefaultWidth  = 1.2
	mtdrDefaultDepth  = 1.2
	mtdrDefaultHeight = 0.55
	mtdrDefaultOpen   = 0.0
	mtdrDefaultSeed   = int64(1)
)

// meshtrapdoorCommand generates procedural floor trapdoors and escape hatches
// (medieval cellar plank trapdoor, dungeon bi-parting pit-trap grate, and
// industrial bolted steel bunker escape hatch).
var MeshtrapdoorCommand = &clikit.Command{
	Name:    "meshtrapdoor",
	Summary: "Generate procedural floor trapdoor and escape hatch GLBs (cellar, pit, bunker)",
	Define:  mtdrDefine,
}

type mtdrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Seed   int64
}

type mtdrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtdrResult struct {
	clikit.Result
	mtdrReport
}

func mtdrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtdrDefaultStyle, "trapdoor `style`: cellar, pit, or bunker")
	fs.Float64Var(&width, "width", mtdrDefaultWidth, "outer frame `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mtdrDefaultDepth, "outer frame `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mtdrDefaultHeight, "curb and shaft `height` in meters (> 0)")
	fs.Float64Var(&open, "open", mtdrDefaultOpen, "door opening `fraction` in [0, 1]")
	fs.Int64Var(&seed, "seed", mtdrDefaultSeed, "deterministic PRNG `seed` for masonry and plank variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh trapdoor takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh trapdoor needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "cellar", "pit", "bunker":
		default:
			return clikit.Usagef("-style must be cellar, pit, or bunker, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be in [0, 1], got %v", open)
		}

		opts := mtdrOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Seed:   seed,
		}

		built, rep, err := mtdrBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh trapdoor: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh trapdoor: mkdir: %w", err)
		}
		if err := mtdrWriteFileAtomic(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh trapdoor: write %s: %w", outPath, err)
		}

		rep.Output = outPath
		rep.Bytes = len(glbBytes)

		doc := mtdrResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshtrapdoor"},
			mtdrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, open=%.2f, submeshes=%d, verts=%d, tris=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Open, doc.Submeshes, doc.Vertices, doc.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mtdrMatSpec struct {
	name      string
	color     [3]float64 // linear RGB
	roughness float32
	metallic  float32
}

type mtdrPalette struct {
	oak          mtdrMatSpec
	woodDark     mtdrMatSpec
	stone        mtdrMatSpec
	iron         mtdrMatSpec
	steel        mtdrMatSpec
	steelBright  mtdrMatSpec
	hazardYellow mtdrMatSpec
	shaftDark    mtdrMatSpec
}

func mtdrDefaultPalette() mtdrPalette {
	return mtdrPalette{
		oak: mtdrMatSpec{
			name:      "trapdoor_oak",
			color:     mtdrHexLinear(0x7c, 0x56, 0x34),
			roughness: 0.78,
			metallic:  0.02,
		},
		woodDark: mtdrMatSpec{
			name:      "trapdoor_wood_dark",
			color:     mtdrHexLinear(0x4a, 0x31, 0x1d),
			roughness: 0.84,
			metallic:  0.02,
		},
		stone: mtdrMatSpec{
			name:      "trapdoor_stone",
			color:     mtdrHexLinear(0x6e, 0x6c, 0x66),
			roughness: 0.88,
			metallic:  0.0,
		},
		iron: mtdrMatSpec{
			name:      "trapdoor_iron",
			color:     mtdrHexLinear(0x28, 0x2a, 0x2e),
			roughness: 0.48,
			metallic:  0.84,
		},
		steel: mtdrMatSpec{
			name:      "trapdoor_bunker_steel",
			color:     mtdrHexLinear(0x4b, 0x56, 0x52),
			roughness: 0.42,
			metallic:  0.72,
		},
		steelBright: mtdrMatSpec{
			name:      "trapdoor_machined_steel",
			color:     mtdrHexLinear(0x9a, 0xa2, 0xa8),
			roughness: 0.30,
			metallic:  0.90,
		},
		hazardYellow: mtdrMatSpec{
			name:      "trapdoor_hazard_yellow",
			color:     mtdrHexLinear(0xe2, 0xa8, 0x18),
			roughness: 0.44,
			metallic:  0.08,
		},
		shaftDark: mtdrMatSpec{
			name:      "trapdoor_shaft_void",
			color:     mtdrHexLinear(0x14, 0x14, 0x16),
			roughness: 0.96,
			metallic:  0.0,
		},
	}
}

type mtdrMeshes struct {
	oak          *mtdrSubmesh
	woodDark     *mtdrSubmesh
	stone        *mtdrSubmesh
	iron         *mtdrSubmesh
	steel        *mtdrSubmesh
	steelBright  *mtdrSubmesh
	hazardYellow *mtdrSubmesh
	shaftDark    *mtdrSubmesh
}

func mtdrNewMeshes() *mtdrMeshes {
	return &mtdrMeshes{
		oak:          &mtdrSubmesh{},
		woodDark:     &mtdrSubmesh{},
		stone:        &mtdrSubmesh{},
		iron:         &mtdrSubmesh{},
		steel:        &mtdrSubmesh{},
		steelBright:  &mtdrSubmesh{},
		hazardYellow: &mtdrSubmesh{},
		shaftDark:    &mtdrSubmesh{},
	}
}

func (g *mtdrMeshes) all() []*mtdrSubmesh {
	return []*mtdrSubmesh{
		g.oak, g.woodDark, g.stone, g.iron,
		g.steel, g.steelBright, g.hazardYellow, g.shaftDark,
	}
}

func (g *mtdrMeshes) mergeFrom(other *mtdrMeshes) {
	dst := g.all()
	src := other.all()
	for i := range dst {
		dst[i].appendSubmesh(src[i])
	}
}

func (g *mtdrMeshes) rotateAroundX(pivotY, pivotZ, angleRad float64) {
	if math.Abs(angleRad) < 1e-12 {
		return
	}
	c, s := math.Cos(angleRad), math.Sin(angleRad)
	for _, sub := range g.all() {
		sub.transform(func(p, n mtdrVec3) (mtdrVec3, mtdrVec3) {
			dy := p.y - pivotY
			dz := p.z - pivotZ
			rp := mtdrVec3{
				x: p.x,
				y: pivotY + dy*c - dz*s,
				z: pivotZ + dy*s + dz*c,
			}
			rn := mtdrVec3{
				x: n.x,
				y: n.y*c - n.z*s,
				z: n.y*s + n.z*c,
			}
			return rp, rn
		})
	}
}

func (g *mtdrMeshes) rotateAroundZ(pivotX, pivotY, angleRad float64) {
	if math.Abs(angleRad) < 1e-12 {
		return
	}
	c, s := math.Cos(angleRad), math.Sin(angleRad)
	for _, sub := range g.all() {
		sub.transform(func(p, n mtdrVec3) (mtdrVec3, mtdrVec3) {
			dx := p.x - pivotX
			dy := p.y - pivotY
			rp := mtdrVec3{
				x: pivotX + dx*c - dy*s,
				y: pivotY + dx*s + dy*c,
				z: p.z,
			}
			rn := mtdrVec3{
				x: n.x*c - n.y*s,
				y: n.x*s + n.y*c,
				z: n.z,
			}
			return rp, rn
		})
	}
}

func (g *mtdrMeshes) rotateAroundY(pivotX, pivotZ, angleRad float64) {
	if math.Abs(angleRad) < 1e-12 {
		return
	}
	c, s := math.Cos(angleRad), math.Sin(angleRad)
	for _, sub := range g.all() {
		sub.transform(func(p, n mtdrVec3) (mtdrVec3, mtdrVec3) {
			dx := p.x - pivotX
			dz := p.z - pivotZ
			rp := mtdrVec3{
				x: pivotX + dx*c + dz*s,
				y: p.y,
				z: pivotZ - dx*s + dz*c,
			}
			rn := mtdrVec3{
				x: n.x*c + n.z*s,
				y: n.y,
				z: -n.x*s + n.z*c,
			}
			return rp, rn
		})
	}
}

func (g *mtdrMeshes) bounds() (bMin, bMax [3]float64, ok bool) {
	bMin = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, s := range g.all() {
		for _, v := range s.positions {
			ok = true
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
	if !ok {
		return [3]float64{}, [3]float64{}, false
	}
	return bMin, bMax, true
}

func mtdrBuild(opts mtdrOptions) (*scenemodel.Built, mtdrReport, error) {
	rng := mtdrNewRNG(opts.Seed)
	meshes := mtdrNewMeshes()

	switch opts.Style {
	case "cellar":
		mtdrBuildCellar(meshes, opts, rng)
	case "pit":
		mtdrBuildPit(meshes, opts, rng)
	case "bunker":
		mtdrBuildBunker(meshes, opts, rng)
	default:
		return nil, mtdrReport{}, fmt.Errorf("gen mesh trapdoor: unsupported style %q", opts.Style)
	}

	bMin, bMax, ok := meshes.bounds()
	if !ok {
		return nil, mtdrReport{}, fmt.Errorf("gen mesh trapdoor: generated empty mesh for style %q", opts.Style)
	}

	// Ensure grounded at y = 0 if any subtle jitter dropped slightly below zero.
	if bMin[1] < 0 {
		shiftY := -bMin[1]
		for _, s := range meshes.all() {
			s.transform(func(p, n mtdrVec3) (mtdrVec3, mtdrVec3) {
				return mtdrVec3{x: p.x, y: p.y + shiftY, z: p.z}, n
			})
		}
		bMin, bMax, _ = meshes.bounds()
	}

	pal := mtdrDefaultPalette()
	matDefs := []struct {
		sub  *mtdrSubmesh
		spec mtdrMatSpec
	}{
		{meshes.oak, pal.oak},
		{meshes.woodDark, pal.woodDark},
		{meshes.stone, pal.stone},
		{meshes.iron, pal.iron},
		{meshes.steel, pal.steel},
		{meshes.steelBright, pal.steelBright},
		{meshes.hazardYellow, pal.hazardYellow},
		{meshes.shaftDark, pal.shaftDark},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 || len(def.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		matNames = append(matNames, def.spec.name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name: def.spec.name,
				BaseColor: math3d.Vec4{
					X: float32(def.spec.color[0]),
					Y: float32(def.spec.color[1]),
					Z: float32(def.spec.color[2]),
					W: 1.0,
				},
				Roughness: def.spec.roughness,
				Metallic:  def.spec.metallic,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("trapdoor")
	if err := root.AddChild(node); err != nil {
		return nil, mtdrReport{}, fmt.Errorf("gen mesh trapdoor: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"trapdoor": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "trapdoor",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}

	rep := mtdrReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtdrCleanVec3(bMin),
		BoundsMax: mtdrCleanVec3(bMax),
	}
	return built, rep, nil
}

// mtdrBuildCellar builds a medieval wooden plank floor trapdoor set in a stone
// and timber curb frame with forged iron strap hinges, recessed iron pull ring,
// diagonal plank battens, and top rungs of a cellar ladder descending into the shaft.
func mtdrBuildCellar(m *mtdrMeshes, opts mtdrOptions, rng *mtdrRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	minDim := math.Min(W, D)
	stoneBorder := mtdrClamp(minDim*0.13, 0.08, 0.24)
	timberW := mtdrClamp(minDim*0.075, 0.05, 0.14)
	timberH := mtdrClamp(H*0.16, 0.045, 0.11)
	lidThick := mtdrClamp(timberH*0.58, 0.028, 0.065)

	stoneH := math.Max(H-timberH, H*0.65)
	curbTop := stoneH + timberH

	innerW := math.Max(W-2*(stoneBorder+timberW), minDim*0.42)
	innerD := math.Max(D-2*(stoneBorder+timberW), minDim*0.42)
	halfInnerW := innerW * 0.5
	halfInnerD := innerD * 0.5
	halfW := W * 0.5
	halfD := D * 0.5

	// Dark cellar shaft bottom slab at y = 0.
	baseSlabH := math.Min(0.03, stoneH*0.15)
	mtdrAddBox(m.shaftDark, 0, baseSlabH*0.5, 0, innerW+0.04, baseSlabH, innerD+0.04)

	// Masonry shaft walls rising from y = 0 to stoneH, segmented into dressed ashlar courses.
	wallThickX := (W - innerW) * 0.5
	wallThickZ := (D - innerD) * 0.5
	mtdrAddStoneRingCourses(m.stone, halfW, halfD, halfInnerW, halfInnerD, 0, stoneH, 3, rng)

	// Inner dark timber shaft liner trim directly below the oak curb.
	linerH := math.Min(0.05, stoneH*0.2)
	linerT := math.Min(0.025, timberW*0.35)
	mtdrAddFrameRect(m.woodDark, halfInnerW+linerT, halfInnerD+linerT, halfInnerW, halfInnerD, stoneH-linerH, stoneH)

	// Chamfered oak timber curb frame around the opening.
	curbOuterW := halfInnerW + timberW
	curbOuterD := halfInnerD + timberW
	mtdrAddTimberCurb(m.oak, curbOuterW, curbOuterD, halfInnerW, halfInnerD, stoneH, curbTop)

	// Rabbeted inner ledge where the closed lid rests.
	ledgeW := math.Min(0.032, timberW*0.45)
	ledgeH := math.Min(0.03, timberH*0.45)
	lidSeatY := curbTop - lidThick
	mtdrAddFrameRect(m.woodDark, halfInnerW, halfInnerD, halfInnerW-ledgeW, halfInnerD-ledgeW, lidSeatY-ledgeH, lidSeatY)

	// Forged iron corner L-brackets and rivets on the oak curb.
	brkLen := math.Min(timberW*1.9, minDim*0.18)
	brkT := 0.008
	brkW := timberW * 0.55
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (curbOuterW - brkW*0.55)
			cz := sz * (curbOuterD - brkLen*0.5)
			mtdrAddBox(m.iron, cx, curbTop+brkT*0.5, cz, brkW, brkT, brkLen)
			cx2 := sx * (curbOuterW - brkLen*0.5)
			cz2 := sz * (curbOuterD - brkW*0.55)
			mtdrAddBox(m.iron, cx2, curbTop+brkT*0.5, cz2, brkLen, brkT, brkW)
			// Rivets on corner brackets.
			mtdrAddRivet(m.iron, sx*(curbOuterW-brkW*0.55), curbTop+brkT, sz*(curbOuterD-brkW*0.55), 0.011)
			mtdrAddRivet(m.iron, sx*(curbOuterW-brkW*0.55), curbTop+brkT, sz*(curbOuterD-brkLen*0.82), 0.010)
			mtdrAddRivet(m.iron, sx*(curbOuterW-brkLen*0.82), curbTop+brkT, sz*(curbOuterD-brkW*0.55), 0.010)
		}
	}

	// Cellar ladder descending along the back (-Z) inner shaft wall.
	ladderW := math.Min(innerW*0.54, 0.52)
	railW := mtdrClamp(minDim*0.032, 0.026, 0.05)
	railD := mtdrClamp(minDim*0.04, 0.032, 0.06)
	ladderZ := -halfInnerD + railD*0.5 + 0.03
	ladderTopY := lidSeatY - ledgeH - 0.015
	ladderBotY := baseSlabH
	if ladderTopY > ladderBotY+0.08 {
		for _, sx := range []float64{-1, 1} {
			rx := sx * (ladderW * 0.5)
			mtdrAddBox(m.woodDark, rx, 0.5*(ladderBotY+ladderTopY), ladderZ, railW, ladderTopY-ladderBotY, railD)
			// Iron wall anchor bracket near top of rail.
			mtdrAddBox(m.iron, rx, ladderTopY-0.05, -halfInnerD+0.018, railW*1.3, 0.022, 0.04)
		}
		rungCount := 3
		if ladderTopY-ladderBotY > 0.55 {
			rungCount = 4
		}
		rungR := mtdrClamp(minDim*0.014, 0.011, 0.02)
		for i := 0; i < rungCount; i++ {
			t := (float64(i) + 0.5) / float64(rungCount)
			ry := mtdrLerp(ladderBotY+0.03, ladderTopY-0.03, t)
			mtdrAddCylinderX(m.oak, 0, ry, ladderZ, rungR, ladderW-railW*0.4, 10)
		}
	}

	// Stationary hinge plates on the back (-Z) curb.
	hingeXOffsets := []float64{-innerW * 0.28, innerW * 0.28}
	hingePinZ := -halfInnerD - 0.008
	hingePinY := curbTop + 0.012
	hingeStrapW := mtdrClamp(innerW*0.075, 0.045, 0.085)
	hingePlateD := math.Min(timberW*0.85, 0.09)
	for _, hx := range hingeXOffsets {
		mtdrAddBox(m.iron, hx, curbTop+0.004, -halfInnerD-hingePlateD*0.5-0.006, hingeStrapW*1.15, 0.008, hingePlateD)
		mtdrAddRivet(m.iron, hx, curbTop+0.008, -halfInnerD-hingePlateD*0.65, 0.010)
		// Stationary knuckle barrels flanking the lid knuckle.
		mtdrAddCylinderX(m.iron, hx-hingeStrapW*0.42, hingePinY, hingePinZ, 0.015, hingeStrapW*0.28, 12)
		mtdrAddCylinderX(m.iron, hx+hingeStrapW*0.42, hingePinY, hingePinZ, 0.015, hingeStrapW*0.28, 12)
		// Continuous hinge pin.
		mtdrAddCylinderX(m.iron, hx, hingePinY, hingePinZ, 0.009, hingeStrapW*1.35, 10)
	}

	// Build the movable trapdoor leaf in its own mesh container, then swing around the back hinge axis.
	leaf := mtdrNewMeshes()
	lidGap := 0.006
	lidW := innerW - 2*lidGap
	lidD := innerD - 2*lidGap
	plankCount := 5
	if W > 1.35 {
		plankCount = 6
	}
	if W > 1.75 {
		plankCount = 7
	}
	plankGap := 0.005
	plankW := (lidW - float64(plankCount-1)*plankGap) / float64(plankCount)
	startX := -lidW*0.5 + plankW*0.5
	for i := 0; i < plankCount; i++ {
		px := startX + float64(i)*(plankW+plankGap)
		// Subtle deterministic plank thickness variation.
		thickJitter := (rng.float64() - 0.5) * 0.004
		pThick := lidThick + thickJitter
		py := curbTop - lidThick + pThick*0.5
		mtdrAddChamferBox(leaf.oak, px, py, 0, plankW, pThick, lidD, 0.004)
	}

	// Underside cross-battens + diagonal Z-brace batten.
	battenH := mtdrClamp(lidThick*0.72, 0.022, 0.048)
	battenD := mtdrClamp(lidD*0.10, 0.06, 0.11)
	battenW := lidW - 2*ledgeW - 0.04
	if battenW > 0.15 {
		battenY := lidSeatY - battenH*0.5
		zFront := lidD*0.5 - ledgeW - battenD*0.5 - 0.03
		zBack := -lidD*0.5 + ledgeW + battenD*0.5 + 0.03
		mtdrAddBox(leaf.woodDark, 0, battenY, zFront, battenW, battenH, battenD)
		mtdrAddBox(leaf.woodDark, 0, battenY, zBack, battenW, battenH, battenD)
		// Diagonal brace between the two battens.
		diagA := mtdrVec3{x: -battenW * 0.36, y: battenY, z: zBack + battenD*0.4}
		diagB := mtdrVec3{x: battenW * 0.36, y: battenY, z: zFront - battenD*0.4}
		mtdrAddRectBar(leaf.woodDark, diagA, diagB, battenD*0.85, battenH*0.92)
	}

	// Forged iron strap hinges across the top of the trapdoor leaf.
	strapLen := lidD * 0.72
	strapT := 0.009
	for _, hx := range hingeXOffsets {
		// Main tapered strap body (two-step forged taper).
		z0 := -halfInnerD + lidGap
		mtdrAddBox(leaf.iron, hx, curbTop+strapT*0.5, z0+strapLen*0.32, hingeStrapW, strapT, strapLen*0.64)
		mtdrAddBox(leaf.iron, hx, curbTop+strapT*0.5, z0+strapLen*0.78, hingeStrapW*0.72, strapT, strapLen*0.32)
		// Spear-tip finial at front of strap.
		mtdrAddCylinderY(leaf.iron, hx, curbTop+strapT*0.5, z0+strapLen*0.95, hingeStrapW*0.42, strapT, 6)
		// Center moving knuckle around hinge pin.
		mtdrAddCylinderX(leaf.iron, hx, hingePinY, hingePinZ, 0.015, hingeStrapW*0.52, 12)
		// Rivets along strap.
		for _, frac := range []float64{0.14, 0.36, 0.58, 0.80} {
			mtdrAddRivet(leaf.iron, hx, curbTop+strapT, z0+strapLen*frac, 0.010)
		}
	}

	// Recessed iron pull ring near the front (+Z) center of the lid.
	ringZ := halfInnerD - math.Max(0.14, lidD*0.17)
	plateW := mtdrClamp(innerW*0.14, 0.09, 0.16)
	plateD := plateW * 0.92
	mtdrAddBox(leaf.iron, 0, curbTop+0.004, ringZ, plateW, 0.008, plateD)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mtdrAddRivet(leaf.iron, sx*plateW*0.36, curbTop+0.008, ringZ+sz*plateD*0.36, 0.007)
		}
	}
	// Staple eye loop and forged pull ring.
	eyeZ := ringZ - plateD*0.18
	mtdrAddCylinderX(leaf.iron, 0, curbTop+0.016, eyeZ, 0.009, 0.032, 10)
	ringMesh := mtdrNewMeshes()
	ringR := mtdrClamp(plateW*0.30, 0.028, 0.048)
	mtdrAddTorusY(ringMesh.iron, 0, curbTop+0.016, eyeZ+ringR*0.82, ringR, 0.008, 16, 8)
	// Slight lift on the pull ring when door is opened.
	if opts.Open > 0.01 {
		ringMesh.rotateAroundX(curbTop+0.016, eyeZ, -opts.Open*0.55)
	}
	leaf.mergeFrom(ringMesh)

	// Swing the trapdoor leaf open around the back hinge axis (-X rotation lifts +Z upward).
	if opts.Open > 0 {
		openAngle := -opts.Open * (102.0 * math.Pi / 180.0)
		leaf.rotateAroundX(hingePinY, hingePinZ, openAngle)
	}
	m.mergeFrom(leaf)

	// Unused wallThickX/wallThickZ check: add outer stone apron bevel around bottom for grounded silhouette.
	apronH := math.Min(0.035, stoneH*0.12)
	apronPad := math.Min(0.025, math.Min(wallThickX, wallThickZ)*0.25)
	mtdrAddFrameRect(m.stone, halfW+apronPad, halfD+apronPad, halfInnerW, halfInnerD, 0, apronH)
}

// mtdrBuildPit builds a dungeon bi-parting iron-barred pit-trap hatch set in an
// ashlar stone floor collar with a side lever trigger, heavy hinge pins, and a
// recessed dark pit shaft.
func mtdrBuildPit(m *mtdrMeshes, opts mtdrOptions, rng *mtdrRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	minDim := math.Min(W, D)
	collarW := mtdrClamp(minDim*0.18, 0.12, 0.28)
	innerW := math.Max(W-2*collarW, minDim*0.48)
	innerD := math.Max(D-2*collarW, minDim*0.48)
	halfW := W * 0.5
	halfD := D * 0.5
	halfInnerW := innerW * 0.5
	halfInnerD := innerD * 0.5

	// Dark recessed pit floor slab at y = 0.
	pitFloorH := math.Min(0.035, H*0.12)
	mtdrAddBox(m.shaftDark, 0, pitFloorH*0.5, 0, innerW+0.04, pitFloorH, innerD+0.04)

	// Heavy dungeon ashlar stone floor collar & pit shaft masonry.
	mtdrAddStoneRingCourses(m.stone, halfW, halfD, halfInnerW, halfInnerD, 0, H, 3, rng)

	// Top dressed stone coping slabs with slight chamfered relief.
	copingH := math.Min(0.04, H*0.12)
	mtdrAddStoneCoping(m.stone, halfW+0.015, halfD+0.015, halfInnerW-0.005, halfInnerD-0.005, H-copingH, H, rng)

	// Interior iron pit wall spikes / brackets descending inside the shaft for dungeon detail.
	spikeY := pitFloorH + (H-pitFloorH)*0.45
	spikeLen := math.Min(0.07, innerW*0.09)
	for _, zFrac := range []float64{-0.26, 0.26} {
		sz := zFrac * innerD
		mtdrAddBar(m.iron, mtdrVec3{-halfInnerW, spikeY, sz}, mtdrVec3{-halfInnerW + spikeLen, spikeY - 0.015, sz}, 0.011, 6)
		mtdrAddBar(m.iron, mtdrVec3{halfInnerW, spikeY, sz}, mtdrVec3{halfInnerW - spikeLen, spikeY - 0.015, sz}, 0.011, 6)
	}

	// Inlaid forged iron rim collar around the pit opening.
	rimW := mtdrClamp(collarW*0.32, 0.035, 0.07)
	rimT := 0.016
	mtdrAddFrameRect(m.iron, halfInnerW+rimW, halfInnerD+rimW, halfInnerW-0.008, halfInnerD-0.008, H-0.004, H+rimT)
	// Corner bolts on iron rim.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mtdrAddRivet(m.iron, sx*(halfInnerW+rimW*0.5), H+rimT, sz*(halfInnerD+rimW*0.5), 0.012)
		}
	}

	// Heavy hinge pintle brackets along left (-X) and right (+X) pit edges.
	hingeZOffsets := []float64{-innerD * 0.30, innerD * 0.30}
	hingePinY := H + rimT + 0.014
	leftPinX := -halfInnerW - 0.012
	rightPinX := halfInnerW + 0.012
	for _, hz := range hingeZOffsets {
		for _, px := range []float64{leftPinX, rightPinX} {
			mtdrAddBox(m.iron, px, H+rimT*0.5, hz, 0.05, rimT*1.6, 0.09)
			mtdrAddCylinderZ(m.iron, px, hingePinY, hz-0.032, 0.016, 0.026, 10)
			mtdrAddCylinderZ(m.iron, px, hingePinY, hz+0.032, 0.016, 0.026, 10)
			mtdrAddCylinderZ(m.iron, px, hingePinY, hz, 0.010, 0.11, 10)
		}
	}

	// Build bi-parting iron-barred pit doors (left and right leaves).
	leafGap := 0.008
	leafW := halfInnerW - leafGap*1.5
	leafD := innerD - 0.016
	frameBarW := mtdrClamp(minDim*0.038, 0.028, 0.055)
	frameBarH := mtdrClamp(H*0.08, 0.028, 0.048)
	barR := mtdrClamp(minDim*0.012, 0.009, 0.018)
	doorCenterY := H + rimT*0.4

	openAngleRad := opts.Open * (95.0 * math.Pi / 180.0)

	for _, side := range []float64{-1, 1} {
		leaf := mtdrNewMeshes()
		// Leaf spans from outer hinge edge to center seam.
		var xOuter, xInner float64
		if side < 0 {
			xOuter = -halfInnerW + leafGap
			xInner = -leafGap * 0.5
		} else {
			xOuter = halfInnerW - leafGap
			xInner = leafGap * 0.5
		}
		cx := 0.5 * (xOuter + xInner)
		spanW := math.Abs(xInner - xOuter)

		// Perimeter iron frame bars (outer, inner, front, back).
		mtdrAddBox(leaf.iron, xOuter-side*frameBarW*0.5, doorCenterY, 0, frameBarW, frameBarH, leafD)
		mtdrAddBox(leaf.iron, xInner+side*frameBarW*0.5, doorCenterY, 0, frameBarW, frameBarH, leafD)
		mtdrAddBox(leaf.iron, cx, doorCenterY, -leafD*0.5+frameBarW*0.5, spanW, frameBarH, frameBarW)
		mtdrAddBox(leaf.iron, cx, doorCenterY, leafD*0.5-frameBarW*0.5, spanW, frameBarH, frameBarW)

		// Center strike flange on right leaf for tight overlap when closed.
		if side > 0 {
			mtdrAddBox(leaf.iron, xInner-0.004, doorCenterY+frameBarH*0.5+0.004, 0, 0.026, 0.008, leafD*0.92)
		}

		// Corner gusset plates and rivets.
		for _, sz := range []float64{-1, 1} {
			mtdrAddBox(leaf.iron, xOuter-side*frameBarW*0.9, doorCenterY+frameBarH*0.5+0.003, sz*(leafD*0.5-frameBarW*0.9), frameBarW*1.6, 0.006, frameBarW*1.6)
			mtdrAddRivet(leaf.iron, xOuter-side*frameBarW*0.65, doorCenterY+frameBarH*0.5+0.006, sz*(leafD*0.5-frameBarW*0.65), 0.009)
		}

		// Longitudinal grate bars running along Z.
		nBarsX := 3
		if leafW > 0.55 {
			nBarsX = 4
		}
		innerSpanX := spanW - 2*frameBarW
		innerSpanZ := leafD - 2*frameBarW
		for i := 1; i <= nBarsX; i++ {
			frac := float64(i) / float64(nBarsX+1)
			bx := cx - innerSpanX*0.5 + frac*innerSpanX
			mtdrAddCylinderZ(leaf.iron, bx, doorCenterY, 0, barR, innerSpanZ+0.01, 8)
		}

		// Transverse grate bars running along X with forged collar rings at intersections.
		nBarsZ := 4
		if leafD > 1.3 {
			nBarsZ = 5
		}
		for j := 1; j <= nBarsZ; j++ {
			frac := float64(j) / float64(nBarsZ+1)
			bz := -innerSpanZ*0.5 + frac*innerSpanZ
			mtdrAddCylinderX(leaf.iron, cx, doorCenterY, bz, barR*0.92, innerSpanX+0.01, 8)
			for i := 1; i <= nBarsX; i++ {
				ifrac := float64(i) / float64(nBarsX+1)
				bx := cx - innerSpanX*0.5 + ifrac*innerSpanX
				mtdrAddBox(leaf.iron, bx, doorCenterY, bz, barR*2.5, barR*2.5, barR*2.5)
			}
		}

		// Moving hinge knuckles connecting leaf to outer hinge pin.
		pinX := rightPinX
		if side < 0 {
			pinX = leftPinX
		}
		for _, hz := range hingeZOffsets {
			mtdrAddCylinderZ(leaf.iron, pinX, hingePinY, hz, 0.016, 0.036, 10)
			// Strap tying knuckle to outer leaf rail.
			mtdrAddBox(leaf.iron, 0.5*(pinX+xOuter-side*frameBarW*0.5), doorCenterY+frameBarH*0.35, hz, math.Abs(pinX-xOuter)+frameBarW, 0.012, 0.034)
		}

		// Swing left leaf upward-left (+Z rotation) and right leaf upward-right (-Z rotation).
		if opts.Open > 0 {
			if side < 0 {
				leaf.rotateAroundZ(leftPinX, hingePinY, openAngleRad)
			} else {
				leaf.rotateAroundZ(rightPinX, hingePinY, -openAngleRad)
			}
		}
		m.mergeFrom(leaf)
	}

	// Side lever trigger mechanism mounted on the right-front (+X, +Z) ashlar collar.
	leverX := halfInnerW + collarW*0.55
	leverZ := halfInnerD * 0.55
	// Iron quadrant housing.
	mtdrAddBox(m.iron, leverX, H+0.03, leverZ, 0.075, 0.06, 0.14)
	mtdrAddBox(m.iron, leverX-0.025, H+0.065, leverZ, 0.014, 0.045, 0.12)
	mtdrAddBox(m.iron, leverX+0.025, H+0.065, leverZ, 0.014, 0.045, 0.12)
	// Mechanical trigger linkage rod into the pit rim.
	mtdrAddBar(m.iron, mtdrVec3{leverX - 0.035, H + 0.025, leverZ}, mtdrVec3{halfInnerW + 0.01, H + 0.018, leverZ}, 0.010, 8)

	// Pivoted lever arm (rotates from forward-tilted closed to pulled-back open).
	leverArm := mtdrNewMeshes()
	leverPivotY := H + 0.04
	leverLen := mtdrClamp(H*0.58, 0.24, 0.42)
	mtdrAddCylinderY(leverArm.iron, leverX, leverPivotY+leverLen*0.5, leverZ, 0.012, leverLen, 10)
	// T-handle grip at top of lever.
	mtdrAddCylinderX(leverArm.steelBright, leverX, leverPivotY+leverLen, leverZ, 0.016, 0.11, 10)
	mtdrAddCylinderX(leverArm.iron, leverX, leverPivotY, leverZ, 0.015, 0.08, 10)
	leverAngle := mtdrLerp(0.45, -0.55, opts.Open)
	leverArm.rotateAroundX(leverPivotY, leverZ, leverAngle)
	m.mergeFrom(leverArm)
}

// mtdrBuildBunker builds an industrial/military bolted steel bunker escape hatch
// with a raised circular steel coaming rim, yellow hazard border, central spoked
// handwheel lock, external heavy hinges, and interior steel ladder rungs.
func mtdrBuildBunker(m *mtdrMeshes, opts mtdrOptions, rng *mtdrRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	minDim := math.Min(W, D)
	halfW := W * 0.5
	halfD := D * 0.5

	// Concrete bunker foundation pad at base.
	padH := mtdrClamp(H*0.36, 0.14, 0.28)
	coamingH := math.Max(H-padH, H*0.45)
	coamingTop := padH + coamingH

	// Circular shaft dimensions inscribed inside the square bunker pad.
	outerR := minDim * 0.38
	wallT := mtdrClamp(outerR*0.12, 0.035, 0.075)
	innerR := math.Max(outerR-wallT, outerR*0.76)

	// Dark recessed cylindrical escape shaft bottom at y = 0.
	baseSlabH := math.Min(0.035, padH*0.25)
	mtdrAddCylinderY(m.shaftDark, 0, baseSlabH*0.5, 0, innerR+0.01, baseSlabH, 24)

	// Square concrete collar around the circular shaft (4 perimeter blocks framing the circular drum).
	mtdrAddBox(m.stone, 0, padH*0.5, -halfD+(halfD-outerR*0.72)*0.5, W, padH, halfD-outerR*0.72)
	mtdrAddBox(m.stone, 0, padH*0.5, halfD-(halfD-outerR*0.72)*0.5, W, padH, halfD-outerR*0.72)
	sideSpanZ := outerR * 1.44
	sideW := math.Max(halfW-outerR*0.72, 0.06)
	mtdrAddBox(m.stone, -halfW+sideW*0.5, padH*0.5, 0, sideW, padH, sideSpanZ)
	mtdrAddBox(m.stone, halfW-sideW*0.5, padH*0.5, 0, sideW, padH, sideSpanZ)

	// Yellow hazard border frame segmented with alternating hazard yellow & dark iron blocks.
	hazW := mtdrClamp(minDim*0.055, 0.035, 0.075)
	hazH := 0.018
	mtdrAddHazardBorder(m.hazardYellow, m.iron, halfW, halfD, hazW, padH, padH+hazH)

	// Corner anchor bolts on concrete pad.
	boltOffX := halfW - hazW - 0.045
	boltOffZ := halfD - hazW - 0.045
	if boltOffX > outerR*0.75 && boltOffZ > outerR*0.75 {
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mtdrAddCylinderY(m.steelBright, sx*boltOffX, padH+0.014, sz*boltOffZ, 0.018, 0.028, 6)
			}
		}
	}

	// Cylindrical steel coaming drum rising from y = baseSlabH to coamingTop.
	const segs = 28
	mtdrAddHollowCylinderY(m.steel, 0, baseSlabH, coamingTop, outerR, innerR, segs)

	// Wide bolted steel base flange ring sitting on top of the concrete pad.
	flangeR := outerR + mtdrClamp(minDim*0.065, 0.045, 0.09)
	flangeH := 0.026
	mtdrAddHollowCylinderY(m.steel, 0, padH, padH+flangeH, flangeR, outerR-0.005, segs)

	// Hex bolts around base flange.
	nFlangeBolts := 12
	boltRingR := 0.5 * (outerR + flangeR)
	for i := 0; i < nFlangeBolts; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(nFlangeBolts)
		bx := math.Cos(ang) * boltRingR
		bz := math.Sin(ang) * boltRingR
		mtdrAddCylinderY(m.steelBright, bx, padH+flangeH+0.010, bz, 0.013, 0.020, 6)
	}

	// 8 radial steel gusset ribs bracing the coaming drum.
	gussetH := coamingH * 0.65
	gussetW := 0.018
	gussetD := (flangeR - outerR) * 0.85
	for i := 0; i < 8; i++ {
		ang := (float64(i) + 0.5) * 2.0 * math.Pi / 8.0
		gMesh := mtdrNewMeshes()
		mtdrAddBox(gMesh.steel, outerR+gussetD*0.45, padH+flangeH+gussetH*0.5, 0, gussetD, gussetH, gussetW)
		gMesh.rotateAroundY(0, 0, ang)
		m.mergeFrom(gMesh)
	}

	// Top rubber/dark sealing gasket lip on the coaming rim.
	mtdrAddHollowCylinderY(m.shaftDark, 0, coamingTop, coamingTop+0.012, outerR-0.006, innerR+0.006, segs)

	// Interior welded steel ladder rungs along the back (-Z) wall of the escape shaft.
	rungW := math.Min(innerR*0.72, 0.34)
	rungZ := -innerR + 0.055
	rungCount := 3
	if coamingTop-baseSlabH > 0.55 {
		rungCount = 4
	}
	for i := 0; i < rungCount; i++ {
		t := (float64(i) + 0.5) / float64(rungCount)
		ry := mtdrLerp(baseSlabH+0.06, coamingTop-0.07, t)
		mtdrAddCylinderX(m.steelBright, 0, ry, rungZ, 0.012, rungW, 8)
		for _, sx := range []float64{-1, 1} {
			mtdrAddBar(m.steelBright, mtdrVec3{sx * rungW * 0.5, ry, rungZ}, mtdrVec3{sx * rungW * 0.5, ry, -innerR - 0.005}, 0.011, 8)
		}
	}

	// External heavy rear hinge assembly at -Z.
	hingeZ := -outerR - 0.055
	hingeY := coamingTop + 0.042
	hingeSpan := outerR * 0.56
	// Fixed hinge clevis brackets welded to coaming.
	for _, sx := range []float64{-1, 1} {
		hx := sx * (hingeSpan * 0.5)
		mtdrAddBox(m.iron, hx, coamingTop-0.03, -outerR-0.025, 0.042, 0.11, 0.075)
		mtdrAddCylinderX(m.iron, hx, hingeY, hingeZ, 0.024, 0.044, 12)
	}
	// Heavy machined steel hinge pin and counterbalance torsion spring coil.
	mtdrAddCylinderX(m.steelBright, 0, hingeY, hingeZ, 0.014, hingeSpan+0.12, 12)
	for i := -2; i <= 2; i++ {
		mtdrAddCylinderX(m.steelBright, float64(i)*0.024, hingeY, hingeZ, 0.024, 0.010, 12)
	}

	// Front (+Z) heavy latch catch bracket on the coaming rim.
	mtdrAddBox(m.iron, 0, coamingTop-0.02, outerR+0.024, 0.09, 0.07, 0.05)
	mtdrAddCylinderX(m.steelBright, 0, coamingTop+0.01, outerR+0.038, 0.011, 0.11, 10)

	// Build the movable circular steel bunker hatch lid in its own mesh container.
	lid := mtdrNewMeshes()
	lidR := outerR + 0.024
	lidBaseY := coamingTop + 0.010
	lidSkirtH := 0.038
	lidDomeH := mtdrClamp(minDim*0.045, 0.032, 0.068)

	// Stepped circular hatch lid skirt + subtle domed crown via lathe profile.
	lidProfile := [][2]float64{
		{0.0, lidBaseY},
		{lidR - 0.008, lidBaseY},
		{lidR, lidBaseY + 0.008},
		{lidR, lidBaseY + lidSkirtH},
		{lidR * 0.88, lidBaseY + lidSkirtH + lidDomeH*0.45},
		{lidR * 0.55, lidBaseY + lidSkirtH + lidDomeH*0.88},
		{lidR * 0.22, lidBaseY + lidSkirtH + lidDomeH},
		{0.0, lidBaseY + lidSkirtH + lidDomeH},
	}
	mtdrAddLatheY(lid.steel, 0, 0, lidProfile, segs)

	// Perimeter lid bolts around the outer bevel ring.
	nLidBolts := 12
	lidBoltR := lidR * 0.90
	lidBoltY := lidBaseY + lidSkirtH + lidDomeH*0.36
	for i := 0; i < nLidBolts; i++ {
		ang := float64(i)*2.0*math.Pi/float64(nLidBolts) + (rng.float64()-0.5)*0.02
		bx := math.Cos(ang) * lidBoltR
		bz := math.Sin(ang) * lidBoltR
		mtdrAddCylinderY(lid.steelBright, bx, lidBoltY, bz, 0.011, 0.018, 6)
	}

	// Twin heavy moving hinge arms welded from lid top to rear hinge pin.
	armTopY := lidBaseY + lidSkirtH + lidDomeH*0.5
	for _, sx := range []float64{-1, 1} {
		hx := sx * (hingeSpan * 0.34)
		mtdrAddBar(lid.iron, mtdrVec3{hx, armTopY, -outerR * 0.55}, mtdrVec3{hx, hingeY, hingeZ}, 0.020, 8)
		mtdrAddCylinderX(lid.iron, hx, hingeY, hingeZ, 0.023, 0.042, 12)
	}

	// Underside radial locking dog latches (4 steel bars visible when hatch swings open).
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		dog := mtdrNewMeshes()
		mtdrAddBox(dog.steelBright, innerR*0.52, lidBaseY-0.014, 0, innerR*0.82, 0.018, 0.028)
		dog.rotateAroundY(0, 0, ang)
		lid.mergeFrom(dog)
	}
	// Central underside hub gear housing.
	mtdrAddCylinderY(lid.iron, 0, lidBaseY-0.018, 0, outerR*0.22, 0.036, 16)

	// Central spoked handwheel lock on top of the hatch lid.
	wheelBaseY := lidBaseY + lidSkirtH + lidDomeH
	spindleH := mtdrClamp(minDim*0.07, 0.055, 0.10)
	// Raised threaded spindle boss & stem.
	mtdrAddCylinderY(lid.iron, 0, wheelBaseY+0.012, 0, outerR*0.16, 0.024, 16)
	mtdrAddCylinderY(lid.steelBright, 0, wheelBaseY+spindleH*0.5, 0, 0.022, spindleH, 12)

	wheelY := wheelBaseY + spindleH
	wheelR := mtdrClamp(outerR*0.44, 0.14, 0.24)
	wheel := mtdrNewMeshes()
	// Central hub cap.
	mtdrAddCylinderY(wheel.steelBright, 0, wheelY, 0, 0.038, 0.032, 14)
	mtdrAddCylinderY(wheel.iron, 0, wheelY+0.020, 0, 0.018, 0.014, 6)
	// High-visibility hazard yellow handwheel rim (torus).
	mtdrAddTorusY(wheel.hazardYellow, 0, wheelY, 0, wheelR, 0.018, 24, 10)
	// 6 radial steel spokes.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		spokeEnd := mtdrVec3{x: math.Cos(ang) * wheelR, y: wheelY, z: math.Sin(ang) * wheelR}
		mtdrAddBar(wheel.steelBright, mtdrVec3{0, wheelY, 0}, spokeEnd, 0.011, 8)
	}
	// Rotate handwheel proportionally when unlocked/open.
	if opts.Open > 0 {
		wheel.rotateAroundY(0, 0, opts.Open*math.Pi*0.75)
	}
	lid.mergeFrom(wheel)

	// Swing bunker hatch open around rear hinge axis (-X rotation lifts +Z upward).
	if opts.Open > 0 {
		openAngle := -opts.Open * (105.0 * math.Pi / 180.0)
		lid.rotateAroundX(hingeY, hingeZ, openAngle)
	}
	m.mergeFrom(lid)
}

// mtdrAddStoneRingCourses builds stacked courses of ashlar stone masonry around a rectangular opening.
func mtdrAddStoneRingCourses(sub *mtdrSubmesh, outerX, outerZ, innerX, innerZ, yMin, yMax float64, courses int, rng *mtdrRNG) {
	if courses < 1 {
		courses = 1
	}
	totalH := yMax - yMin
	courseH := totalH / float64(courses)
	gap := 0.004

	for c := 0; c < courses; c++ {
		cy0 := yMin + float64(c)*courseH
		cy1 := cy0 + courseH - gap
		if c == courses-1 {
			cy1 = yMax
		}
		ch := cy1 - cy0
		cy := 0.5 * (cy0 + cy1)

		// Front (+Z) and back (-Z) runs spanning full outerX.
		wallD := outerZ - innerZ
		nBlocksX := 4
		if outerX*2 > 1.5 {
			nBlocksX = 5
		}
		stagger := 0.0
		if c%2 == 1 {
			stagger = 0.5 / float64(nBlocksX)
		}
		for _, sz := range []float64{-1, 1} {
			cz := sz * (innerZ + wallD*0.5)
			mtdrAddSegmentedRunX(sub, -outerX, outerX, cy, cz, ch, wallD, nBlocksX, stagger, gap, rng)
		}

		// Left (-X) and right (+X) runs between -innerZ and +innerZ.
		wallW := outerX - innerX
		nBlocksZ := 3
		if innerZ*2 > 1.3 {
			nBlocksZ = 4
		}
		for _, sx := range []float64{-1, 1} {
			cx := sx * (innerX + wallW*0.5)
			mtdrAddSegmentedRunZ(sub, -innerZ, innerZ, cx, cy, wallW, ch, nBlocksZ, stagger, gap, rng)
		}
	}
}

func mtdrAddSegmentedRunX(sub *mtdrSubmesh, x0, x1, cy, cz, h, d float64, n int, stagger, gap float64, rng *mtdrRNG) {
	span := x1 - x0
	if span <= 1e-6 || n < 1 {
		return
	}
	step := span / float64(n)
	offset := stagger * span
	cur := x0
	for cur < x1-1e-6 {
		next := cur + step
		if cur == x0 && offset > 1e-4 && offset < step {
			next = x0 + offset
		}
		if next > x1 {
			next = x1
		}
		bw := (next - cur) - gap
		if bw > 0.01 {
			jitter := (rng.float64() - 0.5) * 0.006
			mtdrAddChamferBox(sub, 0.5*(cur+next), cy, cz+jitter*0.5, bw, h, d+jitter, 0.006)
		}
		cur = next
	}
}

func mtdrAddSegmentedRunZ(sub *mtdrSubmesh, z0, z1, cx, cy, w, h float64, n int, stagger, gap float64, rng *mtdrRNG) {
	span := z1 - z0
	if span <= 1e-6 || n < 1 {
		return
	}
	step := span / float64(n)
	offset := stagger * span
	cur := z0
	for cur < z1-1e-6 {
		next := cur + step
		if cur == z0 && offset > 1e-4 && offset < step {
			next = z0 + offset
		}
		if next > z1 {
			next = z1
		}
		bd := (next - cur) - gap
		if bd > 0.01 {
			jitter := (rng.float64() - 0.5) * 0.006
			mtdrAddChamferBox(sub, cx+jitter*0.5, cy, 0.5*(cur+next), w+jitter, h, bd, 0.006)
		}
		cur = next
	}
}

func mtdrAddStoneCoping(sub *mtdrSubmesh, outerX, outerZ, innerX, innerZ, y0, y1 float64, rng *mtdrRNG) {
	h := y1 - y0
	cy := 0.5 * (y0 + y1)
	wallD := outerZ - innerZ
	wallW := outerX - innerX
	for _, sz := range []float64{-1, 1} {
		mtdrAddSegmentedRunX(sub, -outerX, outerX, cy, sz*(innerZ+wallD*0.5), h, wallD, 4, 0, 0.005, rng)
	}
	for _, sx := range []float64{-1, 1} {
		mtdrAddSegmentedRunZ(sub, -innerZ, innerZ, sx*(innerX+wallW*0.5), cy, wallW, h, 3, 0, 0.005, rng)
	}
}

func mtdrAddTimberCurb(sub *mtdrSubmesh, outerX, outerZ, innerX, innerZ, y0, y1 float64) {
	h := y1 - y0
	cy := 0.5 * (y0 + y1)
	wallD := outerZ - innerZ
	wallW := outerX - innerX
	// Front and back beams spanning full outerX.
	mtdrAddChamferBox(sub, 0, cy, -innerZ-wallD*0.5, outerX*2, h, wallD, 0.006)
	mtdrAddChamferBox(sub, 0, cy, innerZ+wallD*0.5, outerX*2, h, wallD, 0.006)
	// Left and right beams fitted cleanly between front and back beams.
	mtdrAddChamferBox(sub, -innerX-wallW*0.5, cy, 0, wallW, h, innerZ*2, 0.006)
	mtdrAddChamferBox(sub, innerX+wallW*0.5, cy, 0, wallW, h, innerZ*2, 0.006)
}

func mtdrAddFrameRect(sub *mtdrSubmesh, outerX, outerZ, innerX, innerZ, y0, y1 float64) {
	h := y1 - y0
	cy := 0.5 * (y0 + y1)
	wallD := outerZ - innerZ
	wallW := outerX - innerX
	if wallD > 1e-6 {
		mtdrAddBox(sub, 0, cy, -innerZ-wallD*0.5, outerX*2, h, wallD)
		mtdrAddBox(sub, 0, cy, innerZ+wallD*0.5, outerX*2, h, wallD)
	}
	if wallW > 1e-6 {
		mtdrAddBox(sub, -innerX-wallW*0.5, cy, 0, wallW, h, innerZ*2)
		mtdrAddBox(sub, innerX+wallW*0.5, cy, 0, wallW, h, innerZ*2)
	}
}

func mtdrAddHazardBorder(yellowSub, darkSub *mtdrSubmesh, halfW, halfD, borderW, y0, y1 float64) {
	h := y1 - y0
	cy := 0.5 * (y0 + y1)
	segLen := math.Max(borderW*1.6, 0.09)

	// Front and back strips.
	nX := int(math.Max(4, math.Round((halfW*2)/segLen)))
	stepX := (halfW * 2) / float64(nX)
	for _, sz := range []float64{-1, 1} {
		cz := sz * (halfD - borderW*0.5)
		for i := 0; i < nX; i++ {
			cx := -halfW + (float64(i)+0.5)*stepX
			target := yellowSub
			if i%2 == 1 {
				target = darkSub
			}
			mtdrAddBox(target, cx, cy, cz, stepX-0.002, h, borderW)
		}
	}

	// Left and right strips between front and back borders.
	innerSpanZ := math.Max(halfD*2-2*borderW, 0.05)
	nZ := int(math.Max(4, math.Round(innerSpanZ/segLen)))
	stepZ := innerSpanZ / float64(nZ)
	for _, sx := range []float64{-1, 1} {
		cx := sx * (halfW - borderW*0.5)
		for i := 0; i < nZ; i++ {
			cz := -innerSpanZ*0.5 + (float64(i)+0.5)*stepZ
			target := yellowSub
			if (i+1)%2 == 1 {
				target = darkSub
			}
			mtdrAddBox(target, cx, cy, cz, borderW, h, stepZ-0.002)
		}
	}
}

func mtdrAddRivet(sub *mtdrSubmesh, x, y, z, r float64) {
	mtdrAddCylinderY(sub, x, y+r*0.35, z, r, r*0.7, 8)
}

// --- Low-level geometry builders ---

type mtdrVec3 struct {
	x, y, z float64
}

type mtdrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mtdrSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtdrNormalize3(nx, ny, nz)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mtdrSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mtdrSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mtdrSubmesh) appendSubmesh(other *mtdrSubmesh) {
	if other == nil || len(other.positions) == 0 {
		return
	}
	base := uint32(len(s.positions))
	s.positions = append(s.positions, other.positions...)
	s.normals = append(s.normals, other.normals...)
	s.uvs = append(s.uvs, other.uvs...)
	for _, idx := range other.indices {
		s.indices = append(s.indices, base+idx)
	}
}

func (s *mtdrSubmesh) transform(fn func(p, n mtdrVec3) (mtdrVec3, mtdrVec3)) {
	for i := range s.positions {
		p := mtdrVec3{float64(s.positions[i].X), float64(s.positions[i].Y), float64(s.positions[i].Z)}
		n := mtdrVec3{float64(s.normals[i].X), float64(s.normals[i].Y), float64(s.normals[i].Z)}
		np, nn := fn(p, n)
		nx, ny, nz := mtdrNormalize3(nn.x, nn.y, nn.z)
		s.positions[i] = math3d.Vec3{X: float32(np.x), Y: float32(np.y), Z: float32(np.z)}
		s.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	}
}

func mtdrAddBox(s *mtdrSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	addFace := func(p0, p1, p2, p3 mtdrVec3, nx, ny, nz, uScale, vScale float64) {
		v0 := s.addVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
		v1 := s.addVertex(p1.x, p1.y, p1.z, nx, ny, nz, uScale, 0)
		v2 := s.addVertex(p2.x, p2.y, p2.z, nx, ny, nz, uScale, vScale)
		v3 := s.addVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, vScale)
		s.addQuad(v0, v1, v2, v3)
	}

	// +Z front
	addFace(mtdrVec3{x0, y0, z1}, mtdrVec3{x1, y0, z1}, mtdrVec3{x1, y1, z1}, mtdrVec3{x0, y1, z1}, 0, 0, 1, sx, sy)
	// -Z back
	addFace(mtdrVec3{x1, y0, z0}, mtdrVec3{x0, y0, z0}, mtdrVec3{x0, y1, z0}, mtdrVec3{x1, y1, z0}, 0, 0, -1, sx, sy)
	// +X right
	addFace(mtdrVec3{x1, y0, z1}, mtdrVec3{x1, y0, z0}, mtdrVec3{x1, y1, z0}, mtdrVec3{x1, y1, z1}, 1, 0, 0, sz, sy)
	// -X left
	addFace(mtdrVec3{x0, y0, z0}, mtdrVec3{x0, y0, z1}, mtdrVec3{x0, y1, z1}, mtdrVec3{x0, y1, z0}, -1, 0, 0, sz, sy)
	// +Y top
	addFace(mtdrVec3{x0, y1, z1}, mtdrVec3{x1, y1, z1}, mtdrVec3{x1, y1, z0}, mtdrVec3{x0, y1, z0}, 0, 1, 0, sx, sz)
	// -Y bottom
	addFace(mtdrVec3{x0, y0, z0}, mtdrVec3{x1, y0, z0}, mtdrVec3{x1, y0, z1}, mtdrVec3{x0, y0, z1}, 0, -1, 0, sx, sz)
}

// mtdrAddChamferBox creates a box with a subtle chamfered top lip for crisp specular highlights on stone and timber.
func mtdrAddChamferBox(s *mtdrSubmesh, cx, cy, cz, sx, sy, sz, bevel float64) {
	b := math.Min(bevel, math.Min(sx, math.Min(sy, sz))*0.22)
	if b <= 1e-4 {
		mtdrAddBox(s, cx, cy, cz, sx, sy, sz)
		return
	}
	// Main lower body + slightly inset top bevel cap.
	bodyH := sy - b
	mtdrAddBox(s, cx, cy-b*0.5, cz, sx, bodyH, sz)
	mtdrAddBox(s, cx, cy+bodyH*0.5, cz, sx-2*b, b, sz-2*b)
}

func mtdrAddCylinderY(s *mtdrSubmesh, cx, cy, cz, r, h float64, segs int) {
	if r <= 1e-9 || h <= 1e-9 || segs < 3 {
		return
	}
	y0, y1 := cy-h*0.5, cy+h*0.5
	bot := make([]uint32, segs+1)
	top := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		px, pz := cx+ca*r, cz+sa*r
		bot[i] = s.addVertex(px, y0, pz, ca, 0, sa, u, 0)
		top[i] = s.addVertex(px, y1, pz, ca, 0, sa, u, h)
	}
	for i := 0; i < segs; i++ {
		s.addQuad(bot[i], top[i], top[i+1], bot[i+1])
	}
	// Caps.
	topCenter := s.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	botCenter := s.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	topCap := make([]uint32, segs+1)
	botCap := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		topCap[i] = s.addVertex(cx+ca*r, y1, cz+sa*r, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		botCap[i] = s.addVertex(cx+ca*r, y0, cz+sa*r, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		s.addTri(topCenter, topCap[i+1], topCap[i])
		s.addTri(botCenter, botCap[i], botCap[i+1])
	}
}

func mtdrAddCylinderX(s *mtdrSubmesh, cx, cy, cz, r, length float64, segs int) {
	mtdrAddBar(s, mtdrVec3{cx - length*0.5, cy, cz}, mtdrVec3{cx + length*0.5, cy, cz}, r, segs)
}

func mtdrAddCylinderZ(s *mtdrSubmesh, cx, cy, cz, r, length float64, segs int) {
	mtdrAddBar(s, mtdrVec3{cx, cy, cz - length*0.5}, mtdrVec3{cx, cy, cz + length*0.5}, r, segs)
}

// mtdrAddBar builds a capped cylinder between arbitrary 3D points a and b.
func mtdrAddBar(s *mtdrSubmesh, a, b mtdrVec3, r float64, segs int) {
	if r <= 1e-9 || segs < 3 {
		return
	}
	dx, dy, dz := b.x-a.x, b.y-a.y, b.z-a.z
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-9 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	ux, uy, uz := mtdrOrthoBasisX(ax, ay, az)
	vx, vy, vz := mtdrCross(ax, ay, az, ux, uy, uz)

	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ca*ux + sa*vx
		ny := ca*uy + sa*vy
		nz := ca*uz + sa*vz
		ringA[i] = s.addVertex(a.x+nx*r, a.y+ny*r, a.z+nz*r, nx, ny, nz, u, 0)
		ringB[i] = s.addVertex(b.x+nx*r, b.y+ny*r, b.z+nz*r, nx, ny, nz, u, length)
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ringA[i], ringA[i+1], ringB[i+1], ringB[i])
	}

	// End caps.
	capAC := s.addVertex(a.x, a.y, a.z, -ax, -ay, -az, 0.5, 0.5)
	capBC := s.addVertex(b.x, b.y, b.z, ax, ay, az, 0.5, 0.5)
	capA := make([]uint32, segs+1)
	capB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		ox := (ca*ux + sa*vx) * r
		oy := (ca*uy + sa*vy) * r
		oz := (ca*uz + sa*vz) * r
		capA[i] = s.addVertex(a.x+ox, a.y+oy, a.z+oz, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		capB[i] = s.addVertex(b.x+ox, b.y+oy, b.z+oz, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		s.addTri(capAC, capA[i+1], capA[i])
		s.addTri(capBC, capB[i], capB[i+1])
	}
}

// mtdrAddRectBar builds an oriented rectangular timber/iron bar between a and b.
func mtdrAddRectBar(s *mtdrSubmesh, a, b mtdrVec3, width, height float64) {
	dx, dy, dz := b.x-a.x, b.y-a.y, b.z-a.z
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-9 {
		return
	}
	// Axis along bar, up is world +Y, side is cross(up, axis).
	ax, ay, az := dx/length, dy/length, dz/length
	sx, sy, sz := mtdrCross(0, 1, 0, ax, ay, az)
	if sx*sx+sy*sy+sz*sz < 1e-6 {
		sx, sy, sz = mtdrOrthoBasisX(ax, ay, az)
	} else {
		sx, sy, sz = mtdrNormalize3(sx, sy, sz)
	}
	ux, uy, uz := mtdrCross(ax, ay, az, sx, sy, sz)

	hw, hh := width*0.5, height*0.5
	pt := func(base mtdrVec3, su, uu float64) mtdrVec3 {
		return mtdrVec3{
			x: base.x + sx*su + ux*uu,
			y: base.y + sy*su + uy*uu,
			z: base.z + sz*su + uz*uu,
		}
	}
	a0, a1, a2, a3 := pt(a, -hw, -hh), pt(a, hw, -hh), pt(a, hw, hh), pt(a, -hw, hh)
	b0, b1, b2, b3 := pt(b, -hw, -hh), pt(b, hw, -hh), pt(b, hw, hh), pt(b, -hw, hh)

	addFace := func(p0, p1, p2, p3 mtdrVec3, nx, ny, nz, us, vs float64) {
		v0 := s.addVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
		v1 := s.addVertex(p1.x, p1.y, p1.z, nx, ny, nz, us, 0)
		v2 := s.addVertex(p2.x, p2.y, p2.z, nx, ny, nz, us, vs)
		v3 := s.addVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, vs)
		s.addQuad(v0, v1, v2, v3)
	}
	addFace(a0, a1, b1, b0, -ux, -uy, -uz, width, length)
	addFace(a1, a2, b2, b1, sx, sy, sz, height, length)
	addFace(a2, a3, b3, b2, ux, uy, uz, width, length)
	addFace(a3, a0, b0, b3, -sx, -sy, -sz, height, length)
	addFace(a3, a2, a1, a0, -ax, -ay, -az, width, height)
	addFace(b0, b1, b2, b3, ax, ay, az, width, height)
}

// mtdrAddHollowCylinderY builds a thick-walled cylindrical ring/drum with outer, inner, top, and bottom faces.
func mtdrAddHollowCylinderY(s *mtdrSubmesh, cx, y0, y1, outerR, innerR float64, segs int) {
	if outerR <= innerR+1e-6 || y1 <= y0+1e-6 || segs < 3 {
		return
	}
	h := y1 - y0
	oBot := make([]uint32, segs+1)
	oTop := make([]uint32, segs+1)
	iBot := make([]uint32, segs+1)
	iTop := make([]uint32, segs+1)
	tOut := make([]uint32, segs+1)
	tIn := make([]uint32, segs+1)
	bOut := make([]uint32, segs+1)
	bIn := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		ox, oz := cx+ca*outerR, sa*outerR
		ix, iz := cx+ca*innerR, sa*innerR

		oBot[i] = s.addVertex(ox, y0, oz, ca, 0, sa, u, 0)
		oTop[i] = s.addVertex(ox, y1, oz, ca, 0, sa, u, h)
		iBot[i] = s.addVertex(ix, y0, iz, -ca, 0, -sa, u, 0)
		iTop[i] = s.addVertex(ix, y1, iz, -ca, 0, -sa, u, h)

		tOut[i] = s.addVertex(ox, y1, oz, 0, 1, 0, u, 1)
		tIn[i] = s.addVertex(ix, y1, iz, 0, 1, 0, u, 0)
		bOut[i] = s.addVertex(ox, y0, oz, 0, -1, 0, u, 1)
		bIn[i] = s.addVertex(ix, y0, iz, 0, -1, 0, u, 0)
	}
	for i := 0; i < segs; i++ {
		// Outer wall (outward normal).
		s.addQuad(oBot[i], oTop[i], oTop[i+1], oBot[i+1])
		// Inner wall (inward normal).
		s.addQuad(iBot[i], iBot[i+1], iTop[i+1], iTop[i])
		// Top annular rim (+Y normal).
		s.addQuad(tIn[i], tIn[i+1], tOut[i+1], tOut[i])
		// Bottom annular rim (-Y normal).
		s.addQuad(bOut[i], bOut[i+1], bIn[i+1], bIn[i])
	}
}

// mtdrAddLatheY revolves a 2D (radius, y) profile around the Y axis at (cx, cz).
func mtdrAddLatheY(s *mtdrSubmesh, cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := make([][]uint32, len(profile))
	for i, pt := range profile {
		r, y := pt[0], pt[1]
		// Estimate outward profile normal from adjacent segments.
		var nr, ny float64
		if i == 0 {
			dr := profile[1][0] - profile[0][0]
			dy := profile[1][1] - profile[0][1]
			nr, ny = dy, -dr
		} else if i == len(profile)-1 {
			dr := profile[i][0] - profile[i-1][0]
			dy := profile[i][1] - profile[i-1][1]
			nr, ny = dy, -dr
		} else {
			dr := profile[i+1][0] - profile[i-1][0]
			dy := profile[i+1][1] - profile[i-1][1]
			nr, ny = dy, -dr
		}
		nl := math.Hypot(nr, ny)
		if nl > 1e-9 {
			nr /= nl
			ny /= nl
		} else {
			nr, ny = 0, 1
		}
		vCoord := float64(i) / float64(len(profile)-1)
		ring := make([]uint32, segs+1)
		for k := 0; k <= segs; k++ {
			uCoord := float64(k) / float64(segs)
			ang := uCoord * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx, nz := ca*nr, sa*nr
			ring[k] = s.addVertex(cx+ca*r, y, cz+sa*r, nx, ny, nz, uCoord, vCoord)
		}
		rings[i] = ring
	}
	for i := 0; i < len(profile)-1; i++ {
		for k := 0; k < segs; k++ {
			s.addQuad(rings[i][k], rings[i+1][k], rings[i+1][k+1], rings[i][k+1])
		}
	}
}

// mtdrAddTorusY builds a horizontal torus centered at (cx, cy, cz) lying in the XZ plane.
func mtdrAddTorusY(s *mtdrSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-9 || minorR <= 1e-9 || majSegs < 3 || minSegs < 3 {
		return
	}
	rings := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ring := make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + minorR*sp
			pz := cz + r*st
			nx := cp * ct
			ny := sp
			nz := cp * st
			ring[j] = s.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
		rings[i] = ring
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			s.addQuad(rings[i][j], rings[i+1][j], rings[i+1][j+1], rings[i][j+1])
		}
	}
}

// --- Math, color, RNG, and file helpers ---

func mtdrOrthoBasisX(ax, ay, az float64) (float64, float64, float64) {
	rx, ry, rz := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		rx, ry, rz = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mtdrCross(rx, ry, rz, ax, ay, az)
	return mtdrNormalize3(ux, uy, uz)
}

func mtdrCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mtdrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtdrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mtdrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mtdrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtdrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtdrCleanZero(v[0]), mtdrCleanZero(v[1]), mtdrCleanZero(v[2])}
}

func mtdrHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mtdrSRGBToLinear(float64(r) / 255.0),
		mtdrSRGBToLinear(float64(g) / 255.0),
		mtdrSRGBToLinear(float64(b) / 255.0),
	}
}

func mtdrSRGBToLinear(c float64) float64 {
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

type mtdrRNG struct {
	state uint64
}

func mtdrNewRNG(seed int64) *mtdrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtdrRNG{state: s}
}

func (r *mtdrRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtdrRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mtdrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtrapdoor-*.tmp")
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
