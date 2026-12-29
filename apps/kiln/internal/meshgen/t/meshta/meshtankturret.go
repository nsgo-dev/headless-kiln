package meshta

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
	mtnktxDefaultStyle    = "mbt"
	mtnktxDefaultMaterial = "auto"
	mtnktxDefaultElev     = 5.0
	mtnktxDefaultOpen     = 0.0
	mtnktxDefaultLit      = true
	mtnktxDefaultSeed     = int64(1)

	mtnktxMinWidth  = 1.5
	mtnktxMaxWidth  = 8.0
	mtnktxMinLength = 2.0
	mtnktxMaxLength = 10.0
	mtnktxMinHeight = 0.6
	mtnktxMaxHeight = 4.0
	mtnktxMinElev   = -15.0
	mtnktxMaxElev   = 45.0
)

var MeshtankturretCommand = &clikit.Command{
	Name:    "meshtankturret",
	Summary: "Generate procedural armored tank turret and heavy gun emplacement GLBs (mbt, wwii, scifi)",
	Define:  mtnktxDefine,
}

type mtnktxOptions struct {
	Style    string
	Material string
	Width    float64
	Length   float64
	Height   float64
	Elev     float64
	Open     float64
	Lit      bool
	Seed     int64
}

type mtnktxReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Length      float64    `json:"length"`
	Height      float64    `json:"height"`
	Elev        float64    `json:"elev"`
	Open        float64    `json:"open"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mtnktxResult struct {
	clikit.Result
	mtnktxReport
}

func mtnktxStyleDefaults(style string) (width, length, height float64) {
	switch style {
	case "wwii":
		return 2.70, 3.60, 1.28
	case "scifi":
		return 3.60, 4.80, 1.25
	default: // mbt
		return 3.40, 4.60, 1.35
	}
}

func mtnktxResolveMaterial(style, mat string) string {
	if mat != "" && mat != "auto" {
		return mat
	}
	switch style {
	case "wwii":
		return "steel"
	case "scifi":
		return "stealth"
	default:
		return "olive"
	}
}

func mtnktxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		length   float64
		height   float64
		elev     float64
		open     float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtnktxDefaultStyle, "turret `style`: mbt, wwii, or scifi")
	fs.StringVar(&material, "material", mtnktxDefaultMaterial, "armor paint `preset`: auto, olive, desert, winter, urban, steel, or stealth")
	fs.Float64Var(&width, "width", 0, "turret hull `width` in meters (0 = style default, or 1.5..8.0)")
	fs.Float64Var(&length, "length", 0, "turret hull `length` in meters (0 = style default, or 2.0..10.0)")
	fs.Float64Var(&height, "height", 0, "turret hull `height` in meters (0 = style default, or 0.6..4.0)")
	fs.Float64Var(&elev, "elev", mtnktxDefaultElev, "main cannon barrel `elevation` in degrees (-15..45)")
	fs.Float64Var(&open, "open", mtnktxDefaultOpen, "commander cupola hatch opening `fraction` (0.0..1.0)")
	fs.BoolVar(&lit, "lit", mtnktxDefaultLit, "enable glowing targeting laser, optic reticles, and sci-fi gauss coils")
	fs.Int64Var(&seed, "seed", mtnktxDefaultSeed, "deterministic PRNG `seed` for stowage and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tankturret takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tankturret needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "mbt", "wwii", "scifi":
		default:
			return clikit.Usagef("-style must be mbt, wwii, or scifi, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case "auto", "olive", "desert", "winter", "urban", "steel", "stealth":
		default:
			return clikit.Usagef("-material must be auto, olive, desert, winter, urban, steel, or stealth, got %q", material)
		}

		defW, defL, defH := mtnktxStyleDefaults(style)
		if !mtnktxIsFinite(width) || width < 0 || (width > 0 && (width < mtnktxMinWidth || width > mtnktxMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mtnktxMinWidth, mtnktxMaxWidth, width)
		}
		if !mtnktxIsFinite(length) || length < 0 || (length > 0 && (length < mtnktxMinLength || length > mtnktxMaxLength)) {
			return clikit.Usagef("-length must be 0 or in [%.1f, %.1f], got %v", mtnktxMinLength, mtnktxMaxLength, length)
		}
		if !mtnktxIsFinite(height) || height < 0 || (height > 0 && (height < mtnktxMinHeight || height > mtnktxMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mtnktxMinHeight, mtnktxMaxHeight, height)
		}
		if !mtnktxIsFinite(elev) || elev < mtnktxMinElev || elev > mtnktxMaxElev {
			return clikit.Usagef("-elev must be finite and in [%.1f, %.1f], got %v", mtnktxMinElev, mtnktxMaxElev, elev)
		}
		if !mtnktxIsFinite(open) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
		}

		if width == 0 {
			width = defW
		}
		if length == 0 {
			length = defL
		}
		if height == 0 {
			height = defH
		}

		opts := mtnktxOptions{
			Style:    style,
			Material: material,
			Width:    width,
			Length:   length,
			Height:   height,
			Elev:     elev,
			Open:     open,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mtnktxWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtnktxResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "meshtankturret"},
			mtnktxReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.2f, length=%.2f, height=%.2f, elev=%.1f, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Length, rep.Height, rep.Elev, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mtnktxMaterials struct {
	armor    *mtnktxSubmesh // Primary sloped/cast turret armor hull, mantlet, cupola
	era      *mtnktxSubmesh // Reactive armor ERA bricks, applique steel, composite plates
	steel    *mtnktxSubmesh // Cannon barrel, muzzle brake, turret ring gear, smoke tubes, stowage rack, pintle MG
	dark     *mtnktxSubmesh // Thermal sleeve wrap, canvas/rubber mantlet cover, gun straps, recoil housing
	accent   *mtnktxSubmesh // Stowage crates, canvas rolls, ammo cans, coil housings, markings
	optic    *mtnktxSubmesh // Armored glass lenses for gunner sight, cupola periscopes, coaxial optic
	emissive *mtnktxSubmesh // Glowing targeting laser, thermal sensor ring, sci-fi gauss accelerator rails
}

func (m *mtnktxMaterials) all() []*mtnktxSubmesh {
	return []*mtnktxSubmesh{
		m.armor,
		m.era,
		m.steel,
		m.dark,
		m.accent,
		m.optic,
		m.emissive,
	}
}

type mtnktxLayout struct {
	width      float64 // Hull width (X)
	length     float64 // Hull length (Z)
	height     float64 // Hull height (Y)
	halfW      float64
	ringRadius float64
	ringH      float64
	hullBaseY  float64
	roofY      float64
	frontZ     float64 // Forwardmost turret nose (+Z)
	rearZ      float64 // Aft turret bustle face (-Z)
	trunnionY  float64 // Cannon elevation pivot Y
	trunnionZ  float64 // Cannon elevation pivot Z
	barrelLen  float64 // Main cannon barrel length
	barrelRad  float64 // Main cannon base radius
	elevRad    float64 // Elevation angle in radians
	cupolaX    float64
	cupolaZ    float64
	cupolaRad  float64
	cupolaH    float64
	openRad    float64 // Cupola hatch opening angle in radians
}

func mtnktxComputeLayout(opts mtnktxOptions) mtnktxLayout {
	w, l, h := opts.Width, opts.Length, opts.Height
	ringH := h * 0.14
	hullBaseY := ringH
	roofY := h
	frontZ := l * 0.44
	rearZ := -l * 0.56
	ringRad := math.Min(w*0.36, l*0.30)

	trunnionY := hullBaseY + (roofY-hullBaseY)*0.52
	trunnionZ := frontZ * 0.72
	barrelLen := l * 1.18
	barrelRad := math.Min(w, h) * 0.088
	cupolaX := w * 0.17
	cupolaZ := -l * 0.08
	cupolaRad := math.Min(w, l) * 0.125
	cupolaH := h * 0.16

	switch opts.Style {
	case "wwii":
		frontZ = l * 0.46
		rearZ = -l * 0.54
		ringRad = math.Min(w*0.38, l*0.33)
		trunnionY = hullBaseY + (roofY-hullBaseY)*0.50
		trunnionZ = frontZ * 0.76
		barrelLen = l * 1.24
		barrelRad = math.Min(w, h) * 0.082
		cupolaX = -w * 0.18
		cupolaZ = -l * 0.12
		cupolaRad = math.Min(w, l) * 0.145
		cupolaH = h * 0.21
	case "scifi":
		frontZ = l * 0.46
		rearZ = -l * 0.54
		ringRad = math.Min(w*0.34, l*0.28)
		trunnionY = hullBaseY + (roofY-hullBaseY)*0.48
		trunnionZ = frontZ * 0.65
		barrelLen = l * 1.12
		barrelRad = math.Min(w, h) * 0.070
		cupolaX = w * 0.19
		cupolaZ = -l * 0.10
		cupolaRad = math.Min(w, l) * 0.115
		cupolaH = h * 0.13
	}

	return mtnktxLayout{
		width:      w,
		length:     l,
		height:     h,
		halfW:      w * 0.5,
		ringRadius: ringRad,
		ringH:      ringH,
		hullBaseY:  hullBaseY,
		roofY:      roofY,
		frontZ:     frontZ,
		rearZ:      rearZ,
		trunnionY:  trunnionY,
		trunnionZ:  trunnionZ,
		barrelLen:  barrelLen,
		barrelRad:  barrelRad,
		elevRad:    opts.Elev * math.Pi / 180.0,
		cupolaX:    cupolaX,
		cupolaZ:    cupolaZ,
		cupolaRad:  cupolaRad,
		cupolaH:    cupolaH,
		openRad:    opts.Open * (105.0 * math.Pi / 180.0),
	}
}

func mtnktxBuild(opts mtnktxOptions) (*scenemodel.Built, mtnktxReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mtnktxDefaultStyle
	}
	switch style {
	case "mbt", "wwii", "scifi":
	default:
		return nil, mtnktxReport{}, fmt.Errorf("gen mesh tankturret: unsupported style %q", opts.Style)
	}

	matPreset := strings.ToLower(strings.TrimSpace(opts.Material))
	if matPreset == "" {
		matPreset = mtnktxDefaultMaterial
	}
	switch matPreset {
	case "auto", "olive", "desert", "winter", "urban", "steel", "stealth":
	default:
		return nil, mtnktxReport{}, fmt.Errorf("gen mesh tankturret: unsupported material %q", opts.Material)
	}
	resolvedMat := mtnktxResolveMaterial(style, matPreset)

	defW, defL, defH := mtnktxStyleDefaults(style)
	w, l, h := opts.Width, opts.Length, opts.Height
	if w == 0 {
		w = defW
	}
	if l == 0 {
		l = defL
	}
	if h == 0 {
		h = defH
	}
	if !mtnktxIsFinite(w) || w < mtnktxMinWidth || w > mtnktxMaxWidth {
		return nil, mtnktxReport{}, fmt.Errorf("gen mesh tankturret: width out of range: %v", w)
	}
	if !mtnktxIsFinite(l) || l < mtnktxMinLength || l > mtnktxMaxLength {
		return nil, mtnktxReport{}, fmt.Errorf("gen mesh tankturret: length out of range: %v", l)
	}
	if !mtnktxIsFinite(h) || h < mtnktxMinHeight || h > mtnktxMaxHeight {
		return nil, mtnktxReport{}, fmt.Errorf("gen mesh tankturret: height out of range: %v", h)
	}
	if !mtnktxIsFinite(opts.Elev) || opts.Elev < mtnktxMinElev || opts.Elev > mtnktxMaxElev {
		return nil, mtnktxReport{}, fmt.Errorf("gen mesh tankturret: elev out of range: %v", opts.Elev)
	}
	if !mtnktxIsFinite(opts.Open) || opts.Open < 0 || opts.Open > 1 {
		return nil, mtnktxReport{}, fmt.Errorf("gen mesh tankturret: open out of range: %v", opts.Open)
	}

	opts.Style = style
	opts.Material = resolvedMat
	opts.Width = w
	opts.Length = l
	opts.Height = h

	mats := &mtnktxMaterials{
		armor:    &mtnktxSubmesh{},
		era:      &mtnktxSubmesh{},
		steel:    &mtnktxSubmesh{},
		dark:     &mtnktxSubmesh{},
		accent:   &mtnktxSubmesh{},
		optic:    &mtnktxSubmesh{},
		emissive: &mtnktxSubmesh{},
	}
	rng := mtnktxNewRNG(opts.Seed)
	lay := mtnktxComputeLayout(opts)

	// Assemble turret components in local space (+Z forward, +Y up).
	mtnktxBuildTurretRing(opts, lay, mats)
	mtnktxBuildHull(opts, lay, rng, mats)
	mtnktxBuildCannon(opts, lay, mats)
	mtnktxBuildOptics(opts, lay, mats)
	mtnktxBuildCupola(opts, lay, mats)
	mtnktxBuildSmokeBanks(opts, lay, mats)
	mtnktxBuildERA(opts, lay, rng, mats)
	mtnktxBuildBustleRack(opts, lay, rng, mats)

	// Ground cleanly so minY == 0.
	mtnktxGroundAssembly(mats)

	pal := mtnktxMaterialPalette(style, resolvedMat, opts.Lit, rng)

	matDefs := []struct {
		sub *mtnktxSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.armor,
			mat: scenemodel.Material{
				Name:      "turret_armor",
				BaseColor: pal.armorCol,
				Roughness: pal.armorRough,
				Metallic:  pal.armorMetal,
			},
		},
		{
			sub: mats.era,
			mat: scenemodel.Material{
				Name:      "turret_era",
				BaseColor: pal.eraCol,
				Roughness: pal.eraRough,
				Metallic:  pal.eraMetal,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "turret_steel",
				BaseColor: pal.steelCol,
				Roughness: 0.36,
				Metallic:  0.86,
			},
		},
		{
			sub: mats.dark,
			mat: scenemodel.Material{
				Name:      "turret_dark",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.15, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.14,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "turret_accent",
				BaseColor: pal.accentCol,
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
		{
			sub: mats.optic,
			mat: scenemodel.Material{
				Name:        "turret_optic",
				BaseColor:   pal.opticCol,
				Roughness:   0.08,
				Metallic:    0.12,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: mats.emissive,
			mat: scenemodel.Material{
				Name:      "turret_emissive",
				BaseColor: pal.emissiveBase,
				Roughness: 0.16,
				Metallic:  0.08,
				Emissive:  pal.emissiveGlow,
			},
		},
	}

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
	node := scene3d.NewNode("tankturret")
	if err := root.AddChild(node); err != nil {
		return nil, mtnktxReport{}, fmt.Errorf("gen mesh tankturret: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"tankturret": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "tankturret",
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

	rep := mtnktxReport{
		Style:       style,
		Material:    resolvedMat,
		Width:       w,
		Length:      l,
		Height:      h,
		Elev:        opts.Elev,
		Open:        opts.Open,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mtnktxCleanVec3(bMin),
		BoundsMax:   mtnktxCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtnktxWriteGLB(outPath string, opts mtnktxOptions) (mtnktxReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtnktxReport{}, errors.New("gen mesh tankturret: output path is required")
	}
	built, rep, err := mtnktxBuild(opts)
	if err != nil {
		return mtnktxReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtnktxReport{}, fmt.Errorf("gen mesh tankturret: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtnktxReport{}, fmt.Errorf("gen mesh tankturret: mkdir: %w", err)
	}
	if err := mtnktxWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtnktxReport{}, fmt.Errorf("gen mesh tankturret: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type mtnktxPalette struct {
	armorCol     math3d.Vec4
	armorRough   float32
	armorMetal   float32
	eraCol       math3d.Vec4
	eraRough     float32
	eraMetal     float32
	steelCol     math3d.Vec4
	accentCol    math3d.Vec4
	accentRough  float32
	accentMetal  float32
	opticCol     math3d.Vec4
	emissiveBase math3d.Vec4
	emissiveGlow math3d.Vec3
}

func mtnktxMaterialPalette(style, matPreset string, lit bool, rng *mtnktxRNG) mtnktxPalette {
	j := (rng.float64() - 0.5) * 0.03
	var pal mtnktxPalette

	switch matPreset {
	case "desert":
		pal.armorCol = math3d.Vec4{X: float32(mtnktxClamp(0.68+j, 0.58, 0.78)), Y: float32(mtnktxClamp(0.60+j, 0.50, 0.70)), Z: float32(mtnktxClamp(0.45+j, 0.36, 0.54)), W: 1.0}
		pal.armorRough = 0.68
		pal.armorMetal = 0.18
		pal.eraCol = math3d.Vec4{X: 0.58, Y: 0.50, Z: 0.37, W: 1.0}
		pal.eraRough = 0.72
		pal.eraMetal = 0.20
		pal.steelCol = math3d.Vec4{X: 0.30, Y: 0.29, Z: 0.27, W: 1.0}
		pal.accentCol = math3d.Vec4{X: 0.44, Y: 0.38, Z: 0.28, W: 1.0}
		pal.accentRough = 0.74
		pal.accentMetal = 0.12
	case "winter":
		pal.armorCol = math3d.Vec4{X: float32(mtnktxClamp(0.80+j, 0.72, 0.88)), Y: float32(mtnktxClamp(0.82+j, 0.74, 0.90)), Z: float32(mtnktxClamp(0.84+j, 0.76, 0.92)), W: 1.0}
		pal.armorRough = 0.62
		pal.armorMetal = 0.16
		pal.eraCol = math3d.Vec4{X: 0.66, Y: 0.69, Z: 0.72, W: 1.0}
		pal.eraRough = 0.66
		pal.eraMetal = 0.22
		pal.steelCol = math3d.Vec4{X: 0.26, Y: 0.28, Z: 0.31, W: 1.0}
		pal.accentCol = math3d.Vec4{X: 0.34, Y: 0.38, Z: 0.42, W: 1.0}
		pal.accentRough = 0.65
		pal.accentMetal = 0.18
	case "urban":
		pal.armorCol = math3d.Vec4{X: float32(mtnktxClamp(0.38+j, 0.30, 0.46)), Y: float32(mtnktxClamp(0.40+j, 0.32, 0.48)), Z: float32(mtnktxClamp(0.43+j, 0.35, 0.52)), W: 1.0}
		pal.armorRough = 0.58
		pal.armorMetal = 0.28
		pal.eraCol = math3d.Vec4{X: 0.27, Y: 0.29, Z: 0.32, W: 1.0}
		pal.eraRough = 0.62
		pal.eraMetal = 0.32
		pal.steelCol = math3d.Vec4{X: 0.24, Y: 0.25, Z: 0.28, W: 1.0}
		pal.accentCol = math3d.Vec4{X: 0.52, Y: 0.36, Z: 0.16, W: 1.0}
		pal.accentRough = 0.56
		pal.accentMetal = 0.20
	case "steel":
		pal.armorCol = math3d.Vec4{X: float32(mtnktxClamp(0.30+j, 0.24, 0.38)), Y: float32(mtnktxClamp(0.32+j, 0.26, 0.40)), Z: float32(mtnktxClamp(0.34+j, 0.28, 0.42)), W: 1.0}
		pal.armorRough = 0.50
		pal.armorMetal = 0.64
		pal.eraCol = math3d.Vec4{X: 0.24, Y: 0.23, Z: 0.22, W: 1.0}
		pal.eraRough = 0.56
		pal.eraMetal = 0.72
		pal.steelCol = math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.25, W: 1.0}
		pal.accentCol = math3d.Vec4{X: 0.38, Y: 0.32, Z: 0.22, W: 1.0}
		pal.accentRough = 0.72
		pal.accentMetal = 0.14
	case "stealth":
		pal.armorCol = math3d.Vec4{X: float32(mtnktxClamp(0.16+j, 0.12, 0.22)), Y: float32(mtnktxClamp(0.18+j, 0.14, 0.24)), Z: float32(mtnktxClamp(0.22+j, 0.16, 0.28)), W: 1.0}
		pal.armorRough = 0.38
		pal.armorMetal = 0.54
		pal.eraCol = math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.30, W: 1.0}
		pal.eraRough = 0.34
		pal.eraMetal = 0.66
		pal.steelCol = math3d.Vec4{X: 0.30, Y: 0.34, Z: 0.40, W: 1.0}
		pal.accentCol = math3d.Vec4{X: 0.62, Y: 0.44, Z: 0.20, W: 1.0}
		pal.accentRough = 0.32
		pal.accentMetal = 0.82
	default: // olive
		pal.armorCol = math3d.Vec4{X: float32(mtnktxClamp(0.27+j, 0.20, 0.34)), Y: float32(mtnktxClamp(0.32+j, 0.25, 0.39)), Z: float32(mtnktxClamp(0.21+j, 0.16, 0.27)), W: 1.0}
		pal.armorRough = 0.62
		pal.armorMetal = 0.24
		pal.eraCol = math3d.Vec4{X: 0.22, Y: 0.26, Z: 0.17, W: 1.0}
		pal.eraRough = 0.66
		pal.eraMetal = 0.26
		pal.steelCol = math3d.Vec4{X: 0.24, Y: 0.25, Z: 0.26, W: 1.0}
		pal.accentCol = math3d.Vec4{X: 0.36, Y: 0.33, Z: 0.22, W: 1.0}
		pal.accentRough = 0.72
		pal.accentMetal = 0.12
	}

	switch style {
	case "scifi":
		pal.opticCol = math3d.Vec4{X: 0.12, Y: 0.56, Z: 0.74, W: 0.62}
		if lit {
			pal.emissiveBase = math3d.Vec4{X: 0.24, Y: 0.90, Z: 1.0, W: 1.0}
			pal.emissiveGlow = math3d.Vec3{X: 0.22, Y: 1.45, Z: 2.10}
		} else {
			pal.emissiveBase = math3d.Vec4{X: 0.10, Y: 0.16, Z: 0.20, W: 1.0}
			pal.emissiveGlow = math3d.Vec3{}
		}
	case "wwii":
		pal.opticCol = math3d.Vec4{X: 0.16, Y: 0.28, Z: 0.32, W: 0.65}
		if lit {
			pal.emissiveBase = math3d.Vec4{X: 1.0, Y: 0.55, Z: 0.16, W: 1.0}
			pal.emissiveGlow = math3d.Vec3{X: 1.60, Y: 0.72, Z: 0.18}
		} else {
			pal.emissiveBase = math3d.Vec4{X: 0.18, Y: 0.14, Z: 0.12, W: 1.0}
			pal.emissiveGlow = math3d.Vec3{}
		}
	default: // mbt
		pal.opticCol = math3d.Vec4{X: 0.14, Y: 0.42, Z: 0.34, W: 0.62}
		if lit {
			pal.emissiveBase = math3d.Vec4{X: 1.0, Y: 0.18, Z: 0.14, W: 1.0}
			pal.emissiveGlow = math3d.Vec3{X: 2.00, Y: 0.26, Z: 0.18}
		} else {
			pal.emissiveBase = math3d.Vec4{X: 0.20, Y: 0.10, Z: 0.10, W: 1.0}
			pal.emissiveGlow = math3d.Vec3{}
		}
	}

	return pal
}

// mtnktxBuildTurretRing builds the cylindrical traverse bearing ring and gear teeth at y=0.
func mtnktxBuildTurretRing(opts mtnktxOptions, lay mtnktxLayout, mats *mtnktxMaterials) {
	r := lay.ringRadius
	h := lay.ringH

	// Base flange resting on y=0.
	mats.steel.addCylinderY(0, 0, 0, h*0.35, r*1.04, r*1.04, 32, true)
	// Main bearing race collar.
	mats.dark.addCylinderY(0, 0, h*0.35, h*0.88, r*0.97, r*0.97, 32, true)
	// Upper turret seat flange.
	mats.steel.addCylinderY(0, 0, h*0.88, h*1.06, r*1.02, r*1.00, 32, true)

	// External gear teeth / mounting bolts around the traverse collar.
	teeth := 24
	if opts.Style == "scifi" {
		teeth = 16
	}
	for i := 0; i < teeth; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(teeth)
		cx := math.Cos(ang) * (r * 1.03)
		cz := math.Sin(ang) * (r * 1.03)
		toothW := (2.0 * math.Pi * r / float64(teeth)) * 0.42
		mtnktxAddRotatedBoxY(mats.steel, cx, h*0.60, cz, toothW, h*0.44, r*0.06, -ang+math.Pi*0.5)
	}
}

// mtnktxBuildHull builds the style-specific armored turret carapace.
func mtnktxBuildHull(opts mtnktxOptions, lay mtnktxLayout, rng *mtnktxRNG, mats *mtnktxMaterials) {
	switch opts.Style {
	case "wwii":
		mtnktxBuildWWIIHull(lay, rng, mats)
	case "scifi":
		mtnktxBuildSciFiHull(lay, rng, mats)
	default:
		mtnktxBuildMBTHull(lay, rng, mats)
	}
}

// mtnktxBuildMBTHull builds a modern sloped composite-armor wedge turret with rear ammo bustle.
func mtnktxBuildMBTHull(lay mtnktxLayout, rng *mtnktxRNG, mats *mtnktxMaterials) {
	y0 := lay.hullBaseY
	yMid := y0 + (lay.roofY-y0)*0.48
	yTop := lay.roofY
	hw := lay.halfW
	fZ := lay.frontZ
	rZ := lay.rearZ

	// Lower hull polygon ring (wider at waist, arrow-head wedge nose, tapered rear bustle).
	lowerRing := [][2]float64{
		{0.0, fZ},
		{hw * 0.72, fZ * 0.42},
		{hw * 1.00, fZ * 0.02},
		{hw * 0.94, rZ * 0.78},
		{hw * 0.80, rZ},
		{-hw * 0.80, rZ},
		{-hw * 0.94, rZ * 0.78},
		{-hw * 1.00, fZ * 0.02},
		{-hw * 0.72, fZ * 0.42},
	}

	// Mid-belt ring (sharp composite armor chine).
	midRing := [][2]float64{
		{0.0, fZ * 1.04},
		{hw * 0.78, fZ * 0.44},
		{hw * 1.02, fZ * 0.02},
		{hw * 0.95, rZ * 0.78},
		{hw * 0.82, rZ},
		{-hw * 0.82, rZ},
		{-hw * 0.95, rZ * 0.78},
		{-hw * 1.02, fZ * 0.02},
		{-hw * 0.78, fZ * 0.44},
	}

	// Upper roof deck ring (sloped inward for ballistic deflection).
	topRing := [][2]float64{
		{0.0, fZ * 0.76},
		{hw * 0.56, fZ * 0.34},
		{hw * 0.80, fZ * 0.00},
		{hw * 0.82, rZ * 0.76},
		{hw * 0.72, rZ * 0.96},
		{-hw * 0.72, rZ * 0.96},
		{-hw * 0.82, rZ * 0.76},
		{-hw * 0.80, fZ * 0.00},
		{-hw * 0.56, fZ * 0.34},
	}

	mtnktxAddLoftedPolygon(mats.armor, [][][2]float64{lowerRing, midRing, topRing}, []float64{y0, yMid, yTop}, true, true)

	// Roof armor blowout panels over rear ammo bustle.
	panelW := hw * 0.54
	panelL := (lay.length * 0.24)
	panelZ := rZ*0.60 - 0.02
	for _, side := range []float64{-1, 1} {
		px := side * hw * 0.34
		mats.armor.addBox(px, yTop+0.025, panelZ, panelW, 0.05, panelL)
		// Panel seam frame.
		mats.dark.addBox(px, yTop+0.052, panelZ, panelW*0.92, 0.012, panelL*0.90)
	}

	// Loader's closed hatch on roof (opposite commander cupola).
	loaderX := -lay.cupolaX * 0.95
	loaderZ := lay.cupolaZ * 0.70
	loaderR := lay.cupolaRad * 0.82
	mats.armor.addCylinderY(loaderX, loaderZ, yTop, yTop+0.07, loaderR, loaderR*0.94, 20, true)
	mats.steel.addBox(loaderX, yTop+0.085, loaderZ+loaderR*0.35, loaderR*0.7, 0.03, 0.04)

	// Roof grab rails & lifting eyes.
	for _, side := range []float64{-1, 1} {
		rx := side * hw * 0.68
		mats.steel.addCylinderZ(rx, yTop+0.04, rZ*0.35, fZ*0.12, 0.018, 8, true)
		mats.steel.addCylinderY(rx, rZ*0.35, yTop-0.01, yTop+0.04, 0.018, 0.018, 8, false)
		mats.steel.addCylinderY(rx, fZ*0.12, yTop-0.01, yTop+0.04, 0.018, 0.018, 8, false)
	}
	_ = rng
}

// mtnktxBuildWWIIHull builds a cast-steel rounded heavy tank turret with weld ridges and pistol ports.
func mtnktxBuildWWIIHull(lay mtnktxLayout, rng *mtnktxRNG, mats *mtnktxMaterials) {
	y0 := lay.hullBaseY
	y1 := y0 + (lay.roofY-y0)*0.35
	y2 := y0 + (lay.roofY-y0)*0.78
	yTop := lay.roofY
	hw := lay.halfW
	fZ := lay.frontZ
	rZ := lay.rearZ

	segs := 24
	makeCastRing := func(scaleX, scaleZ, bulgeFront float64) [][2]float64 {
		pts := make([][2]float64, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			// ang=0 -> +Z front, ang=pi/2 -> +X right, ang=pi -> -Z rear.
			ca := math.Cos(ang)
			sa := math.Sin(ang)
			var z float64
			var x float64
			if ca >= 0 {
				// Rounded cast nose.
				z = ca * fZ * scaleZ * (1.0 + bulgeFront*ca)
				x = sa * hw * scaleX * (0.88 + 0.12*(1.0-ca))
			} else {
				// Tapered rear bustle.
				z = ca * (-rZ) * scaleZ
				taper := 1.0 - 0.24*(-ca)
				x = sa * hw * scaleX * taper
			}
			pts[i] = [2]float64{x, z}
		}
		return pts
	}

	r0 := makeCastRing(0.96, 0.96, 0.0)
	r1 := makeCastRing(1.00, 1.00, 0.03)
	r2 := makeCastRing(0.86, 0.92, 0.0)
	r3 := makeCastRing(0.68, 0.78, -0.02)

	mtnktxAddLoftedPolygon(mats.armor, [][][2]float64{r0, r1, r2, r3}, []float64{y0, y1, y2, yTop}, true, true)

	// Subtle roof ventilator dome and weld collar.
	ventX := -lay.cupolaX * 0.75
	ventZ := fZ * 0.14
	mats.steel.addCylinderY(ventX, ventZ, yTop-0.01, yTop+0.09, lay.width*0.065, lay.width*0.055, 16, true)
	mats.armor.addCylinderY(ventX, ventZ, yTop+0.09, yTop+0.12, lay.width*0.072, lay.width*0.045, 16, true)

	// Side pistol port plugs & lifting hooks.
	for _, side := range []float64{-1, 1} {
		px := side * hw * 0.92
		pz := -lay.length * 0.14
		py := y0 + (yTop-y0)*0.48
		mats.steel.addCylinderX(px-side*0.04, px+side*0.05, py, pz, 0.09, 14, true)
		// Cast lifting lug near roof edge.
		mats.steel.addBox(side*hw*0.72, y2+0.04, fZ*0.18, 0.08, 0.11, 0.12)
	}
	_ = rng
}

// mtnktxBuildSciFiHull builds a faceted stealth hovertank turret with twin weapon bays and reactor bustle.
func mtnktxBuildSciFiHull(lay mtnktxLayout, rng *mtnktxRNG, mats *mtnktxMaterials) {
	y0 := lay.hullBaseY
	y1 := y0 + (lay.roofY-y0)*0.42
	y2 := y0 + (lay.roofY-y0)*0.82
	yTop := lay.roofY
	hw := lay.halfW
	fZ := lay.frontZ
	rZ := lay.rearZ

	// Multi-chine angular stealth silhouette.
	lowerRing := [][2]float64{
		{hw * 0.36, fZ * 0.92},
		{hw * 0.82, fZ * 0.46},
		{hw * 1.00, -lay.length * 0.05},
		{hw * 0.86, rZ * 0.80},
		{hw * 0.56, rZ},
		{-hw * 0.56, rZ},
		{-hw * 0.86, rZ * 0.80},
		{-hw * 1.00, -lay.length * 0.05},
		{-hw * 0.82, fZ * 0.46},
		{-hw * 0.36, fZ * 0.92},
	}

	midRing := [][2]float64{
		{hw * 0.40, fZ},
		{hw * 0.88, fZ * 0.50},
		{hw * 1.05, -lay.length * 0.05},
		{hw * 0.90, rZ * 0.82},
		{hw * 0.60, rZ * 1.02},
		{-hw * 0.60, rZ * 1.02},
		{-hw * 0.90, rZ * 0.82},
		{-hw * 1.05, -lay.length * 0.05},
		{-hw * 0.88, fZ * 0.50},
		{-hw * 0.40, fZ},
	}

	upperRing := [][2]float64{
		{hw * 0.32, fZ * 0.80},
		{hw * 0.68, fZ * 0.38},
		{hw * 0.82, -lay.length * 0.06},
		{hw * 0.72, rZ * 0.78},
		{hw * 0.48, rZ * 0.94},
		{-hw * 0.48, rZ * 0.94},
		{-hw * 0.72, rZ * 0.78},
		{-hw * 0.82, -lay.length * 0.06},
		{-hw * 0.68, fZ * 0.38},
		{-hw * 0.32, fZ * 0.80},
	}

	crownRing := [][2]float64{
		{hw * 0.24, fZ * 0.58},
		{hw * 0.52, fZ * 0.24},
		{hw * 0.64, -lay.length * 0.08},
		{hw * 0.58, rZ * 0.72},
		{hw * 0.38, rZ * 0.86},
		{-hw * 0.38, rZ * 0.86},
		{-hw * 0.58, rZ * 0.72},
		{-hw * 0.64, -lay.length * 0.08},
		{-hw * 0.52, fZ * 0.24},
		{-hw * 0.24, fZ * 0.58},
	}

	mtnktxAddLoftedPolygon(mats.armor, [][][2]float64{lowerRing, midRing, upperRing, crownRing}, []float64{y0, y1, y2, yTop}, true, true)

	// Dorsal capacitor spine & glowing rear cooling vents.
	mats.dark.addBox(0, yTop+0.04, -lay.length*0.18, hw*0.30, 0.08, lay.length*0.42)
	for i := 0; i < 4; i++ {
		vz := rZ*0.30 - float64(i)*lay.length*0.11
		mats.steel.addBox(0, yTop+0.085, vz, hw*0.26, 0.025, 0.05)
		mats.emissive.addBox(0, yTop+0.065, vz+0.035, hw*0.22, 0.018, 0.025)
	}

	// Side heat-sink louvers.
	for _, side := range []float64{-1, 1} {
		for i := 0; i < 3; i++ {
			lz := rZ*0.35 - float64(i)*lay.length*0.12
			mats.dark.addBox(side*hw*0.84, y1+0.06, lz, 0.08, 0.14, 0.16)
			mats.emissive.addBox(side*hw*0.87, y1+0.06, lz, 0.02, 0.05, 0.12)
		}
	}
	_ = rng
}

// mtnktxBuildCannon builds the gun mantlet and elevated main cannon assembly.
func mtnktxBuildCannon(opts mtnktxOptions, lay mtnktxLayout, mats *mtnktxMaterials) {
	// Build cannon in temporary submeshes aligned along +Z from (0, 0, 0),
	// then pitch by -elevRad around X (lifting +Z upward) and translate to (0, trunnionY, trunnionZ).
	tmp := &mtnktxMaterials{
		armor:    &mtnktxSubmesh{},
		era:      &mtnktxSubmesh{},
		steel:    &mtnktxSubmesh{},
		dark:     &mtnktxSubmesh{},
		accent:   &mtnktxSubmesh{},
		optic:    &mtnktxSubmesh{},
		emissive: &mtnktxSubmesh{},
	}

	switch opts.Style {
	case "wwii":
		mtnktxBuildWWIICannon(lay, tmp)
	case "scifi":
		mtnktxBuildSciFiCannon(lay, tmp)
	default:
		mtnktxBuildMBTCannon(lay, tmp)
	}

	// Pitch barrel upward by elevRad around X, then translate to trunnion.
	mtnktxTransformAndMerge(tmp, mats, -lay.elevRad, 0, lay.trunnionY, lay.trunnionZ)
}

func mtnktxBuildMBTCannon(lay mtnktxLayout, tmp *mtnktxMaterials) {
	r := lay.barrelRad
	bLen := lay.barrelLen

	// Heavy armored gun mantlet rotor & shield.
	tmp.armor.addBox(0, 0, 0.12, lay.width*0.30, lay.height*0.34, 0.44)
	tmp.dark.addBox(0, 0, 0.36, lay.width*0.24, lay.height*0.26, 0.14)
	// Recoil cradle collar.
	tmp.steel.addCylinderZ(0, 0, 0.28, 0.85, r*1.45, 20, true)

	// Segmented thermal sleeve along main 120mm smoothbore barrel.
	tmp.dark.addCylinderZ(0, 0, 0.80, bLen*0.36, r*1.12, 20, true)
	// Clamp rings on thermal sleeve.
	for _, frac := range []float64{0.18, 0.28, 0.36} {
		z := bLen * frac
		tmp.steel.addCylinderZ(0, 0, z-0.03, z+0.03, r*1.22, 20, true)
	}

	// Eccentric bore evacuator (fume extractor) mid-barrel.
	evacZ0 := bLen * 0.37
	evacZ1 := bLen * 0.54
	evacR := r * 1.58
	tmp.steel.addCylinderZ(0, r*0.18, evacZ0, evacZ0+0.08, r*1.16, 20, false)
	tmp.dark.addCylinderZ(0, r*0.18, evacZ0+0.04, evacZ1-0.04, evacR, 22, true)
	tmp.steel.addCylinderZ(0, r*0.18, evacZ0+0.08, evacZ0+0.13, evacR*1.04, 22, true)
	tmp.steel.addCylinderZ(0, r*0.18, evacZ1-0.13, evacZ1-0.08, evacR*1.04, 22, true)

	// Forward thermal sleeve & tapered muzzle tube.
	tmp.dark.addCylinderZ(0, 0, evacZ1-0.04, bLen*0.86, r*0.98, 20, true)
	tmp.steel.addCylinderZ(0, 0, bLen*0.85, bLen, r*0.90, 20, true)
	// Flared muzzle collar & dark bore face.
	tmp.steel.addCylinderZ(0, 0, bLen-0.14, bLen, r*1.08, 20, true)
	tmp.dark.addDiscZ(0, 0, bLen+0.002, r*0.66, 1.0, 18)

	// Muzzle Reference Sensor (MRS) mast on top of muzzle.
	tmp.steel.addBox(0, r*1.32, bLen-0.08, 0.035, r*0.72, 0.05)
	tmp.accent.addBox(0, r*1.68, bLen-0.08, 0.05, 0.05, 0.05)
}

func mtnktxBuildWWIICannon(lay mtnktxLayout, tmp *mtnktxMaterials) {
	r := lay.barrelRad
	bLen := lay.barrelLen

	// Cast-steel rounded pig-snout ("Saukopf") gun mantlet.
	tmp.armor.addCylinderX(-lay.width*0.20, lay.width*0.20, 0, 0.14, lay.height*0.24, 18, true)
	tmp.armor.addTaperedCylinderZ(0, 0, 0.10, 0.68, lay.height*0.21, r*1.85, 20, true)
	// Heavy armored recuperator / recoil collar.
	tmp.steel.addTaperedCylinderZ(0, 0, 0.62, 1.25, r*1.65, r*1.28, 20, true)

	// Long tapered rifled heavy gun barrel.
	tmp.steel.addTaperedCylinderZ(0, 0, 1.20, bLen*0.88, r*1.12, r*0.82, 22, true)
	// Barrel locking ring before muzzle brake.
	tmp.dark.addCylinderZ(0, 0, bLen*0.86, bLen*0.90, r*1.04, 20, true)

	// Prominent WWII double-baffle slotted muzzle brake.
	mbZ0 := bLen * 0.90
	mbZ1 := bLen + 0.18
	mbLen := mbZ1 - mbZ0
	mbMid := (mbZ0 + mbZ1) * 0.5
	// Top and bottom heavy brake plates.
	tmp.steel.addBox(0, r*1.25, mbMid, r*2.6, r*0.55, mbLen)
	tmp.steel.addBox(0, -r*1.25, mbMid, r*2.6, r*0.55, mbLen)
	// Rear, center, and front baffle dividers.
	tmp.steel.addBox(0, 0, mbZ0+mbLen*0.08, r*2.6, r*2.5, mbLen*0.16)
	tmp.steel.addBox(0, 0, mbMid, r*2.6, r*2.5, mbLen*0.18)
	tmp.steel.addBox(0, 0, mbZ1-mbLen*0.08, r*2.6, r*2.5, mbLen*0.16)
	// Inner bore shadow disc.
	tmp.dark.addDiscZ(0, 0, mbZ1+0.002, r*0.64, 1.0, 16)
}

func mtnktxBuildSciFiCannon(lay mtnktxLayout, tmp *mtnktxMaterials) {
	r := lay.barrelRad
	bLen := lay.barrelLen
	sep := lay.width * 0.145 // Half-spacing between twin Gauss barrels

	// Central armored twin-trunnion yoke.
	tmp.armor.addBox(0, 0, 0.16, sep*2.9, lay.height*0.32, 0.58)
	tmp.dark.addBox(0, 0, 0.46, sep*2.4, lay.height*0.24, 0.24)

	// Build left and right parallel Gauss accelerator barrels.
	for _, side := range []float64{-1, 1} {
		bx := side * sep

		// Upper and lower magnetic accelerator rail beams.
		tmp.steel.addBox(bx, r*0.88, bLen*0.52, r*1.35, r*0.52, bLen*0.92)
		tmp.steel.addBox(bx, -r*0.88, bLen*0.52, r*1.35, r*0.52, bLen*0.92)
		// Outer armored rail shroud near breech.
		tmp.armor.addBox(bx+side*r*0.45, 0, bLen*0.24, r*0.95, r*2.15, bLen*0.42)

		// Central glowing plasma/Gauss accelerator core strip.
		tmp.emissive.addBox(bx, 0, bLen*0.54, r*0.56, r*0.52, bLen*0.84)

		// Segmented electromagnetic induction coil collars along barrel.
		coils := 6
		for i := 0; i < coils; i++ {
			t := 0.22 + 0.66*float64(i)/float64(coils-1)
			cz := bLen * t
			tmp.accent.addBox(bx, 0, cz, r*1.85, r*2.30, 0.085)
			tmp.dark.addBox(bx, 0, cz+0.06, r*1.55, r*1.90, 0.04)
		}

		// Forked magnetic muzzle prongs.
		tmp.steel.addBox(bx, r*0.98, bLen+0.08, r*1.10, r*0.42, 0.24)
		tmp.steel.addBox(bx, -r*0.98, bLen+0.08, r*1.10, r*0.42, 0.24)
		tmp.emissive.addBox(bx, 0, bLen+0.02, r*0.44, r*0.44, 0.14)
	}

	// Cross-brace bridge linking the twin barrels.
	tmp.dark.addBox(0, 0, bLen*0.36, sep*1.9, r*1.10, 0.20)
	tmp.steel.addBox(0, 0, bLen*0.66, sep*1.9, r*0.80, 0.14)
}

// mtnktxBuildOptics builds the coaxial optic, glowing targeting laser, gunner sight, and CITV.
func mtnktxBuildOptics(opts mtnktxOptions, lay mtnktxLayout, mats *mtnktxMaterials) {
	// 1. Coaxial optic & glowing targeting laser pod mounted beside the main gun mantlet.
	coaxX := -lay.width * 0.18
	if opts.Style == "wwii" {
		coaxX = lay.width * 0.17
	} else if opts.Style == "scifi" {
		coaxX = 0.0 // Centerline targeting pod between twin Gauss barrels
	}
	coaxY := lay.trunnionY + lay.height*0.08
	if opts.Style == "scifi" {
		coaxY = lay.trunnionY + lay.height*0.18
	}
	coaxZ := lay.frontZ * 0.78

	mats.dark.addBox(coaxX, coaxY, coaxZ, 0.22, 0.18, 0.26)
	// Armored brow hood over coaxial optic.
	mats.armor.addBox(coaxX, coaxY+0.10, coaxZ+0.04, 0.26, 0.04, 0.28)
	// Coaxial glass optic lens.
	mats.optic.addCylinderZ(coaxX-0.04, coaxY, coaxZ+0.12, coaxZ+0.15, 0.052, 16, true)
	// Glowing targeting laser emitter lens & short active laser indicator housing.
	mats.steel.addCylinderZ(coaxX+0.06, coaxY, coaxZ+0.10, coaxZ+0.17, 0.032, 14, true)
	mats.emissive.addCylinderZ(coaxX+0.06, coaxY, coaxZ+0.165, coaxZ+0.185, 0.024, 14, true)

	// 2. Gunner's Primary Sight (GPS) armored doghouse on roof front.
	gpsX := lay.width * 0.22
	gpsY := lay.roofY + 0.13
	gpsZ := lay.frontZ * 0.36
	mats.armor.addBox(gpsX, gpsY, gpsZ, 0.34, 0.26, 0.42)
	mats.dark.addBox(gpsX, gpsY, gpsZ+0.20, 0.26, 0.18, 0.06)
	mats.optic.addBox(gpsX, gpsY, gpsZ+0.235, 0.22, 0.14, 0.02)
	mats.emissive.addBox(gpsX+0.08, gpsY+0.04, gpsZ+0.248, 0.04, 0.04, 0.015)

	// 3. Commander's Independent Thermal Viewer (CITV) / panoramic lidar mast (MBT & Sci-Fi).
	if opts.Style != "wwii" {
		citvX := -lay.width * 0.20
		citvZ := lay.frontZ * 0.18
		citvY := lay.roofY
		mats.steel.addCylinderY(citvX, citvZ, citvY, citvY+0.12, 0.13, 0.11, 18, true)
		mats.armor.addCylinderY(citvX, citvZ, citvY+0.12, citvY+0.34, 0.16, 0.15, 18, true)
		mats.optic.addCylinderY(citvX, citvZ, citvY+0.17, citvY+0.28, 0.168, 0.168, 18, false)
		mats.armor.addCylinderY(citvX, citvZ, citvY+0.34, citvY+0.38, 0.15, 0.11, 18, true)
		// Glowing laser rangefinder aperture on CITV front.
		mats.emissive.addBox(citvX, citvY+0.23, citvZ+0.165, 0.07, 0.045, 0.025)
	}
}

// mtnktxBuildCupola builds the commander's armored cupola, periscopes, articulated hatch, and pintle weapon.
func mtnktxBuildCupola(opts mtnktxOptions, lay mtnktxLayout, mats *mtnktxMaterials) {
	cx := lay.cupolaX
	cz := lay.cupolaZ
	r := lay.cupolaRad
	y0 := lay.roofY - 0.02
	y1 := lay.roofY + lay.cupolaH

	// Armored cupola drum collar.
	mats.armor.addCylinderY(cx, cz, y0, y1, r, r*0.95, 24, true)
	// Inner dark hatch well rim (visible when hatch is open).
	mats.dark.addCylinderY(cx, cz, y1-0.02, y1+0.005, r*0.80, r*0.80, 20, true)

	// Ring of vision periscope blocks around cupola circumference.
	periscopes := 7
	if opts.Style == "scifi" {
		periscopes = 6
	}
	for i := 0; i < periscopes; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(periscopes)
		px := cx + math.Sin(ang)*(r*0.96)
		pz := cz + math.Cos(ang)*(r*0.96)
		mtnktxAddRotatedBoxY(mats.dark, px, y0+lay.cupolaH*0.58, pz, 0.11, lay.cupolaH*0.42, 0.06, ang)
		pxOpt := cx + math.Sin(ang)*(r*0.99)
		pzOpt := cz + math.Cos(ang)*(r*0.99)
		mtnktxAddRotatedBoxY(mats.optic, pxOpt, y0+lay.cupolaH*0.58, pzOpt, 0.08, lay.cupolaH*0.26, 0.02, ang)
	}

	// Rear hinge bracket for commander's hatch lid.
	hingeZ := cz - r*0.90
	hingeY := y1 + 0.02
	mats.steel.addBox(cx, hingeY, hingeZ, r*0.42, 0.055, 0.07)

	// Articulated hatch lid built around hinge origin (0, 0, 0), rotated by +openRad around X.
	// Positive rotation around X lifts +Z (front of hatch) upward and backward toward -Z!
	hatchTmp := &mtnktxMaterials{
		armor:    &mtnktxSubmesh{},
		era:      &mtnktxSubmesh{},
		steel:    &mtnktxSubmesh{},
		dark:     &mtnktxSubmesh{},
		accent:   &mtnktxSubmesh{},
		optic:    &mtnktxSubmesh{},
		emissive: &mtnktxSubmesh{},
	}
	lidCenterZ := r * 0.90
	hatchTmp.armor.addCylinderY(0, lidCenterZ, 0, 0.065, r*0.92, r*0.84, 22, true)
	// Exterior grab handle & locking latch on lid top.
	hatchTmp.steel.addBox(0, 0.082, lidCenterZ+r*0.48, r*0.55, 0.03, 0.04)
	hatchTmp.dark.addBox(0, -0.015, lidCenterZ, r*0.65, 0.03, r*0.65) // Interior pad

	// Note: rotating around X by -openRad lifts +Z (front edge) upward!
	mtnktxTransformAndMerge(hatchTmp, mats, -lay.openRad, cx, hingeY, hingeZ)

	// Auxiliary pintle-mounted heavy machine gun (MBT/WWII) or automated defense pod (Sci-Fi).
	mgX := cx + r*1.12
	if cx < 0 {
		mgX = cx - r*1.12
	}
	mgY := y1 + 0.16
	mgZ := cz + r*0.25
	// Pintle post.
	mats.steel.addCylinderY(mgX, mgZ, lay.roofY, mgY, 0.032, 0.028, 10, true)
	if opts.Style == "scifi" {
		// Compact remote-controlled point-defense micro-turret.
		mats.armor.addBox(mgX, mgY+0.04, mgZ, 0.24, 0.18, 0.34)
		mats.steel.addCylinderZ(mgX-0.04, mgY+0.04, mgZ+0.15, mgZ+0.68, 0.022, 10, true)
		mats.steel.addCylinderZ(mgX+0.04, mgY+0.04, mgZ+0.15, mgZ+0.68, 0.022, 10, true)
		mats.emissive.addBox(mgX, mgY+0.10, mgZ+0.175, 0.08, 0.03, 0.02)
	} else {
		// .50 cal / 7.92mm heavy machine gun receiver, barrel, ammo box, and spade grips.
		mats.steel.addBox(mgX, mgY+0.04, mgZ+0.08, 0.10, 0.12, 0.44)
		mats.steel.addCylinderZ(mgX, mgY+0.05, mgZ+0.30, mgZ+0.96, 0.022, 12, true)
		mats.dark.addCylinderZ(mgX, mgY+0.05, mgZ+0.92, mgZ+1.00, 0.030, 12, true) // Flash hider
		mats.accent.addBox(mgX-0.11, mgY+0.02, mgZ+0.10, 0.12, 0.16, 0.22)         // Ammo box
		mats.dark.addBox(mgX, mgY+0.03, mgZ-0.18, 0.14, 0.10, 0.04)                // Spade grips
	}
}

// mtnktxBuildSmokeBanks builds angled clusters of smoke grenade discharger tubes on both cheeks.
func mtnktxBuildSmokeBanks(opts mtnktxOptions, lay mtnktxLayout, mats *mtnktxMaterials) {
	tubesPerSide := 4
	if opts.Style == "mbt" {
		tubesPerSide = 6
	}
	baseY := lay.hullBaseY + (lay.roofY-lay.hullBaseY)*0.66
	baseZ := lay.frontZ * 0.24

	for _, side := range []float64{-1, 1} {
		baseX := side * lay.halfW * 0.90
		// Mounting bracket plate.
		mats.steel.addBox(baseX, baseY, baseZ, 0.08, 0.16, 0.30)

		for i := 0; i < tubesPerSide; i++ {
			row := i / 3
			col := i % 3
			if tubesPerSide == 4 {
				row = i / 2
				col = i % 2
			}
			// Fan outward in azimuth and upward in elevation.
			yaw := side * (0.28 + float64(col)*0.16)
			pitch := 0.42 + float64(row)*0.18
			ox := baseX + side*0.04
			oy := baseY + (float64(row)-0.5)*0.09
			oz := baseZ + (float64(col)-0.5)*0.10

			tubeLen := 0.34
			tubeRad := 0.042
			// Build single tube along +Z then orient by pitch and yaw.
			dx := math.Sin(yaw) * math.Cos(pitch)
			dy := math.Sin(pitch)
			dz := math.Cos(yaw) * math.Cos(pitch)
			mtnktxAddOrientedCylinder(mats.steel, ox, oy, oz, ox+dx*tubeLen, oy+dy*tubeLen, oz+dz*tubeLen, tubeRad, tubeRad*1.08, 12)
			// Rubberized cap on mouth.
			mtnktxAddOrientedCylinder(mats.dark, ox+dx*tubeLen*0.95, oy+dy*tubeLen*0.95, oz+dz*tubeLen*0.95,
				ox+dx*(tubeLen+0.025), oy+dy*(tubeLen+0.025), oz+dz*(tubeLen+0.025), tubeRad*1.06, tubeRad*1.02, 12)
		}
	}
}

// mtnktxBuildERA builds reactive armor ERA bricks, WWII applique track plates, or sci-fi composite tiles.
func mtnktxBuildERA(opts mtnktxOptions, lay mtnktxLayout, rng *mtnktxRNG, mats *mtnktxMaterials) {
	yMid := lay.hullBaseY + (lay.roofY-lay.hullBaseY)*0.50
	hullH := lay.roofY - lay.hullBaseY

	switch opts.Style {
	case "wwii":
		// Bolted spare track-link applique armor strips along both turret flanks.
		for _, side := range []float64{-1, 1} {
			for i := 0; i < 5; i++ {
				t := float64(i) / 4.0
				z := lay.frontZ*0.18 - t*(lay.length*0.56)
				x := side * lay.halfW * (0.95 - 0.12*t)
				mats.era.addBox(x, yMid, z, 0.09, hullH*0.44, 0.22)
				// Track pin bolt ribs.
				mats.steel.addBox(x+side*0.048, yMid+hullH*0.14, z, 0.025, 0.035, 0.24)
				mats.steel.addBox(x+side*0.048, yMid-hullH*0.14, z, 0.025, 0.035, 0.24)
			}
		}
	case "scifi":
		// Beveled composite energy-armor plates along forward cheeks & flanks.
		for _, side := range []float64{-1, 1} {
			// Forward angled cheek plates.
			for i := 0; i < 3; i++ {
				frac := float64(i) / 2.0
				x := side * lay.halfW * (0.50 + 0.36*frac)
				z := lay.frontZ * (0.86 - 0.32*frac)
				ang := -side * 0.56
				mtnktxAddRotatedBoxY(mats.era, x, yMid, z, 0.32, hullH*0.42, 0.10, ang)
				mtnktxAddRotatedBoxY(mats.emissive, x+side*0.03, yMid-hullH*0.14, z+0.04, 0.24, 0.025, 0.03, ang)
			}
			// Side flank plates.
			for i := 0; i < 4; i++ {
				z := lay.frontZ*0.16 - float64(i)*lay.length*0.17
				x := side * lay.halfW * 1.02
				mats.era.addBox(x, yMid, z, 0.10, hullH*0.46, lay.length*0.14)
			}
		}
	default: // mbt
		// Angled wedge-mounted Kontakt/TUSK Explosive Reactive Armor (ERA) bricks on cheeks and flanks.
		for _, side := range []float64{-1, 1} {
			// Frontal wedge cheek ERA array (2 rows x 3 bricks).
			for row := 0; row < 2; row++ {
				ry := lay.hullBaseY + hullH*(0.32+float64(row)*0.34)
				for col := 0; col < 3; col++ {
					frac := (float64(col) + 0.5) / 3.0
					bx := side * lay.halfW * (0.28 + 0.64*frac)
					bz := lay.frontZ * (0.94 - 0.62*frac)
					yaw := -side * 0.68
					jitter := (rng.float64() - 0.5) * 0.012
					mtnktxAddRotatedBoxY(mats.era, bx+jitter, ry, bz, 0.34, hullH*0.28, 0.11, yaw)
					// Mounting bolt boss on brick face.
					mtnktxAddRotatedBoxY(mats.steel, bx+side*0.05, ry, bz+0.05, 0.06, 0.06, 0.04, yaw)
				}
			}
			// Side turret wall ERA brick skirt (5 bricks per flank).
			for i := 0; i < 5; i++ {
				t := (float64(i) + 0.5) / 5.0
				bz := lay.frontZ*0.08 - t*(lay.length*0.56)
				bx := side * lay.halfW * (0.99 - 0.06*t)
				mats.era.addBox(bx, yMid, bz, 0.11, hullH*0.48, lay.length*0.095)
				mats.steel.addBox(bx+side*0.06, yMid, bz, 0.025, 0.05, 0.05)
			}
		}
	}
}

// mtnktxBuildBustleRack builds the rear bustle stowage rack, stowage gear, and dual radio antennas.
func mtnktxBuildBustleRack(opts mtnktxOptions, lay mtnktxLayout, rng *mtnktxRNG, mats *mtnktxMaterials) {
	rackW := lay.width * 0.64
	rackD := lay.length * 0.17
	rackH := (lay.roofY - lay.hullBaseY) * 0.58
	rackY0 := lay.hullBaseY + (lay.roofY-lay.hullBaseY)*0.22
	rackY1 := rackY0 + rackH
	rackZ0 := lay.rearZ
	rackZ1 := lay.rearZ - rackD
	railR := 0.024

	// Tubular steel perimeter rails (top & bottom).
	mats.steel.addCylinderX(-rackW*0.5, rackW*0.5, rackY0, rackZ1, railR, 8, true)
	mats.steel.addCylinderX(-rackW*0.5, rackW*0.5, rackY1, rackZ1, railR, 8, true)
	for _, side := range []float64{-1, 1} {
		rx := side * rackW * 0.5
		mats.steel.addCylinderZ(rx, rackY0, rackZ1, rackZ0+0.06, railR, 8, true)
		mats.steel.addCylinderZ(rx, rackY1, rackZ1, rackZ0+0.06, railR, 8, true)
		mats.steel.addCylinderY(rx, rackZ1, rackY0, rackY1, railR, railR, 8, true)
	}
	// Intermediate vertical cage pickets & bottom floor slats.
	for i := 0; i < 5; i++ {
		px := -rackW*0.5 + rackW*float64(i)/4.0
		mats.steel.addCylinderY(px, rackZ1, rackY0, rackY1, railR*0.75, railR*0.75, 8, true)
		mats.steel.addCylinderZ(px, rackY0, rackZ1, rackZ0+0.04, railR*0.75, 8, true)
	}

	// Bustle stowage cargo (ammo boxes, rolled tarp / power cells, jerrycans).
	cargoZ := (rackZ0 + rackZ1) * 0.5
	jitterX := (rng.float64() - 0.5) * 0.08
	if opts.Style == "scifi" {
		// Twin armored energy capacitor canisters in the rear rack.
		for _, side := range []float64{-1, 1} {
			cx := side * rackW * 0.24
			mats.accent.addCylinderY(cx, cargoZ, rackY0+0.02, rackY1-0.04, rackD*0.34, rackD*0.34, 14, true)
			mats.emissive.addCylinderY(cx, cargoZ, rackY0+rackH*0.42, rackY0+rackH*0.56, rackD*0.355, rackD*0.355, 14, false)
		}
	} else {
		// Ammo crates & rolled canvas bedroll.
		mats.accent.addBox(-rackW*0.24+jitterX, rackY0+rackH*0.36, cargoZ, rackW*0.32, rackH*0.64, rackD*0.72)
		mats.dark.addBox(-rackW*0.24+jitterX, rackY0+rackH*0.70, cargoZ, rackW*0.34, 0.04, rackD*0.76)
		// Rolled canvas tarp cylinder.
		mats.accent.addCylinderX(rackW*0.02, rackW*0.42, rackY0+rackH*0.34, cargoZ, rackD*0.32, 14, true)
		// Straps around canvas roll.
		mats.dark.addCylinderX(rackW*0.10, rackW*0.14, rackY0+rackH*0.34, cargoZ, rackD*0.34, 14, true)
		mats.dark.addCylinderX(rackW*0.30, rackW*0.34, rackY0+rackH*0.34, cargoZ, rackD*0.34, 14, true)
	}

	// Dual rear whip radio antennas on spring-base mounts.
	antH := lay.height * 1.15
	for _, side := range []float64{-1, 1} {
		ax := side * lay.halfW * 0.62
		az := lay.rearZ * 0.86
		ay := lay.roofY
		mats.dark.addCylinderY(ax, az, ay, ay+0.12, 0.042, 0.032, 10, true)
		mats.steel.addCylinderY(ax, az, ay+0.12, ay+antH, 0.014, 0.006, 8, true)
		if opts.Style == "scifi" {
			mats.emissive.addCylinderY(ax, az, ay+antH-0.06, ay+antH+0.02, 0.018, 0.012, 10, true)
		}
	}
}

// mtnktxTransformAndMerge rotates all submeshes in src around X by rotX, translates by (tx, ty, tz),
// and appends the transformed geometry into dst.
func mtnktxTransformAndMerge(src, dst *mtnktxMaterials, rotX, tx, ty, tz float64) {
	c, s := math.Cos(rotX), math.Sin(rotX)
	srcAll := src.all()
	dstAll := dst.all()
	for idx := range srcAll {
		sm := srcAll[idx]
		dm := dstAll[idx]
		if len(sm.positions) == 0 {
			continue
		}
		base := uint32(len(dm.positions))
		for i, p := range sm.positions {
			py, pz := float64(p.Y), float64(p.Z)
			ry := py*c - pz*s
			rz := py*s + pz*c

			n := sm.normals[i]
			ny, nz := float64(n.Y), float64(n.Z)
			rny := ny*c - nz*s
			rnz := ny*s + nz*c
			nx, rny, rnz := mtnktxNormalize3(float64(n.X), rny, rnz)

			dm.positions = append(dm.positions, math3d.Vec3{
				X: float32(float64(p.X) + tx),
				Y: float32(ry + ty),
				Z: float32(rz + tz),
			})
			dm.normals = append(dm.normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(rny),
				Z: float32(rnz),
			})
			dm.uvs = append(dm.uvs, sm.uvs[i])
		}
		for _, triIdx := range sm.indices {
			dm.indices = append(dm.indices, base+triIdx)
		}
	}
}

func mtnktxGroundAssembly(mats *mtnktxMaterials) {
	minY := math.Inf(1)
	for _, sub := range mats.all() {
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
	for _, sub := range mats.all() {
		for i := range sub.positions {
			sub.positions[i].Y += shift
		}
	}
}

// mtnktxSubmesh accumulates vertices and triangles for a single material.
type mtnktxSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtnktxSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtnktxNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtnktxSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtnktxSubmesh) addQuad(p0, p1, p2, p3 [3]float64) {
	n := mtnktxFaceNormal(p0, p1, p2)
	i0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 1, 1)
	i3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mtnktxSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1})
	// -Z back
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0})
	// +X right
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1})
	// -X left
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0})
	// +Y top
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0})
	// -Y bottom
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1})
}

func mtnktxAddRotatedBoxY(m *mtnktxSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) [3]float64 {
		rx := lx*c + lz*s
		rz := -lx*s + lz*c
		return [3]float64{cx + rx, cy + ly, cz + rz}
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	m.addQuad(p001, p101, p111, p011)
	m.addQuad(p100, p000, p010, p110)
	m.addQuad(p101, p100, p110, p111)
	m.addQuad(p000, p001, p011, p010)
	m.addQuad(p011, p111, p110, p010)
	m.addQuad(p000, p100, p101, p001)
}

// mtnktxAddLoftedPolygon lofts a sequence of XZ polygon rings at heights ys with flat faceted side quads.
func mtnktxAddLoftedPolygon(m *mtnktxSubmesh, rings [][][2]float64, ys []float64, capBottom, capTop bool) {
	if len(rings) < 2 || len(rings) != len(ys) {
		return
	}
	n := len(rings[0])
	// Ensure rings are ordered clockwise when viewed from +Y so side quads face outward.
	for r := 0; r < len(rings)-1; r++ {
		y0, y1 := ys[r], ys[r+1]
		for i := 0; i < n; i++ {
			next := (i + 1) % n
			p0 := [3]float64{rings[r][i][0], y0, rings[r][i][1]}
			p1 := [3]float64{rings[r][next][0], y0, rings[r][next][1]}
			p2 := [3]float64{rings[r+1][next][0], y1, rings[r+1][next][1]}
			p3 := [3]float64{rings[r+1][i][0], y1, rings[r+1][i][1]}
			m.addQuad(p0, p1, p2, p3)
		}
	}
	if capBottom {
		mtnktxCapPolygonY(m, rings[0], ys[0], -1.0)
	}
	if capTop {
		mtnktxCapPolygonY(m, rings[len(rings)-1], ys[len(ys)-1], 1.0)
	}
}

func mtnktxCapPolygonY(m *mtnktxSubmesh, ring [][2]float64, y, normalSign float64) {
	if len(ring) < 3 {
		return
	}
	var cx, cz float64
	for _, p := range ring {
		cx += p[0]
		cz += p[1]
	}
	cx /= float64(len(ring))
	cz /= float64(len(ring))

	cIdx := m.addVertex(cx, y, cz, 0, normalSign, 0, 0.5, 0.5)
	vIdx := make([]uint32, len(ring))
	for i, p := range ring {
		vIdx[i] = m.addVertex(p[0], y, p[1], 0, normalSign, 0, 0.5+p[0]*0.2, 0.5+p[1]*0.2)
	}
	for i := 0; i < len(ring); i++ {
		next := (i + 1) % len(ring)
		if normalSign > 0 {
			m.addTri(cIdx, vIdx[i], vIdx[next])
		} else {
			m.addTri(cIdx, vIdx[next], vIdx[i])
		}
	}
}

func (m *mtnktxSubmesh) addCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int, capEnds bool) {
	if y1 < y0 {
		y0, y1 = y1, y0
		r0, r1 = r1, r0
	}
	dy := y1 - y0
	slope := (r0 - r1) / math.Max(dy, 1e-6)
	bRing := make([]uint32, segs+1)
	tRing := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		bRing[i] = m.addVertex(cx+ca*r0, y0, cz+sa*r0, ca, slope, sa, u, 0)
		tRing[i] = m.addVertex(cx+ca*r1, y1, cz+sa*r1, ca, slope, sa, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(bRing[i], tRing[i], tRing[i+1])
		m.addTri(bRing[i], tRing[i+1], bRing[i+1])
	}
	if capEnds {
		m.addDiscY(cx, y0, cz, r0, -1, segs)
		m.addDiscY(cx, y1, cz, r1, 1, segs)
	}
}

func (m *mtnktxSubmesh) addCylinderX(x0, x1, cy, cz, radius float64, segs int, capEnds bool) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	r0 := make([]uint32, segs+1)
	r1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		r0[i] = m.addVertex(x0, cy+sa*radius, cz+ca*radius, 0, sa, ca, 0, u)
		r1[i] = m.addVertex(x1, cy+sa*radius, cz+ca*radius, 0, sa, ca, 1, u)
	}
	for i := 0; i < segs; i++ {
		m.addTri(r0[i], r1[i+1], r0[i+1])
		m.addTri(r0[i], r1[i], r1[i+1])
	}
	if capEnds {
		m.addDiscX(x0, cy, cz, radius, -1, segs)
		m.addDiscX(x1, cy, cz, radius, 1, segs)
	}
}

func (m *mtnktxSubmesh) addCylinderZ(cx, cy, z0, z1, radius float64, segs int, capEnds bool) {
	m.addTaperedCylinderZ(cx, cy, z0, z1, radius, radius, segs, capEnds)
}

func (m *mtnktxSubmesh) addTaperedCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int, capEnds bool) {
	if z1 < z0 {
		z0, z1 = z1, z0
		r0, r1 = r1, r0
	}
	dz := z1 - z0
	slope := (r0 - r1) / math.Max(dz, 1e-6)
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = m.addVertex(cx+ca*r0, cy+sa*r0, z0, ca, sa, slope, u, 0)
		ring1[i] = m.addVertex(cx+ca*r1, cy+sa*r1, z1, ca, sa, slope, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring1[i+1], ring1[i])
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
	}
	if capEnds {
		m.addDiscZ(cx, cy, z0, r0, -1, segs)
		m.addDiscZ(cx, cy, z1, r1, 1, segs)
	}
}

func mtnktxAddOrientedCylinder(m *mtnktxSubmesh, x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int) {
	ax, ay, az := mtnktxNormalize3(x1-x0, y1-y0, z1-z0)
	// Pick perpendicular basis (u, v).
	ux, uy, uz := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		ux, uy, uz = 1.0, 0.0, 0.0
	}
	vx, vy, vz := mtnktxNormalize3(ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux)
	ux, uy, uz = mtnktxNormalize3(vy*az-vz*ay, vz*ax-vx*az, vx*ay-vy*ax)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ux*ca + vx*sa
		ny := uy*ca + vy*sa
		nz := uz*ca + vz*sa
		ring0[i] = m.addVertex(x0+nx*r0, y0+ny*r0, z0+nz*r0, nx, ny, nz, u, 0)
		ring1[i] = m.addVertex(x1+nx*r1, y1+ny*r1, z1+nz*r1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring1[i+1], ring1[i])
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
	}
	// Cap ends.
	c0 := m.addVertex(x0, y0, z0, -ax, -ay, -az, 0.5, 0.5)
	c1 := m.addVertex(x1, y1, z1, ax, ay, az, 0.5, 0.5)
	cap0 := make([]uint32, segs)
	cap1 := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ux*ca + vx*sa
		ny := uy*ca + vy*sa
		nz := uz*ca + vz*sa
		cap0[i] = m.addVertex(x0+nx*r0, y0+ny*r0, z0+nz*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		cap1[i] = m.addVertex(x1+nx*r1, y1+ny*r1, z1+nz*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		m.addTri(c0, cap0[next], cap0[i])
		m.addTri(c1, cap1[i], cap1[next])
	}
}

func (m *mtnktxSubmesh) addDiscY(cx, cy, cz, radius, normalSign float64, segs int) {
	ny := 1.0
	if normalSign < 0 {
		ny = -1.0
	}
	cIdx := m.addVertex(cx, cy, cz, 0, ny, 0, 0.5, 0.5)
	ring := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring[i] = m.addVertex(cx+ca*radius, cy, cz+sa*radius, 0, ny, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		if ny > 0 {
			m.addTri(cIdx, ring[next], ring[i])
		} else {
			m.addTri(cIdx, ring[i], ring[next])
		}
	}
}

func (m *mtnktxSubmesh) addDiscX(cx, cy, cz, radius, normalSign float64, segs int) {
	nx := 1.0
	if normalSign < 0 {
		nx = -1.0
	}
	cIdx := m.addVertex(cx, cy, cz, nx, 0, 0, 0.5, 0.5)
	ring := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring[i] = m.addVertex(cx, cy+sa*radius, cz+ca*radius, nx, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		if nx > 0 {
			m.addTri(cIdx, ring[next], ring[i])
		} else {
			m.addTri(cIdx, ring[i], ring[next])
		}
	}
}

func (m *mtnktxSubmesh) addDiscZ(cx, cy, cz, radius, normalSign float64, segs int) {
	nz := 1.0
	if normalSign < 0 {
		nz = -1.0
	}
	cIdx := m.addVertex(cx, cy, cz, 0, 0, nz, 0.5, 0.5)
	ring := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring[i] = m.addVertex(cx+ca*radius, cy+sa*radius, cz, 0, 0, nz, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		if nz > 0 {
			m.addTri(cIdx, ring[i], ring[next])
		} else {
			m.addTri(cIdx, ring[next], ring[i])
		}
	}
}

func mtnktxFaceNormal(p0, p1, p2 [3]float64) [3]float64 {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mtnktxNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
	return [3]float64{nx, ny, nz}
}

func mtnktxClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type mtnktxRNG struct {
	state uint64
}

func mtnktxNewRNG(seed int64) *mtnktxRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mtnktxRNG{state: s}
}

func (r *mtnktxRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtnktxRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mtnktxNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtnktxIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtnktxCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mtnktxWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtankturret-*.tmp")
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
