package meshdo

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mknlDefaultStyle = "doghouse"
	mknlDefaultBowls = true
	mknlDefaultSeed  = int64(1)

	mknlMinWidth  = 0.5
	mknlMaxWidth  = 8.0
	mknlMinDepth  = 0.5
	mknlMaxDepth  = 8.0
	mknlMinHeight = 0.5
	mknlMaxHeight = 5.0
)

// mknlCommand builds the hound, medieval-kennel and military-kennel styles of kiln gen mesh doghouse, the models kiln gen mesh kennel made before it was merged into doghouse.
var mknlCommand = &clikit.Command{
	Name:   "meshdoghouse",
	Define: mknlDefine,
}

type mknlOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	bowls  bool
	seed   int64
}

type mknlReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Bowls     bool       `json:"bowls"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mknlResult struct {
	clikit.Result
	mknlReport
}

func mknlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		bowls   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mknlDefaultStyle, "kennel `style`: doghouse, medieval, or military")
	fs.Float64Var(&width, "width", 0, "kennel `width` in meters (0 uses style default; otherwise 0.5..8.0)")
	fs.Float64Var(&depth, "depth", 0, "kennel `depth` in meters (0 uses style default; otherwise 0.5..8.0)")
	fs.Float64Var(&height, "height", 0, "kennel `height` in meters (0 uses style default; otherwise 0.5..5.0)")
	fs.BoolVar(&bowls, "bowl", mknlDefaultBowls, "include food/water bowls, feed trough, or water bucket props")
	fs.Int64Var(&seed, "seed", mknlDefaultSeed, "deterministic PRNG `seed` for plank, shingle, and straw variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh doghouse takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh doghouse needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "doghouse", "medieval", "military":
		default:
			return clikit.Usagef("-style must be doghouse, medieval, or military, got %q", style)
		}

		for _, dim := range []struct {
			name     string
			val      float64
			min, max float64
		}{
			{"-width", width, mknlMinWidth, mknlMaxWidth},
			{"-depth", depth, mknlMinDepth, mknlMaxDepth},
			{"-height", height, mknlMinHeight, mknlMaxHeight},
		} {
			if math.IsNaN(dim.val) || math.IsInf(dim.val, 0) || (dim.val != 0 && (dim.val < dim.min || dim.val > dim.max)) {
				return clikit.Usagef("%s must be 0 or in [%.1f, %.1f], got %v", dim.name, dim.min, dim.max, dim.val)
			}
		}

		defW, defD, defH := mknlDefaultDims(style)
		if width == 0 {
			width = defW
		}
		if depth == 0 {
			depth = defD
		}
		if height == 0 {
			height = defH
		}

		opts := mknlOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			bowls:  bowls,
			seed:   seed,
		}

		rep, err := mknlWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mknlResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdoghouse"},
			mknlReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, bowls=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Bowls, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mknlDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "medieval":
		return 2.20, 2.00, 2.15
	case "military":
		return 2.80, 3.20, 2.25
	default: // doghouse
		return 1.15, 1.45, 1.25
	}
}

// ---------------------------------------------------------------------------
// Material Palette & Submesh Containers
// ---------------------------------------------------------------------------

type mknlPalette struct {
	woodColor    math3d.Vec4
	woodRough    float32
	woodMetal    float32
	trimColor    math3d.Vec4
	trimRough    float32
	trimMetal    float32
	roofColor    math3d.Vec4
	roofRough    float32
	roofMetal    float32
	stoneColor   math3d.Vec4
	stoneRough   float32
	metalColor   math3d.Vec4
	metalRough   float32
	metalMetal   float32
	ironColor    math3d.Vec4
	ironRough    float32
	ironMetal    float32
	ceramicColor math3d.Vec4
	ceramicRough float32
	strawColor   math3d.Vec4
	strawRough   float32
	waterColor   math3d.Vec4
	waterRough   float32
}

func mknlBuildPalette(style string) mknlPalette {
	p := mknlPalette{
		woodColor:    mknlSRGBVec4(0.54, 0.36, 0.21),
		woodRough:    0.78,
		woodMetal:    0.02,
		trimColor:    mknlSRGBVec4(0.84, 0.79, 0.70),
		trimRough:    0.66,
		trimMetal:    0.03,
		roofColor:    mknlSRGBVec4(0.36, 0.22, 0.16),
		roofRough:    0.84,
		roofMetal:    0.04,
		stoneColor:   mknlSRGBVec4(0.52, 0.50, 0.46),
		stoneRough:   0.88,
		metalColor:   mknlSRGBVec4(0.72, 0.75, 0.78),
		metalRough:   0.32,
		metalMetal:   0.86,
		ironColor:    mknlSRGBVec4(0.18, 0.19, 0.21),
		ironRough:    0.52,
		ironMetal:    0.78,
		ceramicColor: mknlSRGBVec4(0.70, 0.22, 0.17),
		ceramicRough: 0.28,
		strawColor:   mknlSRGBVec4(0.80, 0.66, 0.30),
		strawRough:   0.92,
		waterColor:   mknlSRGBVec4(0.24, 0.48, 0.62),
		waterRough:   0.12,
	}

	switch style {
	case "medieval":
		p.woodColor = mknlSRGBVec4(0.38, 0.26, 0.16)
		p.woodRough = 0.84
		p.trimColor = mknlSRGBVec4(0.29, 0.19, 0.12)
		p.trimRough = 0.86
		p.roofColor = mknlSRGBVec4(0.32, 0.24, 0.17)
		p.roofRough = 0.88
		p.stoneColor = mknlSRGBVec4(0.49, 0.47, 0.43)
		p.ironColor = mknlSRGBVec4(0.15, 0.15, 0.17)
		p.ironRough = 0.56
	case "military":
		p.woodColor = mknlSRGBVec4(0.32, 0.36, 0.25) // olive drab insulated shelter
		p.woodRough = 0.62
		p.woodMetal = 0.12
		p.trimColor = mknlSRGBVec4(0.21, 0.24, 0.18) // dark tactical trim / rubber flap
		p.trimRough = 0.72
		p.trimMetal = 0.18
		p.roofColor = mknlSRGBVec4(0.64, 0.67, 0.70) // galvanized corrugated canopy
		p.roofRough = 0.36
		p.roofMetal = 0.82
		p.stoneColor = mknlSRGBVec4(0.56, 0.55, 0.53) // poured concrete pad
		p.stoneRough = 0.86
		p.metalColor = mknlSRGBVec4(0.70, 0.73, 0.76) // galvanized steel pipe & chainlink
		p.metalRough = 0.34
		p.metalMetal = 0.85
		p.ceramicColor = mknlSRGBVec4(0.86, 0.66, 0.12) // tactical warning placard
		p.ceramicRough = 0.42
	}

	return p
}

type mknlMats struct {
	wood    *mknlSubmesh
	trim    *mknlSubmesh
	roof    *mknlSubmesh
	stone   *mknlSubmesh
	metal   *mknlSubmesh
	iron    *mknlSubmesh
	ceramic *mknlSubmesh
	straw   *mknlSubmesh
	water   *mknlSubmesh
}

func mknlNewMats() *mknlMats {
	return &mknlMats{
		wood:    &mknlSubmesh{},
		trim:    &mknlSubmesh{},
		roof:    &mknlSubmesh{},
		stone:   &mknlSubmesh{},
		metal:   &mknlSubmesh{},
		iron:    &mknlSubmesh{},
		ceramic: &mknlSubmesh{},
		straw:   &mknlSubmesh{},
		water:   &mknlSubmesh{},
	}
}

func (m *mknlMats) all() []*mknlSubmesh {
	return []*mknlSubmesh{m.wood, m.trim, m.roof, m.stone, m.metal, m.iron, m.ceramic, m.straw, m.water}
}

// ---------------------------------------------------------------------------
// Top-Level Builder & GLB Writer
// ---------------------------------------------------------------------------

func mknlBuildModel(opts mknlOptions) (*scenemodel.Built, mknlReport, error) {
	if opts.width < mknlMinWidth || opts.width > mknlMaxWidth ||
		opts.depth < mknlMinDepth || opts.depth > mknlMaxDepth ||
		opts.height < mknlMinHeight || opts.height > mknlMaxHeight {
		return nil, mknlReport{}, fmt.Errorf("gen mesh doghouse: invalid dimensions %.2fx%.2fx%.2f", opts.width, opts.depth, opts.height)
	}

	m := mknlNewMats()
	rng := mknlNewRNG(opts.seed)

	switch opts.style {
	case "doghouse":
		mknlBuildDoghouse(opts, rng, m)
	case "medieval":
		mknlBuildMedieval(opts, rng, m)
	case "military":
		mknlBuildMilitary(opts, rng, m)
	default:
		return nil, mknlReport{}, fmt.Errorf("gen mesh doghouse: unsupported style %q", opts.style)
	}

	mknlGround(m.all())

	pal := mknlBuildPalette(opts.style)
	matDefs := []struct {
		sub *mknlSubmesh
		mat scenemodel.Material
	}{
		{
			sub: m.wood,
			mat: scenemodel.Material{
				Name:      "kennel_wood",
				BaseColor: pal.woodColor,
				Roughness: pal.woodRough,
				Metallic:  pal.woodMetal,
			},
		},
		{
			sub: m.trim,
			mat: scenemodel.Material{
				Name:      "kennel_trim",
				BaseColor: pal.trimColor,
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
			},
		},
		{
			sub: m.roof,
			mat: scenemodel.Material{
				Name:      "kennel_roof",
				BaseColor: pal.roofColor,
				Roughness: pal.roofRough,
				Metallic:  pal.roofMetal,
			},
		},
		{
			sub: m.stone,
			mat: scenemodel.Material{
				Name:      "kennel_stone",
				BaseColor: pal.stoneColor,
				Roughness: pal.stoneRough,
				Metallic:  0.02,
			},
		},
		{
			sub: m.metal,
			mat: scenemodel.Material{
				Name:      "kennel_metal",
				BaseColor: pal.metalColor,
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			sub: m.iron,
			mat: scenemodel.Material{
				Name:      "kennel_iron",
				BaseColor: pal.ironColor,
				Roughness: pal.ironRough,
				Metallic:  pal.ironMetal,
			},
		},
		{
			sub: m.ceramic,
			mat: scenemodel.Material{
				Name:      "kennel_ceramic",
				BaseColor: pal.ceramicColor,
				Roughness: pal.ceramicRough,
				Metallic:  0.05,
			},
		},
		{
			sub: m.straw,
			mat: scenemodel.Material{
				Name:      "kennel_straw",
				BaseColor: pal.strawColor,
				Roughness: pal.strawRough,
				Metallic:  0.0,
			},
		},
		{
			sub: m.water,
			mat: scenemodel.Material{
				Name:      "kennel_water",
				BaseColor: pal.waterColor,
				Roughness: pal.waterRough,
				Metallic:  0.08,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sub.positions,
				Normals:   md.sub.normals,
				UVs:       md.sub.uvs,
				Indices:   md.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("kennel_" + opts.style)
	if err := root.AddChild(node); err != nil {
		return nil, mknlReport{}, fmt.Errorf("gen mesh doghouse: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"kennel_" + opts.style: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "kennel_" + opts.style,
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

	rep := mknlReport{
		Style:     opts.style,
		Width:     opts.width,
		Depth:     opts.depth,
		Height:    opts.height,
		Bowls:     opts.bowls,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mknlCleanVec3(bMin),
		BoundsMax: mknlCleanVec3(bMax),
	}
	return built, rep, nil
}

func mknlWriteGLB(outPath string, opts mknlOptions) (mknlReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mknlReport{}, errors.New("gen mesh doghouse: output path is required")
	}
	built, rep, err := mknlBuildModel(opts)
	if err != nil {
		return mknlReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mknlReport{}, fmt.Errorf("gen mesh doghouse: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mknlReport{}, fmt.Errorf("gen mesh doghouse: mkdir: %w", err)
	}
	if err := mknlWriteFileAtomic(outPath, glbBytes); err != nil {
		return mknlReport{}, fmt.Errorf("gen mesh doghouse: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Classic Rustic Wooden Hound Doghouse
// ---------------------------------------------------------------------------

func mknlBuildDoghouse(opts mknlOptions, rng *mknlRNG, m *mknlMats) {
	W := opts.width
	D := opts.depth
	H := opts.height

	// Raised deck porch spans full width and depth; house sits on the rear 68% of the deck.
	skidH := math.Max(0.045, H*0.042)
	deckThick := math.Max(0.028, H*0.025)
	deckTop := skidH + deckThick
	deckW := W
	deckD := D
	houseW := W * 0.86
	houseD := D * 0.68
	porchD := deckD - houseD
	houseZMin := -deckD * 0.5
	houseZMax := houseZMin + houseD
	porchZMax := deckD * 0.5

	// Three longitudinal foundation skids under the deck.
	skidW := math.Max(0.055, W*0.05)
	for _, sx := range []float64{-deckW*0.44 + skidW*0.5, 0, deckW*0.44 - skidW*0.5} {
		m.trim.addBox(sx, skidH*0.5, 0, skidW, skidH, deckD*0.96)
	}

	// Individual transverse deck planks across the floor and front porch.
	plankCount := int(math.Max(7, math.Round(deckD/0.11)))
	plankPitch := deckD / float64(plankCount)
	plankGap := plankPitch * 0.08
	for i := 0; i < plankCount; i++ {
		zCenter := -deckD*0.5 + (float64(i)+0.5)*plankPitch
		yJit := rng.rangeF(-0.002, 0.002)
		m.wood.addBox(0, skidH+deckThick*0.5+yJit, zCenter, deckW, deckThick, plankPitch-plankGap)
	}

	// Front porch low side curb trim & step lip.
	curbH := deckThick * 1.15
	curbW := math.Max(0.035, W*0.032)
	m.trim.addBox(-deckW*0.5+curbW*0.5, deckTop+curbH*0.35, houseZMax+porchD*0.5, curbW, curbH, porchD)
	m.trim.addBox(deckW*0.5-curbW*0.5, deckTop+curbH*0.35, houseZMax+porchD*0.5, curbW, curbH, porchD)

	// House walls: eave height ~58% of total height, gable peak at H.
	eaveY := deckTop + (H-deckTop)*0.58
	wallH := eaveY - deckTop
	peakY := H
	wallT := math.Max(0.04, W*0.038)
	hw := houseW * 0.5

	// Solid inner backing walls so no light leaks between overlapping clapboards.
	innerT := wallT * 0.55
	m.trim.addBox(-hw+innerT*0.5, deckTop+wallH*0.5, (houseZMin+houseZMax)*0.5, innerT, wallH, houseD-innerT)
	m.trim.addBox(hw-innerT*0.5, deckTop+wallH*0.5, (houseZMin+houseZMax)*0.5, innerT, wallH, houseD-innerT)
	m.trim.addBox(0, deckTop+wallH*0.5, houseZMin+innerT*0.5, houseW-innerT*2, wallH, innerT)

	// Overlapping clapboard siding planks on left, right, and rear walls.
	clapRows := int(math.Max(5, math.Round(wallH/0.11)))
	clapH := wallH / float64(clapRows)
	clapT := wallT * 0.55
	for r := 0; r < clapRows; r++ {
		yMid := deckTop + (float64(r)+0.5)*clapH
		outOff := float64(r%2)*0.004 + rng.rangeF(-0.002, 0.002)
		boardH := clapH * 1.12
		// Left & right walls
		m.wood.addBox(-hw-clapT*0.3-outOff, yMid, (houseZMin+houseZMax)*0.5, clapT, boardH, houseD)
		m.wood.addBox(hw+clapT*0.3+outOff, yMid, (houseZMin+houseZMax)*0.5, clapT, boardH, houseD)
		// Rear wall
		m.wood.addBox(0, yMid, houseZMin-clapT*0.3-outOff, houseW, boardH, clapT)
	}

	// Front wall with arched doorway cutout.
	doorW := houseW * 0.44
	doorStraightH := wallH * 0.54
	doorArchR := doorW * 0.5
	if doorStraightH+doorArchR > wallH*0.92 {
		doorStraightH = math.Max(wallH*0.25, wallH*0.92-doorArchR)
	}
	sideW := (houseW - doorW) * 0.5
	frontZ := houseZMax - wallT*0.5

	// Lower left & right flanking sections of the front wall (with clapboards).
	for r := 0; r < clapRows; r++ {
		yBot := deckTop + float64(r)*clapH
		yTop := yBot + clapH
		yMid := (yBot + yTop) * 0.5
		if yTop <= deckTop+doorStraightH+0.005 {
			m.wood.addBox(-hw+sideW*0.5, yMid, frontZ, sideW, clapH*1.08, wallT)
			m.wood.addBox(hw-sideW*0.5, yMid, frontZ, sideW, clapH*1.08, wallT)
		} else {
			// Above straight door jam, compute horizontal chord outside the arch.
			dy := math.Max(0, yMid-(deckTop+doorStraightH))
			var cutHalf float64
			if dy < doorArchR {
				cutHalf = math.Sqrt(doorArchR*doorArchR - dy*dy)
			}
			if cutHalf > 0.005 {
				segW := hw - cutHalf
				if segW > 0.005 {
					m.wood.addBox(-hw+segW*0.5, yMid, frontZ, segW, clapH*1.08, wallT)
					m.wood.addBox(hw-segW*0.5, yMid, frontZ, segW, clapH*1.08, wallT)
				}
			} else {
				m.wood.addBox(0, yMid, frontZ, houseW, clapH*1.08, wallT)
			}
		}
	}

	// Trim frame around the arched doorway (left/right jambs + segmented arch molding).
	jambW := math.Max(0.032, houseW*0.032)
	jambT := wallT * 1.25
	m.trim.addBox(-doorW*0.5-jambW*0.35, deckTop+doorStraightH*0.5, frontZ+wallT*0.12, jambW, doorStraightH, jambT)
	m.trim.addBox(doorW*0.5+jambW*0.35, deckTop+doorStraightH*0.5, frontZ+wallT*0.12, jambW, doorStraightH, jambT)

	archSegs := 14
	archCenterY := deckTop + doorStraightH
	for i := 0; i < archSegs; i++ {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		aMid := 0.5 * (a0 + a1)
		rMid := doorArchR + jambW*0.42
		cx := math.Cos(aMid) * rMid
		cy := archCenterY + math.Sin(aMid)*rMid
		segLen := (a1 - a0) * rMid * 1.14
		tx := -math.Sin(aMid)
		ty := math.Cos(aMid)
		p0 := mknlV3(cx-tx*segLen*0.5, cy-ty*segLen*0.5, frontZ+wallT*0.14)
		p1 := mknlV3(cx+tx*segLen*0.5, cy+ty*segLen*0.5, frontZ+wallT*0.14)
		m.trim.addBeamBetween(p0, p1, jambW*0.95, jambT)
	}

	// Vertical corner trim boards on all four corners.
	cornerW := math.Max(0.045, houseW*0.048)
	for _, cx := range []float64{-hw, hw} {
		for _, cz := range []float64{houseZMin, houseZMax} {
			m.trim.addBox(cx, deckTop+wallH*0.5, cz, cornerW, wallH, cornerW)
		}
	}

	// Front and rear triangular gable walls.
	m.wood.addGableWall(houseZMin+wallT*0.5, eaveY, peakY, hw, wallT)
	m.wood.addGableWall(frontZ, eaveY, peakY, hw, wallT)

	// Gable pitched roof with eaves overhang, exposed rafters, overlapping shingles, and ridge cap.
	eaveOverhangX := math.Max(0.11, houseW*0.13)
	eaveOverhangZ := math.Max(0.13, houseD*0.16)
	roofZMin := houseZMin - eaveOverhangZ
	roofZMax := houseZMax + eaveOverhangZ*1.35 // extra overhang over front porch
	roofLenZ := roofZMax - roofZMin
	roofCenterZ := 0.5 * (roofZMin + roofZMax)

	slopeDX := hw + eaveOverhangX
	slopeDY := (peakY - eaveY) * (slopeDX / hw)
	roofEaveY := peakY - slopeDY
	slopeLen := math.Hypot(slopeDX, slopeDY)
	roofDeckT := math.Max(0.025, H*0.022)

	// Left and right solid roof sheathing slabs.
	for _, side := range []float64{-1, 1} {
		pPeak := mknlV3(0, peakY, roofCenterZ)
		pEave := mknlV3(side*slopeDX, roofEaveY, roofCenterZ)
		m.trim.addRoofSlope(pPeak, pEave, roofLenZ, roofDeckT)
	}

	// Exposed rafter tails underneath the eaves.
	rafterCount := 5
	rafterW := math.Max(0.028, W*0.026)
	for i := 0; i < rafterCount; i++ {
		t := float64(i) / float64(rafterCount-1)
		rz := roofZMin + 0.04 + t*(roofLenZ-0.08)
		for _, side := range []float64{-1, 1} {
			p0 := mknlV3(0, peakY-roofDeckT*1.1, rz)
			p1 := mknlV3(side*slopeDX*0.97, roofEaveY-roofDeckT*1.1, rz)
			m.trim.addBeamBetween(p0, p1, rafterW, rafterW*1.3)
		}
	}

	// Overlapping staggered roof shingles on both roof slopes.
	shingleRows := int(math.Max(4, math.Round(slopeLen/0.11)))
	shingleCols := int(math.Max(5, math.Round(roofLenZ/0.14)))
	shingleThick := math.Max(0.014, H*0.012)
	rowStep := slopeLen / float64(shingleRows)
	colStep := roofLenZ / float64(shingleCols)

	for _, side := range []float64{-1, 1} {
		// Unit vector down slope and outward normal.
		ux := side * slopeDX / slopeLen
		uy := -slopeDY / slopeLen
		nx := side * slopeDY / slopeLen
		ny := slopeDX / slopeLen
		for r := 0; r < shingleRows; r++ {
			stagger := 0.0
			if r%2 == 1 {
				stagger = colStep * 0.45
			}
			sDist := (float64(r) + 0.5) * rowStep
			for c := 0; c < shingleCols; c++ {
				z0 := roofZMin + float64(c)*colStep + stagger
				z1 := z0 + colStep*0.94
				if z0 >= roofZMax {
					continue
				}
				if z1 > roofZMax {
					z1 = roofZMax
				}
				zMid := 0.5 * (z0 + z1)
				zW := z1 - z0
				if zW < 0.02 {
					continue
				}
				lift := roofDeckT*0.5 + shingleThick*0.5 + float64(r%2)*0.002 + rng.rangeF(-0.0015, 0.002)
				cx := ux*sDist + nx*lift
				cy := peakY + uy*sDist + ny*lift
				p0 := mknlV3(cx-ux*rowStep*0.56, cy-uy*rowStep*0.56, zMid)
				p1 := mknlV3(cx+ux*rowStep*0.56, cy+uy*rowStep*0.56, zMid)
				m.roof.addRoofSlope(p0, p1, zW, shingleThick)
			}
		}
	}

	// Timber ridge cap beam along the roof peak.
	ridgeH := math.Max(0.045, H*0.04)
	m.roof.addBox(0, peakY+roofDeckT*0.5+shingleThick+ridgeH*0.25, roofCenterZ, ridgeH*1.5, ridgeH, roofLenZ+0.02)

	// Wooden bone nameplate mounted above the arched doorway on the front gable.
	boneY := math.Min(peakY-0.14, eaveY+(peakY-eaveY)*0.34)
	boneZ := frontZ + wallT*0.65
	boneW := math.Min(houseW*0.36, 0.34)
	boneH := boneW * 0.28
	boneT := 0.024
	m.trim.addBox(0, boneY, boneZ, boneW*0.74, boneH, boneT)
	knuckleR := boneH * 0.58
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			m.trim.addCylinderZ(sx*boneW*0.36, boneY+sy*boneH*0.42, boneZ, knuckleR, boneT, 10)
		}
	}
	// Two small iron mounting nails on the nameplate.
	for _, sx := range []float64{-1, 1} {
		m.iron.addCylinderZ(sx*boneW*0.24, boneY, boneZ+boneT*0.55, 0.008, 0.01, 8)
	}

	// Optional props: food/water bowls on the front porch + tied leash stake beside the porch.
	if opts.bowls {
		bowlR := math.Min(0.11, math.Min(porchD*0.34, deckW*0.14))
		bowlH := bowlR * 0.58
		bowlZ := houseZMax + porchD*0.54
		bowlSpacing := math.Min(deckW*0.28, bowlR*2.5)
		// Water bowl (ceramic red/terracotta) on the left of the porch.
		mknlAddPetBowl(m.ceramic, m.water, -bowlSpacing, deckTop, bowlZ, bowlR, bowlH, 16)
		// Food bowl (polished steel with kibble/straw fill) on the right of the porch.
		mknlAddPetBowl(m.metal, m.straw, bowlSpacing, deckTop, bowlZ, bowlR, bowlH, 16)

		// Steel leash stake driven into the ground beside the front-right porch corner.
		stakeX := deckW*0.5 + 0.14
		stakeZ := porchZMax - 0.14
		stakeH := math.Min(0.36, H*0.30)
		m.iron.addCylinderY(stakeX, stakeH*0.5, stakeZ, 0.012, stakeH, 10)
		// Swivel ring at top of stake.
		m.iron.addHollowCylinderY(stakeX, stakeH+0.022, stakeZ, 0.032, 0.022, 0.014, 12)
		// Short coiled leash/tether chain links resting from stake onto the ground.
		prev := mknlV3(stakeX, stakeH, stakeZ)
		for i := 1; i <= 5; i++ {
			t := float64(i) / 5.0
			cur := mknlV3(
				stakeX-0.06*t+math.Sin(t*math.Pi)*0.04,
				math.Max(0.012, stakeH*(1.0-t)*(1.0-t)),
				stakeZ+0.12*t,
			)
			m.iron.addBeamBetween(prev, cur, 0.012, 0.012)
			prev = cur
		}
	}
}

// ---------------------------------------------------------------------------
// Style 2: Medieval Castle Courtyard Hunting Kennel Stall
// ---------------------------------------------------------------------------

func mknlBuildMedieval(opts mknlOptions, rng *mknlRNG, m *mknlMats) {
	W := opts.width
	D := opts.depth
	H := opts.height

	hw := W * 0.5
	hd := D * 0.5
	stoneH := H * 0.34
	wallT := math.Max(0.14, W*0.07)

	// Flagstone floor slab.
	floorH := 0.07
	m.stone.addBox(0, floorH*0.5, 0, W, floorH, D)

	// Dressed ashlar stone plinth walls on left, right, and rear sides.
	courses := int(math.Max(3, math.Round(stoneH/0.20)))
	courseH := (stoneH - floorH) / float64(courses)
	for c := 0; c < courses; c++ {
		yMid := floorH + (float64(c)+0.5)*courseH
		stagger := float64(c%2) * 0.16
		// Rear stone wall
		rearBlocks := int(math.Max(4, math.Round(W/0.34)))
		bw := W / float64(rearBlocks)
		for i := 0; i < rearBlocks; i++ {
			x0 := -hw + float64(i)*bw + stagger*0.5
			if x0 >= hw {
				continue
			}
			x1 := math.Min(hw, x0+bw*0.95)
			if x1-x0 < 0.05 {
				continue
			}
			outJit := rng.rangeF(-0.008, 0.010)
			m.stone.addBox(0.5*(x0+x1), yMid, -hd+wallT*0.5+outJit, x1-x0, courseH*0.94, wallT)
		}
		// Left & right stone walls
		sideBlocks := int(math.Max(4, math.Round((D-wallT)/0.34)))
		bd := (D - wallT) / float64(sideBlocks)
		for _, side := range []float64{-1, 1} {
			for i := 0; i < sideBlocks; i++ {
				z0 := -hd + wallT + float64(i)*bd + stagger*0.4
				if z0 >= hd {
					continue
				}
				z1 := math.Min(hd, z0+bd*0.95)
				if z1-z0 < 0.05 {
					continue
				}
				outJit := rng.rangeF(-0.008, 0.010)
				m.stone.addBox(side*(hw-wallT*0.5)+side*outJit, yMid, 0.5*(z0+z1), wallT, courseH*0.94, z1-z0)
			}
		}
	}

	// Heavy oak timber frame posts (taller in front, sloped toward rear for shed roof).
	frontEaveY := H * 0.88
	rearEaveY := H * 0.72
	postS := math.Max(0.11, W*0.055)
	// Four corner posts.
	m.trim.addBox(-hw+postS*0.5, floorH+(frontEaveY-floorH)*0.5, hd-postS*0.5, postS, frontEaveY-floorH, postS)
	m.trim.addBox(hw-postS*0.5, floorH+(frontEaveY-floorH)*0.5, hd-postS*0.5, postS, frontEaveY-floorH, postS)
	m.trim.addBox(-hw+postS*0.5, floorH+(rearEaveY-floorH)*0.5, -hd+postS*0.5, postS, rearEaveY-floorH, postS)
	m.trim.addBox(hw-postS*0.5, floorH+(rearEaveY-floorH)*0.5, -hd+postS*0.5, postS, rearEaveY-floorH, postS)

	// Top wall plates (front, rear, and sloped side plates).
	m.trim.addBox(0, frontEaveY-postS*0.5, hd-postS*0.5, W, postS, postS)
	m.trim.addBox(0, rearEaveY-postS*0.5, -hd+postS*0.5, W, postS, postS)
	for _, side := range []float64{-1, 1} {
		pFront := mknlV3(side*(hw-postS*0.5), frontEaveY-postS*0.5, hd-postS*0.5)
		pRear := mknlV3(side*(hw-postS*0.5), rearEaveY-postS*0.5, -hd+postS*0.5)
		m.trim.addBeamBetween(pFront, pRear, postS, postS)
		// Diagonal timber knee braces on front corners.
		braceLen := math.Min(0.38, W*0.18)
		pVert := mknlV3(side*(hw-postS*0.5), frontEaveY-postS-braceLen, hd-postS*0.5)
		pHoriz := mknlV3(side*(hw-postS-braceLen), frontEaveY-postS*0.5, hd-postS*0.5)
		m.trim.addBeamBetween(pVert, pHoriz, postS*0.68, postS*0.68)
	}

	// Vertical oak plank cladding above the stone plinth on left, right, and rear walls.
	plankT := 0.036
	rearPlanks := int(math.Max(8, math.Round((W-postS*2)/0.16)))
	rearPlankW := (W - postS*2) / float64(rearPlanks)
	for i := 0; i < rearPlanks; i++ {
		px := -hw + postS + (float64(i)+0.5)*rearPlankW
		hRear := rearEaveY - stoneH
		m.wood.addBox(px, stoneH+hRear*0.5, -hd+wallT*0.5, rearPlankW*0.92, hRear, plankT)
	}
	sidePlanks := int(math.Max(7, math.Round((D-postS*2)/0.16)))
	sidePlankD := (D - postS*2) / float64(sidePlanks)
	for _, side := range []float64{-1, 1} {
		for i := 0; i < sidePlanks; i++ {
			pz := -hd + postS + (float64(i)+0.5)*sidePlankD
			t := (pz + hd) / D
			topY := rearEaveY + t*(frontEaveY-rearEaveY)
			hSide := topY - stoneH
			m.wood.addBox(side*(hw-wallT*0.5), stoneH+hSide*0.5, pz, plankT, hSide, sidePlankD*0.92)
		}
	}

	// Sloped medieval timber shed roof with overhanging rafters and weathered roof planks.
	overhangZ := math.Max(0.20, D*0.12)
	overhangX := math.Max(0.16, W*0.09)
	roofW := W + overhangX*2
	rafterCount := int(math.Max(5, math.Round(roofW/0.45)))
	roofSlope := (frontEaveY - rearEaveY) / D
	frontRoofY := frontEaveY + roofSlope*overhangZ
	rearRoofY := rearEaveY - roofSlope*overhangZ
	if frontRoofY > H {
		shift := frontRoofY - H
		frontRoofY -= shift
		rearRoofY -= shift
	}

	for i := 0; i < rafterCount; i++ {
		rx := -roofW*0.5 + 0.08 + float64(i)/float64(rafterCount-1)*(roofW-0.16)
		pF := mknlV3(rx, frontRoofY-0.04, hd+overhangZ)
		pR := mknlV3(rx, rearRoofY-0.04, -hd-overhangZ)
		m.trim.addBeamBetween(pF, pR, 0.065, 0.09)
	}

	// Overlapping roof board courses running left-to-right.
	roofCourses := int(math.Max(6, math.Round((D+overhangZ*2)/0.22)))
	roofSpanZ := D + overhangZ*2
	for c := 0; c < roofCourses; c++ {
		t0 := float64(c) / float64(roofCourses)
		t1 := float64(c+1) / float64(roofCourses)
		z0 := -hd - overhangZ + t0*roofSpanZ
		z1 := -hd - overhangZ + t1*roofSpanZ
		y0 := rearRoofY + t0*(frontRoofY-rearRoofY) + 0.025 + float64(c%2)*0.008
		y1 := rearRoofY + t1*(frontRoofY-rearRoofY) + 0.025 + float64(c%2)*0.008
		p0 := mknlV3(0, y0, z0)
		p1 := mknlV3(0, y1, z1)
		m.roof.addRoofSlopeZ(p0, p1, roofW, 0.028)
	}

	// Front wrought-iron grated enclosure wall & hinged kennel door.
	frontZ := hd - postS*0.5
	gateW := math.Min(0.88, (W-postS*2)*0.48)
	gateX0 := -hw + postS
	gateX1 := gateX0 + gateW
	gateH := (frontEaveY - floorH - postS) * 0.94
	gateTopY := floorH + gateH

	// Vertical iron divider post between gate and fixed grate.
	m.trim.addBox(gateX1+postS*0.4, floorH+(frontEaveY-floorH-postS)*0.5, frontZ, postS*0.75, frontEaveY-floorH-postS, postS*0.75)

	// Gate frame (wrought-iron perimeter + horizontal straps + vertical bars).
	barR := 0.012
	m.iron.addBox(gateX0+0.02, floorH+gateH*0.5, frontZ, 0.032, gateH, 0.032)
	m.iron.addBox(gateX1-0.02, floorH+gateH*0.5, frontZ, 0.032, gateH, 0.032)
	for _, f := range []float64{0.08, 0.48, 0.92} {
		m.iron.addBox(0.5*(gateX0+gateX1), floorH+gateH*f, frontZ, gateW-0.02, 0.036, 0.026)
	}
	gateBars := int(math.Max(4, math.Round(gateW/0.12)))
	for i := 1; i < gateBars; i++ {
		bx := gateX0 + float64(i)/float64(gateBars)*gateW
		m.iron.addCylinderY(bx, floorH+gateH*0.5, frontZ, barR, gateH-0.04, 8)
	}
	// Hinges and sliding iron latch on the gate.
	for _, hy := range []float64{floorH + gateH*0.22, floorH + gateH*0.78} {
		m.iron.addBox(gateX0+0.05, hy, frontZ+0.022, 0.12, 0.04, 0.018)
		m.iron.addCylinderY(gateX0+0.01, hy, frontZ+0.024, 0.016, 0.07, 8)
	}
	m.iron.addBox(gateX1-0.05, floorH+gateH*0.52, frontZ+0.028, 0.14, 0.034, 0.022)
	m.iron.addCylinderY(gateX1-0.09, floorH+gateH*0.52, frontZ+0.048, 0.014, 0.05, 8)

	// Fixed right-side wrought-iron grille above low stone knee wall.
	fixedX0 := gateX1 + postS*0.78
	fixedX1 := hw - postS
	if fixedX1-fixedX0 > 0.18 {
		fixedW := fixedX1 - fixedX0
		fixedCX := 0.5 * (fixedX0 + fixedX1)
		// Low stone knee wall under the fixed grate.
		kneeH := stoneH * 0.65
		m.stone.addBox(fixedCX, floorH+(kneeH-floorH)*0.5, frontZ, fixedW, kneeH-floorH, wallT*0.8)
		grateBot := kneeH
		grateTop := gateTopY
		grateH := grateTop - grateBot
		// Horizontal iron crossbars.
		for _, f := range []float64{0.05, 0.5, 0.95} {
			m.iron.addBox(fixedCX, grateBot+grateH*f, frontZ, fixedW, 0.032, 0.024)
		}
		fixedBars := int(math.Max(3, math.Round(fixedW/0.12)))
		for i := 1; i < fixedBars; i++ {
			bx := fixedX0 + float64(i)/float64(fixedBars)*fixedW
			m.iron.addCylinderY(bx, grateBot+grateH*0.5, frontZ, barR, grateH, 8)
		}
	}

	// Golden straw bedding pile inside the rear-left sleeping corner.
	bedW := W * 0.54
	bedD := D * 0.48
	bedCX := -hw + wallT + bedW*0.52
	bedCZ := -hd + wallT + bedD*0.52
	m.straw.addBox(bedCX, floorH+0.055, bedCZ, bedW, 0.11, bedD)
	m.straw.addBox(bedCX+0.03, floorH+0.12, bedCZ-0.02, bedW*0.78, 0.06, bedD*0.76)
	// Scattered straw stalks / wisps on top of the bedding.
	for i := 0; i < 24; i++ {
		sx := bedCX + rng.rangeF(-bedW*0.46, bedW*0.46)
		sz := bedCZ + rng.rangeF(-bedD*0.46, bedD*0.46)
		ang := rng.rangeF(0, math.Pi)
		slen := rng.rangeF(0.12, 0.28)
		p0 := mknlV3(sx-math.Cos(ang)*slen*0.5, floorH+0.145+rng.rangeF(0, 0.025), sz-math.Sin(ang)*slen*0.5)
		p1 := mknlV3(sx+math.Cos(ang)*slen*0.5, floorH+0.155+rng.rangeF(0, 0.025), sz+math.Sin(ang)*slen*0.5)
		m.straw.addBeamBetween(p0, p1, 0.014, 0.010)
	}

	// Optional props: wooden feed trough + coopered wooden water bucket with iron hoops.
	if opts.bowls {
		// Wooden feed trough along the right inner wall.
		troughL := math.Min(0.72, D*0.38)
		troughW := 0.24
		troughH := 0.22
		troughX := hw - wallT - troughW*0.72
		troughZ := -0.05
		// End X-legs
		for _, dz := range []float64{-troughL * 0.42, troughL * 0.42} {
			m.trim.addBox(troughX, floorH+troughH*0.45, troughZ+dz, troughW*0.95, troughH*0.9, 0.032)
		}
		// Trough bottom and flared side planks
		m.wood.addBox(troughX, floorH+0.09, troughZ, troughW*0.65, 0.026, troughL)
		m.wood.addBeamBetween(
			mknlV3(troughX-troughW*0.30, floorH+0.09, troughZ),
			mknlV3(troughX-troughW*0.48, floorH+troughH, troughZ),
			troughL, 0.024,
		)
		m.wood.addBeamBetween(
			mknlV3(troughX+troughW*0.30, floorH+0.09, troughZ),
			mknlV3(troughX+troughW*0.48, floorH+troughH, troughZ),
			troughL, 0.024,
		)
		// Grain/feed fill inside trough.
		m.straw.addBox(troughX, floorH+0.15, troughZ, troughW*0.68, 0.04, troughL*0.88)

		// Coopered wooden water bucket near front-right corner.
		bktX := hw - wallT - 0.24
		bktZ := hd - postS - 0.26
		bktR := 0.135
		bktH := 0.25
		m.wood.addHollowCylinderY(bktX, floorH+bktH*0.5, bktZ, bktR, bktR*0.86, bktH, 14)
		m.wood.addCylinderY(bktX, floorH+0.02, bktZ, bktR*0.90, 0.03, 14)
		// Two forged iron hoops around the bucket.
		m.iron.addHollowCylinderY(bktX, floorH+bktH*0.26, bktZ, bktR+0.006, bktR-0.002, 0.022, 14)
		m.iron.addHollowCylinderY(bktX, floorH+bktH*0.76, bktZ, bktR+0.006, bktR-0.002, 0.022, 14)
		// Water fill disc inside bucket.
		m.water.addCylinderY(bktX, floorH+bktH*0.78, bktZ, bktR*0.84, 0.02, 14)
		// Arched iron bail handle resting to the side.
		m.iron.addBeamBetween(
			mknlV3(bktX-bktR, floorH+bktH*0.92, bktZ),
			mknlV3(bktX, floorH+bktH*1.32, bktZ+0.04),
			0.012, 0.012,
		)
		m.iron.addBeamBetween(
			mknlV3(bktX, floorH+bktH*1.32, bktZ+0.04),
			mknlV3(bktX+bktR, floorH+bktH*0.92, bktZ),
			0.012, 0.012,
		)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Military K9 Outpost Fenced Kennel Run
// ---------------------------------------------------------------------------

func mknlBuildMilitary(opts mknlOptions, rng *mknlRNG, m *mknlMats) {
	W := opts.width
	D := opts.depth
	H := opts.height

	hw := W * 0.5
	hd := D * 0.5

	// Poured concrete base pad with subtle perimeter curb.
	padH := 0.08
	m.stone.addBox(0, padH*0.5, 0, W+0.12, padH, D+0.12)

	// Tubular galvanized steel frame posts & top/bottom perimeter rails.
	fenceH := H * 0.84
	postR := 0.026
	railR := 0.020
	fenceTopY := padH + fenceH

	// Corner posts + intermediate side/rear posts.
	for _, sx := range []float64{-hw, hw} {
		for _, sz := range []float64{-hd, hd} {
			m.metal.addCylinderY(sx, padH+fenceH*0.5, sz, postR, fenceH, 10)
			// Base mounting flange plate.
			m.iron.addBox(sx, padH+0.012, sz, 0.11, 0.024, 0.11)
		}
		// Mid side post.
		m.metal.addCylinderY(sx, padH+fenceH*0.5, 0, postR*0.9, fenceH, 10)
		// Top & bottom side rails.
		m.metal.addCylinderZ(sx, fenceTopY-railR, 0, railR, D, 8)
		m.metal.addCylinderZ(sx, padH+0.05, 0, railR, D, 8)
	}
	// Rear mid post + rear top/bottom rails.
	m.metal.addCylinderY(0, padH+fenceH*0.5, -hd, postR*0.9, fenceH, 10)
	m.metal.addCylinderX(0, fenceTopY-railR, -hd, railR, W, 8)
	m.metal.addCylinderX(0, padH+0.05, -hd, railR, W, 8)
	// Front top transom bar.
	m.metal.addCylinderX(0, fenceTopY-railR, hd, railR, W, 8)

	// Chainlink / diamond wire mesh panels on left, right, and rear walls.
	mknlAddChainlinkPanelZ(m.metal, -hw, -hd, hd, padH+0.06, fenceTopY-0.03)
	mknlAddChainlinkPanelZ(m.metal, hw, -hd, hd, padH+0.06, fenceTopY-0.03)
	mknlAddChainlinkPanelX(m.metal, -hd, -hw, hw, padH+0.06, fenceTopY-0.03)

	// Front fence panel with hinged tactical gate on the left-center.
	gateW := math.Min(1.05, W*0.42)
	gateX0 := -hw + 0.06
	gateX1 := gateX0 + gateW
	gateH := fenceH - 0.10
	// Gate latch post.
	m.metal.addCylinderY(gateX1+0.04, padH+fenceH*0.5, hd, postR*0.95, fenceH, 10)
	// Gate tubular perimeter frame.
	m.metal.addCylinderY(gateX0+0.03, padH+0.06+gateH*0.5, hd, railR, gateH, 8)
	m.metal.addCylinderY(gateX1-0.03, padH+0.06+gateH*0.5, hd, railR, gateH, 8)
	m.metal.addCylinderX(0.5*(gateX0+gateX1), padH+0.06+gateH, hd, railR, gateW-0.06, 8)
	m.metal.addCylinderX(0.5*(gateX0+gateX1), padH+0.08, hd, railR, gateW-0.06, 8)
	m.metal.addCylinderX(0.5*(gateX0+gateX1), padH+0.06+gateH*0.5, hd, railR*0.8, gateW-0.06, 8)
	// Chainlink fill inside the gate.
	mknlAddChainlinkPanelX(m.metal, hd, gateX0+0.04, gateX1-0.04, padH+0.09, padH+0.05+gateH)

	// Heavy iron hinges and tactical gate latch.
	for _, hy := range []float64{padH + gateH*0.25, padH + gateH*0.78} {
		m.iron.addBox(gateX0+0.01, hy, hd, 0.08, 0.045, 0.05)
	}
	m.iron.addBox(gateX1+0.01, padH+gateH*0.52, hd+0.02, 0.09, 0.08, 0.045)

	// Tactical K9 Unit warning placard mounted on the gate mid-rail.
	m.ceramic.addBox(0.5*(gateX0+gateX1), padH+gateH*0.62, hd+0.022, math.Min(0.42, gateW*0.52), 0.20, 0.014)
	m.iron.addBox(0.5*(gateX0+gateX1), padH+gateH*0.62, hd+0.014, math.Min(0.45, gateW*0.56), 0.23, 0.010)

	// Fixed right front chainlink panel.
	fixedX0 := gateX1 + 0.06
	fixedX1 := hw - 0.02
	if fixedX1-fixedX0 > 0.18 {
		m.metal.addCylinderX(0.5*(fixedX0+fixedX1), padH+0.05, hd, railR, fixedX1-fixedX0, 8)
		mknlAddChainlinkPanelX(m.metal, hd, fixedX0, fixedX1, padH+0.06, fenceTopY-0.03)
	}

	// Corrugated metal sun canopy covering the rear 68% of the run.
	canopyZMin := -hd - 0.14
	canopyZMax := -hd + D*0.68
	canopyD := canopyZMax - canopyZMin
	canopyW := W + 0.28
	canopyFrontY := H
	canopyRearY := fenceTopY + (H-fenceTopY)*0.22

	// Canopy tubular support rafters.
	for _, rx := range []float64{-hw, 0, hw} {
		m.metal.addBeamBetween(
			mknlV3(rx, canopyRearY-0.04, canopyZMin+0.06),
			mknlV3(rx, canopyFrontY-0.04, canopyZMax-0.06),
			0.038, 0.038,
		)
	}
	// Front & rear purlins under corrugated sheets.
	m.metal.addCylinderX(0, canopyFrontY-0.045, canopyZMax-0.10, 0.018, canopyW*0.95, 8)
	m.metal.addCylinderX(0, canopyRearY-0.045, canopyZMin+0.10, 0.018, canopyW*0.95, 8)

	// Ribbed corrugated galvanized roof sheet.
	mknlAddCorrugatedCanopy(m.roof, canopyW, canopyZMin, canopyZMax, canopyRearY, canopyFrontY, 24)
	_ = canopyD

	// Insulated K9 tactical shelter box tucked inside the rear of the run.
	boxW := math.Min(1.20, W*0.48)
	boxD := math.Min(1.35, D*0.42)
	boxH := math.Min(1.02, fenceH*0.56)
	boxCX := hw - boxW*0.5 - 0.20
	boxCZ := -hd + boxD*0.5 + 0.18
	skidH := 0.05
	boxBotY := padH + skidH
	boxTopY := boxBotY + boxH

	// Steel skid rails under shelter box.
	for _, sx := range []float64{boxCX - boxW*0.38, boxCX + boxW*0.38} {
		m.iron.addBox(sx, padH+skidH*0.5, boxCZ, 0.06, skidH, boxD*0.94)
	}
	// Insulated olive-drab shelter walls (hollowed front doorway).
	wallT := 0.055
	doorW := boxW * 0.44
	doorH := boxH * 0.72
	// Floor, roof, rear, left, right walls.
	m.wood.addBox(boxCX, boxBotY+wallT*0.5, boxCZ, boxW, wallT, boxD)
	m.wood.addBox(boxCX, boxTopY-wallT*0.5, boxCZ, boxW+0.08, wallT*1.2, boxD+0.10)
	m.wood.addBox(boxCX, boxBotY+boxH*0.5, boxCZ-boxD*0.5+wallT*0.5, boxW, boxH, wallT)
	m.wood.addBox(boxCX-boxW*0.5+wallT*0.5, boxBotY+boxH*0.5, boxCZ, wallT, boxH, boxD)
	m.wood.addBox(boxCX+boxW*0.5-wallT*0.5, boxBotY+boxH*0.5, boxCZ, wallT, boxH, boxD)
	// Front wall flanking sections + header above doorway.
	frontBoxZ := boxCZ + boxD*0.5 - wallT*0.5
	flankW := (boxW - doorW) * 0.5
	m.wood.addBox(boxCX-boxW*0.5+flankW*0.5, boxBotY+boxH*0.5, frontBoxZ, flankW, boxH, wallT)
	m.wood.addBox(boxCX+boxW*0.5-flankW*0.5, boxBotY+boxH*0.5, frontBoxZ, flankW, boxH, wallT)
	headerH := boxH - doorH
	m.wood.addBox(boxCX, boxTopY-headerH*0.5, frontBoxZ, doorW, headerH, wallT)
	// Reinforced corner aluminum trim on the shelter box.
	for _, sx := range []float64{-boxW * 0.5, boxW * 0.5} {
		for _, sz := range []float64{-boxD * 0.5, boxD * 0.5} {
			m.metal.addBox(boxCX+sx, boxBotY+boxH*0.5, boxCZ+sz, 0.04, boxH, 0.04)
		}
	}
	// Heavy rubber wind-flap strips hanging in the doorway.
	flapStrips := 4
	flapW := doorW / float64(flapStrips)
	for i := 0; i < flapStrips; i++ {
		fx := boxCX - doorW*0.5 + (float64(i)+0.5)*flapW
		jitZ := rng.rangeF(-0.008, 0.008)
		m.trim.addBox(fx, boxBotY+doorH*0.54, frontBoxZ+0.01+jitZ, flapW*0.86, doorH*0.88, 0.012)
	}

	// Optional props: raised stainless steel dual-bowl K9 feeding station.
	if opts.bowls {
		standX := -hw + 0.34
		standZ := -hd + D*0.58
		standW := 0.28
		standL := 0.58
		standH := 0.18
		// Tubular steel bowl stand frame.
		m.iron.addBox(standX, padH+standH, standZ, standW, 0.022, standL)
		for _, sx := range []float64{-standW * 0.44, standW * 0.44} {
			for _, sz := range []float64{-standL * 0.44, standL * 0.44} {
				m.iron.addCylinderY(standX+sx, padH+standH*0.5, standZ+sz, 0.014, standH, 8)
			}
		}
		// Stainless steel water & food dishes set into the stand.
		mknlAddPetBowl(m.metal, m.water, standX, padH+standH+0.01, standZ-standL*0.24, 0.105, 0.075, 16)
		mknlAddPetBowl(m.metal, m.straw, standX, padH+standH+0.01, standZ+standL*0.24, 0.105, 0.075, 16)
	}
}

// ---------------------------------------------------------------------------
// Reusable Prop & Fence Geometry Helpers
// ---------------------------------------------------------------------------

func mknlAddPetBowl(body, fill *mknlSubmesh, cx, baseY, cz, radius, height float64, segs int) {
	// Outer wall and inner cavity of the bowl.
	body.addHollowCylinderY(cx, baseY+height*0.5, cz, radius, radius*0.84, height, segs)
	// Solid bottom floor.
	body.addCylinderY(cx, baseY+height*0.14, cz, radius*0.88, height*0.28, segs)
	// Rounded lip rim at top.
	body.addHollowCylinderY(cx, baseY+height, cz, radius*1.06, radius*0.82, height*0.16, segs)
	// Liquid or kibble fill disc inside.
	fill.addCylinderY(cx, baseY+height*0.72, cz, radius*0.82, height*0.18, segs)
}

func mknlAddChainlinkPanelZ(s *mknlSubmesh, x, z0, z1, y0, y1 float64) {
	spanZ := z1 - z0
	spanY := y1 - y0
	if spanZ <= 0.05 || spanY <= 0.05 {
		return
	}
	wireT := 0.008
	step := 0.22
	// Diagonal criss-cross strands in the Y-Z plane.
	count := int(math.Ceil((spanZ + spanY) / step))
	for i := 0; i <= count; i++ {
		d := float64(i) * step
		// Rising diagonal: (z - z0) - (y - y0) = d - spanY
		c := d - spanY
		za := math.Max(z0, z0+c)
		zb := math.Min(z1, z0+c+spanY)
		if zb-za > 0.04 {
			ya := y0 + (za - z0 - c)
			yb := y0 + (zb - z0 - c)
			s.addBeamBetween(mknlV3(x, ya, za), mknlV3(x, yb, zb), wireT, wireT)
		}
		// Falling diagonal: (z - z0) + (y - y0) = d
		za2 := math.Max(z0, z0+d-spanY)
		zb2 := math.Min(z1, z0+d)
		if zb2-za2 > 0.04 {
			ya2 := y0 + d - (za2 - z0)
			yb2 := y0 + d - (zb2 - z0)
			s.addBeamBetween(mknlV3(x, ya2, za2), mknlV3(x, yb2, zb2), wireT, wireT)
		}
	}
}

func mknlAddChainlinkPanelX(s *mknlSubmesh, z, x0, x1, y0, y1 float64) {
	spanX := x1 - x0
	spanY := y1 - y0
	if spanX <= 0.05 || spanY <= 0.05 {
		return
	}
	wireT := 0.008
	step := 0.22
	count := int(math.Ceil((spanX + spanY) / step))
	for i := 0; i <= count; i++ {
		d := float64(i) * step
		c := d - spanY
		xa := math.Max(x0, x0+c)
		xb := math.Min(x1, x0+c+spanY)
		if xb-xa > 0.04 {
			ya := y0 + (xa - x0 - c)
			yb := y0 + (xb - x0 - c)
			s.addBeamBetween(mknlV3(xa, ya, z), mknlV3(xb, yb, z), wireT, wireT)
		}
		xa2 := math.Max(x0, x0+d-spanY)
		xb2 := math.Min(x1, x0+d)
		if xb2-xa2 > 0.04 {
			ya2 := y0 + d - (xa2 - x0)
			yb2 := y0 + d - (xb2 - x0)
			s.addBeamBetween(mknlV3(xa2, ya2, z), mknlV3(xb2, yb2, z), wireT, wireT)
		}
	}
}

func mknlAddCorrugatedCanopy(s *mknlSubmesh, width, zMin, zMax, yRear, yFront float64, ribs int) {
	if ribs < 4 {
		ribs = 4
	}
	hw := width * 0.5
	thick := 0.016
	amp := 0.018
	steps := ribs * 2
	for i := 0; i < steps; i++ {
		u0 := float64(i) / float64(steps)
		u1 := float64(i+1) / float64(steps)
		x0 := -hw + u0*width
		x1 := -hw + u1*width
		dy0 := math.Sin(u0*float64(ribs)*2*math.Pi) * amp
		dy1 := math.Sin(u1*float64(ribs)*2*math.Pi) * amp

		// Top face quad
		t00 := mknlV3(x0, yRear+dy0+thick*0.5, zMin)
		t10 := mknlV3(x1, yRear+dy1+thick*0.5, zMin)
		t11 := mknlV3(x1, yFront+dy1+thick*0.5, zMax)
		t01 := mknlV3(x0, yFront+dy0+thick*0.5, zMax)
		s.addQuad(t00, t01, t11, t10, u0, 0, u1, 1)

		// Bottom face quad
		b00 := mknlV3(x0, yRear+dy0-thick*0.5, zMin)
		b10 := mknlV3(x1, yRear+dy1-thick*0.5, zMin)
		b11 := mknlV3(x1, yFront+dy1-thick*0.5, zMax)
		b01 := mknlV3(x0, yFront+dy0-thick*0.5, zMax)
		s.addQuad(b00, b10, b11, b01, u0, 0, u1, 1)

		// Front and rear thickness caps
		s.addQuad(t01, b01, b11, t11, u1, 0, u0, 0.1)
		s.addQuad(t10, b10, b00, t00, u1, 0, u0, 0.1)
	}
}

// ---------------------------------------------------------------------------
// Low-Level Mesh Builder Primitives
// ---------------------------------------------------------------------------

type mknlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mknlSubmesh) addTri(a, b, c math3d.Vec3, uva, uvb, uvc math3d.Vec2) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	n := mknlNormalize3(mknlCross3(ab, ac))
	base := uint32(len(s.positions))
	s.positions = append(s.positions, a, b, c)
	s.normals = append(s.normals, n, n, n)
	s.uvs = append(s.uvs, uva, uvb, uvc)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mknlSubmesh) addQuad(a, b, c, d math3d.Vec3, u0, v0, u1, v1 float64) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	n := mknlNormalize3(mknlCross3(ab, ac))
	base := uint32(len(s.positions))
	s.positions = append(s.positions, a, b, c, d)
	s.normals = append(s.normals, n, n, n, n)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(u0), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v1)},
		math3d.Vec2{X: float32(u0), Y: float32(v1)},
	)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func (s *mknlSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	s.addQuad(mknlV3(x0, y0, z1), mknlV3(x1, y0, z1), mknlV3(x1, y1, z1), mknlV3(x0, y1, z1), 0, 0, sx, sy)
	// -Z back
	s.addQuad(mknlV3(x1, y0, z0), mknlV3(x0, y0, z0), mknlV3(x0, y1, z0), mknlV3(x1, y1, z0), 0, 0, sx, sy)
	// +X right
	s.addQuad(mknlV3(x1, y0, z1), mknlV3(x1, y0, z0), mknlV3(x1, y1, z0), mknlV3(x1, y1, z1), 0, 0, sz, sy)
	// -X left
	s.addQuad(mknlV3(x0, y0, z0), mknlV3(x0, y0, z1), mknlV3(x0, y1, z1), mknlV3(x0, y1, z0), 0, 0, sz, sy)
	// +Y top
	s.addQuad(mknlV3(x0, y1, z1), mknlV3(x1, y1, z1), mknlV3(x1, y1, z0), mknlV3(x0, y1, z0), 0, 0, sx, sz)
	// -Y bottom
	s.addQuad(mknlV3(x0, y0, z0), mknlV3(x1, y0, z0), mknlV3(x1, y0, z1), mknlV3(x0, y0, z1), 0, 0, sx, sz)
}

func (s *mknlSubmesh) addBeamBetween(a, b math3d.Vec3, width, height float64) {
	dir := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	l := mknlLen3(dir)
	if l < 1e-6 || width <= 0 || height <= 0 {
		return
	}
	fwd := mknlNormalize3(dir)
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(fwd.Y)) > 0.95 {
		up = math3d.Vec3{X: 0, Y: 0, Z: 1}
	}
	right := mknlNormalize3(mknlCross3(fwd, up))
	trueUp := mknlNormalize3(mknlCross3(right, fwd))

	hw := float32(width * 0.5)
	hh := float32(height * 0.5)

	corner := func(p math3d.Vec3, sr, su float32) math3d.Vec3 {
		return math3d.Vec3{
			X: p.X + right.X*sr*hw + trueUp.X*su*hh,
			Y: p.Y + right.Y*sr*hw + trueUp.Y*su*hh,
			Z: p.Z + right.Z*sr*hw + trueUp.Z*su*hh,
		}
	}

	a00 := corner(a, -1, -1)
	a10 := corner(a, 1, -1)
	a11 := corner(a, 1, 1)
	a01 := corner(a, -1, 1)

	b00 := corner(b, -1, -1)
	b10 := corner(b, 1, -1)
	b11 := corner(b, 1, 1)
	b01 := corner(b, -1, 1)

	// Four side faces + two end caps.
	s.addQuad(a01, a11, b11, b01, 0, 0, width, l)
	s.addQuad(a10, a00, b00, b10, 0, 0, width, l)
	s.addQuad(a11, a10, b10, b11, 0, 0, height, l)
	s.addQuad(a00, a01, b01, b00, 0, 0, height, l)
	s.addQuad(a00, a10, a11, a01, 0, 0, width, height)
	s.addQuad(b10, b00, b01, b11, 0, 0, width, height)
}

func (s *mknlSubmesh) addRoofSlope(p0, p1 math3d.Vec3, lengthZ, thick float64) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	sl := math.Hypot(dx, dy)
	if sl < 1e-6 || lengthZ <= 0 || thick <= 0 {
		return
	}
	nx := -dy / sl
	ny := dx / sl
	if ny < 0 {
		nx = -nx
		ny = -ny
	}
	ht := float32(thick * 0.5)
	hz := float32(lengthZ * 0.5)
	off := math3d.Vec3{X: float32(nx) * ht, Y: float32(ny) * ht, Z: 0}

	pt := func(p math3d.Vec3, sn, sz float32) math3d.Vec3 {
		return math3d.Vec3{
			X: p.X + off.X*sn,
			Y: p.Y + off.Y*sn,
			Z: p.Z + sz*hz,
		}
	}

	t00 := pt(p0, 1, -1)
	t01 := pt(p0, 1, 1)
	t11 := pt(p1, 1, 1)
	t10 := pt(p1, 1, -1)

	b00 := pt(p0, -1, -1)
	b01 := pt(p0, -1, 1)
	b11 := pt(p1, -1, 1)
	b10 := pt(p1, -1, -1)

	if dx >= 0 {
		s.addQuad(t00, t01, t11, t10, 0, 0, lengthZ, sl)
		s.addQuad(b00, b10, b11, b01, 0, 0, sl, lengthZ)
		s.addQuad(b01, b11, t11, t01, 0, 0, sl, thick)
		s.addQuad(b10, b00, t00, t10, 0, 0, sl, thick)
		s.addQuad(b11, b10, t10, t11, 0, 0, lengthZ, thick)
		s.addQuad(b00, b01, t01, t00, 0, 0, lengthZ, thick)
	} else {
		s.addQuad(t00, t10, t11, t01, 0, 0, sl, lengthZ)
		s.addQuad(b00, b01, b11, b10, 0, 0, lengthZ, sl)
		s.addQuad(b11, b01, t01, t11, 0, 0, sl, thick)
		s.addQuad(b00, b10, t10, t00, 0, 0, sl, thick)
		s.addQuad(b10, b11, t11, t10, 0, 0, lengthZ, thick)
		s.addQuad(b01, b00, t00, t01, 0, 0, lengthZ, thick)
	}
}

func (s *mknlSubmesh) addRoofSlopeZ(p0, p1 math3d.Vec3, widthX, thick float64) {
	dz := float64(p1.Z - p0.Z)
	dy := float64(p1.Y - p0.Y)
	sl := math.Hypot(dz, dy)
	if sl < 1e-6 || widthX <= 0 || thick <= 0 {
		return
	}
	nz := -dy / sl
	ny := dz / sl
	if ny < 0 {
		nz = -nz
		ny = -ny
	}
	ht := float32(thick * 0.5)
	hx := float32(widthX * 0.5)
	off := math3d.Vec3{X: 0, Y: float32(ny) * ht, Z: float32(nz) * ht}

	pt := func(p math3d.Vec3, sn, sx float32) math3d.Vec3 {
		return math3d.Vec3{
			X: p.X + sx*hx,
			Y: p.Y + off.Y*sn,
			Z: p.Z + off.Z*sn,
		}
	}

	t00 := pt(p0, 1, -1)
	t10 := pt(p0, 1, 1)
	t11 := pt(p1, 1, 1)
	t01 := pt(p1, 1, -1)

	b00 := pt(p0, -1, -1)
	b10 := pt(p0, -1, 1)
	b11 := pt(p1, -1, 1)
	b01 := pt(p1, -1, -1)

	s.addQuad(t00, t01, t11, t10, 0, 0, sl, widthX)
	s.addQuad(b00, b10, b11, b01, 0, 0, widthX, sl)
	s.addQuad(t01, b01, b11, t11, widthX, 0, 0, thick)
	s.addQuad(t10, b10, b00, t00, widthX, 0, 0, thick)
	s.addQuad(t11, b11, b10, t10, sl, 0, 0, thick)
	s.addQuad(t00, b00, b01, t01, sl, 0, 0, thick)
}

func (s *mknlSubmesh) addGableWall(cz, baseY, peakY, halfW, thick float64) {
	if halfW <= 0 || peakY <= baseY || thick <= 0 {
		return
	}
	hz := thick * 0.5
	z0, z1 := cz-hz, cz+hz

	fl := mknlV3(-halfW, baseY, z1)
	fr := mknlV3(halfW, baseY, z1)
	ft := mknlV3(0, peakY, z1)

	bl := mknlV3(-halfW, baseY, z0)
	br := mknlV3(halfW, baseY, z0)
	bt := mknlV3(0, peakY, z0)

	// Front & back triangles
	s.addTri(fl, fr, ft, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
	s.addTri(br, bl, bt, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
	// Side slope strips + bottom cap
	s.addQuad(fl, ft, bt, bl, 0, 0, 1, 0.2)
	s.addQuad(ft, fr, br, bt, 0, 0, 1, 0.2)
	s.addQuad(bl, br, fr, fl, 0, 0, 1, 0.2)
}

func (s *mknlSubmesh) addCylinderY(cx, cy, cz, radius, height float64, segs int) {
	if radius <= 0 || height <= 0 || segs < 3 {
		return
	}
	y0 := cy - height*0.5
	y1 := cy + height*0.5
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		x0, z0 := cx+math.Cos(a0)*radius, cz+math.Sin(a0)*radius
		x1, z1 := cx+math.Cos(a1)*radius, cz+math.Sin(a1)*radius
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addQuad(mknlV3(x0, y0, z0), mknlV3(x0, y1, z0), mknlV3(x1, y1, z1), mknlV3(x1, y0, z1), u0, 0, u1, height)
		s.addTri(mknlV3(cx, y1, cz), mknlV3(x1, y1, z1), mknlV3(x0, y1, z0),
			math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a1)), Y: float32(0.5 + 0.5*math.Sin(a1))},
			math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a0)), Y: float32(0.5 + 0.5*math.Sin(a0))})
		s.addTri(mknlV3(cx, y0, cz), mknlV3(x0, y0, z0), mknlV3(x1, y0, z1),
			math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a0)), Y: float32(0.5 + 0.5*math.Sin(a0))},
			math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a1)), Y: float32(0.5 + 0.5*math.Sin(a1))})
	}
}

func (s *mknlSubmesh) addCylinderX(cx, cy, cz, radius, length float64, segs int) {
	if radius <= 0 || length <= 0 || segs < 3 {
		return
	}
	x0 := cx - length*0.5
	x1 := cx + length*0.5
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		y0, z0 := cy+math.Cos(a0)*radius, cz+math.Sin(a0)*radius
		y1, z1 := cy+math.Cos(a1)*radius, cz+math.Sin(a1)*radius
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addQuad(mknlV3(x1, y0, z0), mknlV3(x0, y0, z0), mknlV3(x0, y1, z1), mknlV3(x1, y1, z1), length, u0, 0, u1)
		s.addTri(mknlV3(x1, cy, cz), mknlV3(x1, y0, z0), mknlV3(x1, y1, z1),
			math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		s.addTri(mknlV3(x0, cy, cz), mknlV3(x0, y1, z1), mknlV3(x0, y0, z0),
			math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 1, Y: 0.5})
	}
}

func (s *mknlSubmesh) addCylinderZ(cx, cy, cz, radius, length float64, segs int) {
	if radius <= 0 || length <= 0 || segs < 3 {
		return
	}
	z0 := cz - length*0.5
	z1 := cz + length*0.5
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		x0, y0 := cx+math.Cos(a0)*radius, cy+math.Sin(a0)*radius
		x1, y1 := cx+math.Cos(a1)*radius, cy+math.Sin(a1)*radius
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addQuad(mknlV3(x0, y0, z0), mknlV3(x1, y1, z0), mknlV3(x1, y1, z1), mknlV3(x0, y0, z1), u0, 0, u1, length)
		s.addTri(mknlV3(cx, cy, z1), mknlV3(x0, y0, z1), mknlV3(x1, y1, z1),
			math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		s.addTri(mknlV3(cx, cy, z0), mknlV3(x1, y1, z0), mknlV3(x0, y0, z0),
			math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 1, Y: 0.5})
	}
}

func (s *mknlSubmesh) addHollowCylinderY(cx, cy, cz, outerR, innerR, height float64, segs int) {
	if outerR <= innerR || innerR <= 0 || height <= 0 || segs < 3 {
		return
	}
	y0 := cy - height*0.5
	y1 := cy + height*0.5
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		ox0, oz0 := cx+c0*outerR, cz+s0*outerR
		ox1, oz1 := cx+c1*outerR, cz+s1*outerR
		ix0, iz0 := cx+c0*innerR, cz+s0*innerR
		ix1, iz1 := cx+c1*innerR, cz+s1*innerR

		// Outer wall
		s.addQuad(mknlV3(ox0, y0, oz0), mknlV3(ox0, y1, oz0), mknlV3(ox1, y1, oz1), mknlV3(ox1, y0, oz1), u0, 0, u1, height)
		// Inner wall
		s.addQuad(mknlV3(ix1, y0, iz1), mknlV3(ix1, y1, iz1), mknlV3(ix0, y1, iz0), mknlV3(ix0, y0, iz0), u0, 0, u1, height)
		// Top rim
		s.addQuad(mknlV3(ox0, y1, oz0), mknlV3(ix0, y1, iz0), mknlV3(ix1, y1, iz1), mknlV3(ox1, y1, oz1), u0, 0, u1, 0.2)
		// Bottom rim
		s.addQuad(mknlV3(ox1, y0, oz1), mknlV3(ix1, y0, iz1), mknlV3(ix0, y0, iz0), mknlV3(ox0, y0, oz0), u0, 0, u1, 0.2)
	}
}

// ---------------------------------------------------------------------------
// Grounding, Math, RNG & Atomic File Helpers
// ---------------------------------------------------------------------------

func mknlGround(subs []*mknlSubmesh) {
	minY := math.Inf(1)
	for _, sub := range subs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	offY := float32(minY)
	for _, sub := range subs {
		for i := range sub.positions {
			sub.positions[i].Y -= offY
		}
	}
}

type mknlRNG struct {
	state uint64
}

func mknlNewRNG(seed int64) *mknlRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mknlRNG{state: s}
}

func (r *mknlRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mknlRNG) nextF() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mknlRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF()
}

func mknlV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mknlCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mknlLen3(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mknlNormalize3(v math3d.Vec3) math3d.Vec3 {
	l := mknlLen3(v)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mknlSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mknlSRGBVec4(r, g, b float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mknlSRGBToLinear(r),
		Y: mknlSRGBToLinear(g),
		Z: mknlSRGBToLinear(b),
		W: 1.0,
	}
}

func mknlCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mknlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdoghouse-*.tmp")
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
