package meshcl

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mclwDefaultPreset   = "bouldering"
	mclwDefaultOverhang = 15.0
	mclwDefaultHolds    = 48
	mclwDefaultVolumes  = 5
	mclwDefaultPads     = true
	mclwDefaultRope     = false
	mclwDefaultSeed     = int64(1)

	mclwMinOverhang = 0.0
	mclwMaxOverhang = 45.0
	mclwMinHolds    = 0
	mclwMaxHolds    = 400
	mclwMinVolumes  = 0
	mclwMaxVolumes  = 32
)

var MeshclimbingwallCommand = &clikit.Command{
	Name:    "meshclimbingwall",
	Summary: "Generate procedural indoor bouldering, overhang lead, speed, tower, cave, and playground climbing wall GLBs",
	Define:  mclwDefine,
}

type mclwOptions struct {
	preset      string
	width       float64
	wallHeight  float64
	overhang    float64
	overhangSet bool
	holds       int
	volumes     int
	pads        bool
	rope        bool
	ropeSet     bool
	seed        int64
}

type mclwNormalizedOpts struct {
	preset     string
	width      float64
	wallHeight float64
	overhang   float64
	holds      int
	volumes    int
	pads       bool
	rope       bool
	seed       int64
}

type mclwReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Width      float64    `json:"width"`
	WallHeight float64    `json:"wallHeight"`
	Overhang   float64    `json:"overhang"`
	Holds      int        `json:"holds"`
	Volumes    int        `json:"volumes"`
	Pads       bool       `json:"pads"`
	Rope       bool       `json:"rope"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mclwResult struct {
	clikit.Result
	mclwReport
}

func mclwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		preset     string
		width      float64
		wallHeight float64
		overhang   float64
		holds      int
		volumes    int
		pads       bool
		rope       bool
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mclwDefaultPreset, "climbing wall `style`: bouldering, overhang, tower, speed, cave, or playground")
	fs.Float64Var(&width, "width", 0, "wall `width` in meters (0 uses style default)")
	fs.Float64Var(&wallHeight, "wall-height", 0, "wall `height` in meters (0 uses style default)")
	fs.Float64Var(&overhang, "overhang", mclwDefaultOverhang, "overhang tilt angle in `degrees` (0..45; defaults to style angle when omitted)")
	fs.IntVar(&holds, "holds", mclwDefaultHolds, "number of climbing `holds` (0..400)")
	fs.IntVar(&volumes, "volumes", mclwDefaultVolumes, "number of geometric climbing `volumes` (0..32)")
	fs.BoolVar(&pads, "pads", mclwDefaultPads, "include floor crash pads")
	fs.BoolVar(&rope, "rope", mclwDefaultRope, "include top-rope and anchor hardware (defaults on for overhang, tower, speed, and playground)")
	fs.Int64Var(&seed, "seed", mclwDefaultSeed, "deterministic PRNG `seed` for panel, hold, and volume variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh climbingwall takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh climbingwall needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "bouldering", "overhang", "tower", "speed", "cave", "playground":
		default:
			return clikit.Usagef("-style must be bouldering, overhang, tower, speed, cave, or playground, got %q", preset)
		}

		if !mclwIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mclwIsFinite(wallHeight) || wallHeight < 0 {
			return clikit.Usagef("-wall-height must be finite and >= 0, got %v", wallHeight)
		}
		if !mclwIsFinite(overhang) || overhang < mclwMinOverhang || overhang > mclwMaxOverhang {
			return clikit.Usagef("-overhang must be in [0, 45], got %v", overhang)
		}
		if holds < mclwMinHolds || holds > mclwMaxHolds {
			return clikit.Usagef("-holds must be in [%d, %d], got %d", mclwMinHolds, mclwMaxHolds, holds)
		}
		if volumes < mclwMinVolumes || volumes > mclwMaxVolumes {
			return clikit.Usagef("-volumes must be in [%d, %d], got %d", mclwMinVolumes, mclwMaxVolumes, volumes)
		}

		overhangSet := false
		ropeSet := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "overhang":
				overhangSet = true
			case "rope":
				ropeSet = true
			}
		})

		opts := mclwOptions{
			preset:      preset,
			width:       width,
			wallHeight:  wallHeight,
			overhang:    overhang,
			overhangSet: overhangSet,
			holds:       holds,
			volumes:     volumes,
			pads:        pads,
			rope:        rope,
			ropeSet:     ropeSet,
			seed:        seed,
		}

		rep, err := mclwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mclwResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshclimbingwall"},
			mclwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, width=%.2f, height=%.2f, overhang=%.1fdeg, holds=%d, volumes=%d, pads=%v, rope=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.WallHeight, rep.Overhang, rep.Holds, rep.Volumes, rep.Pads, rep.Rope, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mclwPresetDefaults struct {
	width      float64
	wallHeight float64
	overhang   float64
	rope       bool
	panelHex   string
	steelHex   string
	volumeHex  string
	padHex     string
	ropeHex    string
	anchorHex  string
}

func mclwDefaultsForPreset(preset string) mclwPresetDefaults {
	switch preset {
	case "overhang":
		return mclwPresetDefaults{
			width:      5.6,
			wallHeight: 8.4,
			overhang:   28.0,
			rope:       true,
			panelHex:   "#8c9298",
			steelHex:   "#2e343b",
			volumeHex:  "#434952",
			padHex:     "#2b4363",
			ropeHex:    "#e06824",
			anchorHex:  "#ccd3da",
		}
	case "tower":
		return mclwPresetDefaults{
			width:      3.2,
			wallHeight: 7.4,
			overhang:   10.0,
			rope:       true,
			panelHex:   "#b8aa94",
			steelHex:   "#353c42",
			volumeHex:  "#4d5259",
			padHex:     "#313a45",
			ropeHex:    "#d95f24",
			anchorHex:  "#cfd6dc",
		}
	case "speed":
		return mclwPresetDefaults{
			width:      3.2,
			wallHeight: 10.0,
			overhang:   5.0,
			rope:       true,
			panelHex:   "#c2ced9",
			steelHex:   "#2c333a",
			volumeHex:  "#495461",
			padHex:     "#243a59",
			ropeHex:    "#e05224",
			anchorHex:  "#d2d9e0",
		}
	case "cave":
		return mclwPresetDefaults{
			width:      5.4,
			wallHeight: 3.8,
			overhang:   32.0,
			rope:       false,
			panelHex:   "#cfa97c",
			steelHex:   "#30353b",
			volumeHex:  "#444a52",
			padHex:     "#2c384a",
			ropeHex:    "#d96b27",
			anchorHex:  "#c8cfd6",
		}
	case "playground":
		return mclwPresetDefaults{
			width:      4.8,
			wallHeight: 2.8,
			overhang:   8.0,
			rope:       true,
			panelHex:   "#d9bc8c",
			steelHex:   "#3c4d59",
			volumeHex:  "#4f606e",
			padHex:     "#2f5c78",
			ropeHex:    "#c2a26b",
			anchorHex:  "#c8cfd6",
		}
	default: // bouldering
		return mclwPresetDefaults{
			width:      6.0,
			wallHeight: 4.2,
			overhang:   15.0,
			rope:       false,
			panelHex:   "#d4b587",
			steelHex:   "#32373d",
			volumeHex:  "#454b54",
			padHex:     "#294466",
			ropeHex:    "#dc6a26",
			anchorHex:  "#c8cfd6",
		}
	}
}

func mclwNormalizeOptions(opts mclwOptions) (mclwNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.preset))
	if preset == "" {
		preset = mclwDefaultPreset
	}
	switch preset {
	case "bouldering", "overhang", "tower", "speed", "cave", "playground":
	default:
		return mclwNormalizedOpts{}, fmt.Errorf("gen mesh climbingwall: unsupported style %q", opts.preset)
	}

	defs := mclwDefaultsForPreset(preset)

	width := opts.width
	if width == 0 {
		width = defs.width
	}
	if !mclwIsFinite(width) || width <= 0 {
		return mclwNormalizedOpts{}, fmt.Errorf("gen mesh climbingwall: width must be finite and > 0, got %v", opts.width)
	}

	wallHeight := opts.wallHeight
	if wallHeight == 0 {
		wallHeight = defs.wallHeight
	}
	if !mclwIsFinite(wallHeight) || wallHeight <= 0 {
		return mclwNormalizedOpts{}, fmt.Errorf("gen mesh climbingwall: wall-height must be finite and > 0, got %v", opts.wallHeight)
	}

	overhang := defs.overhang
	if opts.overhangSet {
		overhang = opts.overhang
	}
	if !mclwIsFinite(overhang) || overhang < mclwMinOverhang || overhang > mclwMaxOverhang {
		return mclwNormalizedOpts{}, fmt.Errorf("gen mesh climbingwall: overhang must be in [0, 45], got %v", overhang)
	}

	if opts.holds < mclwMinHolds || opts.holds > mclwMaxHolds {
		return mclwNormalizedOpts{}, fmt.Errorf("gen mesh climbingwall: holds must be in [%d, %d], got %d", mclwMinHolds, mclwMaxHolds, opts.holds)
	}
	if opts.volumes < mclwMinVolumes || opts.volumes > mclwMaxVolumes {
		return mclwNormalizedOpts{}, fmt.Errorf("gen mesh climbingwall: volumes must be in [%d, %d], got %d", mclwMinVolumes, mclwMaxVolumes, opts.volumes)
	}

	rope := defs.rope
	if opts.ropeSet {
		rope = opts.rope
	}

	return mclwNormalizedOpts{
		preset:     preset,
		width:      width,
		wallHeight: wallHeight,
		overhang:   overhang,
		holds:      opts.holds,
		volumes:    opts.volumes,
		pads:       opts.pads,
		rope:       rope,
		seed:       opts.seed,
	}, nil
}

type mclwMaterials struct {
	panel  *mclwSubmesh
	steel  *mclwSubmesh
	holdR  *mclwSubmesh
	holdB  *mclwSubmesh
	holdY  *mclwSubmesh
	holdG  *mclwSubmesh
	volume *mclwSubmesh
	pad    *mclwSubmesh
	rope   *mclwSubmesh
	anchor *mclwSubmesh
}

func (m *mclwMaterials) holdSubmesh(route int) *mclwSubmesh {
	switch ((route % 4) + 4) % 4 {
	case 0:
		return m.holdR
	case 1:
		return m.holdB
	case 2:
		return m.holdY
	default:
		return m.holdG
	}
}

func (m *mclwMaterials) all() []*mclwSubmesh {
	return []*mclwSubmesh{
		m.panel, m.steel, m.holdR, m.holdB, m.holdY, m.holdG,
		m.volume, m.pad, m.rope, m.anchor,
	}
}

func mclwBuildModel(opts mclwOptions) (*scenemodel.Built, mclwReport, error) {
	cfg, err := mclwNormalizeOptions(opts)
	if err != nil {
		return nil, mclwReport{}, err
	}

	mats := &mclwMaterials{
		panel:  &mclwSubmesh{},
		steel:  &mclwSubmesh{},
		holdR:  &mclwSubmesh{},
		holdB:  &mclwSubmesh{},
		holdY:  &mclwSubmesh{},
		holdG:  &mclwSubmesh{},
		volume: &mclwSubmesh{},
		pad:    &mclwSubmesh{},
		rope:   &mclwSubmesh{},
		anchor: &mclwSubmesh{},
	}
	rng := mclwNewRNG(cfg.seed)

	switch cfg.preset {
	case "bouldering":
		mclwBuildBouldering(cfg, rng, mats)
	case "overhang":
		mclwBuildOverhang(cfg, rng, mats)
	case "tower":
		mclwBuildTower(cfg, rng, mats)
	case "speed":
		mclwBuildSpeed(cfg, rng, mats)
	case "cave":
		mclwBuildCave(cfg, rng, mats)
	case "playground":
		mclwBuildPlayground(cfg, rng, mats)
	}

	// Ground cleanly onto y = 0.
	mclwGroundAll(mats.all())

	defs := mclwDefaultsForPreset(cfg.preset)
	panelRGB := mclwMustHexRGBLinear(defs.panelHex)
	steelRGB := mclwMustHexRGBLinear(defs.steelHex)
	volumeRGB := mclwMustHexRGBLinear(defs.volumeHex)
	padRGB := mclwMustHexRGBLinear(defs.padHex)
	ropeRGB := mclwMustHexRGBLinear(defs.ropeHex)
	anchorRGB := mclwMustHexRGBLinear(defs.anchorHex)

	holdRedRGB := mclwMustHexRGBLinear("#dc3b34")
	holdBlueRGB := mclwMustHexRGBLinear("#2a72d6")
	holdYellowRGB := mclwMustHexRGBLinear("#e8b824")
	holdGreenRGB := mclwMustHexRGBLinear("#2ca65a")

	matDefs := []struct {
		sub *mclwSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.panel,
			mat: mclwMakeMaterial("climbing_wall_panel", panelRGB, 0.78, 0.02),
		},
		{
			sub: mats.steel,
			mat: mclwMakeMaterial("climbing_steel_frame", steelRGB, 0.42, 0.82),
		},
		{
			sub: mats.holdR,
			mat: mclwMakeMaterial("climbing_holds_red", holdRedRGB, 0.68, 0.02),
		},
		{
			sub: mats.holdB,
			mat: mclwMakeMaterial("climbing_holds_blue", holdBlueRGB, 0.68, 0.02),
		},
		{
			sub: mats.holdY,
			mat: mclwMakeMaterial("climbing_holds_yellow", holdYellowRGB, 0.68, 0.02),
		},
		{
			sub: mats.holdG,
			mat: mclwMakeMaterial("climbing_holds_green", holdGreenRGB, 0.68, 0.02),
		},
		{
			sub: mats.volume,
			mat: mclwMakeMaterial("climbing_volume", volumeRGB, 0.82, 0.02),
		},
		{
			sub: mats.pad,
			mat: mclwMakeMaterial("climbing_crash_pad", padRGB, 0.62, 0.02),
		},
		{
			sub: mats.rope,
			mat: mclwMakeMaterial("climbing_rope", ropeRGB, 0.88, 0.0),
		},
		{
			sub: mats.anchor,
			mat: mclwMakeMaterial("climbing_anchor_steel", anchorRGB, 0.26, 0.92),
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("climbing_wall")
	if err := root.AddChild(node); err != nil {
		return nil, mclwReport{}, fmt.Errorf("gen mesh climbingwall: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"climbing_wall": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "climbing_wall",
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

	rep := mclwReport{
		Preset:     cfg.preset,
		Width:      cfg.width,
		WallHeight: cfg.wallHeight,
		Overhang:   cfg.overhang,
		Holds:      cfg.holds,
		Volumes:    cfg.volumes,
		Pads:       cfg.pads,
		Rope:       cfg.rope,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mclwCleanVec3(bMin),
		BoundsMax:  mclwCleanVec3(bMax),
	}
	return built, rep, nil
}

func mclwWriteGLB(outPath string, opts mclwOptions) (mclwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mclwReport{}, errors.New("gen mesh climbingwall: output path is required")
	}

	built, rep, err := mclwBuildModel(opts)
	if err != nil {
		return mclwReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mclwReport{}, fmt.Errorf("gen mesh climbingwall: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mclwReport{}, fmt.Errorf("gen mesh climbingwall: mkdir: %w", err)
	}
	if err := mclwWriteFileAtomic(outPath, glbBytes); err != nil {
		return mclwReport{}, fmt.Errorf("gen mesh climbingwall: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Preset Builders
// ============================================================================

// mclwFacet represents a climbable quad panel surface (a=BL, b=BR, c=TR, d=TL when facing +normal).
type mclwFacet struct {
	a, b, c, d mclwVec3
	normal     mclwVec3
	right      mclwVec3
	up         mclwVec3
	width      float64
	height     float64
}

func mclwMakeFacet(a, b, c, d mclwVec3) mclwFacet {
	ab := b.sub(a)
	ad := d.sub(a)
	n := ab.cross(ad).norm()
	r := ab.norm()
	u := n.cross(r).norm()
	return mclwFacet{
		a:      a,
		b:      b,
		c:      c,
		d:      d,
		normal: n,
		right:  r,
		up:     u,
		width:  ab.len(),
		height: ad.len(),
	}
}

func (f mclwFacet) point(u, v float64) mclwVec3 {
	bot := f.a.lerp(f.b, u)
	top := f.d.lerp(f.c, u)
	return bot.lerp(top, v)
}

// 1. Bouldering wall: multi-panel faceted birch plywood with kickboard, steel A-frame bracing, volumes, route holds, and stitched crash pads.
func mclwBuildBouldering(cfg mclwNormalizedOpts, rng *mclwRNG, mats *mclwMaterials) {
	w := cfg.width
	h := cfg.wallHeight
	kickH := math.Min(0.42, h*0.12)
	overRad := cfg.overhang * math.Pi / 180.0
	leanZ := (h - kickH) * math.Tan(overRad)
	panelThick := 0.14

	bays := int(math.Round(w / 1.5))
	if bays < 3 {
		bays = 3
	}
	if bays > 8 {
		bays = 8
	}

	// Faceted Z offsets across bays for subtle gym arete/dihedral geometry.
	bayZ := make([]float64, bays+1)
	for i := 0; i <= bays; i++ {
		if i == 0 || i == bays {
			bayZ[i] = 0
		} else {
			sign := 1.0
			if i%2 == 0 {
				sign = -1.0
			}
			bayZ[i] = sign * (0.12 + 0.08*rng.float64()) * math.Min(1.0, w/4.0)
		}
	}

	var climbFacets []mclwFacet
	maxFrontZ := leanZ
	for i := 0; i < bays; i++ {
		x0 := -w/2 + w*float64(i)/float64(bays)
		x1 := -w/2 + w*float64(i+1)/float64(bays)
		z0 := bayZ[i]
		z1 := bayZ[i+1]

		// Vertical kickboard panel.
		ka := mclwVec3{x0, 0, z0}
		kb := mclwVec3{x1, 0, z1}
		kc := mclwVec3{x1, kickH, z1}
		kd := mclwVec3{x0, kickH, z0}
		mats.panel.addPrismPanel(ka, kb, kc, kd, panelThick)

		// Main overhanging plywood face.
		topZ0 := z0 + leanZ
		topZ1 := z1 + leanZ
		if topZ0 > maxFrontZ {
			maxFrontZ = topZ0
		}
		if topZ1 > maxFrontZ {
			maxFrontZ = topZ1
		}
		ma := kd
		mb := kc
		mc := mclwVec3{x1, h, topZ1}
		md := mclwVec3{x0, h, topZ0}
		mats.panel.addPrismPanel(ma, mb, mc, md, panelThick)
		climbFacets = append(climbFacets, mclwMakeFacet(ma, mb, mc, md))

		// Top fascia cap trim.
		mats.steel.addOrientedBox(
			md.lerp(mc, 0.5).add(mclwVec3{0, 0.04, -panelThick * 0.5}),
			mc.sub(md).norm(),
			mclwVec3{0, 1, 0},
			mc.sub(md).norm().cross(mclwVec3{0, 1, 0}).norm(),
			mc.sub(md).len()*0.5+0.01,
			0.04,
			panelThick*0.55,
		)
	}

	// Steel rear structural A-frame bracing.
	backZ := -math.Max(1.1, leanZ*0.65+0.7)
	strutCount := bays + 1
	for i := 0; i < strutCount; i++ {
		x := -w/2 + w*float64(i)/float64(bays)
		zBase := bayZ[i] - panelThick
		zTop := bayZ[i] + leanZ - panelThick

		// Rear vertical steel column.
		mats.steel.addBox(x, h*0.48, backZ, 0.10, h*0.96, 0.10)
		// Floor baseplate.
		mats.steel.addBox(x, 0.02, backZ, 0.24, 0.04, 0.28)
		// Bottom tie beam to wall kickboard.
		mats.steel.addStrut(mclwVec3{x, 0.08, backZ}, mclwVec3{x, 0.08, zBase}, 0.045, 8)
		// Top horizontal tie beam.
		mats.steel.addStrut(mclwVec3{x, h - 0.12, backZ}, mclwVec3{x, h - 0.12, zTop}, 0.045, 8)
		// Diagonal brace from rear base to upper wall.
		mats.steel.addStrut(mclwVec3{x, 0.12, backZ}, mclwVec3{x, h * 0.65, zBase + (zTop-zBase)*0.65}, 0.04, 8)
		// Secondary upper diagonal brace.
		mats.steel.addStrut(mclwVec3{x, h * 0.45, backZ}, mclwVec3{x, h * 0.92, zBase + (zTop-zBase)*0.92}, 0.035, 8)
	}
	// Horizontal rear purlins.
	for _, frac := range []float64{0.3, 0.65, 0.94} {
		mats.steel.addBox(0, h*frac, backZ, w+0.06, 0.07, 0.07)
	}

	// Volumes and holds on the climbable faces.
	mclwPlaceVolumes(mats.volume, climbFacets, cfg.volumes, 0.45, 0.22, rng)
	mclwPlaceRouteHolds(mats, climbFacets, cfg.holds, 0.11, rng)

	// Optional top-rope anchors & rope.
	if cfg.rope {
		anchorPos := mclwVec3{0, h - 0.16, bayZ[bays/2] + leanZ + 0.04}
		mclwAddAnchorStation(mats.anchor, anchorPos, mclwVec3{0, 0, 1})
		floorY := 0.0
		if cfg.pads {
			floorY = 0.28
		}
		mclwAddHangingRope(mats.rope, anchorPos.add(mclwVec3{0, -0.06, 0.05}), floorY, 0.018, 22, rng)
	}

	// Thick stitched crash pads covering the landing zone in front of the wall.
	if cfg.pads {
		padDepth := math.Max(2.2, maxFrontZ+1.4)
		padThick := 0.28
		padCenterZ := padDepth*0.5 + 0.02
		mclwAddStitchedCrashPad(mats.pad, 0, padCenterZ, w+0.6, padDepth, padThick, math.Max(2, math.Round(w/1.5)), 2)
	}
}

// 2. Overhang lead-climbing wall: tall 3-tier faceted wall (vertical start, steep overhanging belly, upper headwall), heavy steel truss, anchors, rope.
func mclwBuildOverhang(cfg mclwNormalizedOpts, rng *mclwRNG, mats *mclwMaterials) {
	w := cfg.width
	h := cfg.wallHeight
	overRad := cfg.overhang * math.Pi / 180.0
	panelThick := 0.16

	y1 := h * 0.22
	y2 := h * 0.72
	z1 := 0.0
	z2 := (y2 - y1) * math.Tan(overRad)
	z3 := z2 + (h-y2)*math.Tan(overRad*0.42)

	bays := int(math.Round(w / 1.4))
	if bays < 3 {
		bays = 3
	}
	if bays > 7 {
		bays = 7
	}

	// Prow profile: center bays project slightly further forward.
	prowZ := make([]float64, bays+1)
	for i := 0; i <= bays; i++ {
		t := 2.0*float64(i)/float64(bays) - 1.0 // -1..1
		prowZ[i] = (1.0 - t*t) * 0.35 * math.Min(1.0, w/4.0)
	}

	var climbFacets []mclwFacet
	for i := 0; i < bays; i++ {
		x0 := -w/2 + w*float64(i)/float64(bays)
		x1 := -w/2 + w*float64(i+1)/float64(bays)
		p0 := prowZ[i]
		p1 := prowZ[i+1]

		// Tier 1: Lower vertical wall.
		t1a := mclwVec3{x0, 0, p0 * 0.3}
		t1b := mclwVec3{x1, 0, p1 * 0.3}
		t1c := mclwVec3{x1, y1, z1 + p1*0.5}
		t1d := mclwVec3{x0, y1, z1 + p0*0.5}
		mats.panel.addPrismPanel(t1a, t1b, t1c, t1d, panelThick)
		climbFacets = append(climbFacets, mclwMakeFacet(t1a, t1b, t1c, t1d))

		// Tier 2: Steep overhanging prow.
		t2c := mclwVec3{x1, y2, z2 + p1}
		t2d := mclwVec3{x0, y2, z2 + p0}
		mats.panel.addPrismPanel(t1d, t1c, t2c, t2d, panelThick)
		climbFacets = append(climbFacets, mclwMakeFacet(t1d, t1c, t2c, t2d))

		// Tier 3: Upper headwall.
		t3c := mclwVec3{x1, h, z3 + p1*0.8}
		t3d := mclwVec3{x0, h, z3 + p0*0.8}
		mats.panel.addPrismPanel(t2d, t2c, t3c, t3d, panelThick)
		climbFacets = append(climbFacets, mclwMakeFacet(t2d, t2c, t3c, t3d))
	}

	// Heavy rear steel truss frame supporting the tall overhang.
	backZ := -math.Max(1.6, z3*0.55+0.9)
	midBackZ := backZ * 0.45
	for i := 0; i <= bays; i++ {
		x := -w/2 + w*float64(i)/float64(bays)
		p := prowZ[i]
		// Rear main column & baseplate.
		mats.steel.addBox(x, h*0.5, backZ, 0.14, h, 0.14)
		mats.steel.addBox(x, 0.025, backZ, 0.32, 0.05, 0.36)
		// Mid secondary column & baseplate.
		mats.steel.addBox(x, y2*0.5, midBackZ, 0.10, y2, 0.10)
		mats.steel.addBox(x, 0.025, midBackZ, 0.24, 0.05, 0.24)
		// Horizontal steel ties.
		mats.steel.addStrut(mclwVec3{x, 0.10, backZ}, mclwVec3{x, 0.10, p*0.3 - panelThick}, 0.055, 8)
		mats.steel.addStrut(mclwVec3{x, y1, backZ}, mclwVec3{x, y1, z1 + p*0.5 - panelThick}, 0.05, 8)
		mats.steel.addStrut(mclwVec3{x, y2, backZ}, mclwVec3{x, y2, z2 + p - panelThick}, 0.055, 8)
		mats.steel.addStrut(mclwVec3{x, h - 0.16, backZ}, mclwVec3{x, h - 0.16, z3 + p*0.8 - panelThick}, 0.06, 8)
		// Diagonal truss struts.
		mats.steel.addStrut(mclwVec3{x, 0.12, backZ}, mclwVec3{x, y2, midBackZ}, 0.045, 8)
		mats.steel.addStrut(mclwVec3{x, y1, midBackZ}, mclwVec3{x, y2, z2 + p - panelThick}, 0.045, 8)
		mats.steel.addStrut(mclwVec3{x, y2 * 0.7, backZ}, mclwVec3{x, h - 0.18, z3 + p*0.8 - panelThick}, 0.05, 8)
	}
	// Cross-bracing horizontal girders across the rear frame.
	for _, frac := range []float64{0.25, 0.50, 0.75, 0.97} {
		mats.steel.addBox(0, h*frac, backZ, w+0.12, 0.09, 0.09)
	}

	// Volumes and holds.
	mclwPlaceVolumes(mats.volume, climbFacets, cfg.volumes, 0.55, 0.26, rng)
	mclwPlaceRouteHolds(mats, climbFacets, cfg.holds, 0.12, rng)

	// Top-rope anchors, lead quickdraw hangers, and hanging braided ropes.
	if cfg.rope {
		lanes := 2
		if w < 3.6 {
			lanes = 1
		}
		floorY := 0.0
		if cfg.pads {
			floorY = 0.26
		}
		for l := 0; l < lanes; l++ {
			t := 0.5
			if lanes > 1 {
				t = 0.28 + 0.44*float64(l)/float64(lanes-1)
			}
			ax := -w/2 + w*t
			pNorm := 2.0*t - 1.0
			pOff := (1.0 - pNorm*pNorm) * 0.35 * math.Min(1.0, w/4.0)
			anchorPos := mclwVec3{ax, h - 0.24, z3 + pOff*0.8 + 0.03}
			mclwAddAnchorStation(mats.anchor, anchorPos, mclwVec3{0, 0, 1})
			// Twin rope strands from anchor to floor.
			mclwAddHangingRope(mats.rope, anchorPos.add(mclwVec3{-0.06, -0.07, 0.05}), floorY, 0.018, 28, rng)
			mclwAddHangingRope(mats.rope, anchorPos.add(mclwVec3{0.06, -0.07, 0.06}), floorY, 0.018, 28, rng)

			// Lead bolt hangers along the climb line.
			for b := 1; b <= 4; b++ {
				bf := float64(b) / 5.0
				by := h * bf
				var bz float64
				if by <= y1 {
					bz = pOff * (0.3 + 0.2*(by/y1))
				} else if by <= y2 {
					u := (by - y1) / (y2 - y1)
					bz = z1 + (z2-z1)*u + pOff*(0.5+0.5*u)
				} else {
					u := (by - y2) / (h - y2)
					bz = z2 + (z3-z2)*u + pOff*(1.0-0.2*u)
				}
				mclwAddBoltHanger(mats.anchor, mclwVec3{ax, by, bz + 0.02}, mclwVec3{0, 0, 1})
			}
		}
	}

	if cfg.pads {
		padDepth := math.Max(2.4, z3+1.4)
		mclwAddStitchedCrashPad(mats.pad, 0, padDepth*0.5+0.05, w+0.7, padDepth, 0.26, math.Max(2, math.Round(w/1.4)), 2)
	}
}

// 3. Tower: freestanding 4-sided outdoor/festival climbing tower with steel truss core and auto-belay header.
func mclwBuildTower(cfg mclwNormalizedOpts, rng *mclwRNG, mats *mclwMaterials) {
	w := cfg.width
	h := cfg.wallHeight
	half := w * 0.5
	overRad := cfg.overhang * math.Pi / 180.0
	flare := math.Min(half*0.55, (h*0.5)*math.Tan(overRad)*0.5)
	panelThick := 0.14

	kickH := math.Min(0.45, h*0.10)
	midH := h * 0.62
	topR := half + flare*0.45
	midR := half + flare

	// Ground steel plinth base.
	mats.steel.addBox(0, 0.06, 0, w+0.45, 0.12, w+0.45)

	// Interior structural steel corner columns & X-bracing.
	coreR := half * 0.72
	corners := [4][2]float64{
		{-coreR, -coreR},
		{coreR, -coreR},
		{coreR, coreR},
		{-coreR, coreR},
	}
	for _, c := range corners {
		mats.steel.addBox(c[0], h*0.52, c[1], 0.12, h*1.04, 0.12)
	}
	// Auto-belay steel header canopy frame at the crown.
	canopyY := h + 0.28
	canopyR := topR + 0.32
	mats.steel.addBox(0, canopyY, 0, canopyR*2, 0.14, canopyR*2)
	for _, c := range corners {
		mats.steel.addStrut(mclwVec3{c[0], h - 0.3, c[1]}, mclwVec3{c[0] * 1.4, canopyY - 0.05, c[1] * 1.4}, 0.05, 8)
	}

	// Build all 4 climbing faces (rotating around Y by 0, 90, 180, 270 degrees).
	var allFacets []mclwFacet
	for face := 0; face < 4; face++ {
		ang := float64(face) * math.Pi * 0.5
		rot := func(v mclwVec3) mclwVec3 {
			ca, sa := math.Cos(ang), math.Sin(ang)
			return mclwVec3{
				x: v.x*ca + v.z*sa,
				y: v.y,
				z: -v.x*sa + v.z*ca,
			}
		}

		// Tier 1: Lower vertical kickboard.
		a0 := rot(mclwVec3{-half, 0.12, half})
		b0 := rot(mclwVec3{half, 0.12, half})
		c0 := rot(mclwVec3{half, kickH, half})
		d0 := rot(mclwVec3{-half, kickH, half})
		mats.panel.addPrismPanel(a0, b0, c0, d0, panelThick)

		// Tier 2: Flared overhanging mid face.
		c1 := rot(mclwVec3{midR, midH, midR})
		d1 := rot(mclwVec3{-midR, midH, midR})
		mats.panel.addPrismPanel(d0, c0, c1, d1, panelThick)
		allFacets = append(allFacets, mclwMakeFacet(d0, c0, c1, d1))

		// Tier 3: Upper tapered headwall.
		c2 := rot(mclwVec3{topR, h, topR})
		d2 := rot(mclwVec3{-topR, h, topR})
		mats.panel.addPrismPanel(d1, c1, c2, d2, panelThick)
		allFacets = append(allFacets, mclwMakeFacet(d1, c1, c2, d2))

		// Exposed corner steel trim along the vertical edge.
		mats.steel.addStrut(b0, c1, 0.045, 8)
		mats.steel.addStrut(c1, c2, 0.045, 8)

		// Auto-belay anchor station & hanging webbing/rope on each face.
		if cfg.rope {
			nrm := rot(mclwVec3{0, 0, 1})
			anchorPos := rot(mclwVec3{0, canopyY - 0.10, topR + 0.18})
			mclwAddAnchorStation(mats.anchor, anchorPos, nrm)
			floorY := 0.0
			if cfg.pads {
				floorY = 0.24
			}
			mclwAddHangingRope(mats.rope, anchorPos.add(mclwVec3{0, -0.07, 0}).add(nrm.mul(0.04)), floorY, 0.016, 24, rng)
		}
	}

	mclwPlaceVolumes(mats.volume, allFacets, cfg.volumes, 0.42, 0.20, rng)
	mclwPlaceRouteHolds(mats, allFacets, cfg.holds, 0.11, rng)

	// Perimeter crash pads around all 4 sides of the tower.
	if cfg.pads {
		padW := 1.45
		padThick := 0.24
		outerSpan := w + padW*2 + 0.45
		offset := half + 0.225 + padW*0.5
		mclwAddStitchedCrashPad(mats.pad, 0, offset, outerSpan, padW, padThick, 3, 1)
		mclwAddStitchedCrashPad(mats.pad, 0, -offset, outerSpan, padW, padThick, 3, 1)
		mclwAddStitchedCrashPad(mats.pad, offset, 0, padW, w+0.45, padThick, 1, 2)
		mclwAddStitchedCrashPad(mats.pad, -offset, 0, padW, w+0.45, padThick, 1, 2)
	}
}

// 4. Speed wall: standardized competition twin-lane vertical/5-deg grid wall with symmetrical holds, top buzzers, auto-belay ropes, and floor timing pads.
func mclwBuildSpeed(cfg mclwNormalizedOpts, rng *mclwRNG, mats *mclwMaterials) {
	w := cfg.width
	h := cfg.wallHeight
	overRad := cfg.overhang * math.Pi / 180.0
	leanZ := h * math.Tan(overRad)
	panelThick := 0.14

	cols := 2
	rows := int(math.Round(h / 1.5))
	if rows < 4 {
		rows = 4
	}
	if rows > 10 {
		rows = 10
	}

	seam := 0.025
	var laneFacets [2][]mclwFacet

	// Uniform grid panels with visible dark steel seam backing.
	for r := 0; r < rows; r++ {
		y0 := h * float64(r) / float64(rows)
		y1 := h * float64(r+1) / float64(rows)
		z0 := y0 * math.Tan(overRad)
		z1 := y1 * math.Tan(overRad)
		for c := 0; c < cols; c++ {
			x0 := -w/2 + w*float64(c)/float64(cols) + seam*0.5
			x1 := -w/2 + w*float64(c+1)/float64(cols) - seam*0.5
			pa := mclwVec3{x0, y0 + seam*0.5, z0}
			pb := mclwVec3{x1, y0 + seam*0.5, z0}
			pc := mclwVec3{x1, y1 - seam*0.5, z1}
			pd := mclwVec3{x0, y1 - seam*0.5, z1}
			mats.panel.addPrismPanel(pa, pb, pc, pd, panelThick)
			laneFacets[c] = append(laneFacets[c], mclwMakeFacet(pa, pb, pc, pd))
		}
	}

	// Dark steel backing frame & center lane divider strip.
	mats.steel.addPrismPanel(
		mclwVec3{-w/2 - 0.05, 0, -panelThick * 0.85},
		mclwVec3{w/2 + 0.05, 0, -panelThick * 0.85},
		mclwVec3{w/2 + 0.05, h, leanZ - panelThick*0.85},
		mclwVec3{-w/2 - 0.05, h, leanZ - panelThick*0.85},
		0.06,
	)

	// Rear structural steel support truss.
	backZ := -math.Max(1.3, leanZ*0.5+0.9)
	for _, x := range []float64{-w * 0.46, 0, w * 0.46} {
		mats.steel.addBox(x, h*0.5, backZ, 0.12, h, 0.12)
		mats.steel.addBox(x, 0.025, backZ, 0.28, 0.05, 0.32)
		mats.steel.addStrut(mclwVec3{x, 0.10, backZ}, mclwVec3{x, 0.10, -panelThick}, 0.05, 8)
		mats.steel.addStrut(mclwVec3{x, h - 0.15, backZ}, mclwVec3{x, h - 0.15, leanZ - panelThick}, 0.055, 8)
		mats.steel.addStrut(mclwVec3{x, 0.12, backZ}, mclwVec3{x, h * 0.55, leanZ*0.55 - panelThick}, 0.045, 8)
		mats.steel.addStrut(mclwVec3{x, h * 0.45, backZ}, mclwVec3{x, h - 0.15, leanZ - panelThick}, 0.045, 8)
	}
	for _, frac := range []float64{0.25, 0.5, 0.75, 0.96} {
		mats.steel.addBox(0, h*frac, backZ, w+0.08, 0.08, 0.08)
	}

	// Top auto-belay gantry bar & finish buzzer pads.
	gantryY := h + 0.22
	gantryZ := leanZ + 0.18
	mats.steel.addBox(0, gantryY, gantryZ-0.12, w+0.2, 0.12, 0.44)
	for c := 0; c < cols; c++ {
		laneX := -w*0.25 + float64(c)*w*0.5
		// Top finish timing buzzer pad (bright yellow on dark bezel).
		buzzerZ := (h - 0.38) * math.Tan(overRad)
		mats.steel.addBox(laneX, h-0.38, buzzerZ+0.03, 0.44, 0.34, 0.06)
		mats.holdY.addBox(laneX, h-0.38, buzzerZ+0.065, 0.34, 0.24, 0.04)

		if cfg.rope {
			anchorPos := mclwVec3{laneX, gantryY - 0.08, gantryZ}
			mclwAddAnchorStation(mats.anchor, anchorPos, mclwVec3{0, 0, 1})
			floorY := 0.0
			if cfg.pads {
				floorY = 0.22
			}
			mclwAddHangingRope(mats.rope, anchorPos.add(mclwVec3{0, -0.07, 0.04}), floorY, 0.015, 28, rng)
		}
	}

	// Optional symmetrical volumes if requested.
	if cfg.volumes > 0 {
		perLane := cfg.volumes / 2
		if perLane == 0 && cfg.volumes > 0 {
			perLane = 1
		}
		// Generate identical volume placements on both lanes for competition symmetry.
		for i := 0; i < perLane; i++ {
			fi := i % len(laneFacets[0])
			u := 0.25 + 0.5*rng.float64()
			v := 0.25 + 0.5*rng.float64()
			sz := 0.36 + 0.14*rng.float64()
			depth := 0.16 + 0.06*rng.float64()
			rotA := rng.float64() * math.Pi * 2
			mclwAddVolumeOnFacet(mats.volume, laneFacets[0][fi], u, v, sz, depth, rotA)
			if i*2+1 < cfg.volumes {
				mclwAddVolumeOnFacet(mats.volume, laneFacets[1][fi], u, v, sz, depth, rotA)
			}
		}
	}

	// Symmetrical twin-lane speed holds (classic red competition holds).
	perLaneHolds := cfg.holds / 2
	if perLaneHolds == 0 && cfg.holds > 0 {
		perLaneHolds = 1
	}
	for i := 0; i < perLaneHolds; i++ {
		fracY := (float64(i) + 0.5) / float64(perLaneHolds)
		// Keep holds below finish buzzer.
		yTarget := 0.45 + fracY*(h-1.05)
		rowIdx := int(yTarget / (h / float64(rows)))
		if rowIdx < 0 {
			rowIdx = 0
		}
		if rowIdx >= rows {
			rowIdx = rows - 1
		}
		rowY0 := h * float64(rowIdx) / float64(rows)
		rowH := h / float64(rows)
		v := mclwClamp((yTarget-rowY0)/rowH, 0.12, 0.88)
		u := 0.22 + 0.56*rng.float64()
		style := i % 4
		scale := 0.11 + 0.03*rng.float64()
		rotA := rng.float64() * math.Pi * 2
		mclwAddHoldOnFacet(mats.holdR, laneFacets[0][rowIdx], u, v, style, scale, rotA)
		if i*2+1 < cfg.holds {
			mclwAddHoldOnFacet(mats.holdR, laneFacets[1][rowIdx], u, v, style, scale, rotA)
		}
	}

	// Floor timing start pads + safety mats.
	padThick := 0.20
	if cfg.pads {
		padDepth := math.Max(2.2, leanZ+1.6)
		mclwAddStitchedCrashPad(mats.pad, 0, padDepth*0.5+0.04, w+0.6, padDepth, padThick, 2, 2)
		// Twin floor timing sensor pads resting flush on the mat near the base of each lane.
		for c := 0; c < cols; c++ {
			laneX := -w*0.25 + float64(c)*w*0.5
			mats.steel.addBox(laneX, padThick+0.02, 0.55, 0.62, 0.04, 0.52)
			mats.holdY.addBox(laneX, padThick+0.045, 0.55, 0.50, 0.02, 0.40)
		}
	} else {
		// Still include floor timing pads directly on y=0.
		for c := 0; c < cols; c++ {
			laneX := -w*0.25 + float64(c)*w*0.5
			mats.steel.addBox(laneX, 0.025, 0.55, 0.62, 0.05, 0.52)
			mats.holdY.addBox(laneX, 0.055, 0.55, 0.50, 0.02, 0.40)
		}
	}
}

// 5. Cave: arched bouldering roof cave with side kickboards, exterior steel arch ribs, ceiling holds & volumes, and crash mat pit.
func mclwBuildCave(cfg mclwNormalizedOpts, rng *mclwRNG, mats *mclwMaterials) {
	w := cfg.width
	h := cfg.wallHeight
	depth := math.Max(3.2, w*0.68)
	panelThick := 0.16
	kickH := math.Min(0.75, h*0.24)

	// Arch cross-section in X-Y plane, extruded along Z in [-depth/2, +depth/2].
	// Inner climbing faces point inward toward the center of the cave.
	archSegs := 7
	halfW := w * 0.5
	archH := h - kickH
	// Overhang angle controls how tightly the roof curves inward.
	pinch := 0.85 + 0.15*(cfg.overhang/45.0)

	profile := make([]mclwVec3, 0, archSegs+3)
	// Left kickboard bottom -> top.
	profile = append(profile, mclwVec3{-halfW, 0, 0})
	profile = append(profile, mclwVec3{-halfW, kickH, 0})
	// Arch curve from left (pi) to right (0).
	for i := 1; i < archSegs; i++ {
		ang := math.Pi * (1.0 - float64(i)/float64(archSegs))
		px := halfW * math.Cos(ang) * pinch
		py := kickH + archH*math.Sin(ang)
		profile = append(profile, mclwVec3{px, py, 0})
	}
	// Right kickboard top -> bottom.
	profile = append(profile, mclwVec3{halfW, kickH, 0})
	profile = append(profile, mclwVec3{halfW, 0, 0})

	zBays := 3
	var climbFacets []mclwFacet
	for zb := 0; zb < zBays; zb++ {
		z0 := -depth*0.5 + depth*float64(zb)/float64(zBays)
		z1 := -depth*0.5 + depth*float64(zb+1)/float64(zBays)
		for s := 0; s < len(profile)-1; s++ {
			p0 := profile[s]
			p1 := profile[s+1]
			// Order corners so front normal points INWARD toward cave center (0, h*0.3, 0).
			a := mclwVec3{p0.x, p0.y, z0}
			b := mclwVec3{p0.x, p0.y, z1}
			c := mclwVec3{p1.x, p1.y, z1}
			d := mclwVec3{p1.x, p1.y, z0}
			// Check if normal points inward; if not, reverse winding.
			f := mclwMakeFacet(a, b, c, d)
			center := a.add(b).add(c).add(d).mul(0.25)
			toInside := mclwVec3{0, h * 0.25, center.z}.sub(center)
			if f.normal.dot(toInside) < 0 {
				a, b, c, d = d, c, b, a
				f = mclwMakeFacet(a, b, c, d)
			}
			mats.panel.addPrismPanel(a, b, c, d, panelThick)
			// Skip bottom kickboard strips for volumes, include all panels above kickboard for holds.
			if s >= 1 && s <= len(profile)-3 {
				climbFacets = append(climbFacets, f)
			}
		}
	}

	// Exterior structural steel arch ribs and grounded baseplates.
	for zb := 0; zb <= zBays; zb++ {
		z := -depth*0.5 + depth*float64(zb)/float64(zBays)
		// Baseplates on both sides.
		mats.steel.addBox(-halfW-panelThick*0.8, 0.025, z, 0.34, 0.05, 0.26)
		mats.steel.addBox(halfW+panelThick*0.8, 0.025, z, 0.34, 0.05, 0.26)
		for s := 0; s < len(profile)-1; s++ {
			p0 := profile[s]
			p1 := profile[s+1]
			mid := p0.lerp(p1, 0.5)
			outDir := mid.sub(mclwVec3{0, h * 0.25, 0}).norm()
			q0 := mclwVec3{p0.x, p0.y, z}.add(outDir.mul(panelThick + 0.05))
			q1 := mclwVec3{p1.x, p1.y, z}.add(outDir.mul(panelThick + 0.05))
			mats.steel.addStrut(q0, q1, 0.05, 8)
		}
	}
	// Longitudinal steel purlins along the arch exterior.
	for s := 1; s < len(profile)-1; s += 2 {
		p := profile[s]
		outDir := p.sub(mclwVec3{0, h * 0.25, 0}).norm()
		q0 := mclwVec3{p.x, p.y, -depth * 0.5}.add(outDir.mul(panelThick + 0.06))
		q1 := mclwVec3{p.x, p.y, depth * 0.5}.add(outDir.mul(panelThick + 0.06))
		mats.steel.addStrut(q0, q1, 0.04, 8)
	}

	mclwPlaceVolumes(mats.volume, climbFacets, cfg.volumes, 0.42, 0.20, rng)
	mclwPlaceRouteHolds(mats, climbFacets, cfg.holds, 0.11, rng)

	if cfg.rope {
		anchorPos := mclwVec3{0, h - 0.08, 0}
		mclwAddAnchorStation(mats.anchor, anchorPos, mclwVec3{0, -1, 0})
		floorY := 0.0
		if cfg.pads {
			floorY = 0.30
		}
		mclwAddHangingRope(mats.rope, anchorPos.add(mclwVec3{0, -0.09, 0}), floorY, 0.018, 20, rng)
	}

	// Crash mat pit filling the entire cave floor footprint.
	if cfg.pads {
		pitW := w - 0.08
		pitD := depth + 0.8
		mclwAddStitchedCrashPad(mats.pad, 0, 0, pitW, pitD, 0.30, 3, 2)
	}
}

// 6. Playground: compact kids climbing wall with angled birch face, colorful jug holds, and cargo-net flank.
func mclwBuildPlayground(cfg mclwNormalizedOpts, rng *mclwRNG, mats *mclwMaterials) {
	w := cfg.width
	h := cfg.wallHeight
	overRad := cfg.overhang * math.Pi / 180.0
	leanZ := h * math.Tan(overRad)
	panelThick := 0.12

	// Left 62% is climbing panel, right 38% is cargo net flank.
	climbW := w * 0.62
	netW := w - climbW
	climbX0 := -w * 0.5
	climbX1 := climbX0 + climbW
	netX0 := climbX1
	netX1 := w * 0.5

	// Two gentle kids climbing panels side-by-side.
	midX := (climbX0 + climbX1) * 0.5
	var climbFacets []mclwFacet
	for i := 0; i < 2; i++ {
		x0, x1 := climbX0, midX
		hTop0, hTop1 := h*0.92, h
		if i == 1 {
			x0, x1 = midX, climbX1
			hTop0, hTop1 = h, h*0.95
		}
		pa := mclwVec3{x0, 0, 0}
		pb := mclwVec3{x1, 0, 0}
		pc := mclwVec3{x1, hTop1, hTop1 * math.Tan(overRad)}
		pd := mclwVec3{x0, hTop0, hTop0 * math.Tan(overRad)}
		mats.panel.addPrismPanel(pa, pb, pc, pd, panelThick)
		climbFacets = append(climbFacets, mclwMakeFacet(pa, pb, pc, pd))
	}

	// Cargo-net flank frame (steel/timber posts + top/bottom crossbars).
	netTopZ := leanZ * 0.95
	postLeftBot := mclwVec3{netX0 + 0.05, 0, 0}
	postLeftTop := mclwVec3{netX0 + 0.05, h * 0.95, netTopZ}
	postRightBot := mclwVec3{netX1 - 0.05, 0, 0}
	postRightTop := mclwVec3{netX1 - 0.05, h * 0.95, netTopZ}

	mats.steel.addStrut(postLeftBot, postLeftTop, 0.05, 10)
	mats.steel.addStrut(postRightBot, postRightTop, 0.05, 10)
	mats.steel.addStrut(postLeftTop, postRightTop, 0.05, 10)
	mats.steel.addStrut(postLeftBot.add(mclwVec3{0, 0.14, 0}), postRightBot.add(mclwVec3{0, 0.14, 0}), 0.04, 10)
	// Baseplates for posts.
	mats.steel.addBox(postLeftBot.x, 0.02, 0, 0.22, 0.04, 0.22)
	mats.steel.addBox(postRightBot.x, 0.02, 0, 0.22, 0.04, 0.22)

	// Woven cargo net rope grid inside the flank frame.
	vStrands := int(math.Max(3, math.Round(netW/0.36)))
	hStrands := int(math.Max(4, math.Round(h/0.38)))
	for i := 1; i <= vStrands; i++ {
		t := float64(i) / float64(vStrands+1)
		bPt := postLeftBot.add(mclwVec3{0, 0.14, 0}).lerp(postRightBot.add(mclwVec3{0, 0.14, 0}), t)
		tPt := postLeftTop.lerp(postRightTop, t)
		mats.rope.addStrut(bPt, tPt, 0.016, 6)
	}
	for j := 1; j <= hStrands; j++ {
		t := float64(j) / float64(hStrands+1)
		lPt := postLeftBot.add(mclwVec3{0, 0.14, 0}).lerp(postLeftTop, t)
		rPt := postRightBot.add(mclwVec3{0, 0.14, 0}).lerp(postRightTop, t)
		mats.rope.addStrut(lPt, rPt, 0.016, 6)
	}

	// Rear A-frame support legs grounded at y = 0.
	backZ := -math.Max(1.0, h*0.42)
	for _, x := range []float64{climbX0 + 0.08, climbX1, netX1 - 0.05} {
		topY := h * 0.93
		topZ := topY * math.Tan(overRad)
		mats.steel.addStrut(mclwVec3{x, 0.02, backZ}, mclwVec3{x, topY, topZ - panelThick*0.5}, 0.045, 8)
		mats.steel.addStrut(mclwVec3{x, 0.06, backZ}, mclwVec3{x, 0.06, -panelThick * 0.5}, 0.04, 8)
		mats.steel.addBox(x, 0.02, backZ, 0.22, 0.04, 0.24)
	}
	// Rear horizontal stabilizer bar.
	mats.steel.addStrut(mclwVec3{climbX0 + 0.08, h * 0.45, backZ * 0.55}, mclwVec3{netX1 - 0.05, h * 0.45, backZ * 0.55}, 0.04, 8)

	// Small kid-friendly volumes and larger colorful jug holds.
	mclwPlaceVolumes(mats.volume, climbFacets, cfg.volumes, 0.34, 0.14, rng)
	mclwPlaceRouteHolds(mats, climbFacets, cfg.holds, 0.14, rng)

	// Optional play rope hanging from the top crossbar.
	if cfg.rope {
		anchorPos := mclwVec3{midX, h - 0.12, leanZ + 0.04}
		mclwAddAnchorStation(mats.anchor, anchorPos, mclwVec3{0, 0, 1})
		floorY := 0.0
		if cfg.pads {
			floorY = 0.20
		}
		mclwAddHangingRope(mats.rope, anchorPos.add(mclwVec3{0, -0.07, 0.04}), floorY, 0.022, 16, rng)
	}

	if cfg.pads {
		padDepth := math.Max(1.8, leanZ+1.2)
		mclwAddStitchedCrashPad(mats.pad, 0, padDepth*0.5+0.04, w+0.5, padDepth, 0.20, 3, 1)
	}
}

// ============================================================================
// Climbing Feature Helpers (Volumes, Holds, Anchors, Ropes, Crash Pads)
// ============================================================================

func mclwPlaceVolumes(sub *mclwSubmesh, facets []mclwFacet, count int, baseSize, baseDepth float64, rng *mclwRNG) {
	if count <= 0 || len(facets) == 0 {
		return
	}
	for i := 0; i < count; i++ {
		f := facets[i%len(facets)]
		u := 0.20 + 0.60*rng.float64()
		v := 0.20 + 0.60*rng.float64()
		sz := baseSize * (0.75 + 0.55*rng.float64())
		maxSz := math.Min(f.width, f.height) * 0.42
		if sz > maxSz {
			sz = maxSz
		}
		if sz < 0.12 {
			sz = 0.12
		}
		depth := baseDepth * (0.75 + 0.50*rng.float64())
		rot := rng.float64() * math.Pi * 2
		mclwAddVolumeOnFacet(sub, f, u, v, sz, depth, rot)
	}
}

func mclwAddVolumeOnFacet(sub *mclwSubmesh, f mclwFacet, u, v, radius, depth, rot float64) {
	center := f.point(u, v).add(f.normal.mul(-0.01))
	sides := 3
	if rot > math.Pi {
		sides = 4
	}
	base := make([]mclwVec3, sides)
	for i := 0; i < sides; i++ {
		a := rot + 2.0*math.Pi*float64(i)/float64(sides)
		r := radius * (0.85 + 0.25*math.Abs(math.Sin(float64(i)*1.7+rot)))
		pt := center.add(f.right.mul(math.Cos(a) * r)).add(f.up.mul(math.Sin(a) * r))
		base[i] = pt
	}
	apexOffset := f.right.mul(math.Cos(rot+0.5) * radius * 0.18).add(f.up.mul(math.Sin(rot+0.5) * radius * 0.18))
	apex := center.add(apexOffset).add(f.normal.mul(depth))

	// Sloped side faces (CCW from outside).
	for i := 0; i < sides; i++ {
		p0 := base[i]
		p1 := base[(i+1)%sides]
		sub.addTri(p0, p1, apex, 1.0)
	}
	// Base cap (facing -normal).
	if sides == 3 {
		sub.addTri(base[0], base[2], base[1], 1.0)
	} else {
		sub.addQuad(base[0], base[3], base[2], base[1], 1.0)
	}
}

func mclwPlaceRouteHolds(mats *mclwMaterials, facets []mclwFacet, count int, baseScale float64, rng *mclwRNG) {
	if count <= 0 || len(facets) == 0 {
		return
	}
	routes := 4
	for i := 0; i < count; i++ {
		route := i % routes
		fIdx := (i + route*2) % len(facets)
		f := facets[fIdx]
		// Spread holds organically along each route.
		u := 0.10 + 0.80*rng.float64()
		v := 0.10 + 0.80*rng.float64()
		style := (i + route) % 4
		scale := baseScale * (0.65 + 0.70*rng.float64())
		rot := (rng.float64() - 0.5) * 0.8
		mclwAddHoldOnFacet(mats.holdSubmesh(route), f, u, v, style, scale, rot)
	}
}

// mclwAddHoldOnFacet adds a sculpted multi-faceted climbing hold (jug, crimp, sloper, or pinch) seated on the facet.
func mclwAddHoldOnFacet(sub *mclwSubmesh, f mclwFacet, u, v float64, style int, scale, rot float64) {
	center := f.point(u, v).add(f.normal.mul(-0.008))
	ca, sa := math.Cos(rot), math.Sin(rot)
	rVec := f.right.mul(ca).add(f.up.mul(sa))
	uVec := f.right.mul(-sa).add(f.up.mul(ca))
	nVec := f.normal

	// Shape ratios per hold type.
	rx, ry, rz := scale*0.72, scale*0.48, scale*0.42
	switch style % 4 {
	case 0: // Jug: wide, deep positive lip
		rx, ry, rz = scale*0.85, scale*0.52, scale*0.58
	case 1: // Crimp: thin, wide edge
		rx, ry, rz = scale*0.78, scale*0.26, scale*0.26
	case 2: // Sloper: large rounded dome
		rx, ry, rz = scale*0.88, scale*0.78, scale*0.50
	case 3: // Pinch: tall vertical block
		rx, ry, rz = scale*0.42, scale*0.82, scale*0.46
	}

	const segs = 6
	baseRing := make([]mclwVec3, segs)
	topRing := make([]mclwVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		// Subtle organic asymmetry.
		bump := 0.88 + 0.20*math.Sin(float64(i)*2.3+rot)
		bx := math.Cos(ang) * rx * bump
		by := math.Sin(ang) * ry * bump
		baseRing[i] = center.add(rVec.mul(bx)).add(uVec.mul(by))

		// Top face slightly narrower and shifted upward for a grip lip.
		tx := bx * 0.68
		ty := by*0.62 + ry*0.14
		tz := rz * (0.85 + 0.15*math.Sin(ang))
		topRing[i] = center.add(rVec.mul(tx)).add(uVec.mul(ty)).add(nVec.mul(tz))
	}
	topCenter := center.add(uVec.mul(ry * 0.10)).add(nVec.mul(rz * 1.04))

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		// Side skirt quad.
		sub.addQuad(baseRing[i], baseRing[j], topRing[j], topRing[i], 4.0)
		// Top crown fan triangle.
		sub.addTri(topRing[i], topRing[j], topCenter, 4.0)
	}
}

func mclwAddAnchorStation(sub *mclwSubmesh, pos, normal mclwVec3) {
	n := normal.norm()
	up := mclwVec3{0, 1, 0}
	if math.Abs(n.dot(up)) > 0.92 {
		up = mclwVec3{0, 0, 1}
	}
	right := up.cross(n).norm()
	up = n.cross(right).norm()

	// Steel mounting plate.
	sub.addOrientedBox(pos, right, up, n, 0.16, 0.055, 0.015)
	// Twin anchor bolts + brushed steel rappel rings.
	for _, sx := range []float64{-0.08, 0.08} {
		boltPos := pos.add(right.mul(sx)).add(n.mul(0.02))
		sub.addOrientedBox(boltPos, right, up, n, 0.018, 0.018, 0.018)
		ringCenter := boltPos.add(up.mul(-0.045)).add(n.mul(0.025))
		sub.addTorusRing(ringCenter, n, 0.036, 0.008, 12, 6)
	}
}

func mclwAddBoltHanger(sub *mclwSubmesh, pos, normal mclwVec3) {
	n := normal.norm()
	up := mclwVec3{0, 1, 0}
	right := up.cross(n).norm()
	up = n.cross(right).norm()
	sub.addOrientedBox(pos, right, up, n, 0.028, 0.035, 0.012)
	sub.addTorusRing(pos.add(up.mul(-0.028)).add(n.mul(0.02)), n, 0.022, 0.006, 10, 6)
}

func mclwAddHangingRope(sub *mclwSubmesh, top mclwVec3, floorY, radius float64, segs int, rng *mclwRNG) {
	if segs < 6 {
		segs = 6
	}
	if top.y <= floorY+0.05 {
		return
	}
	phase := rng.float64() * math.Pi * 2
	swayAmp := 0.035 + 0.02*rng.float64()

	pts := make([]mclwVec3, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		y := top.y + (floorY+radius-top.y)*t
		env := math.Sin(t * math.Pi)
		dx := math.Sin(t*math.Pi*2.5+phase) * swayAmp * env
		dz := math.Cos(t*math.Pi*2.0+phase) * swayAmp * 0.6 * env
		pts[i] = mclwVec3{top.x + dx, y, top.z + dz}
	}
	for i := 0; i < segs; i++ {
		sub.addStrut(pts[i], pts[i+1], radius, 6)
	}
	// Small coiled tail resting on the floor/mat.
	tailBase := pts[segs]
	const coilSegs = 8
	for i := 0; i < coilSegs; i++ {
		a0 := float64(i) * (math.Pi * 1.6 / float64(coilSegs))
		a1 := float64(i+1) * (math.Pi * 1.6 / float64(coilSegs))
		r0 := 0.08 + 0.06*float64(i)/float64(coilSegs)
		r1 := 0.08 + 0.06*float64(i+1)/float64(coilSegs)
		p0 := mclwVec3{tailBase.x + math.Cos(a0)*r0 - 0.08, floorY + radius, tailBase.z + math.Sin(a0)*r0}
		p1 := mclwVec3{tailBase.x + math.Cos(a1)*r1 - 0.08, floorY + radius, tailBase.z + math.Sin(a1)*r1}
		sub.addStrut(p0, p1, radius, 6)
	}
}

func mclwAddStitchedCrashPad(sub *mclwSubmesh, cx, cz, width, depth, thickness float64, segsX, segsZ float64) {
	nx := int(math.Max(1, segsX))
	nz := int(math.Max(1, segsZ))
	seam := 0.025
	tileW := width / float64(nx)
	tileD := depth / float64(nz)

	// Continuous lower foam base slab so there are no see-through gaps between seams.
	sub.addBox(cx, thickness*0.35, cz, width, thickness*0.70, depth)

	// Stitched upper vinyl cushion tiles with slight beveled step.
	for ix := 0; ix < nx; ix++ {
		for iz := 0; iz < nz; iz++ {
			tx := cx - width*0.5 + (float64(ix)+0.5)*tileW
			tz := cz - depth*0.5 + (float64(iz)+0.5)*tileD
			tw := math.Max(0.1, tileW-seam)
			td := math.Max(0.1, tileD-seam)
			sub.addBox(tx, thickness*0.80, tz, tw, thickness*0.24, td)
			sub.addBox(tx, thickness*0.95, tz, math.Max(0.08, tw-0.06), thickness*0.10, math.Max(0.08, td-0.06))
		}
	}
}

// ============================================================================
// Low-Level Geometry & Math Helpers (mclw*)
// ============================================================================

type mclwVec3 struct {
	x, y, z float64
}

func (v mclwVec3) add(o mclwVec3) mclwVec3 { return mclwVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mclwVec3) sub(o mclwVec3) mclwVec3 { return mclwVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mclwVec3) mul(s float64) mclwVec3  { return mclwVec3{v.x * s, v.y * s, v.z * s} }
func (v mclwVec3) dot(o mclwVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mclwVec3) cross(o mclwVec3) mclwVec3 {
	return mclwVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mclwVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mclwVec3) norm() mclwVec3 {
	l := v.len()
	if l < 1e-12 {
		return mclwVec3{0, 1, 0}
	}
	return mclwVec3{v.x / l, v.y / l, v.z / l}
}
func (v mclwVec3) lerp(o mclwVec3, t float64) mclwVec3 {
	return mclwVec3{
		v.x + (o.x-v.x)*t,
		v.y + (o.y-v.y)*t,
		v.z + (o.z-v.z)*t,
	}
}

type mclwSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mclwSubmesh) addVertex(p, n mclwVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mclwSubmesh) addTri(a, b, c mclwVec3, uvScale float64) {
	ab := b.sub(a)
	ac := c.sub(a)
	n := ab.cross(ac)
	if n.len() < 1e-10 {
		return
	}
	n = n.norm()
	t := ab.norm()
	bt := n.cross(t).norm()

	i0 := m.addVertex(a, n, 0, 0)
	i1 := m.addVertex(b, n, ab.dot(t)*uvScale, ab.dot(bt)*uvScale)
	i2 := m.addVertex(c, n, ac.dot(t)*uvScale, ac.dot(bt)*uvScale)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mclwSubmesh) addQuad(a, b, c, d mclwVec3, uvScale float64) {
	ab := b.sub(a)
	ad := d.sub(a)
	n := ab.cross(ad)
	if n.len() < 1e-10 {
		return
	}
	n = n.norm()
	t := ab.norm()
	bt := n.cross(t).norm()

	i0 := m.addVertex(a, n, 0, 0)
	i1 := m.addVertex(b, n, ab.dot(t)*uvScale, ab.dot(bt)*uvScale)
	ac := c.sub(a)
	i2 := m.addVertex(c, n, ac.dot(t)*uvScale, ac.dot(bt)*uvScale)
	i3 := m.addVertex(d, n, ad.dot(t)*uvScale, ad.dot(bt)*uvScale)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mclwSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mclwVec3{cx, cy, cz},
		mclwVec3{1, 0, 0},
		mclwVec3{0, 1, 0},
		mclwVec3{0, 0, 1},
		sx*0.5, sy*0.5, sz*0.5,
	)
}

func (m *mclwSubmesh) addOrientedBox(center, right, up, fwd mclwVec3, hx, hy, hz float64) {
	r := right.mul(hx)
	u := up.mul(hy)
	f := fwd.mul(hz)

	// 8 corners.
	p000 := center.sub(r).sub(u).sub(f)
	p100 := center.add(r).sub(u).sub(f)
	p110 := center.add(r).add(u).sub(f)
	p010 := center.sub(r).add(u).sub(f)

	p001 := center.sub(r).sub(u).add(f)
	p101 := center.add(r).sub(u).add(f)
	p111 := center.add(r).add(u).add(f)
	p011 := center.sub(r).add(u).add(f)

	// +Z front, -Z back, +X right, -X left, +Y top, -Y bottom (all CCW outward).
	m.addQuad(p001, p101, p111, p011, 1.0)
	m.addQuad(p100, p000, p010, p110, 1.0)
	m.addQuad(p101, p100, p110, p111, 1.0)
	m.addQuad(p000, p001, p011, p010, 1.0)
	m.addQuad(p011, p111, p110, p010, 1.0)
	m.addQuad(p000, p100, p101, p001, 1.0)
}

func (m *mclwSubmesh) addPrismPanel(a, b, c, d mclwVec3, thickness float64) {
	n := b.sub(a).cross(d.sub(a)).norm()
	off := n.mul(-thickness)
	a2 := a.add(off)
	b2 := b.add(off)
	c2 := c.add(off)
	d2 := d.add(off)

	// Front & back faces.
	m.addQuad(a, b, c, d, 0.5)
	m.addQuad(b2, a2, d2, c2, 0.5)
	// Four edge faces.
	m.addQuad(a2, b2, b, a, 0.5)
	m.addQuad(b2, c2, c, b, 0.5)
	m.addQuad(c2, d2, d, c, 0.5)
	m.addQuad(d2, a2, a, d, 0.5)
}

func (m *mclwSubmesh) addStrut(a, b mclwVec3, radius float64, sides int) {
	dir := b.sub(a)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	if sides < 4 {
		sides = 4
	}
	axis := dir.mul(1.0 / length)
	ref := mclwVec3{0, 1, 0}
	if math.Abs(axis.dot(ref)) > 0.92 {
		ref = mclwVec3{1, 0, 0}
	}
	uVec := ref.cross(axis).norm()
	vVec := axis.cross(uVec).norm()

	ringA := make([]mclwVec3, sides)
	ringB := make([]mclwVec3, sides)
	for i := 0; i < sides; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(sides)
		off := uVec.mul(math.Cos(ang) * radius).add(vVec.mul(math.Sin(ang) * radius))
		ringA[i] = a.add(off)
		ringB[i] = b.add(off)
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		m.addQuad(ringA[i], ringA[j], ringB[j], ringB[i], 1.0)
		m.addTri(a, ringA[j], ringA[i], 1.0)
		m.addTri(b, ringB[i], ringB[j], 1.0)
	}
}

func (m *mclwSubmesh) addTorusRing(center, normal mclwVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	n := normal.norm()
	ref := mclwVec3{0, 1, 0}
	if math.Abs(n.dot(ref)) > 0.92 {
		ref = mclwVec3{1, 0, 0}
	}
	uVec := ref.cross(n).norm()
	vVec := n.cross(uVec).norm()

	ring := func(i, j int) mclwVec3 {
		theta := 2.0 * math.Pi * float64(i%majorSegs) / float64(majorSegs)
		phi := 2.0 * math.Pi * float64(j%minorSegs) / float64(minorSegs)
		radDir := uVec.mul(math.Cos(theta)).add(vVec.mul(math.Sin(theta)))
		cPt := center.add(radDir.mul(majorR))
		return cPt.add(radDir.mul(math.Cos(phi) * minorR)).add(n.mul(math.Sin(phi) * minorR))
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			p00 := ring(i, j)
			p10 := ring(i+1, j)
			p11 := ring(i+1, j+1)
			p01 := ring(i, j+1)
			m.addQuad(p00, p10, p11, p01, 4.0)
		}
	}
}

func mclwGroundAll(subs []*mclwSubmesh) {
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-6 {
		// Clamp tiny negative floating-point noise to 0.
		for _, s := range subs {
			for i := range s.positions {
				if s.positions[i].Y < 0 && s.positions[i].Y > -1e-5 {
					s.positions[i].Y = 0
				}
			}
		}
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
			if s.positions[i].Y < 0 && s.positions[i].Y > -1e-5 {
				s.positions[i].Y = 0
			}
		}
	}
}

func mclwMakeMaterial(name string, rgb [3]float64, roughness, metallic float32) scenemodel.Material {
	return scenemodel.Material{
		Name: name,
		BaseColor: math3d.Vec4{
			X: float32(rgb[0]),
			Y: float32(rgb[1]),
			Z: float32(rgb[2]),
			W: 1.0,
		},
		Roughness: roughness,
		Metallic:  metallic,
	}
}

func mclwMustHexRGBLinear(hex string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mclwSRGBToLinear(float64(r) / 255.0),
		mclwSRGBToLinear(float64(g) / 255.0),
		mclwSRGBToLinear(float64(b) / 255.0),
	}
}

func mclwSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mclwIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mclwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mclwCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*10000) / 10000
		}
	}
	return v
}

// mclwRNG is a deterministic splitmix64 PRNG.
type mclwRNG struct {
	state uint64
}

func mclwNewRNG(seed int64) *mclwRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mclwRNG{state: s}
}

func (r *mclwRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mclwRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func mclwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mclw-*.tmp")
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
