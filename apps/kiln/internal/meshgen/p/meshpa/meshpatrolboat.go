package meshpa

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
	mptrbDefaultStyle = "gunboat"
	mptrbDefaultLit   = true
	mptrbDefaultSeed  = int64(1)

	mptrbMinLength = 5.0
	mptrbMaxLength = 28.0
	mptrbMinBeam   = 1.8
	mptrbMaxBeam   = 8.5
	mptrbMinHeight = 1.8
	mptrbMaxHeight = 8.0
)

var MeshpatrolboatCommand = &clikit.Command{
	Name:    "meshpatrolboat",
	Summary: "Generate procedural tactical riverine gunboat, coast guard interceptor RIB, and stealth hydrofoil patrol cutter GLBs (gunboat, coastguard, stealth)",
	Define:  mptrbDefine,
}

type mptrbOptions struct {
	Style    string
	Length   float64
	Beam     float64
	Height   float64
	Material string
	Lit      bool
	Seed     int64
}

type mptrbReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Length      float64    `json:"length"`
	Beam        float64    `json:"beam"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mptrbResult struct {
	clikit.Result
	mptrbReport
}

func mptrbStyleDefaults(style string) (length, beam, height float64, matPreset string) {
	switch style {
	case "coastguard":
		return 9.60, 3.15, 3.45, "coastguard"
	case "stealth":
		return 14.20, 3.95, 3.85, "stealth"
	default: // gunboat
		return 11.80, 3.40, 3.90, "naval"
	}
}

func mptrbValidStyle(s string) bool {
	switch s {
	case "gunboat", "coastguard", "stealth":
		return true
	default:
		return false
	}
}

func mptrbValidMaterial(m string) bool {
	switch m {
	case "", "naval", "coastguard", "stealth", "olive", "arctic":
		return true
	default:
		return false
	}
}

func mptrbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		beam     float64
		height   float64
		material string
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mptrbDefaultStyle, "patrol boat `style`: gunboat, coastguard, or stealth")
	fs.Float64Var(&length, "length", 0, "overall hull `length` in meters (0 = style default, or 5.0..28.0)")
	fs.Float64Var(&beam, "beam", 0, "overall hull `beam` width in meters (0 = style default, or 1.8..8.5)")
	fs.Float64Var(&height, "height", 0, "overall vessel `height` in meters (0 = style default, or 1.8..8.0)")
	fs.StringVar(&material, "material", "", "hull finish `material` preset: naval, coastguard, stealth, olive, or arctic (empty = style default)")
	fs.BoolVar(&lit, "lit", mptrbDefaultLit, "enable glowing searchlight, port/starboard navigation lights, masthead beacon, and console glow")
	fs.Int64Var(&seed, "seed", mptrbDefaultSeed, "deterministic PRNG `seed` for deck hardware, antennas, and equipment variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh patrolboat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh patrolboat needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mptrbValidStyle(style) {
			return clikit.Usagef("-style must be gunboat, coastguard, or stealth, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if !mptrbValidMaterial(material) {
			return clikit.Usagef("-material must be naval, coastguard, stealth, olive, or arctic, got %q", material)
		}

		if !mptrbIsFinite(length) || length < 0 || (length > 0 && (length < mptrbMinLength || length > mptrbMaxLength)) {
			return clikit.Usagef("-length must be 0 or in [%.1f, %.1f], got %v", mptrbMinLength, mptrbMaxLength, length)
		}
		if !mptrbIsFinite(beam) || beam < 0 || (beam > 0 && (beam < mptrbMinBeam || beam > mptrbMaxBeam)) {
			return clikit.Usagef("-beam must be 0 or in [%.1f, %.1f], got %v", mptrbMinBeam, mptrbMaxBeam, beam)
		}
		if !mptrbIsFinite(height) || height < 0 || (height > 0 && (height < mptrbMinHeight || height > mptrbMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mptrbMinHeight, mptrbMaxHeight, height)
		}

		opts := mptrbOptions{
			Style:    style,
			Length:   length,
			Beam:     beam,
			Height:   height,
			Material: material,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mptrbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mptrbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpatrolboat"},
			mptrbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, length=%.2fm, beam=%.2fm, height=%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Length, rep.Beam, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mptrbMaterials struct {
	hull           *mptrbSubmesh // Primary hull plating, chine shell, faceted armor
	deck           *mptrbSubmesh // Non-skid working deck or Hypalon pontoon collar
	superstructure *mptrbSubmesh // Pilothouse walls, roof, armored brow, mast tower
	accent         *mptrbSubmesh // Rescue stripes, hull markings, tactical trim
	metal          *mptrbSubmesh // Gun turret, tow bitts, deck safety rails, hydrofoil struts, cleats
	darkTrim       *mptrbSubmesh // Rubber fendering, outboard cowlings, waterjet shrouds, radar mounts, gear
	glass          *mptrbSubmesh // Raked tinted pilothouse glazing
	searchlight    *mptrbSubmesh // Bow/roof searchlight lenses & stern floodlight
	navPort        *mptrbSubmesh // Port red navigation lamp
	navStarboard   *mptrbSubmesh // Starboard green navigation lamp & helm display
	beacon         *mptrbSubmesh // Masthead patrol strobe / tactical beacon
}

func mptrbBuild(opts mptrbOptions) (*scenemodel.Built, mptrbReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mptrbDefaultStyle
	}
	if !mptrbValidStyle(style) {
		return nil, mptrbReport{}, fmt.Errorf("gen mesh patrolboat: unsupported style %q", opts.Style)
	}

	defL, defB, defH, defMat := mptrbStyleDefaults(style)
	l, b, h := opts.Length, opts.Beam, opts.Height
	if l == 0 {
		l = defL
	}
	if b == 0 {
		b = defB
	}
	if h == 0 {
		h = defH
	}
	matPreset := strings.ToLower(strings.TrimSpace(opts.Material))
	if matPreset == "" {
		matPreset = defMat
	}
	if !mptrbValidMaterial(matPreset) {
		return nil, mptrbReport{}, fmt.Errorf("gen mesh patrolboat: unsupported material preset %q", opts.Material)
	}

	if !mptrbIsFinite(l) || l < mptrbMinLength || l > mptrbMaxLength {
		return nil, mptrbReport{}, fmt.Errorf("gen mesh patrolboat: length out of range: %v", l)
	}
	if !mptrbIsFinite(b) || b < mptrbMinBeam || b > mptrbMaxBeam {
		return nil, mptrbReport{}, fmt.Errorf("gen mesh patrolboat: beam out of range: %v", b)
	}
	if !mptrbIsFinite(h) || h < mptrbMinHeight || h > mptrbMaxHeight {
		return nil, mptrbReport{}, fmt.Errorf("gen mesh patrolboat: height out of range: %v", h)
	}

	opts.Style = style
	opts.Length = l
	opts.Beam = b
	opts.Height = h
	opts.Material = matPreset

	mats := &mptrbMaterials{
		hull:           &mptrbSubmesh{},
		deck:           &mptrbSubmesh{},
		superstructure: &mptrbSubmesh{},
		accent:         &mptrbSubmesh{},
		metal:          &mptrbSubmesh{},
		darkTrim:       &mptrbSubmesh{},
		glass:          &mptrbSubmesh{},
		searchlight:    &mptrbSubmesh{},
		navPort:        &mptrbSubmesh{},
		navStarboard:   &mptrbSubmesh{},
		beacon:         &mptrbSubmesh{},
	}
	rng := mptrbNewRNG(opts.Seed)

	switch style {
	case "gunboat":
		mptrbBuildGunboat(opts, rng, mats)
	case "coastguard":
		mptrbBuildCoastGuard(opts, rng, mats)
	case "stealth":
		mptrbBuildStealth(opts, rng, mats)
	}

	// Ground vessel cleanly so lowest keel/skeg/hydrofoil point sits at y = 0.
	mptrbGroundAssembly(mats)

	matDefs := mptrbMaterialDefs(matPreset, style, opts.Lit, mats)

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		if def.mat.Emissive.X > 0 || def.mat.Emissive.Y > 0 || def.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("patrolboat")
	if err := root.AddChild(node); err != nil {
		return nil, mptrbReport{}, fmt.Errorf("gen mesh patrolboat: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"patrolboat": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "patrolboat",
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

	rep := mptrbReport{
		Style:       style,
		Material:    matPreset,
		Length:      l,
		Beam:        b,
		Height:      h,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mptrbCleanVec3(bMin),
		BoundsMax:   mptrbCleanVec3(bMax),
	}
	return built, rep, nil
}

type mptrbMatDef struct {
	sub *mptrbSubmesh
	mat scenemodel.Material
}

func mptrbMaterialDefs(preset, style string, lit bool, mats *mptrbMaterials) []mptrbMatDef {
	hullMat := scenemodel.Material{
		Name:      "patrolboat_hull",
		BaseColor: math3d.Vec4{X: 0.34, Y: 0.38, Z: 0.42, W: 1.0}, // Naval haze gray
		Roughness: 0.48,
		Metallic:  0.34,
	}
	deckMat := scenemodel.Material{
		Name:      "patrolboat_deck",
		BaseColor: math3d.Vec4{X: 0.21, Y: 0.23, Z: 0.25, W: 1.0}, // Non-skid charcoal deck
		Roughness: 0.82,
		Metallic:  0.10,
	}
	superMat := scenemodel.Material{
		Name:      "patrolboat_superstructure",
		BaseColor: math3d.Vec4{X: 0.40, Y: 0.44, Z: 0.48, W: 1.0}, // Lighter haze gray cabin
		Roughness: 0.44,
		Metallic:  0.28,
	}
	accentMat := scenemodel.Material{
		Name:      "patrolboat_accent",
		BaseColor: math3d.Vec4{X: 0.48, Y: 0.14, Z: 0.12, W: 1.0}, // Anti-fouling oxide red accent
		Roughness: 0.52,
		Metallic:  0.12,
	}
	metalMat := scenemodel.Material{
		Name:      "patrolboat_metal",
		BaseColor: math3d.Vec4{X: 0.52, Y: 0.55, Z: 0.59, W: 1.0}, // Brushed marine steel / gunmetal
		Roughness: 0.28,
		Metallic:  0.86,
	}
	darkTrimMat := scenemodel.Material{
		Name:      "patrolboat_dark_trim",
		BaseColor: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1.0}, // Heavy rubber & cowling composite
		Roughness: 0.72,
		Metallic:  0.18,
	}
	glassMat := scenemodel.Material{
		Name:        "patrolboat_glass",
		BaseColor:   math3d.Vec4{X: 0.10, Y: 0.20, Z: 0.28, W: 0.46},
		Roughness:   0.06,
		Metallic:    0.14,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	switch preset {
	case "coastguard":
		hullMat.BaseColor = math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.94, W: 1.0} // Rescue white fiberglass/alloy
		hullMat.Roughness = 0.28
		hullMat.Metallic = 0.10
		deckMat.BaseColor = math3d.Vec4{X: 0.17, Y: 0.19, Z: 0.22, W: 1.0} // Heavy Hypalon charcoal collar & non-skid
		deckMat.Roughness = 0.78
		deckMat.Metallic = 0.04
		superMat.BaseColor = math3d.Vec4{X: 0.93, Y: 0.94, Z: 0.96, W: 1.0} // White all-weather pilothouse
		superMat.Roughness = 0.26
		superMat.Metallic = 0.08
		accentMat.BaseColor = math3d.Vec4{X: 0.92, Y: 0.28, Z: 0.06, W: 1.0} // International rescue orange
		accentMat.Roughness = 0.34
		accentMat.Metallic = 0.06
		metalMat.BaseColor = math3d.Vec4{X: 0.80, Y: 0.84, Z: 0.88, W: 1.0} // Marine stainless steel
		metalMat.Roughness = 0.18
		metalMat.Metallic = 0.92
		glassMat.BaseColor = math3d.Vec4{X: 0.14, Y: 0.26, Z: 0.34, W: 0.40}
	case "stealth":
		hullMat.BaseColor = math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.19, W: 1.0} // Matte radar-absorbent carbon slate
		hullMat.Roughness = 0.62
		hullMat.Metallic = 0.42
		deckMat.BaseColor = math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.13, W: 1.0} // Stealth obsidian deck
		deckMat.Roughness = 0.72
		deckMat.Metallic = 0.30
		superMat.BaseColor = math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.24, W: 1.0} // Faceted composite superstructure
		superMat.Roughness = 0.58
		superMat.Metallic = 0.44
		accentMat.BaseColor = math3d.Vec4{X: 0.16, Y: 0.34, Z: 0.42, W: 1.0} // Muted tactical slate-teal panel trim
		accentMat.Roughness = 0.40
		accentMat.Metallic = 0.55
		metalMat.BaseColor = math3d.Vec4{X: 0.28, Y: 0.31, Z: 0.36, W: 1.0} // Darkened titanium alloy
		metalMat.Roughness = 0.34
		metalMat.Metallic = 0.88
		glassMat.BaseColor = math3d.Vec4{X: 0.06, Y: 0.12, Z: 0.18, W: 0.56} // Smoked stealth glazing
	case "olive":
		hullMat.BaseColor = math3d.Vec4{X: 0.24, Y: 0.28, Z: 0.20, W: 1.0} // Riverine olive drab
		hullMat.Roughness = 0.64
		hullMat.Metallic = 0.20
		deckMat.BaseColor = math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.16, W: 1.0} // Mud-charcoal non-skid
		deckMat.Roughness = 0.86
		deckMat.Metallic = 0.08
		superMat.BaseColor = math3d.Vec4{X: 0.28, Y: 0.32, Z: 0.23, W: 1.0} // Olive cabin
		superMat.Roughness = 0.60
		superMat.Metallic = 0.18
		accentMat.BaseColor = math3d.Vec4{X: 0.54, Y: 0.47, Z: 0.32, W: 1.0} // Desert/riverine tan marking
		accentMat.Roughness = 0.58
		accentMat.Metallic = 0.06
		metalMat.BaseColor = math3d.Vec4{X: 0.26, Y: 0.27, Z: 0.25, W: 1.0} // Parkerized dark steel
		metalMat.Roughness = 0.44
		metalMat.Metallic = 0.78
	case "arctic":
		hullMat.BaseColor = math3d.Vec4{X: 0.82, Y: 0.86, Z: 0.90, W: 1.0} // Polar ice-gray hull
		hullMat.Roughness = 0.36
		hullMat.Metallic = 0.22
		deckMat.BaseColor = math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.29, W: 1.0} // Cold-weather dark non-skid
		deckMat.Roughness = 0.80
		deckMat.Metallic = 0.10
		superMat.BaseColor = math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.93, W: 1.0} // Ice-white cabin
		superMat.Roughness = 0.32
		superMat.Metallic = 0.16
		accentMat.BaseColor = math3d.Vec4{X: 0.88, Y: 0.30, Z: 0.08, W: 1.0} // Polar safety orange
		accentMat.Roughness = 0.38
		accentMat.Metallic = 0.08
	}

	searchBase := math3d.Vec4{X: 0.76, Y: 0.78, Z: 0.80, W: 1.0}
	searchEmissive := math3d.Vec3{}
	portBase := math3d.Vec4{X: 0.42, Y: 0.10, Z: 0.10, W: 1.0}
	portEmissive := math3d.Vec3{}
	stbdBase := math3d.Vec4{X: 0.10, Y: 0.38, Z: 0.16, W: 1.0}
	stbdEmissive := math3d.Vec3{}
	beaconBase := math3d.Vec4{X: 0.16, Y: 0.30, Z: 0.52, W: 1.0}
	beaconEmissive := math3d.Vec3{}
	if style == "gunboat" {
		beaconBase = math3d.Vec4{X: 0.58, Y: 0.42, Z: 0.12, W: 1.0}
	} else if style == "stealth" {
		beaconBase = math3d.Vec4{X: 0.12, Y: 0.42, Z: 0.52, W: 1.0}
	}

	if lit {
		searchBase = math3d.Vec4{X: 0.99, Y: 0.97, Z: 0.88, W: 1.0}
		searchEmissive = math3d.Vec3{X: 1.55, Y: 1.48, Z: 1.24}
		portBase = math3d.Vec4{X: 0.95, Y: 0.14, Z: 0.12, W: 1.0}
		portEmissive = math3d.Vec3{X: 1.45, Y: 0.16, Z: 0.10}
		stbdBase = math3d.Vec4{X: 0.12, Y: 0.92, Z: 0.28, W: 1.0}
		stbdEmissive = math3d.Vec3{X: 0.14, Y: 1.38, Z: 0.34}
		switch style {
		case "gunboat":
			beaconBase = math3d.Vec4{X: 1.0, Y: 0.70, Z: 0.16, W: 1.0}
			beaconEmissive = math3d.Vec3{X: 1.55, Y: 0.98, Z: 0.18}
		case "stealth":
			beaconBase = math3d.Vec4{X: 0.16, Y: 0.84, Z: 1.0, W: 1.0}
			beaconEmissive = math3d.Vec3{X: 0.20, Y: 1.25, Z: 1.65}
		default: // coastguard
			beaconBase = math3d.Vec4{X: 0.18, Y: 0.62, Z: 1.0, W: 1.0}
			beaconEmissive = math3d.Vec3{X: 0.24, Y: 0.88, Z: 1.70}
		}
	}

	return []mptrbMatDef{
		{sub: mats.hull, mat: hullMat},
		{sub: mats.deck, mat: deckMat},
		{sub: mats.superstructure, mat: superMat},
		{sub: mats.accent, mat: accentMat},
		{sub: mats.metal, mat: metalMat},
		{sub: mats.darkTrim, mat: darkTrimMat},
		{sub: mats.glass, mat: glassMat},
		{
			sub: mats.searchlight,
			mat: scenemodel.Material{
				Name:      "patrolboat_searchlight",
				BaseColor: searchBase,
				Emissive:  searchEmissive,
				Roughness: 0.14,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.navPort,
			mat: scenemodel.Material{
				Name:      "patrolboat_nav_port",
				BaseColor: portBase,
				Emissive:  portEmissive,
				Roughness: 0.18,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.navStarboard,
			mat: scenemodel.Material{
				Name:      "patrolboat_nav_starboard",
				BaseColor: stbdBase,
				Emissive:  stbdEmissive,
				Roughness: 0.18,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.beacon,
			mat: scenemodel.Material{
				Name:      "patrolboat_beacon",
				BaseColor: beaconBase,
				Emissive:  beaconEmissive,
				Roughness: 0.16,
				Metallic:  0.08,
			},
		},
	}
}

func mptrbWriteGLB(outPath string, opts mptrbOptions) (mptrbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mptrbReport{}, errors.New("gen mesh patrolboat: output path is required")
	}
	built, rep, err := mptrbBuild(opts)
	if err != nil {
		return mptrbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mptrbReport{}, fmt.Errorf("gen mesh patrolboat: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mptrbReport{}, fmt.Errorf("gen mesh patrolboat: mkdir: %w", err)
	}
	if err := mptrbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mptrbReport{}, fmt.Errorf("gen mesh patrolboat: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// =============================================================================
// Shared Lofted Deep-V Chine Hull & Marine Sub-Assemblies
// =============================================================================

type mptrbHullSpec struct {
	length        float64
	beam          float64
	freeboard     float64 // Hull height from keel to sheer amidships
	deadrise      float64 // Vertical rise from keel to chine (deep-V sharpness)
	bowSheerBoost float64 // Extra sheer height at bow tip
	sternTaper    float64 // Transom beam fraction relative to max beam
	deckCrown     float64 // Centerline deck camber
	tumblehome    float64 // Fraction inward at sheer relative to chine (0 = flared, >0 = stealth tumblehome)
	stations      int
}

type mptrbStation struct {
	t        float64
	z        float64
	halfBeam float64
	chineHB  float64
	keelY    float64
	chineY   float64
	sheerY   float64
	crownY   float64
	pts      [7][3]float64 // 0:port sheer, 1:port upper, 2:port chine, 3:keel, 4:stbd chine, 5:stbd upper, 6:stbd sheer
}

func mptrbComputeStations(spec mptrbHullSpec) []mptrbStation {
	n := spec.stations
	if n < 8 {
		n = 8
	}
	stations := make([]mptrbStation, n+1)
	halfL := spec.length * 0.5
	maxHB := spec.beam * 0.5

	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		z := -halfL + t*spec.length

		// Smooth naval patrol planform: sharp entry at bow, full midbody, slight stern taper.
		var beamFrac float64
		if t < 0.42 {
			u := t / 0.42
			beamFrac = math.Pow(math.Sin(u*math.Pi*0.5), 0.72)
		} else {
			u := (t - 0.42) / 0.58
			beamFrac = 1.0 - (1.0-spec.sternTaper)*u*u
		}
		if i == 0 {
			beamFrac = 0.015
		}
		hb := maxHB * beamFrac

		// Keel rises forward at the stem.
		keelRise := 0.0
		if t < 0.28 {
			u := (0.28 - t) / 0.28
			keelRise = spec.freeboard * 0.46 * u * u
		}
		keelY := keelRise

		// Chine rises gently toward the bow.
		chineY := keelY + spec.deadrise*(0.88+0.35*(1.0-t))
		if i == 0 {
			chineY = keelY + spec.deadrise*0.35
		}

		// Sheerline sweeps up toward the bow.
		bowCurve := math.Pow(1.0-t, 2.2)
		sheerY := spec.freeboard + spec.bowSheerBoost*bowCurve
		if sheerY < chineY+0.12 {
			sheerY = chineY + 0.12
		}

		var chineHB, upperHB, sheerHB float64
		if spec.tumblehome > 0 {
			// Faceted stealth hull: widest at chine/upper knuckle, angling inward to sheer.
			chineHB = hb * 0.96
			upperHB = hb * (1.00 - spec.tumblehome*0.35)
			sheerHB = hb * (1.00 - spec.tumblehome)
		} else {
			// Classic flared deep-V hull: narrower at chine, flared out at sheer.
			chineHB = hb * 0.84
			upperHB = hb * 0.95
			sheerHB = hb
		}
		upperY := chineY + (sheerY-chineY)*0.54
		crownY := sheerY + spec.deckCrown*beamFrac

		st := mptrbStation{
			t:        t,
			z:        z,
			halfBeam: sheerHB,
			chineHB:  chineHB,
			keelY:    keelY,
			chineY:   chineY,
			sheerY:   sheerY,
			crownY:   crownY,
		}
		st.pts[0] = [3]float64{-sheerHB, sheerY, z}
		st.pts[1] = [3]float64{-upperHB, upperY, z}
		st.pts[2] = [3]float64{-chineHB, chineY, z}
		st.pts[3] = [3]float64{0, keelY, z}
		st.pts[4] = [3]float64{chineHB, chineY, z}
		st.pts[5] = [3]float64{upperHB, upperY, z}
		st.pts[6] = [3]float64{sheerHB, sheerY, z}
		stations[i] = st
	}
	return stations
}

func mptrbSampleStation(stations []mptrbStation, t float64) mptrbStation {
	if t <= 0 {
		return stations[0]
	}
	if t >= 1 {
		return stations[len(stations)-1]
	}
	f := t * float64(len(stations)-1)
	idx := int(math.Floor(f))
	if idx >= len(stations)-1 {
		return stations[len(stations)-1]
	}
	frac := f - float64(idx)
	a, b := stations[idx], stations[idx+1]
	out := mptrbStation{
		t:        t,
		z:        a.z + (b.z-a.z)*frac,
		halfBeam: a.halfBeam + (b.halfBeam-a.halfBeam)*frac,
		chineHB:  a.chineHB + (b.chineHB-a.chineHB)*frac,
		keelY:    a.keelY + (b.keelY-a.keelY)*frac,
		chineY:   a.chineY + (b.chineY-a.chineY)*frac,
		sheerY:   a.sheerY + (b.sheerY-a.sheerY)*frac,
		crownY:   a.crownY + (b.crownY-a.crownY)*frac,
	}
	for k := 0; k < 7; k++ {
		out.pts[k] = [3]float64{
			a.pts[k][0] + (b.pts[k][0]-a.pts[k][0])*frac,
			a.pts[k][1] + (b.pts[k][1]-a.pts[k][1])*frac,
			a.pts[k][2] + (b.pts[k][2]-a.pts[k][2])*frac,
		}
	}
	return out
}

func mptrbBuildHullShell(mats *mptrbMaterials, stations []mptrbStation, addBulwark bool, bulwarkH float64) {
	// Outer hull plating lofted between consecutive stations.
	for i := 0; i < len(stations)-1; i++ {
		a, b := stations[i], stations[i+1]
		for k := 0; k < 6; k++ {
			p0, p1 := a.pts[k], a.pts[k+1]
			p2, p3 := b.pts[k+1], b.pts[k]
			// Outward normal: (p1-p0) x (p3-p0) points outward on port/bottom/starboard.
			n := mptrbFaceNormal(p0, p1, p3)
			mats.hull.addQuad(p0, p1, p2, p3, n)
		}
	}

	// Waterline accent boot stripe along the lower freeboard.
	for i := 1; i < len(stations)-1; i++ {
		a, b := stations[i], stations[i+1]
		for _, side := range []float64{-1, 1} {
			idxChine := 2
			idxUpper := 1
			if side > 0 {
				idxChine = 4
				idxUpper = 5
			}
			a0 := a.pts[idxChine]
			a1 := mptrbLerp3(a.pts[idxChine], a.pts[idxUpper], 0.32)
			b0 := b.pts[idxChine]
			b1 := mptrbLerp3(b.pts[idxChine], b.pts[idxUpper], 0.32)
			// Slight outward offset so boot stripe sits proud of hull plating.
			off := side * 0.012
			a0[0] += off
			a1[0] += off
			b0[0] += off
			b1[0] += off
			if side < 0 {
				n := mptrbFaceNormal(a1, a0, b1)
				mats.accent.addQuad(a1, a0, b0, b1, n)
			} else {
				n := mptrbFaceNormal(a0, a1, b0)
				mats.accent.addQuad(a0, a1, b1, b0, n)
			}
		}
	}

	// Deck surface with gentle camber.
	for i := 0; i < len(stations)-1; i++ {
		a, b := stations[i], stations[i+1]
		aCenter := [3]float64{0, a.crownY, a.z}
		bCenter := [3]float64{0, b.crownY, b.z}
		// Port half deck.
		nPort := mptrbFaceNormal(a.pts[0], bCenter, aCenter)
		mats.deck.addQuad(a.pts[0], b.pts[0], bCenter, aCenter, nPort)
		// Starboard half deck.
		nStbd := mptrbFaceNormal(aCenter, b.pts[6], a.pts[6])
		mats.deck.addQuad(aCenter, bCenter, b.pts[6], a.pts[6], nStbd)
	}

	// Transom bulkhead cap (facing +Z).
	last := stations[len(stations)-1]
	tCenter := [3]float64{0, last.crownY, last.z}
	tNorm := [3]float64{0, 0, 1}
	for k := 0; k < 6; k++ {
		mats.hull.addTriPts(tCenter, last.pts[k], last.pts[k+1], tNorm)
	}

	// Bow stem cap (facing -Z).
	first := stations[0]
	bCenter := [3]float64{0, first.crownY, first.z}
	bNorm := [3]float64{0, 0, -1}
	for k := 0; k < 6; k++ {
		mats.hull.addTriPts(bCenter, first.pts[k+1], first.pts[k], bNorm)
	}

	// Keel skeg fin along aft half for directional stability and grounding.
	stMid := mptrbSampleStation(stations, 0.45)
	stAft := mptrbSampleStation(stations, 0.94)
	skegLen := stAft.z - stMid.z
	mats.hull.addTaperedBox(0, stMid.keelY-0.06, (stMid.z+stAft.z)*0.5, 0.08, 0.14, 0.18, skegLen*0.92, skegLen)

	// Optional armored side bulwark coaming around deck perimeter.
	if addBulwark && bulwarkH > 0 {
		thick := 0.08
		for i := 1; i < len(stations)-1; i++ {
			a, b := stations[i], stations[i+1]
			for _, side := range []float64{-1, 1} {
				ax := side * (a.halfBeam - thick*0.5)
				bx := side * (b.halfBeam - thick*0.5)
				ay := a.sheerY + bulwarkH*0.5
				by := b.sheerY + bulwarkH*0.5
				p0 := [3]float64{ax, ay, a.z}
				p1 := [3]float64{bx, by, b.z}
				mats.hull.addBeam(p0, p1, thick, bulwarkH)
			}
		}
	}
}

// mptrbAddInflatableCollar builds a full-perimeter Hypalon RIB pontoon collar around the hull sheer.
func mptrbAddInflatableCollar(mats *mptrbMaterials, stations []mptrbStation, tubeR float64) {
	segs := 12
	for _, side := range []float64{-1, 1} {
		// Loft tube along hull stations from near bow to past transom.
		rings := make([][][3]float64, 0, len(stations))
		for i := 0; i < len(stations); i++ {
			st := stations[i]
			// Taper radius near bow tip and stern cone.
			rScale := 1.0
			if st.t < 0.14 {
				rScale = 0.58 + 0.42*(st.t/0.14)
			} else if st.t > 0.92 {
				rScale = 1.0 - 0.35*((st.t-0.92)/0.08)
			}
			r := tubeR * rScale
			cx := side * (st.halfBeam + r*0.52)
			cy := st.sheerY - r*0.10
			cz := st.z

			ring := make([][3]float64, segs+1)
			for s := 0; s <= segs; s++ {
				ang := 2.0 * math.Pi * float64(s) / float64(segs)
				px := cx + math.Cos(ang)*r
				py := cy + math.Sin(ang)*r
				ring[s] = [3]float64{px, py, cz}
			}
			rings = append(rings, ring)
		}

		for i := 0; i < len(rings)-1; i++ {
			for s := 0; s < segs; s++ {
				p0 := rings[i][s]
				p1 := rings[i][s+1]
				p2 := rings[i+1][s+1]
				p3 := rings[i+1][s]
				n := mptrbFaceNormal(p0, p1, p2)
				mats.deck.addQuad(p0, p1, p2, p3, n)
			}
		}

		// Stern rounded end-cone cap.
		lastSt := stations[len(stations)-1]
		rEnd := tubeR * 0.65
		cx := side * (lastSt.halfBeam + rEnd*0.52)
		cy := lastSt.sheerY - rEnd*0.10
		mats.darkTrim.addSphere(cx, cy, lastSt.z+0.08, rEnd*0.95, 10)

		// Chamber seam wear-bands & rescue accent stripes along the collar.
		for _, frac := range []float64{0.22, 0.44, 0.66, 0.85} {
			st := mptrbSampleStation(stations, frac)
			cxB := side * (st.halfBeam + tubeR*0.52)
			cyB := st.sheerY - tubeR*0.10
			sub := mats.darkTrim
			if frac == 0.22 || frac == 0.44 {
				sub = mats.accent
			}
			sub.addCylinderZ(cxB, cyB, st.z-0.06, tubeR*1.04, 0.12, 12)
		}
	}

	// Bow nose wrap-around collar bumper connecting port and starboard tubes.
	bowSt := stations[0]
	mats.darkTrim.addSphere(0, bowSt.sheerY-tubeR*0.08, bowSt.z-tubeR*0.18, tubeR*0.72, 12)
}

// mptrbAddDeckRails installs perimeter tubular deck safety rails and bow pulpit.
func mptrbAddDeckRails(mats *mptrbMaterials, stations []mptrbStation, startT, endT, railH, r float64, doubleTier bool) {
	steps := 7
	for _, side := range []float64{-1, 1} {
		var prevTop, prevMid [3]float64
		for i := 0; i <= steps; i++ {
			t := startT + (endT-startT)*float64(i)/float64(steps)
			st := mptrbSampleStation(stations, t)
			x := side * (st.halfBeam - 0.10)
			baseY := st.sheerY + 0.04
			topPt := [3]float64{x, baseY + railH, st.z}
			midPt := [3]float64{x, baseY + railH*0.52, st.z}

			// Vertical stanchion post.
			mats.metal.addStrut([3]float64{x, baseY, st.z}, topPt, r*0.85, 6)

			if i > 0 {
				mats.metal.addStrut(prevTop, topPt, r, 6)
				if doubleTier {
					mats.metal.addStrut(prevMid, midPt, r*0.78, 6)
				}
			}
			prevTop = topPt
			prevMid = midPt
		}
	}

	// Connect bow pulpit across the stem if startT is near the bow.
	if startT < 0.22 {
		stBow := mptrbSampleStation(stations, startT)
		stTip := mptrbSampleStation(stations, startT*0.45)
		pL := [3]float64{-(stBow.halfBeam - 0.10), stBow.sheerY + 0.04 + railH, stBow.z}
		pR := [3]float64{stBow.halfBeam - 0.10, stBow.sheerY + 0.04 + railH, stBow.z}
		pTip := [3]float64{0, stTip.sheerY + 0.06 + railH*1.08, stTip.z}
		mats.metal.addStrut(pL, pTip, r, 6)
		mats.metal.addStrut(pR, pTip, r, 6)
		mats.metal.addStrut([3]float64{0, stTip.sheerY + 0.02, stTip.z}, pTip, r*0.85, 6)
	}
}

// mptrbAddPilothouse builds an enclosed glazed pilothouse cabin with reverse-raked or forward-raked windshield,
// side windows, roof brow, aft door, and interior helm console.
func mptrbAddPilothouse(mats *mptrbMaterials, centerZ, baseY, cabW, cabL, cabH float64, reverseRake, stealthFacet bool) (roofY float64) {
	roofY = baseY + cabH
	frontZ := centerZ - cabL*0.5
	rearZ := centerZ + cabL*0.5

	// Lower solid armored cabin trunk (waist height).
	waistH := cabH * 0.44
	topW := cabW * 0.90
	if stealthFacet {
		topW = cabW * 0.78
	}
	mats.superstructure.addTaperedBox(0, baseY+waistH*0.5, centerZ, cabW, topW*1.04, waistH, cabL, cabL*0.98)

	// Upper window mullion corner pillars & glazed cabin band.
	winH := cabH * 0.44
	winBaseY := baseY + waistH
	winTopY := winBaseY + winH
	rakeShift := 0.16
	if reverseRake {
		rakeShift = -0.20 // Forward-leaning glare-reducing naval patrol windshield
	}
	frontTopZ := frontZ + rakeShift
	rearTopZ := rearZ - 0.08
	if stealthFacet {
		rearTopZ = rearZ - 0.22
	}

	botHW := topW * 0.50
	topHW := topW * 0.44
	if stealthFacet {
		topHW = topW * 0.36
	}

	// Four corner armored mullions.
	pillarR := 0.055
	mats.superstructure.addStrut([3]float64{-botHW, winBaseY, frontZ}, [3]float64{-topHW, winTopY, frontTopZ}, pillarR, 6)
	mats.superstructure.addStrut([3]float64{botHW, winBaseY, frontZ}, [3]float64{topHW, winTopY, frontTopZ}, pillarR, 6)
	mats.superstructure.addStrut([3]float64{-botHW, winBaseY, rearZ}, [3]float64{-topHW, winTopY, rearTopZ}, pillarR, 6)
	mats.superstructure.addStrut([3]float64{botHW, winBaseY, rearZ}, [3]float64{topHW, winTopY, rearTopZ}, pillarR, 6)
	// Center windshield mullion.
	mats.superstructure.addStrut([3]float64{0, winBaseY, frontZ}, [3]float64{0, winTopY, frontTopZ}, pillarR*0.8, 6)
	// Side mid mullions.
	midZ := centerZ + 0.06
	mats.superstructure.addStrut([3]float64{-botHW, winBaseY, midZ}, [3]float64{-topHW, winTopY, midZ}, pillarR*0.75, 6)
	mats.superstructure.addStrut([3]float64{botHW, winBaseY, midZ}, [3]float64{topHW, winTopY, midZ}, pillarR*0.75, 6)

	// Glazed front windshield pane.
	fBL := [3]float64{-botHW * 0.96, winBaseY + 0.02, frontZ + 0.01}
	fBR := [3]float64{botHW * 0.96, winBaseY + 0.02, frontZ + 0.01}
	fTR := [3]float64{topHW * 0.96, winTopY - 0.02, frontTopZ + 0.01}
	fTL := [3]float64{-topHW * 0.96, winTopY - 0.02, frontTopZ + 0.01}
	mats.glass.addQuad(fBR, fBL, fTL, fTR, mptrbFaceNormal(fBR, fBL, fTL))

	// Glazed port & starboard side windows.
	sPortBL := [3]float64{-botHW + 0.01, winBaseY + 0.02, rearZ - 0.04}
	sPortBR := [3]float64{-botHW + 0.01, winBaseY + 0.02, frontZ + 0.04}
	sPortTR := [3]float64{-topHW + 0.01, winTopY - 0.02, frontTopZ + 0.04}
	sPortTL := [3]float64{-topHW + 0.01, winTopY - 0.02, rearTopZ - 0.04}
	mats.glass.addQuad(sPortBR, sPortBL, sPortTL, sPortTR, mptrbFaceNormal(sPortBR, sPortBL, sPortTL))

	sStbdBL := [3]float64{botHW - 0.01, winBaseY + 0.02, frontZ + 0.04}
	sStbdBR := [3]float64{botHW - 0.01, winBaseY + 0.02, rearZ - 0.04}
	sStbdTR := [3]float64{topHW - 0.01, winTopY - 0.02, rearTopZ - 0.04}
	sStbdTL := [3]float64{topHW - 0.01, winTopY - 0.02, frontTopZ + 0.04}
	mats.glass.addQuad(sStbdBR, sStbdBL, sStbdTL, sStbdTR, mptrbFaceNormal(sStbdBR, sStbdBL, sStbdTL))

	// Solid aft bulkhead with recessed watertight door & small porthole.
	mats.superstructure.addTaperedBox(0, winBaseY+winH*0.5, rearZ-0.06, topW*0.92, topHW*2.0, winH, 0.10, 0.10)
	mats.darkTrim.addBox(0, baseY+cabH*0.44, rearZ+0.01, cabW*0.34, cabH*0.72, 0.05)
	mats.glass.addBox(0, winBaseY+winH*0.55, rearZ+0.04, cabW*0.20, winH*0.38, 0.02)

	// Roof cap & overhanging sun/glare visor brow.
	roofH := cabH * 0.12
	roofCenterZ := (frontTopZ + rearTopZ) * 0.5
	roofL := math.Abs(rearTopZ-frontTopZ) + 0.28
	mats.superstructure.addTaperedBox(0, winTopY+roofH*0.5, roofCenterZ-0.06, topHW*2.18, topHW*2.04, roofH, roofL, roofL*0.96)
	roofY = winTopY + roofH

	// Roof side grab handrails.
	for _, side := range []float64{-1, 1} {
		rx := side * (topHW * 0.92)
		mats.metal.addStrut([3]float64{rx, roofY + 0.08, frontTopZ + 0.18}, [3]float64{rx, roofY + 0.08, rearTopZ - 0.12}, 0.018, 6)
		mats.metal.addStrut([3]float64{rx, roofY, frontTopZ + 0.18}, [3]float64{rx, roofY + 0.08, frontTopZ + 0.18}, 0.016, 6)
		mats.metal.addStrut([3]float64{rx, roofY, rearTopZ - 0.12}, [3]float64{rx, roofY + 0.08, rearTopZ - 0.12}, 0.016, 6)
	}

	// Interior helm console + illuminated MFD radar screen visible through windshield.
	mats.darkTrim.addBox(0, baseY+waistH*0.85, frontZ+0.34, cabW*0.64, 0.28, 0.34)
	mats.navStarboard.addBox(0, baseY+waistH*1.04, frontZ+0.30, cabW*0.36, 0.14, 0.04)

	// Wing-mounted port (red) & starboard (green) navigation light housings.
	navY := winTopY - 0.08
	navZ := frontTopZ + 0.36
	mats.darkTrim.addBox(-(topHW + 0.08), navY, navZ, 0.12, 0.10, 0.16)
	mats.navPort.addBox(-(topHW + 0.12), navY, navZ-0.05, 0.07, 0.06, 0.08)

	mats.darkTrim.addBox(topHW+0.08, navY, navZ, 0.12, 0.10, 0.16)
	mats.navStarboard.addBox(topHW+0.12, navY, navZ-0.05, 0.07, 0.06, 0.08)

	return roofY
}

// mptrbAddSearchlight mounts a directional marine searchlight on a gimbal yoke.
func mptrbAddSearchlight(mats *mptrbMaterials, cx, baseY, cz, scale float64) {
	// Pedestal & U-yoke.
	mats.metal.addCylinderY(cx, baseY, cz, 0.045*scale, 0.12*scale, 8)
	mats.metal.addBox(cx, baseY+0.13*scale, cz, 0.22*scale, 0.03*scale, 0.06*scale)
	// Lamp drum housing.
	mats.darkTrim.addCylinderZ(cx, baseY+0.20*scale, cz-0.12*scale, 0.10*scale, 0.24*scale, 12)
	// Glowing forward lens.
	mats.searchlight.addCylinderZ(cx, baseY+0.20*scale, cz-0.135*scale, 0.086*scale, 0.025*scale, 12)
}

// mptrbAddTwinOutboards mounts twin heavy-duty outboard motors on the transom.
func mptrbAddTwinOutboards(mats *mptrbMaterials, transomZ, sheerY, transomW, scale float64) {
	offsets := []float64{-transomW * 0.22, transomW * 0.22}
	for _, ox := range offsets {
		// Transom mounting clamp bracket.
		mats.metal.addBox(ox, sheerY-0.12*scale, transomZ+0.08*scale, 0.20*scale, 0.26*scale, 0.16*scale)

		// Sculpted powerhead cowling.
		cowlY := sheerY + 0.20*scale
		cowlZ := transomZ + 0.34*scale
		mats.darkTrim.addTaperedBox(ox, cowlY, cowlZ, 0.34*scale, 0.26*scale, 0.56*scale, 0.58*scale, 0.46*scale)
		// Rescue/accent stripe band around cowling.
		mats.accent.addBox(ox, cowlY+0.06*scale, cowlZ, 0.33*scale, 0.07*scale, 0.54*scale)

		// Midsection leg shaft.
		legTopY := cowlY - 0.28*scale
		legH := 0.62 * scale
		mats.darkTrim.addTaperedBox(ox, legTopY-legH*0.5, cowlZ-0.04*scale, 0.14*scale, 0.22*scale, legH, 0.26*scale, 0.34*scale)

		// Anti-ventilation cavitation plate.
		cavY := legTopY - legH + 0.08*scale
		mats.darkTrim.addBox(ox, cavY, cowlZ+0.02*scale, 0.30*scale, 0.03*scale, 0.36*scale)

		// Lower torpedo gearcase & skeg.
		gearY := cavY - 0.14*scale
		mats.darkTrim.addCylinderZ(ox, gearY, cowlZ-0.22*scale, 0.075*scale, 0.44*scale, 10)
		mats.darkTrim.addTaperedBox(ox, gearY-0.15*scale, cowlZ-0.02*scale, 0.025*scale, 0.05*scale, 0.20*scale, 0.16*scale, 0.26*scale)

		// 3-blade stainless propeller.
		propZ := cowlZ + 0.25*scale
		mats.metal.addCylinderZ(ox, gearY, propZ-0.05*scale, 0.045*scale, 0.10*scale, 8)
		for b := 0; b < 3; b++ {
			ang := float64(b) * (2.0 * math.Pi / 3.0)
			bx := ox + math.Cos(ang)*0.11*scale
			by := gearY + math.Sin(ang)*0.11*scale
			mats.metal.addStrut([3]float64{ox, gearY, propZ}, [3]float64{bx, by, propZ + 0.02*scale}, 0.032*scale, 6)
		}
	}
	// Hydraulic tie-bar linking twin outboards.
	mats.metal.addStrut([3]float64{offsets[0], sheerY - 0.04*scale, transomZ + 0.16*scale},
		[3]float64{offsets[1], sheerY - 0.04*scale, transomZ + 0.16*scale}, 0.024*scale, 8)
}

// mptrbAddTwinWaterjets mounts twin marine waterjet propulsion nozzles with steering deflectors and trim tabs.
func mptrbAddTwinWaterjets(mats *mptrbMaterials, transomZ, chineY, transomW, scale float64, stealthShroud bool) {
	offsets := []float64{-transomW * 0.23, transomW * 0.23}
	for _, ox := range offsets {
		nozY := chineY + 0.12*scale
		// Outer nozzle housing.
		mats.darkTrim.addCylinderZ(ox, nozY, transomZ-0.04*scale, 0.17*scale, 0.44*scale, 12)
		// Inner metallic impeller duct ring.
		mats.metal.addCylinderZ(ox, nozY, transomZ+0.34*scale, 0.13*scale, 0.14*scale, 12)
		// Reversing bucket & steering deflector hood.
		mats.metal.addBox(ox, nozY+0.14*scale, transomZ+0.42*scale, 0.28*scale, 0.08*scale, 0.24*scale)
		if stealthShroud {
			// Angular radar-absorbing hood over the waterjet.
			mats.hull.addTaperedBox(ox, nozY+0.16*scale, transomZ+0.26*scale, 0.50*scale, 0.36*scale, 0.28*scale, 0.56*scale, 0.42*scale)
		}
	}
	// Twin stern trim tabs.
	for _, side := range []float64{-1, 1} {
		tx := side * transomW * 0.38
		mats.metal.addBox(tx, chineY-0.02*scale, transomZ+0.18*scale, 0.36*scale, 0.03*scale, 0.32*scale)
		mats.metal.addStrut([3]float64{tx, chineY + 0.24*scale, transomZ}, [3]float64{tx, chineY, transomZ + 0.22*scale}, 0.022*scale, 6)
	}
}

// mptrbAddDeckCleats places pairs of horned mooring cleats along the gunwales.
func mptrbAddDeckCleats(mats *mptrbMaterials, stations []mptrbStation, fracs []float64) {
	for _, f := range fracs {
		st := mptrbSampleStation(stations, f)
		for _, side := range []float64{-1, 1} {
			cx := side * (st.halfBeam - 0.14)
			cy := st.sheerY + 0.03
			mats.metal.addBox(cx, cy, st.z, 0.08, 0.04, 0.18)
			mats.metal.addBox(cx, cy+0.05, st.z, 0.06, 0.04, 0.30)
		}
	}
}

// =============================================================================
// Style 1: Armored Naval Gunboat / Riverine Patrol Craft
// =============================================================================

func mptrbBuildGunboat(opts mptrbOptions, rng *mptrbRNG, mats *mptrbMaterials) {
	freeboard := opts.Height * 0.31
	spec := mptrbHullSpec{
		length:        opts.Length,
		beam:          opts.Beam,
		freeboard:     freeboard,
		deadrise:      freeboard * 0.34,
		bowSheerBoost: freeboard * 0.24,
		sternTaper:    0.84,
		deckCrown:     0.08,
		tumblehome:    0,
		stations:      16,
	}
	stations := mptrbComputeStations(spec)
	mptrbBuildHullShell(mats, stations, true, 0.22)

	// Heavy rubber riverine bow push-knees (twin vertical fenders at the stem).
	bowSt := mptrbSampleStation(stations, 0.04)
	for _, side := range []float64{-1, 1} {
		mats.darkTrim.addBox(side*0.18, bowSt.sheerY-0.18, bowSt.z-0.10, 0.14, freeboard*0.72, 0.22)
	}

	// Side rubber D-fender strake along gunwales.
	for i := 1; i < len(stations)-1; i++ {
		a, b := stations[i], stations[i+1]
		for _, side := range []float64{-1, 1} {
			p0 := [3]float64{side * (a.halfBeam + 0.04), a.sheerY - 0.04, a.z}
			p1 := [3]float64{side * (b.halfBeam + 0.04), b.sheerY - 0.04, b.z}
			mats.darkTrim.addStrut(p0, p1, 0.065, 8)
		}
	}

	// Bow pintle-mounted gun turret on raised armored circular gun tub.
	turretSt := mptrbSampleStation(stations, 0.20)
	tubY := turretSt.crownY
	tubR := math.Min(turretSt.halfBeam*0.56, 0.62)
	mats.hull.addCylinderY(0, tubY, turretSt.z, tubR, 0.34, 16)
	mats.metal.addCylinderY(0, tubY+0.34, turretSt.z, 0.10, 0.52, 10)
	// Curved/angled armored gun shield.
	gunY := tubY + 0.88
	mats.hull.addTaperedBox(0, gunY+0.04, turretSt.z-0.22, 0.78, 0.66, 0.56, 0.07, 0.07)
	// Twin-barrel heavy machine gun receiver, barrels, cooling jackets, and ammo box.
	mats.darkTrim.addBox(0, gunY, turretSt.z+0.02, 0.28, 0.18, 0.58)
	mats.darkTrim.addBox(0.24, gunY-0.02, turretSt.z+0.04, 0.18, 0.22, 0.28) // Ammo box
	for _, bx := range []float64{-0.075, 0.075} {
		mats.metal.addCylinderZ(bx, gunY+0.02, turretSt.z-1.15, 0.024, 0.96, 8)
		mats.darkTrim.addCylinderZ(bx, gunY+0.02, turretSt.z-0.68, 0.038, 0.42, 8)
	}
	// Pintle traverse yaw variation from seed (subtle aiming detail on sight/optics).
	sightOff := (rng.float64() - 0.5) * 0.06
	mats.darkTrim.addBox(sightOff, gunY+0.14, turretSt.z-0.06, 0.10, 0.10, 0.22)

	// Glazed armored pilothouse cabin with reverse-raked windshield.
	cabSt := mptrbSampleStation(stations, 0.50)
	cabW := opts.Beam * 0.66
	cabL := opts.Length * 0.31
	cabH := opts.Height * 0.37
	roofY := mptrbAddPilothouse(mats, cabSt.z, cabSt.crownY-0.02, cabW, cabL, cabH, true, false)

	// Roof-mounted tactical searchlight forward of mast.
	mptrbAddSearchlight(mats, 0, roofY, cabSt.z-cabL*0.36, 1.05)

	// A-frame lattice radar mast with open-array T-bar marine radar scanner & comms whips.
	mastZ := cabSt.z + cabL*0.08
	mastH := math.Max(0.85, opts.Height-roofY-0.18)
	mastBaseW := cabW * 0.48
	mats.superstructure.addStrut([3]float64{-mastBaseW * 0.5, roofY, mastZ + 0.14}, [3]float64{-0.16, roofY + mastH, mastZ - 0.10}, 0.045, 8)
	mats.superstructure.addStrut([3]float64{mastBaseW * 0.5, roofY, mastZ + 0.14}, [3]float64{0.16, roofY + mastH, mastZ - 0.10}, 0.045, 8)
	// Crossbar & radar platform.
	mats.superstructure.addBox(0, roofY+mastH*0.58, mastZ, mastBaseW*0.78, 0.06, 0.20)
	mats.superstructure.addBox(0, roofY+mastH, mastZ-0.10, 0.46, 0.07, 0.36)
	// Open-array rotating radar scanner bar.
	radarYaw := (rng.float64() - 0.5) * 0.55
	mats.darkTrim.addCylinderY(0, roofY+mastH+0.03, mastZ-0.10, 0.10, 0.14, 10)
	rx := math.Cos(radarYaw) * 0.58
	rz := math.Sin(radarYaw) * 0.58
	mats.superstructure.addBeam([3]float64{-rx, roofY + mastH + 0.20, mastZ - 0.10 - rz},
		[3]float64{rx, roofY + mastH + 0.20, mastZ - 0.10 + rz}, 0.08, 0.11)
	// Masthead amber patrol strobe beacon.
	mats.metal.addCylinderY(0, roofY+mastH+0.03, mastZ-0.24, 0.025, 0.30, 6)
	mats.beacon.addCylinderY(0, roofY+mastH+0.33, mastZ-0.24, 0.055, 0.11, 10)
	// Twin comms whip antennas & GPS dome.
	for _, side := range []float64{-1, 1} {
		whipH := 0.85 + rng.float64()*0.30
		mats.metal.addStrut([3]float64{side * mastBaseW * 0.36, roofY + mastH*0.58, mastZ},
			[3]float64{side * (mastBaseW*0.36 + 0.12), roofY + mastH*0.58 + whipH, mastZ + 0.24}, 0.014, 6)
	}
	mats.superstructure.addSphere(mastBaseW*0.22, roofY+mastH*0.64, mastZ-0.06, 0.09, 8)

	// Aft engine deck hatch, stern pintle post, and seed-varied supply crates.
	aftSt := mptrbSampleStation(stations, 0.80)
	mats.hull.addTaperedBox(0, aftSt.crownY+0.16, aftSt.z, opts.Beam*0.48, opts.Beam*0.44, 0.32, opts.Length*0.18, opts.Length*0.16)
	mats.darkTrim.addBox(0, aftSt.crownY+0.33, aftSt.z, opts.Beam*0.34, 0.04, opts.Length*0.12)
	// Stern auxiliary pintle post.
	sternSt := mptrbSampleStation(stations, 0.92)
	mats.metal.addCylinderY(0, sternSt.crownY, sternSt.z, 0.06, 0.82, 8)
	// Seed-varied stowage ammo/equipment crate on aft deck.
	crateSide := 1.0
	if rng.float64() < 0.5 {
		crateSide = -1.0
	}
	mats.darkTrim.addBox(crateSide*(opts.Beam*0.32), aftSt.crownY+0.18, aftSt.z+0.25, 0.42, 0.34, 0.62)

	// Perimeter safety rails, cleats, and twin waterjet nozzles.
	mptrbAddDeckRails(mats, stations, 0.08, 0.90, 0.62, 0.022, true)
	mptrbAddDeckCleats(mats, stations, []float64{0.14, 0.52, 0.90})
	transom := stations[len(stations)-1]
	mptrbAddTwinWaterjets(mats, transom.z, transom.chineY, transom.halfBeam*2.0, 1.0, false)
}

// =============================================================================
// Style 2: High-Speed Coast Guard Interceptor RIB
// =============================================================================

func mptrbBuildCoastGuard(opts mptrbOptions, rng *mptrbRNG, mats *mptrbMaterials) {
	freeboard := opts.Height * 0.27
	tubeR := math.Min(opts.Beam*0.125, 0.42)
	// Reserve collar width so overall beam stays true to opts.Beam.
	hullBeam := math.Max(1.2, opts.Beam-tubeR*2.05)

	spec := mptrbHullSpec{
		length:        opts.Length,
		beam:          hullBeam,
		freeboard:     freeboard,
		deadrise:      freeboard * 0.40,
		bowSheerBoost: freeboard * 0.26,
		sternTaper:    0.88,
		deckCrown:     0.05,
		tumblehome:    0,
		stations:      16,
	}
	stations := mptrbComputeStations(spec)
	mptrbBuildHullShell(mats, stations, false, 0)
	mptrbAddInflatableCollar(mats, stations, tubeR)

	// Bow cruciform stainless steel tow bitt / Samson post & anchor roller.
	bowSt := mptrbSampleStation(stations, 0.16)
	mats.metal.addBox(0, bowSt.crownY+0.03, bowSt.z, 0.36, 0.06, 0.36)
	mats.metal.addCylinderY(0, bowSt.crownY+0.06, bowSt.z, 0.065, 0.46, 10)
	mats.metal.addStrut([3]float64{-0.26, bowSt.crownY + 0.38, bowSt.z}, [3]float64{0.26, bowSt.crownY + 0.38, bowSt.z}, 0.042, 8)
	// Anchor fairlead roller at extreme bow.
	tipSt := mptrbSampleStation(stations, 0.06)
	mats.metal.addBox(0, tipSt.crownY+0.06, tipSt.z, 0.18, 0.12, 0.38)
	mats.darkTrim.addCylinderZ(0, tipSt.crownY+0.08, tipSt.z-0.22, 0.055, 0.14, 8)

	// All-weather enclosed interceptor pilothouse cabin (forward-raked aerodynamic windshield).
	cabSt := mptrbSampleStation(stations, 0.48)
	cabW := hullBeam * 0.78
	cabL := opts.Length * 0.34
	cabH := opts.Height * 0.41
	roofY := mptrbAddPilothouse(mats, cabSt.z, cabSt.crownY-0.02, cabW, cabL, cabH, false, false)

	// Diagonal international-orange Coast Guard rescue stripes on cabin sides.
	for _, side := range []float64{-1, 1} {
		sx := side * (cabW*0.49 + 0.015)
		mats.accent.addBeam([3]float64{sx, cabSt.crownY + 0.10, cabSt.z - cabL*0.26},
			[3]float64{sx, cabSt.crownY + cabH*0.44, cabSt.z - cabL*0.04}, 0.03, 0.24)
		mats.accent.addBeam([3]float64{sx, cabSt.crownY + 0.10, cabSt.z + cabL*0.04},
			[3]float64{sx, cabSt.crownY + cabH*0.44, cabSt.z + cabL*0.20}, 0.03, 0.11)
	}

	// Side-mounted orange rescue lifebuoy rings on pilothouse aft flanks.
	for _, side := range []float64{-1, 1} {
		rx := side * (cabW*0.47 + 0.06)
		ry := cabSt.crownY + cabH*0.42
		rz := cabSt.z + cabL*0.30
		mats.accent.addTorusX(rx, ry, rz, 0.22, 0.055, 14, 8)
	}

	// Dual roof searchlights + patrol lightbar beacon on roof brow.
	for _, side := range []float64{-1, 1} {
		mptrbAddSearchlight(mats, side*cabW*0.28, roofY, cabSt.z-cabL*0.34, 0.90)
	}
	// Patrol blue strobe lightbar.
	barZ := cabSt.z - cabL*0.18
	mats.darkTrim.addBox(0, roofY+0.07, barZ, cabW*0.52, 0.06, 0.18)
	mats.beacon.addBox(-cabW*0.15, roofY+0.13, barZ, cabW*0.18, 0.08, 0.15)
	mats.beacon.addBox(cabW*0.15, roofY+0.13, barZ, cabW*0.18, 0.08, 0.15)
	mats.searchlight.addBox(0, roofY+0.13, barZ, cabW*0.10, 0.08, 0.15)

	// Swept-back aluminum radar arch mast with enclosed white radome scanner & VHF whips.
	archZ := cabSt.z + cabL*0.36
	archH := math.Max(0.70, opts.Height-roofY-0.22)
	archW := cabW * 0.84
	mats.superstructure.addStrut([3]float64{-archW * 0.5, roofY - 0.04, archZ}, [3]float64{-archW * 0.38, roofY + archH, archZ + 0.26}, 0.055, 8)
	mats.superstructure.addStrut([3]float64{archW * 0.5, roofY - 0.04, archZ}, [3]float64{archW * 0.38, roofY + archH, archZ + 0.26}, 0.055, 8)
	mats.superstructure.addStrut([3]float64{-archW * 0.38, roofY + archH, archZ + 0.26}, [3]float64{archW * 0.38, roofY + archH, archZ + 0.26}, 0.055, 8)
	// Enclosed marine radome scanner.
	mats.superstructure.addCylinderY(0, roofY+archH+0.04, archZ+0.24, 0.28, 0.22, 16)
	mats.darkTrim.addCylinderY(0, roofY+archH+0.02, archZ+0.24, 0.29, 0.04, 16)
	// Twin VHF antennas.
	for _, side := range []float64{-1, 1} {
		antH := 0.72 + rng.float64()*0.25
		mats.metal.addStrut([3]float64{side * archW * 0.36, roofY + archH, archZ + 0.26},
			[3]float64{side * (archW*0.36 + 0.06), roofY + archH + antH, archZ + 0.42}, 0.013, 6)
	}

	// Aft stern towing frame & transom motor crash-guard bar.
	aftSt := mptrbSampleStation(stations, 0.84)
	towW := hullBeam * 0.58
	mats.metal.addStrut([3]float64{-towW * 0.5, aftSt.crownY, aftSt.z}, [3]float64{-towW * 0.36, aftSt.crownY + 0.78, aftSt.z + 0.16}, 0.036, 8)
	mats.metal.addStrut([3]float64{towW * 0.5, aftSt.crownY, aftSt.z}, [3]float64{towW * 0.36, aftSt.crownY + 0.78, aftSt.z + 0.16}, 0.036, 8)
	mats.metal.addStrut([3]float64{-towW * 0.36, aftSt.crownY + 0.78, aftSt.z + 0.16}, [3]float64{towW * 0.36, aftSt.crownY + 0.78, aftSt.z + 0.16}, 0.036, 8)
	// Stern tow bollard post.
	mats.metal.addCylinderY(0, aftSt.crownY, aftSt.z+0.04, 0.055, 0.76, 8)

	// Perimeter safety rails & cleats.
	mptrbAddDeckRails(mats, stations, 0.09, 0.88, 0.54, 0.020, false)
	mptrbAddDeckCleats(mats, stations, []float64{0.18, 0.86})

	// Twin heavy-duty outboard motors on transom.
	transom := stations[len(stations)-1]
	mptrbAddTwinOutboards(mats, transom.z, transom.sheerY-0.06, transom.halfBeam*2.0, 1.05)
}

// =============================================================================
// Style 3: Sci-Fi Stealth Hydrofoil Patrol Cutter
// =============================================================================

func mptrbBuildStealth(opts mptrbOptions, rng *mptrbRNG, mats *mptrbMaterials) {
	freeboard := opts.Height * 0.30
	spec := mptrbHullSpec{
		length:        opts.Length,
		beam:          opts.Beam,
		freeboard:     freeboard,
		deadrise:      freeboard * 0.36,
		bowSheerBoost: freeboard * 0.14,
		sternTaper:    0.82,
		deckCrown:     0.10,
		tumblehome:    0.18, // Signature inward-sloping radar-deflecting tumblehome sides
		stations:      12,   // Crisp angular stealth faceting
	}
	stations := mptrbComputeStations(spec)
	mptrbBuildHullShell(mats, stations, false, 0)

	// Submerged hydrofoil wing assemblies (forward main foil + aft stabilizer foil).
	foilDepth := opts.Height * 0.24
	fwdSt := mptrbSampleStation(stations, 0.32)
	aftFoilSt := mptrbSampleStation(stations, 0.82)

	// Forward main hydrofoil wing & swept V-struts.
	fwdSpan := opts.Beam * 1.18
	fwdFoilY := fwdSt.keelY - foilDepth
	mats.metal.addTaperedBox(0, fwdFoilY, fwdSt.z, fwdSpan, fwdSpan*0.92, 0.09, 0.52, 0.44)
	for _, side := range []float64{-1, 1} {
		// Angled hydrofoil struts from hull chine to submerged wing.
		mats.metal.addBeam([3]float64{side * fwdSt.chineHB * 0.72, fwdSt.chineY - 0.04, fwdSt.z - 0.10},
			[3]float64{side * fwdSpan * 0.36, fwdFoilY + 0.04, fwdSt.z + 0.04}, 0.08, 0.34)
		// Upturned wingtip stabilizer fins.
		mats.accent.addBeam([3]float64{side * fwdSpan * 0.48, fwdFoilY, fwdSt.z},
			[3]float64{side * fwdSpan * 0.54, fwdFoilY + 0.26, fwdSt.z + 0.14}, 0.05, 0.28)
	}

	// Aft stabilizer hydrofoil wing & twin vertical struts.
	aftSpan := opts.Beam * 0.88
	aftFoilY := aftFoilSt.keelY - foilDepth
	mats.metal.addTaperedBox(0, aftFoilY, aftFoilSt.z, aftSpan, aftSpan*0.92, 0.08, 0.40, 0.34)
	for _, side := range []float64{-1, 1} {
		mats.metal.addBeam([3]float64{side * aftFoilSt.chineHB * 0.62, aftFoilSt.chineY - 0.04, aftFoilSt.z},
			[3]float64{side * aftSpan * 0.34, aftFoilY + 0.03, aftFoilSt.z + 0.06}, 0.07, 0.28)
	}

	// Low-observable faceted stealth RWS (remote weapon station) turret on foredeck.
	turretSt := mptrbSampleStation(stations, 0.22)
	turretY := turretSt.crownY
	mats.superstructure.addTaperedBox(0, turretY+0.24, turretSt.z, 0.96, 0.64, 0.48, 1.12, 0.76)
	// Shrouded angular autocannon / railgun barrel.
	mats.darkTrim.addTaperedBox(0, turretY+0.28, turretSt.z-0.88, 0.16, 0.11, 0.14, 1.24, 1.18)
	mats.metal.addCylinderZ(0, turretY+0.28, turretSt.z-1.66, 0.028, 0.44, 8)
	// Electro-optical sensor turret pod on cupola.
	mats.darkTrim.addBox(0.20, turretY+0.54, turretSt.z-0.06, 0.18, 0.16, 0.22)
	mats.beacon.addBox(0.20, turretY+0.54, turretSt.z-0.18, 0.11, 0.09, 0.03)

	// Integrated faceted stealth pilothouse cabin.
	cabSt := mptrbSampleStation(stations, 0.50)
	cabW := opts.Beam * 0.70
	cabL := opts.Length * 0.34
	cabH := opts.Height * 0.31
	roofY := mptrbAddPilothouse(mats, cabSt.z, cabSt.crownY-0.04, cabW, cabL, cabH, true, true)

	// Flush roof-integrated searchlight emitter & tactical beacon strips.
	mats.darkTrim.addTaperedBox(0, roofY+0.09, cabSt.z-cabL*0.36, 0.44, 0.32, 0.16, 0.36, 0.28)
	mats.searchlight.addBox(0, roofY+0.09, cabSt.z-cabL*0.36-0.18, 0.26, 0.09, 0.04)

	// Tapered pyramidal stealth mast with flat phased-array radar panels.
	mastZ := cabSt.z + cabL*0.04
	mastH := math.Max(0.85, opts.Height-roofY-foilDepth-0.12)
	mats.superstructure.addTaperedBox(0, roofY+mastH*0.5, mastZ, 0.88, 0.26, mastH, 1.04, 0.34)
	// Four-sided flat phased-array radar panels mounted on the mast faces.
	panelY := roofY + mastH*0.62
	mats.accent.addBox(0, panelY, mastZ-0.31, 0.36, 0.28, 0.04)
	mats.accent.addBox(0, panelY, mastZ+0.31, 0.36, 0.28, 0.04)
	mats.accent.addBox(-0.30, panelY, mastZ, 0.04, 0.28, 0.36)
	mats.accent.addBox(0.30, panelY, mastZ, 0.04, 0.28, 0.36)
	// Masthead stealth beacon cap & swept-back blade antennas.
	mats.beacon.addTaperedBox(0, roofY+mastH+0.06, mastZ, 0.22, 0.14, 0.12, 0.26, 0.16)
	for _, side := range []float64{-1, 1} {
		bladeH := 0.56 + rng.float64()*0.20
		mats.darkTrim.addBeam([3]float64{side * 0.18, roofY + mastH*0.75, mastZ + 0.12},
			[3]float64{side * 0.26, roofY + mastH*0.75 + bladeH, mastZ + 0.42}, 0.03, 0.10)
	}

	// Aft stealth drone/interceptor bay hatch & angled side intake louvers.
	aftSt := mptrbSampleStation(stations, 0.80)
	mats.superstructure.addTaperedBox(0, aftSt.crownY+0.14, aftSt.z, opts.Beam*0.50, opts.Beam*0.40, 0.28, opts.Length*0.20, opts.Length*0.16)
	for _, side := range []float64{-1, 1} {
		mats.accent.addBox(side*(opts.Beam*0.23), aftSt.crownY+0.18, aftSt.z, 0.06, 0.10, opts.Length*0.12)
	}

	// Low-profile perimeter safety rails, flush cleats, and twin shrouded stealth waterjets.
	mptrbAddDeckRails(mats, stations, 0.10, 0.88, 0.52, 0.018, false)
	mptrbAddDeckCleats(mats, stations, []float64{0.16, 0.54, 0.88})
	transom := stations[len(stations)-1]
	mptrbAddTwinWaterjets(mats, transom.z, transom.chineY, transom.halfBeam*2.0, 1.08, true)
}

// =============================================================================
// Grounding & Geometry Primitives
// =============================================================================

func mptrbGroundAssembly(mats *mptrbMaterials) {
	all := []*mptrbSubmesh{
		mats.hull, mats.deck, mats.superstructure, mats.accent, mats.metal,
		mats.darkTrim, mats.glass, mats.searchlight, mats.navPort, mats.navStarboard, mats.beacon,
	}
	minY := math.Inf(1)
	for _, sub := range all {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, sub := range all {
		for i := range sub.positions {
			sub.positions[i].Y += shift
		}
	}
}

type mptrbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mptrbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mptrbNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mptrbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mptrbSubmesh) addTriPts(p0, p1, p2, n [3]float64) {
	i0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 0.5, 1)
	m.addTri(i0, i1, i2)
}

func (m *mptrbSubmesh) addQuad(p0, p1, p2, p3, n [3]float64) {
	i0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 1, 1)
	i3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mptrbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addTaperedBox(cx, cy, cz, sx, sx, sy, sz, sz)
}

func (m *mptrbSubmesh) addTaperedBox(cx, cy, cz, botW, topW, hY, botD, topD float64) {
	if hY <= 0 || (botW <= 0 && topW <= 0) || (botD <= 0 && topD <= 0) {
		return
	}
	hy := hY * 0.5
	bhx, bhz := botW*0.5, botD*0.5
	thx, thz := topW*0.5, topD*0.5

	p0 := [3]float64{cx - bhx, cy - hy, cz - bhz}
	p1 := [3]float64{cx + bhx, cy - hy, cz - bhz}
	p2 := [3]float64{cx + thx, cy + hy, cz - thz}
	p3 := [3]float64{cx - thx, cy + hy, cz - thz}
	p4 := [3]float64{cx - bhx, cy - hy, cz + bhz}
	p5 := [3]float64{cx + bhx, cy - hy, cz + bhz}
	p6 := [3]float64{cx + thx, cy + hy, cz + thz}
	p7 := [3]float64{cx - thx, cy + hy, cz + thz}

	m.addQuad(p7, p6, p2, p3, [3]float64{0, 1, 0})
	m.addQuad(p0, p1, p5, p4, [3]float64{0, -1, 0})
	m.addQuad(p4, p5, p6, p7, mptrbFaceNormal(p4, p5, p6))
	m.addQuad(p1, p0, p3, p2, mptrbFaceNormal(p1, p0, p3))
	m.addQuad(p5, p1, p2, p6, mptrbFaceNormal(p5, p1, p2))
	m.addQuad(p0, p4, p7, p3, mptrbFaceNormal(p0, p4, p7))
}

// addBeam creates an oriented rectangular bar between p0 and p1 with cross-section (width x height).
func (m *mptrbSubmesh) addBeam(p0, p1 [3]float64, width, height float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || width <= 0 || height <= 0 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mptrbNormalize3(refY*az-refZ*ay, refZ*ax-refX*az, refX*ay-refY*ax)
	vx, vy, vz := ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux

	hw, hh := width*0.5, height*0.5
	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return [3]float64{
			base[0] + ux*su*hw + vx*sv*hh,
			base[1] + uy*su*hw + vy*sv*hh,
			base[2] + uz*su*hw + vz*sv*hh,
		}
	}
	a0, a1, a2, a3 := pt(p0, -1, -1), pt(p0, 1, -1), pt(p0, 1, 1), pt(p0, -1, 1)
	b0, b1, b2, b3 := pt(p1, -1, -1), pt(p1, 1, -1), pt(p1, 1, 1), pt(p1, -1, 1)

	m.addQuad(a0, a1, b1, b0, mptrbFaceNormal(a0, a1, b1))
	m.addQuad(a1, a2, b2, b1, mptrbFaceNormal(a1, a2, b2))
	m.addQuad(a2, a3, b3, b2, mptrbFaceNormal(a2, a3, b3))
	m.addQuad(a3, a0, b0, b3, mptrbFaceNormal(a3, a0, b0))
	m.addQuad(a3, a2, a1, a0, [3]float64{-ax, -ay, -az})
	m.addQuad(b0, b1, b2, b3, [3]float64{ax, ay, az})
}

func (m *mptrbSubmesh) addCylinderY(cx, baseY, cz, radius, height float64, segs int) {
	m.addStrut([3]float64{cx, baseY, cz}, [3]float64{cx, baseY + height, cz}, radius, segs)
}

func (m *mptrbSubmesh) addCylinderZ(cx, cy, startZ, radius, length float64, segs int) {
	m.addStrut([3]float64{cx, cy, startZ}, [3]float64{cx, cy, startZ + length}, radius, segs)
}

func (m *mptrbSubmesh) addStrut(p0, p1 [3]float64, radius float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || radius <= 0 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mptrbNormalize3(refY*az-refZ*ay, refZ*ax-refX*az, refX*ay-refY*ax)
	vx, vy, vz := ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uFrac := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * uFrac
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ux*ca + vx*sa
		ny := uy*ca + vy*sa
		nz := uz*ca + vz*sa
		ring0[i] = m.addVertex(p0[0]+nx*radius, p0[1]+ny*radius, p0[2]+nz*radius, nx, ny, nz, uFrac, 0)
		ring1[i] = m.addVertex(p1[0]+nx*radius, p1[1]+ny*radius, p1[2]+nz*radius, nx, ny, nz, uFrac, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	botCenter := m.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
	botRing := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		botRing[i] = m.addVertex(p0[0]+rx*radius, p0[1]+ry*radius, p0[2]+rz*radius, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		m.addTri(botCenter, botRing[next], botRing[i])
	}

	topCenter := m.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
	topRing := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		topRing[i] = m.addVertex(p1[0]+rx*radius, p1[1]+ry*radius, p1[2]+rz*radius, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		m.addTri(topCenter, topRing[i], topRing[next])
	}
}

func (m *mptrbSubmesh) addSphere(cx, cy, cz, radius float64, segs int) {
	if radius <= 0 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	rings := segs / 2
	if rings < 3 {
		rings = 3
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		vFrac := float64(r) / float64(rings)
		phi := vFrac * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uFrac := float64(s) / float64(segs)
			theta := uFrac * 2.0 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			row[s] = m.addVertex(cx+nx*radius, cy+ny*radius, cz+nz*radius, nx, ny, nz, uFrac, vFrac)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r][s+1]
			c := grid[r+1][s+1]
			d := grid[r+1][s]
			if r > 0 {
				m.addTri(a, b, c)
			}
			if r < rings-1 {
				m.addTri(a, c, d)
			}
		}
	}
}

// addTorusX builds a torus whose symmetry axis is X (ideal for side-mounted rescue lifebuoys).
func (m *mptrbSubmesh) addTorusX(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 4 || minorSegs < 4 {
		return
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx := sp
			ny := ct * cp
			nz := st * cp
			px := cx + minorR*sp
			py := cy + (majorR+minorR*cp)*ct
			pz := cz + (majorR+minorR*cp)*st
			row[j] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

func mptrbLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mptrbFaceNormal(p0, p1, p2 [3]float64) [3]float64 {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mptrbNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
	return [3]float64{nx, ny, nz}
}

type mptrbRNG struct {
	state uint64
}

func mptrbNewRNG(seed int64) *mptrbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mptrbRNG{state: s}
}

func (r *mptrbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mptrbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mptrbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mptrbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mptrbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mptrbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpatrolboat-*.tmp")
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
