package meshtu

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
	mtrbjStyleTurbofan = "turbofan"
	mtrbjStyleFighter  = "fighter"
	mtrbjStylePlasma   = "plasma"

	mtrbjMountPylon = "pylon"
	mtrbjMountStand = "stand"

	mtrbjMatDefault   = "default"
	mtrbjMatAirline   = "airline"
	mtrbjMatStealth   = "stealth"
	mtrbjMatTitanium  = "titanium"
	mtrbjMatWeathered = "weathered"
	mtrbjMatScifi     = "scifi"

	mtrbjDefaultStyle    = mtrbjStyleTurbofan
	mtrbjDefaultMount    = mtrbjMountPylon
	mtrbjDefaultMaterial = mtrbjMatDefault
	mtrbjDefaultBlades   = 18
	mtrbjDefaultLit      = false
	mtrbjDefaultSeed     = int64(1)

	mtrbjMinLength   = 1.0
	mtrbjMaxLength   = 18.0
	mtrbjMinDiameter = 0.4
	mtrbjMaxDiameter = 8.0
	mtrbjMinBlades   = 6
	mtrbjMaxBlades   = 48
)

var MeshturbinejetCommand = &clikit.Command{
	Name:    "meshturbinejet",
	Summary: "Generate procedural aircraft and sci-fi jet turbine engine GLBs (turbofan, fighter, plasma)",
	Define:  mtrbjDefine,
}

type mtrbjOptions struct {
	Style    string
	Length   float64
	Diameter float64
	Blades   int
	Mount    string
	Material string
	Lit      bool
	Seed     int64
}

type mtrbjReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Length      float64    `json:"length"`
	Diameter    float64    `json:"diameter"`
	Blades      int        `json:"blades"`
	Mount       string     `json:"mount"`
	Material    string     `json:"material"`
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

type mtrbjResult struct {
	clikit.Result
	mtrbjReport
}

func mtrbjDefaultDimensions(style string) (length, diameter float64) {
	switch style {
	case mtrbjStyleFighter:
		return 5.2, 1.25
	case mtrbjStylePlasma:
		return 4.8, 2.1
	default: // turbofan
		return 4.6, 2.6
	}
}

func mtrbjResolveMaterial(style, mat string) string {
	if mat != "" && mat != mtrbjMatDefault {
		return mat
	}
	switch style {
	case mtrbjStyleFighter:
		return mtrbjMatStealth
	case mtrbjStylePlasma:
		return mtrbjMatScifi
	default:
		return mtrbjMatAirline
	}
}

func mtrbjDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		diameter float64
		blades   int
		mount    string
		material string
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtrbjDefaultStyle, "engine `style`: turbofan, fighter, or plasma")
	fs.Float64Var(&length, "length", 0, "engine `length` in meters (0 uses style default; or 1.0..18.0)")
	fs.Float64Var(&diameter, "diameter", 0, "nacelle outer `diameter` in meters (0 uses style default; or 0.4..8.0)")
	fs.IntVar(&blades, "blades", mtrbjDefaultBlades, "compressor fan blade `count` (6..48)")
	fs.StringVar(&mount, "mount", mtrbjDefaultMount, "mounting `structure`: pylon or stand")
	fs.StringVar(&material, "material", mtrbjDefaultMaterial, "material `preset`: default, airline, stealth, titanium, weathered, or scifi")
	fs.BoolVar(&lit, "lit", mtrbjDefaultLit, "enable glowing afterburner or plasma exhaust core")
	fs.Int64Var(&seed, "seed", mtrbjDefaultSeed, "deterministic PRNG `seed` for plumbing, fasteners, and trim variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh turbinejet takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh turbinejet needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mtrbjStyleTurbofan, mtrbjStyleFighter, mtrbjStylePlasma:
		default:
			return clikit.Usagef("-style must be turbofan, fighter, or plasma, got %q", style)
		}

		if !mtrbjIsFinite(length) || (length != 0 && (length < mtrbjMinLength || length > mtrbjMaxLength)) {
			return clikit.Usagef("-length must be 0 or in [%.1f, %.1f], got %v", mtrbjMinLength, mtrbjMaxLength, length)
		}
		if !mtrbjIsFinite(diameter) || (diameter != 0 && (diameter < mtrbjMinDiameter || diameter > mtrbjMaxDiameter)) {
			return clikit.Usagef("-diameter must be 0 or in [%.1f, %.1f], got %v", mtrbjMinDiameter, mtrbjMaxDiameter, diameter)
		}
		if blades < mtrbjMinBlades || blades > mtrbjMaxBlades {
			return clikit.Usagef("-blades must be in [%d, %d], got %d", mtrbjMinBlades, mtrbjMaxBlades, blades)
		}

		mount = strings.ToLower(strings.TrimSpace(mount))
		switch mount {
		case mtrbjMountPylon, mtrbjMountStand:
		default:
			return clikit.Usagef("-mount must be pylon or stand, got %q", mount)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case mtrbjMatDefault, mtrbjMatAirline, mtrbjMatStealth, mtrbjMatTitanium, mtrbjMatWeathered, mtrbjMatScifi:
		default:
			return clikit.Usagef("-material must be default, airline, stealth, titanium, weathered, or scifi, got %q", material)
		}

		opts := mtrbjOptions{
			Style:    style,
			Length:   length,
			Diameter: diameter,
			Blades:   blades,
			Mount:    mount,
			Material: material,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mtrbjWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrbjResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshturbinejet"},
			mtrbjReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2fm, diameter=%.2fm, blades=%d, mount=%s, material=%s, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Diameter, rep.Blades, rep.Mount, rep.Material, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mtrbjMaterials struct {
	nacelle   *mtrbjSubmesh // Outer nacelle cowling, aerodynamic panels, thruster armor
	intakeLip *mtrbjSubmesh // Polished leading edge intake ring, bolted flanges, hub collars
	darkMetal *mtrbjSubmesh // Inner acoustic liner, core casing, exhaust duct, structural spine
	blades    *mtrbjSubmesh // Swept compressor fan blades, stator vanes, variable nozzle petals
	plumbing  *mtrbjSubmesh // Fuel/hydraulic manifolds, actuator rods, containment coils
	accent    *mtrbjSubmesh // Livery stripes, spinner spiral, hazard bands, trim rings
	mount     *mtrbjSubmesh // Overhead wing pylon or rolling maintenance stand cradle
	coreGlow  *mtrbjSubmesh // Afterburner flameholder, plasma core rings, exhaust plume
}

type mtrbjPalette struct {
	nacelleColor   math3d.Vec4
	nacelleRough   float32
	nacelleMetal   float32
	lipColor       math3d.Vec4
	lipRough       float32
	lipMetal       float32
	darkColor      math3d.Vec4
	darkRough      float32
	darkMetal      float32
	bladeColor     math3d.Vec4
	bladeRough     float32
	bladeMetal     float32
	plumbingColor  math3d.Vec4
	plumbingRough  float32
	plumbingMetal  float32
	accentColor    math3d.Vec4
	accentRough    float32
	accentMetal    float32
	mountColor     math3d.Vec4
	mountRough     float32
	mountMetal     float32
	coreBaseOff    math3d.Vec4
	coreBaseOn     math3d.Vec4
	coreEmissiveOn math3d.Vec3
}

func mtrbjSelectPalette(style, matPreset string) mtrbjPalette {
	var p mtrbjPalette
	switch matPreset {
	case mtrbjMatStealth:
		p = mtrbjPalette{
			nacelleColor:  math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.27, W: 1.0},
			nacelleRough:  0.52,
			nacelleMetal:  0.35,
			lipColor:      math3d.Vec4{X: 0.42, Y: 0.45, Z: 0.49, W: 1.0},
			lipRough:      0.34,
			lipMetal:      0.86,
			darkColor:     math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1.0},
			darkRough:     0.58,
			darkMetal:     0.72,
			bladeColor:    math3d.Vec4{X: 0.28, Y: 0.30, Z: 0.33, W: 1.0},
			bladeRough:    0.30,
			bladeMetal:    0.90,
			plumbingColor: math3d.Vec4{X: 0.54, Y: 0.48, Z: 0.38, W: 1.0},
			plumbingRough: 0.36,
			plumbingMetal: 0.88,
			accentColor:   math3d.Vec4{X: 0.56, Y: 0.58, Z: 0.60, W: 1.0},
			accentRough:   0.46,
			accentMetal:   0.20,
			mountColor:    math3d.Vec4{X: 0.26, Y: 0.28, Z: 0.30, W: 1.0},
			mountRough:    0.55,
			mountMetal:    0.45,
		}
	case mtrbjMatTitanium:
		p = mtrbjPalette{
			nacelleColor:  math3d.Vec4{X: 0.68, Y: 0.70, Z: 0.73, W: 1.0},
			nacelleRough:  0.28,
			nacelleMetal:  0.90,
			lipColor:      math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.90, W: 1.0},
			lipRough:      0.16,
			lipMetal:      0.96,
			darkColor:     math3d.Vec4{X: 0.20, Y: 0.21, Z: 0.23, W: 1.0},
			darkRough:     0.44,
			darkMetal:     0.82,
			bladeColor:    math3d.Vec4{X: 0.36, Y: 0.39, Z: 0.43, W: 1.0},
			bladeRough:    0.26,
			bladeMetal:    0.92,
			plumbingColor: math3d.Vec4{X: 0.76, Y: 0.56, Z: 0.32, W: 1.0},
			plumbingRough: 0.28,
			plumbingMetal: 0.92,
			accentColor:   math3d.Vec4{X: 0.82, Y: 0.24, Z: 0.14, W: 1.0},
			accentRough:   0.32,
			accentMetal:   0.18,
			mountColor:    math3d.Vec4{X: 0.76, Y: 0.58, Z: 0.14, W: 1.0},
			mountRough:    0.42,
			mountMetal:    0.35,
		}
	case mtrbjMatWeathered:
		p = mtrbjPalette{
			nacelleColor:  math3d.Vec4{X: 0.36, Y: 0.38, Z: 0.34, W: 1.0},
			nacelleRough:  0.68,
			nacelleMetal:  0.30,
			lipColor:      math3d.Vec4{X: 0.56, Y: 0.57, Z: 0.55, W: 1.0},
			lipRough:      0.46,
			lipMetal:      0.78,
			darkColor:     math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.13, W: 1.0},
			darkRough:     0.72,
			darkMetal:     0.64,
			bladeColor:    math3d.Vec4{X: 0.26, Y: 0.27, Z: 0.27, W: 1.0},
			bladeRough:    0.48,
			bladeMetal:    0.82,
			plumbingColor: math3d.Vec4{X: 0.48, Y: 0.37, Z: 0.27, W: 1.0},
			plumbingRough: 0.54,
			plumbingMetal: 0.76,
			accentColor:   math3d.Vec4{X: 0.78, Y: 0.58, Z: 0.16, W: 1.0},
			accentRough:   0.62,
			accentMetal:   0.12,
			mountColor:    math3d.Vec4{X: 0.54, Y: 0.36, Z: 0.16, W: 1.0},
			mountRough:    0.66,
			mountMetal:    0.40,
		}
	case mtrbjMatScifi:
		p = mtrbjPalette{
			nacelleColor:  math3d.Vec4{X: 0.80, Y: 0.83, Z: 0.87, W: 1.0},
			nacelleRough:  0.26,
			nacelleMetal:  0.22,
			lipColor:      math3d.Vec4{X: 0.30, Y: 0.34, Z: 0.40, W: 1.0},
			lipRough:      0.24,
			lipMetal:      0.88,
			darkColor:     math3d.Vec4{X: 0.12, Y: 0.14, Z: 0.18, W: 1.0},
			darkRough:     0.42,
			darkMetal:     0.78,
			bladeColor:    math3d.Vec4{X: 0.38, Y: 0.44, Z: 0.52, W: 1.0},
			bladeRough:    0.22,
			bladeMetal:    0.92,
			plumbingColor: math3d.Vec4{X: 0.78, Y: 0.54, Z: 0.26, W: 1.0},
			plumbingRough: 0.24,
			plumbingMetal: 0.94,
			accentColor:   math3d.Vec4{X: 0.12, Y: 0.66, Z: 0.86, W: 1.0},
			accentRough:   0.26,
			accentMetal:   0.30,
			mountColor:    math3d.Vec4{X: 0.24, Y: 0.28, Z: 0.34, W: 1.0},
			mountRough:    0.44,
			mountMetal:    0.62,
		}
	default: // airline
		p = mtrbjPalette{
			nacelleColor:  math3d.Vec4{X: 0.92, Y: 0.93, Z: 0.95, W: 1.0},
			nacelleRough:  0.20,
			nacelleMetal:  0.10,
			lipColor:      math3d.Vec4{X: 0.82, Y: 0.85, Z: 0.88, W: 1.0},
			lipRough:      0.16,
			lipMetal:      0.95,
			darkColor:     math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.20, W: 1.0},
			darkRough:     0.54,
			darkMetal:     0.68,
			bladeColor:    math3d.Vec4{X: 0.26, Y: 0.29, Z: 0.33, W: 1.0},
			bladeRough:    0.26,
			bladeMetal:    0.88,
			plumbingColor: math3d.Vec4{X: 0.70, Y: 0.72, Z: 0.74, W: 1.0},
			plumbingRough: 0.30,
			plumbingMetal: 0.90,
			accentColor:   math3d.Vec4{X: 0.08, Y: 0.24, Z: 0.56, W: 1.0},
			accentRough:   0.24,
			accentMetal:   0.14,
			mountColor:    math3d.Vec4{X: 0.84, Y: 0.66, Z: 0.12, W: 1.0},
			mountRough:    0.38,
			mountMetal:    0.30,
		}
	}

	switch style {
	case mtrbjStylePlasma:
		p.coreBaseOff = math3d.Vec4{X: 0.10, Y: 0.22, Z: 0.30, W: 1.0}
		p.coreBaseOn = math3d.Vec4{X: 0.38, Y: 0.88, Z: 1.00, W: 1.0}
		p.coreEmissiveOn = math3d.Vec3{X: 0.45, Y: 2.40, Z: 3.60}
	case mtrbjStyleFighter:
		p.coreBaseOff = math3d.Vec4{X: 0.22, Y: 0.16, Z: 0.14, W: 1.0}
		p.coreBaseOn = math3d.Vec4{X: 1.00, Y: 0.62, Z: 0.24, W: 1.0}
		p.coreEmissiveOn = math3d.Vec3{X: 3.40, Y: 1.55, Z: 0.45}
	default: // turbofan
		p.coreBaseOff = math3d.Vec4{X: 0.20, Y: 0.19, Z: 0.18, W: 1.0}
		p.coreBaseOn = math3d.Vec4{X: 1.00, Y: 0.56, Z: 0.20, W: 1.0}
		p.coreEmissiveOn = math3d.Vec3{X: 2.60, Y: 1.10, Z: 0.28}
	}
	return p
}

func mtrbjMaterialDefs(style, matPreset string, lit bool, mats *mtrbjMaterials) []struct {
	sub *mtrbjSubmesh
	mat scenemodel.Material
} {
	pal := mtrbjSelectPalette(style, matPreset)
	coreBase := pal.coreBaseOff
	var coreEmissive math3d.Vec3
	if lit {
		coreBase = pal.coreBaseOn
		coreEmissive = pal.coreEmissiveOn
	}

	return []struct {
		sub *mtrbjSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.nacelle,
			mat: scenemodel.Material{
				Name:        "turbine_nacelle",
				DoubleSided: true,
				BaseColor:   pal.nacelleColor,
				Roughness:   pal.nacelleRough,
				Metallic:    pal.nacelleMetal,
			},
		},
		{
			sub: mats.intakeLip,
			mat: scenemodel.Material{
				Name:        "turbine_intake_lip",
				DoubleSided: true,
				BaseColor:   pal.lipColor,
				Roughness:   pal.lipRough,
				Metallic:    pal.lipMetal,
			},
		},
		{
			sub: mats.darkMetal,
			mat: scenemodel.Material{
				Name:        "turbine_core_casing",
				DoubleSided: true,
				BaseColor:   pal.darkColor,
				Roughness:   pal.darkRough,
				Metallic:    pal.darkMetal,
			},
		},
		{
			sub: mats.blades,
			mat: scenemodel.Material{
				Name:      "turbine_fan_blades",
				BaseColor: pal.bladeColor,
				Roughness: pal.bladeRough,
				Metallic:  pal.bladeMetal,
			},
		},
		{
			sub: mats.plumbing,
			mat: scenemodel.Material{
				Name:      "turbine_plumbing_manifold",
				BaseColor: pal.plumbingColor,
				Roughness: pal.plumbingRough,
				Metallic:  pal.plumbingMetal,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:        "turbine_accent_trim",
				DoubleSided: true,
				BaseColor:   pal.accentColor,
				Roughness:   pal.accentRough,
				Metallic:    pal.accentMetal,
			},
		},
		{
			sub: mats.mount,
			mat: scenemodel.Material{
				Name:      "turbine_mount_structure",
				BaseColor: pal.mountColor,
				Roughness: pal.mountRough,
				Metallic:  pal.mountMetal,
			},
		},
		{
			sub: mats.coreGlow,
			mat: scenemodel.Material{
				Name:      "turbine_afterburner_core",
				BaseColor: coreBase,
				Roughness: 0.22,
				Metallic:  0.18,
				Emissive:  coreEmissive,
			},
		},
	}
}

func mtrbjBuild(opts mtrbjOptions) (*scenemodel.Built, mtrbjReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mtrbjDefaultStyle
	}
	switch style {
	case mtrbjStyleTurbofan, mtrbjStyleFighter, mtrbjStylePlasma:
	default:
		return nil, mtrbjReport{}, fmt.Errorf("gen mesh turbinejet: unsupported style %q", opts.Style)
	}

	defLen, defDiam := mtrbjDefaultDimensions(style)
	length := opts.Length
	if length == 0 {
		length = defLen
	}
	diameter := opts.Diameter
	if diameter == 0 {
		diameter = defDiam
	}
	blades := opts.Blades
	if blades == 0 {
		blades = mtrbjDefaultBlades
	}
	mount := strings.ToLower(strings.TrimSpace(opts.Mount))
	if mount == "" {
		mount = mtrbjDefaultMount
	}
	matPreset := strings.ToLower(strings.TrimSpace(opts.Material))
	if matPreset == "" {
		matPreset = mtrbjDefaultMaterial
	}

	if !mtrbjIsFinite(length) || length < mtrbjMinLength || length > mtrbjMaxLength {
		return nil, mtrbjReport{}, fmt.Errorf("gen mesh turbinejet: length out of range: %v", length)
	}
	if !mtrbjIsFinite(diameter) || diameter < mtrbjMinDiameter || diameter > mtrbjMaxDiameter {
		return nil, mtrbjReport{}, fmt.Errorf("gen mesh turbinejet: diameter out of range: %v", diameter)
	}
	if blades < mtrbjMinBlades || blades > mtrbjMaxBlades {
		return nil, mtrbjReport{}, fmt.Errorf("gen mesh turbinejet: blades out of range: %d", blades)
	}
	switch mount {
	case mtrbjMountPylon, mtrbjMountStand:
	default:
		return nil, mtrbjReport{}, fmt.Errorf("gen mesh turbinejet: unsupported mount %q", opts.Mount)
	}
	switch matPreset {
	case mtrbjMatDefault, mtrbjMatAirline, mtrbjMatStealth, mtrbjMatTitanium, mtrbjMatWeathered, mtrbjMatScifi:
	default:
		return nil, mtrbjReport{}, fmt.Errorf("gen mesh turbinejet: unsupported material %q", opts.Material)
	}

	resolvedMat := mtrbjResolveMaterial(style, matPreset)

	mats := &mtrbjMaterials{
		nacelle:   &mtrbjSubmesh{},
		intakeLip: &mtrbjSubmesh{},
		darkMetal: &mtrbjSubmesh{},
		blades:    &mtrbjSubmesh{},
		plumbing:  &mtrbjSubmesh{},
		accent:    &mtrbjSubmesh{},
		mount:     &mtrbjSubmesh{},
		coreGlow:  &mtrbjSubmesh{},
	}
	rng := mtrbjNewRNG(opts.Seed)

	radius := diameter * 0.5
	switch style {
	case mtrbjStyleTurbofan:
		mtrbjBuildTurbofan(mats, length, radius, blades, mount, opts.Lit, rng)
	case mtrbjStyleFighter:
		mtrbjBuildFighter(mats, length, radius, blades, mount, opts.Lit, rng)
	case mtrbjStylePlasma:
		mtrbjBuildPlasma(mats, length, radius, blades, mount, opts.Lit, rng)
	}

	mtrbjCenterAndGround(mats)

	matDefs := mtrbjMaterialDefs(style, resolvedMat, opts.Lit, mats)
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
	node := scene3d.NewNode("turbine_jet")
	if err := root.AddChild(node); err != nil {
		return nil, mtrbjReport{}, fmt.Errorf("gen mesh turbinejet: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"turbine_jet": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "turbine_jet",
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

	rep := mtrbjReport{
		Style:       style,
		Length:      length,
		Diameter:    diameter,
		Blades:      blades,
		Mount:       mount,
		Material:    resolvedMat,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mtrbjCleanVec3(bMin),
		BoundsMax:   mtrbjCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtrbjWriteGLB(outPath string, opts mtrbjOptions) (mtrbjReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtrbjReport{}, errors.New("gen mesh turbinejet: output path is required")
	}
	built, rep, err := mtrbjBuild(opts)
	if err != nil {
		return mtrbjReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtrbjReport{}, fmt.Errorf("gen mesh turbinejet: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtrbjReport{}, fmt.Errorf("gen mesh turbinejet: mkdir: %w", err)
	}
	if err := mtrbjWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtrbjReport{}, fmt.Errorf("gen mesh turbinejet: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// mtrbjBuildTurbofan constructs a commercial high-bypass turbofan engine pod:
// curved intake nacelle lip, outer aerodynamic cowl with thrust-reverser louvers,
// spiral nose spinner, wide-chord swept fan blades, stator guide vanes,
// protruding core exhaust nozzle with variable petals, belly plumbing manifolds,
// and either an overhead wing-mount pylon or a rolling maintenance cradle.
func mtrbjBuildTurbofan(mats *mtrbjMaterials, length, radius float64, blades int, mount string, lit bool, rng *mtrbjRNG) {
	const segs = 36
	halfL := length * 0.5
	zFront := halfL
	zBack := -halfL

	// 1. Curved intake nacelle lip (polished metal leading edge torus/revolve).
	zLipStart := zFront
	zLipEnd := zFront - length*0.09
	lipProfile := [][2]float64{
		{zLipEnd, radius * 0.965},
		{zFront - length*0.045, radius * 0.935},
		{zFront - length*0.014, radius * 0.895},
		{zLipStart, radius * 0.845},
		{zFront - length*0.012, radius * 0.795},
		{zFront - length*0.045, radius * 0.785},
		{zLipEnd, radius * 0.790},
	}
	mtrbjAddRevolveOpen(mats.intakeLip, lipProfile, segs, false)

	// 2. Outer aerodynamic nacelle cowl (from lip back to bypass exit).
	zBypassExit := zFront - length*0.68
	cowlProfile := [][2]float64{
		{zLipEnd, radius * 0.965},
		{zFront - length*0.18, radius * 1.000},
		{zFront - length*0.34, radius * 0.992},
		{zFront - length*0.50, radius * 0.940},
		{zBypassExit, radius * 0.825},
		{zBypassExit, radius * 0.775},
		{zFront - length*0.50, radius * 0.790},
	}
	mtrbjAddRevolveOpen(mats.nacelle, cowlProfile, segs, false)

	// 3. Inner acoustic duct barrel (dark composite liner).
	innerProfile := [][2]float64{
		{zLipEnd, radius * 0.790},
		{zFront - length*0.26, radius * 0.792},
		{zFront - length*0.48, radius * 0.780},
		{zBypassExit, radius * 0.775},
	}
	mtrbjAddRevolveOpen(mats.darkMetal, innerProfile, segs, true)

	// 4. Airline livery accent bands and thrust reverser cowl seam ring.
	mtrbjAddBandRing(mats.accent, zFront-length*0.24, zFront-length*0.31, radius*1.003, radius*1.000, segs)
	mtrbjAddBandRing(mats.darkMetal, zFront-length*0.47, zFront-length*0.495, radius*0.955, radius*0.946, segs)

	// Thrust reverser vent louvers along port and starboard mid-aft cowl.
	louverCount := 7
	for side := -1.0; side <= 1.0; side += 2.0 {
		for i := 0; i < louverCount; i++ {
			ang := side*(0.42+float64(i)*0.11) + math.Pi*0.5
			if side < 0 {
				ang = math.Pi - (0.42 + float64(i)*0.11) - math.Pi*0.5
			}
			// Place around +/- X flanks.
			az := float64(i-louverCount/2) * 0.14
			if side < 0 {
				az = math.Pi + az
			}
			rMid := radius * 0.935
			z0 := zFront - length*0.52
			z1 := zFront - length*0.59
			p0 := mtrbjV3(math.Cos(az)*rMid, math.Sin(az)*rMid, z0)
			p1 := mtrbjV3(math.Cos(az)*rMid*0.97, math.Sin(az)*rMid*0.97, z1)
			mats.darkMetal.addCylinder(p0, p1, radius*0.016, radius*0.014, 6, true, true)
			_ = ang
		}
	}

	// 5. Spiral nose spinner cone + rotor hub.
	zFan := zFront - length*0.22
	zSpinnerTip := zFront - length*0.03
	hubR := radius * 0.25
	mtrbjAddSpinnerWithSpiral(mats.darkMetal, mats.accent, mats.intakeLip, zFan, zSpinnerTip, hubR, segs, rng)

	// 6. Angled wide-chord compressor fan blades + rear outlet guide vanes (OGVs).
	phase := rng.float64() * 2.0 * math.Pi
	mtrbjAddFanBlades(mats.blades, mats.intakeLip, zFan, hubR*0.92, radius*0.775, blades, length*0.068, 0.56, 0.24, phase)
	mtrbjAddStatorVanes(mats.darkMetal, zFan-length*0.13, hubR*1.12, radius*0.775, blades+4, length*0.040, -0.22)

	// 7. Inner core cowl (hot section) protruding aft of bypass duct + tailcone plug.
	zCoreExit := zBack + length*0.14
	coreProfile := [][2]float64{
		{zFront - length*0.36, radius * 0.44},
		{zBypassExit, radius * 0.52},
		{zCoreExit + length*0.06, radius * 0.44},
		{zCoreExit, radius * 0.36},
	}
	mtrbjAddRevolveOpen(mats.darkMetal, coreProfile, segs, false)
	// Polished thermal flange ring around core exit.
	mtrbjAddBandRing(mats.intakeLip, zBypassExit-length*0.02, zBypassExit-length*0.055, radius*0.528, radius*0.515, segs)

	// Exhaust plug / central tailcone protruding to zBack.
	plugProfile := [][2]float64{
		{zCoreExit + length*0.04, radius * 0.22},
		{zCoreExit - length*0.04, radius * 0.14},
		{zBack, radius * 0.018},
	}
	mtrbjAddRevolveOpen(mats.intakeLip, plugProfile, 24, false)
	mats.intakeLip.addCylinder(mtrbjV3(0, 0, zBack+length*0.01), mtrbjV3(0, 0, zBack), radius*0.022, radius*0.004, 12, false, true)

	// 8. Variable exhaust chevron petals around core nozzle.
	mtrbjAddExhaustPetals(mats.blades, mats.plumbing, zCoreExit+length*0.03, zCoreExit-length*0.05, radius*0.37, radius*0.32, 14, 0.05, true)

	// 9. Inner turbine glow & exhaust core.
	mtrbjAddCoreGlow(mats.coreGlow, zCoreExit+length*0.08, zCoreExit-length*0.03, radius*0.29, radius*0.21, lit, false)

	// 10. Exterior accessory gearbox & belly/flank fuel/hydraulic plumbing manifolds.
	mtrbjAddPlumbingManifolds(mats.plumbing, mats.darkMetal, zFront-length*0.24, zBypassExit+length*0.04, radius*0.99, radius*0.84, 3, true, rng)

	// 11. Mounting pylon or maintenance stand cradle.
	if mount == mtrbjMountStand {
		mtrbjAddMaintenanceStand(mats.mount, mats.darkMetal, mats.intakeLip, length*0.56, radius*1.04, zFront-length*0.36)
	} else {
		mtrbjAddWingPylon(mats.mount, mats.intakeLip, mats.darkMetal, length, radius, zFront-length*0.18, zCoreExit+length*0.02)
	}
}

// mtrbjBuildFighter constructs a military afterburning fighter jet turbine:
// sharp supersonic intake lip, ribbed multi-stage compressor casing,
// dense exterior fuel/hydraulic plumbing manifolds, variable convergent-divergent
// "turkey feather" exhaust nozzle petals with actuator rods, annular flameholders,
// and intense afterburner glow when -lit is enabled.
func mtrbjBuildFighter(mats *mtrbjMaterials, length, radius float64, blades int, mount string, lit bool, rng *mtrbjRNG) {
	const segs = 32
	halfL := length * 0.5
	zFront := halfL
	zBack := -halfL

	// 1. Sharp chamfered supersonic intake lip.
	zLipEnd := zFront - length*0.06
	lipProfile := [][2]float64{
		{zLipEnd, radius * 0.94},
		{zFront - length*0.018, radius * 0.91},
		{zFront, radius * 0.86},
		{zFront - length*0.015, radius * 0.82},
		{zLipEnd, radius * 0.83},
	}
	mtrbjAddRevolveOpen(mats.intakeLip, lipProfile, segs, false)

	// 2. Multi-stage axial compressor & combustor barrel + afterburner shroud.
	zNozzleStart := zBack + length*0.18
	casingProfile := [][2]float64{
		{zLipEnd, radius * 0.94},
		{zFront - length*0.24, radius * 0.98},
		{zFront - length*0.44, radius * 0.90},
		{zFront - length*0.58, radius * 0.97},
		{zNozzleStart, radius * 0.95},
		{zNozzleStart, radius * 0.83},
		{zLipEnd, radius * 0.83},
	}
	mtrbjAddRevolveOpen(mats.nacelle, casingProfile, segs, false)

	// Inner compressor / afterburner liner.
	innerProfile := [][2]float64{
		{zLipEnd, radius * 0.83},
		{zFront - length*0.40, radius * 0.78},
		{zNozzleStart, radius * 0.81},
		{zBack + length*0.05, radius * 0.72},
	}
	mtrbjAddRevolveOpen(mats.darkMetal, innerProfile, segs, true)

	// Bolted structural reinforcement flange rings along the barrel.
	flangeFracs := []float64{0.14, 0.28, 0.42, 0.56, 0.70, 0.81}
	for _, f := range flangeFracs {
		zf := zFront - length*f
		rF := radius * 0.985
		if f > 0.35 && f < 0.52 {
			rF = radius * 0.935
		}
		mtrbjAddBandRing(mats.intakeLip, zf+length*0.010, zf-length*0.010, rF+radius*0.032, rF+radius*0.032, segs)
		// Circumferential bolt heads on flange.
		for b := 0; b < 12; b++ {
			ang := float64(b) * 2.0 * math.Pi / 12.0
			bx := math.Cos(ang) * (rF + radius*0.022)
			by := math.Sin(ang) * (rF + radius*0.022)
			mats.darkMetal.addCylinder(
				mtrbjV3(bx, by, zf+length*0.016),
				mtrbjV3(bx, by, zf-length*0.016),
				radius*0.014, radius*0.014, 6, true, true,
			)
		}
	}

	// Tactical squadron accent band near intake.
	mtrbjAddBandRing(mats.accent, zFront-length*0.08, zFront-length*0.125, radius*0.968, radius*0.976, segs)

	// 3. Pointed titanium spinner cone with spiral marker + compressor blades & inlet guide vanes.
	zFan := zFront - length*0.14
	zSpinnerTip := zFront - length*0.015
	hubR := radius * 0.28
	mtrbjAddSpinnerWithSpiral(mats.darkMetal, mats.accent, mats.intakeLip, zFan, zSpinnerTip, hubR, segs, rng)

	phase := rng.float64() * 2.0 * math.Pi
	mtrbjAddFanBlades(mats.blades, mats.intakeLip, zFan, hubR*0.92, radius*0.815, blades, length*0.045, 0.62, 0.20, phase)
	mtrbjAddStatorVanes(mats.darkMetal, zFan-length*0.09, hubR*1.05, radius*0.815, blades+6, length*0.032, -0.28)

	// 4. Dense exterior fuel, hydraulic, and bleed-air plumbing manifolds + accessory gearbox.
	mtrbjAddPlumbingManifolds(mats.plumbing, mats.darkMetal, zFront-length*0.16, zNozzleStart+length*0.04, radius*0.99, radius*0.97, 5, true, rng)

	// Annular fuel distribution manifold ring around combustor.
	zManifold := zFront - length*0.50
	mtrbjAddTorusRing(mats.plumbing, zManifold, radius*0.99, radius*0.035, 28, 8)
	// Nozzle actuator linkage ring.
	mtrbjAddTorusRing(mats.plumbing, zNozzleStart+length*0.02, radius*1.00, radius*0.032, 28, 8)

	// 5. Variable convergent-divergent ("turkey feather") exhaust nozzle petals.
	petalCount := 16
	mtrbjAddExhaustPetals(mats.blades, mats.plumbing, zNozzleStart, zBack, radius*0.93, radius*0.74, petalCount, 0.14, true)
	// Secondary overlapping seal petals slightly inset.
	mtrbjAddExhaustPetals(mats.darkMetal, nil, zNozzleStart-length*0.01, zBack+length*0.015, radius*0.89, radius*0.70, petalCount, 0.08, false)

	// 6. Annular flameholder rings and afterburner core glow.
	mtrbjAddTorusRing(mats.darkMetal, zNozzleStart+length*0.06, radius*0.52, radius*0.028, 24, 6)
	mtrbjAddTorusRing(mats.darkMetal, zNozzleStart+length*0.06, radius*0.28, radius*0.024, 20, 6)
	mtrbjAddCoreGlow(mats.coreGlow, zNozzleStart+length*0.07, zBack-length*0.08, radius*0.64, radius*0.42, lit, true)

	// 7. Mounting pylon or military maintenance stand cradle.
	if mount == mtrbjMountStand {
		mtrbjAddMaintenanceStand(mats.mount, mats.darkMetal, mats.intakeLip, length*0.60, radius*1.06, zFront-length*0.48)
	} else {
		mtrbjAddWingPylon(mats.mount, mats.intakeLip, mats.darkMetal, length*0.92, radius*0.96, zFront-length*0.16, zNozzleStart+length*0.06)
	}
}

// mtrbjBuildPlasma constructs a sci-fi ion/plasma thruster engine:
// chamfered armored intake shroud, magnetic containment spire with spiral energy coil,
// pitched electromagnetic impeller blades, exposed toroid containment field rings along
// an open structural accelerator spine, cryogenic coolant manifolds, vectored nozzle
// baffles, and electric-cyan plasma core & exhaust plume when -lit is enabled.
func mtrbjBuildPlasma(mats *mtrbjMaterials, length, radius float64, blades int, mount string, lit bool, rng *mtrbjRNG) {
	const segs = 24
	halfL := length * 0.5
	zFront := halfL
	zBack := -halfL

	// 1. Armored chamfered intake shroud (octagonal-chamfered sci-fi aesthetic via 16 segs).
	zShroudEnd := zFront - length*0.30
	lipProfile := [][2]float64{
		{zFront - length*0.06, radius * 0.95},
		{zFront - length*0.015, radius * 0.92},
		{zFront, radius * 0.85},
		{zFront - length*0.02, radius * 0.78},
		{zFront - length*0.06, radius * 0.79},
	}
	mtrbjAddRevolveOpen(mats.intakeLip, lipProfile, 16, false)

	shroudProfile := [][2]float64{
		{zFront - length*0.06, radius * 0.95},
		{zFront - length*0.14, radius * 1.00},
		{zShroudEnd, radius * 0.92},
		{zShroudEnd, radius * 0.76},
		{zFront - length*0.06, radius * 0.79},
	}
	mtrbjAddRevolveOpen(mats.nacelle, shroudProfile, 16, false)

	// Accent armor trim ring around intake shroud.
	mtrbjAddBandRing(mats.accent, zFront-length*0.12, zFront-length*0.16, radius*1.008, radius*1.004, 16)

	// 2. Magnetic spire nose spinner with glowing/accent spiral coil + impeller blades.
	zFan := zFront - length*0.17
	zSpinnerTip := zFront + length*0.02
	hubR := radius * 0.24
	mtrbjAddSpinnerWithSpiral(mats.darkMetal, mats.accent, mats.intakeLip, zFan, zSpinnerTip, hubR, segs, rng)

	phase := rng.float64() * 2.0 * math.Pi
	mtrbjAddFanBlades(mats.blades, mats.accent, zFan, hubR*0.90, radius*0.77, blades, length*0.055, 0.52, 0.18, phase)

	// 3. Open-frame plasma accelerator core & structural longitudinal spine rails.
	zNozzleStart := zBack + length*0.22
	coreProfile := [][2]float64{
		{zShroudEnd + length*0.04, radius * 0.64},
		{zNozzleStart, radius * 0.58},
		{zBack + length*0.06, radius * 0.52},
	}
	mtrbjAddRevolveOpen(mats.darkMetal, coreProfile, segs, false)

	// 4 longitudinal armored spine beams connecting intake shroud to nozzle collar.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		rBeam := radius * 0.84
		p0 := mtrbjV3(math.Cos(ang)*rBeam, math.Sin(ang)*rBeam, zShroudEnd+length*0.02)
		p1 := mtrbjV3(math.Cos(ang)*rBeam*0.92, math.Sin(ang)*rBeam*0.92, zNozzleStart-length*0.02)
		mats.nacelle.addCylinder(p0, p1, radius*0.065, radius*0.058, 6, true, true)
		// Outer radiator fin rib along each spine beam.
		rFin := radius * 0.94
		pf0 := mtrbjV3(math.Cos(ang)*rFin, math.Sin(ang)*rFin, zShroudEnd-length*0.04)
		pf1 := mtrbjV3(math.Cos(ang)*rFin*0.94, math.Sin(ang)*rFin*0.94, zNozzleStart+length*0.04)
		mats.accent.addCylinder(pf0, pf1, radius*0.024, radius*0.022, 6, true, true)
	}

	// 4. Three heavy magnetic containment toroid coils with glowing energy slits.
	coilCount := 3
	for i := 0; i < coilCount; i++ {
		t := float64(i+1) / float64(coilCount+1)
		zc := zShroudEnd + (zNozzleStart-zShroudEnd)*t
		mtrbjAddTorusRing(mats.plumbing, zc, radius*0.76, radius*0.068, 28, 10)
		mtrbjAddTorusRing(mats.coreGlow, zc, radius*0.66, radius*0.032, 24, 8)
	}

	// Rear nozzle armor collar.
	mtrbjAddBandRing(mats.nacelle, zNozzleStart+length*0.03, zNozzleStart-length*0.03, radius*0.86, radius*0.82, 16)

	// 5. Cryogenic coolant & plasma-feed plumbing manifolds along flanks.
	mtrbjAddPlumbingManifolds(mats.plumbing, mats.darkMetal, zShroudEnd, zNozzleStart+length*0.02, radius*0.88, radius*0.82, 4, false, rng)

	// 6. Vectored magnetic thrust nozzle petals (8 heavy armored baffles + actuators).
	mtrbjAddExhaustPetals(mats.blades, mats.plumbing, zNozzleStart, zBack, radius*0.80, radius*0.68, 8, 0.16, true)

	// 7. Ion acceleration chamber core & tapered plasma exhaust plume.
	mtrbjAddCoreGlow(mats.coreGlow, zNozzleStart+length*0.06, zBack-length*0.10, radius*0.54, radius*0.36, lit, true)

	// 8. Mounting pylon or sci-fi gantry maintenance stand.
	if mount == mtrbjMountStand {
		mtrbjAddMaintenanceStand(mats.mount, mats.darkMetal, mats.intakeLip, length*0.58, radius*1.02, zFront-length*0.44)
	} else {
		mtrbjAddWingPylon(mats.mount, mats.intakeLip, mats.darkMetal, length*0.90, radius*0.98, zFront-length*0.16, zNozzleStart+length*0.02)
	}
}

// mtrbjAddSpinnerWithSpiral builds a tapered nose spinner cone with a raised helical spiral band.
func mtrbjAddSpinnerWithSpiral(coneSub, spiralSub, ringSub *mtrbjSubmesh, zBase, zTip, baseR float64, segs int, rng *mtrbjRNG) {
	coneProfile := [][2]float64{
		{zBase, baseR},
		{zBase + (zTip-zBase)*0.35, baseR * 0.78},
		{zBase + (zTip-zBase)*0.72, baseR * 0.40},
		{zTip, baseR * 0.04},
	}
	mtrbjAddRevolveOpen(coneSub, coneProfile, segs, false)
	// Rounded spinner tip cap.
	coneSub.addSphere(0, 0, zTip, baseR*0.045, baseR*0.045, baseR*0.045, 10, 6)
	// Base hub collar ring.
	ringSub.addCylinder(mtrbjV3(0, 0, zBase-baseR*0.12), mtrbjV3(0, 0, zBase+baseR*0.04), baseR*1.02, baseR*1.01, segs, true, false)

	// Helical spiral painted stripe on spinner surface.
	const steps = 28
	startAngle := rng.float64() * 2.0 * math.Pi
	turns := 1.65
	var prev math3d.Vec3
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		z := zBase + (zTip-zBase)*(0.10+0.82*t)
		r := baseR * (1.0 - 0.90*math.Pow(t, 1.05)) * 1.025
		ang := startAngle + t*turns*2.0*math.Pi
		pt := mtrbjV3(math.Cos(ang)*r, math.Sin(ang)*r, z)
		if i > 0 {
			tubeR := baseR * (0.042 * (1.0 - 0.55*t))
			spiralSub.addCylinder(prev, pt, tubeR, tubeR*0.95, 6, i == 1, i == steps)
		}
		prev = pt
	}
}

// mtrbjAddFanBlades builds twisted, pitched airfoil compressor fan blades radiating around Z.
func mtrbjAddFanBlades(bladeSub, tipSub *mtrbjSubmesh, zCenter, rHub, rTip float64, count int, chord, rootTwist, tipTwist, phase float64) {
	if count < 1 || rTip <= rHub {
		return
	}
	const spanSteps = 4
	thickness := chord * 0.10

	for i := 0; i < count; i++ {
		ang := phase + float64(i)*2.0*math.Pi/float64(count)
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Radial direction R and tangential direction T in XY plane.
		rx, ry := ca, sa
		tx, ty := -sa, ca

		rings := make([][]math3d.Vec3, 0, spanSteps+1)
		for s := 0; s <= spanSteps; s++ {
			frac := float64(s) / float64(spanSteps)
			r := rHub + (rTip-rHub)*frac
			// Taper chord slightly at root, broaden mid-span, slight sweep.
			cSpan := chord * (0.72 + 0.36*math.Sin(frac*math.Pi*0.75))
			th := thickness * (1.25 - 0.55*frac)
			twist := rootTwist + (tipTwist-rootTwist)*frac
			ct, st := math.Cos(twist), math.Sin(twist)
			// Forward sweep near tip.
			sweepZ := chord * 0.14 * math.Sin(frac*math.Pi)

			// 4-point diamond/airfoil cross-section around blade centerline.
			halfC := cSpan * 0.5
			halfT := th * 0.5
			// Local chord vector along (T*ct + Z*st), thickness normal along (-T*st + Z*ct).
			leX := rx*r + tx*(halfC*ct)
			leY := ry*r + ty*(halfC*ct)
			leZ := zCenter + sweepZ + halfC*st

			teX := rx*r - tx*(halfC*ct)
			teY := ry*r - ty*(halfC*ct)
			teZ := zCenter + sweepZ - halfC*st

			upX := rx*r - tx*(halfT*st)
			upY := ry*r - ty*(halfT*st)
			upZ := zCenter + sweepZ + halfT*ct

			dnX := rx*r + tx*(halfT*st)
			dnY := ry*r + ty*(halfT*st)
			dnZ := zCenter + sweepZ - halfT*ct

			rings = append(rings, []math3d.Vec3{
				mtrbjV3(leX, leY, leZ),
				mtrbjV3(upX, upY, upZ),
				mtrbjV3(teX, teY, teZ),
				mtrbjV3(dnX, dnY, dnZ),
			})
		}
		bladeSub.addLoft(rings, true, true)

		// Polished metallic leading-edge reinforcement strip on outer half of blade.
		if tipSub != nil {
			r0 := rHub + (rTip-rHub)*0.55
			r1 := rTip * 0.995
			p0 := mtrbjV3(rx*r0+tx*(chord*0.46*math.Cos(tipTwist)), ry*r0+ty*(chord*0.46*math.Cos(tipTwist)), zCenter+chord*0.46*math.Sin(tipTwist))
			p1 := mtrbjV3(rx*r1+tx*(chord*0.44*math.Cos(tipTwist)), ry*r1+ty*(chord*0.44*math.Cos(tipTwist)), zCenter+chord*0.44*math.Sin(tipTwist))
			tipSub.addCylinder(p0, p1, thickness*0.30, thickness*0.24, 5, true, true)
		}
	}
}

// mtrbjAddStatorVanes adds an internal ring of fixed outlet guide vanes behind the main fan.
func mtrbjAddStatorVanes(sub *mtrbjSubmesh, zCenter, rInner, rOuter float64, count int, chord, twist float64) {
	mtrbjAddFanBlades(sub, nil, zCenter, rInner, rOuter, count, chord, twist, twist, 0.13)
}

// mtrbjAddExhaustPetals creates articulated variable-geometry exhaust nozzle petals and optional hydraulic actuator rods.
func mtrbjAddExhaustPetals(petalSub, actuatorSub *mtrbjSubmesh, zStart, zEnd, rStart, rEnd float64, count int, gapFrac float64, withActuators bool) {
	if count < 4 {
		count = 4
	}
	step := 2.0 * math.Pi / float64(count)
	halfAng := step * 0.5 * (1.0 - gapFrac)
	thick := (rStart + rEnd) * 0.025

	for i := 0; i < count; i++ {
		ang := float64(i) * step
		a0 := ang - halfAng
		a1 := ang + halfAng

		// Build a tapered curved petal prism with 3 stations along Z.
		rings := make([][]math3d.Vec3, 0, 3)
		for s := 0; s < 3; s++ {
			t := float64(s) / 2.0
			z := zStart + (zEnd-zStart)*t
			r := rStart + (rEnd-rStart)*t
			// Slight taper in angular width toward exhaust tip.
			wScale := 1.0 - 0.12*t
			aa0 := ang - halfAng*wScale
			aa1 := ang + halfAng*wScale
			rOut := r + thick*(1.0-0.3*t)
			rIn := r - thick*0.45

			rings = append(rings, []math3d.Vec3{
				mtrbjV3(math.Cos(aa0)*rOut, math.Sin(aa0)*rOut, z),
				mtrbjV3(math.Cos(aa1)*rOut, math.Sin(aa1)*rOut, z),
				mtrbjV3(math.Cos(aa1)*rIn, math.Sin(aa1)*rIn, z),
				mtrbjV3(math.Cos(aa0)*rIn, math.Sin(aa0)*rIn, z),
			})
		}
		petalSub.addLoft(rings, true, true)

		if withActuators && actuatorSub != nil {
			rAct0 := rStart + thick*2.4
			rAct1 := (rStart+rEnd)*0.5 + thick*1.6
			p0 := mtrbjV3(math.Cos(ang)*rAct0, math.Sin(ang)*rAct0, zStart+math.Abs(zStart-zEnd)*0.32)
			p1 := mtrbjV3(math.Cos(ang)*rAct1, math.Sin(ang)*rAct1, (zStart+zEnd)*0.5)
			actuatorSub.addCylinder(p0, p1, thick*0.55, thick*0.40, 6, true, true)
			_ = a0
			_ = a1
		}
	}
}

// mtrbjAddCoreGlow adds the internal afterburner/plasma glow core and optional exhaust plume cone.
func mtrbjAddCoreGlow(sub *mtrbjSubmesh, zInner, zOuter, rInner, rOuter float64, lit, withPlume bool) {
	// Inner glowing chamber disk / ring.
	sub.addCylinder(mtrbjV3(0, 0, zInner), mtrbjV3(0, 0, (zInner+zOuter)*0.5), rInner, rInner*0.72, 24, true, true)
	if lit && withPlume {
		// Tapered luminous afterburner / plasma exhaust plume extending past nozzle.
		plumeLen := math.Abs(zInner - zOuter)
		zPlumeEnd := zOuter - plumeLen*0.95
		sub.addCylinder(mtrbjV3(0, 0, (zInner+zOuter)*0.45), mtrbjV3(0, 0, zPlumeEnd), rOuter*0.86, rOuter*0.08, 24, false, true)
		// Inner Mach diamond core.
		sub.addSphere(0, 0, zOuter-plumeLen*0.18, rOuter*0.42, rOuter*0.42, plumeLen*0.24, 16, 10)
	}
}

// mtrbjAddPlumbingManifolds builds exterior fuel/hydraulic pipes, mounting clamps, valves, and accessory gearbox.
func mtrbjAddPlumbingManifolds(pipeSub, bracketSub *mtrbjSubmesh, zFront, zBack, rFront, rBack float64, lines int, withGearbox bool, rng *mtrbjRNG) {
	if lines < 1 {
		lines = 1
	}
	pipeR := (rFront + rBack) * 0.016
	clampR := pipeR * 1.65

	for i := 0; i < lines; i++ {
		// Distribute pipes along lower half and flanks (avoiding top pylon centerline at +Y).
		baseAng := -math.Pi*0.82 + float64(i)*(math.Pi*0.64)/float64(max(lines-1, 1))
		if lines == 1 {
			baseAng = -math.Pi * 0.5
		}
		// Small deterministic angular jitter per seed.
		ang := baseAng + (rng.float64()-0.5)*0.08
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Route a 4-segment pipe with an offset step and mounting clamps.
		const segCount = 4
		pts := make([]math3d.Vec3, 0, segCount+1)
		for s := 0; s <= segCount; s++ {
			t := float64(s) / float64(segCount)
			z := zFront + (zBack-zFront)*t
			r := rFront + (rBack-rFront)*t + pipeR*1.45
			if s == 2 {
				r += pipeR * 0.65
			}
			pts = append(pts, mtrbjV3(ca*r, sa*r, z))
		}
		for s := 0; s < segCount; s++ {
			pipeSub.addCylinder(pts[s], pts[s+1], pipeR, pipeR, 8, s == 0, s == segCount-1)
			if s > 0 {
				pipeSub.addSphere(float64(pts[s].X), float64(pts[s].Y), float64(pts[s].Z), pipeR*1.25, pipeR*1.25, pipeR*1.25, 8, 6)
				// Mounting clamp collar.
				mid := mtrbjLerp(pts[s-1], pts[s], 0.5)
				bracketSub.addCylinder(
					mtrbjV3(float64(mid.X), float64(mid.Y), float64(mid.Z)+pipeR*0.9),
					mtrbjV3(float64(mid.X), float64(mid.Y), float64(mid.Z)-pipeR*0.9),
					clampR, clampR, 8, true, true,
				)
			}
		}
	}

	if withGearbox {
		// Accessory gearbox module bolted to the lower belly of the engine.
		zMid := (zFront + zBack) * 0.52
		rMid := (rFront + rBack) * 0.5
		gbW := rMid * 0.52
		gbH := rMid * 0.16
		gbD := math.Abs(zFront-zBack) * 0.28
		bracketSub.addBox(0, -(rMid + gbH*0.35), zMid, gbW, gbH, gbD)
		// Twin hydraulic pressure canisters beside gearbox.
		for side := -1.0; side <= 1.0; side += 2.0 {
			cx := side * (gbW*0.5 + pipeR*2.2)
			cy := -(rMid + gbH*0.25)
			pipeSub.addCylinder(
				mtrbjV3(cx, cy, zMid+gbD*0.36),
				mtrbjV3(cx, cy, zMid-gbD*0.36),
				pipeR*1.8, pipeR*1.8, 10, true, true,
			)
		}
	}
}

// mtrbjAddWingPylon adds an overhead aerodynamic wing-mount pylon strut with attachment clevises.
func mtrbjAddWingPylon(mountSub, clevisSub, detailSub *mtrbjSubmesh, length, radius, zFront, zBack float64) {
	pylonH := radius * 0.52
	yBot := radius * 0.88
	yTop := radius + pylonH
	z0 := zFront
	z1 := zBack
	wBot := radius * 0.24
	wTop := radius * 0.34

	// Streamlined tapered pylon strut lofted vertically from nacelle crown to wing mount plate.
	rings := [][]math3d.Vec3{
		{
			mtrbjV3(0, yBot, z0),
			mtrbjV3(wBot*0.5, yBot, z0-(z0-z1)*0.22),
			mtrbjV3(wBot*0.42, yBot, z1+(z0-z1)*0.15),
			mtrbjV3(0, yBot, z1),
			mtrbjV3(-wBot*0.42, yBot, z1+(z0-z1)*0.15),
			mtrbjV3(-wBot*0.5, yBot, z0-(z0-z1)*0.22),
		},
		{
			mtrbjV3(0, yTop, z0-(z0-z1)*0.10),
			mtrbjV3(wTop*0.5, yTop, z0-(z0-z1)*0.28),
			mtrbjV3(wTop*0.45, yTop, z1+(z0-z1)*0.10),
			mtrbjV3(0, yTop, z1-(z0-z1)*0.08),
			mtrbjV3(-wTop*0.45, yTop, z1+(z0-z1)*0.10),
			mtrbjV3(-wTop*0.5, yTop, z0-(z0-z1)*0.28),
		},
	}
	mountSub.addLoft(rings, true, true)

	// Upper structural wing-attachment mounting plate and twin titanium clevis lugs.
	plateLen := math.Abs(z0-z1) * 0.78
	zMid := (z0 + z1) * 0.5
	detailSub.addBox(0, yTop+radius*0.03, zMid, wTop*1.25, radius*0.06, plateLen)
	for _, f := range []float64{-0.28, 0.28} {
		zl := zMid + plateLen*f
		for side := -1.0; side <= 1.0; side += 2.0 {
			clevisSub.addBox(side*wTop*0.42, yTop+radius*0.10, zl, radius*0.04, radius*0.11, radius*0.12)
		}
		clevisSub.addCylinder(
			mtrbjV3(-wTop*0.52, yTop+radius*0.11, zl),
			mtrbjV3(wTop*0.52, yTop+radius*0.11, zl),
			radius*0.028, radius*0.028, 10, true, true,
		)
	}
	_ = length
}

// mtrbjAddMaintenanceStand builds a heavy steel rolling engine maintenance cradle stand underneath the turbine.
func mtrbjAddMaintenanceStand(frameSub, wheelSub, pinSub *mtrbjSubmesh, standLen, cradleR, zCenter float64) {
	halfL := standLen * 0.5
	frameW := cradleR * 1.45
	yBase := -(cradleR * 1.48)
	beamT := cradleR * 0.085

	// Rectangular base dolly rails.
	for side := -1.0; side <= 1.0; side += 2.0 {
		frameSub.addBox(side*frameW*0.5, yBase+beamT*0.5, zCenter, beamT, beamT, standLen)
	}
	for end := -1.0; end <= 1.0; end += 2.0 {
		frameSub.addBox(0, yBase+beamT*0.5, zCenter+end*halfL, frameW+beamT, beamT, beamT)
	}

	// Front and rear curved support cradles with A-frame diagonal struts.
	for end := -1.0; end <= 1.0; end += 2.0 {
		ze := zCenter + end*halfL*0.72
		const arcSegs = 10
		var prev math3d.Vec3
		for i := 0; i <= arcSegs; i++ {
			ang := -math.Pi*0.78 + float64(i)*(math.Pi*0.56)/float64(arcSegs)
			pt := mtrbjV3(math.Cos(ang)*cradleR, math.Sin(ang)*cradleR, ze)
			if i > 0 {
				frameSub.addCylinder(prev, pt, beamT*0.58, beamT*0.58, 8, i == 1, i == arcSegs)
			}
			prev = pt
		}
		// Vertical and diagonal A-frame legs connecting cradle shoulders to base rails.
		for side := -1.0; side <= 1.0; side += 2.0 {
			ang := -math.Pi * 0.25
			if side < 0 {
				ang = -math.Pi * 0.75
			}
			topPt := mtrbjV3(math.Cos(ang)*cradleR, math.Sin(ang)*cradleR, ze)
			botPt := mtrbjV3(side*frameW*0.5, yBase+beamT, ze)
			frameSub.addCylinder(botPt, topPt, beamT*0.48, beamT*0.44, 8, true, true)
			// Diagonal gusset toward center.
			midBot := mtrbjV3(side*frameW*0.5, yBase+beamT, zCenter)
			frameSub.addCylinder(midBot, topPt, beamT*0.34, beamT*0.32, 6, true, true)
		}
	}

	// 4 heavy industrial caster wheels at the corners.
	wheelR := cradleR * 0.14
	wheelW := cradleR * 0.08
	for side := -1.0; side <= 1.0; side += 2.0 {
		for end := -1.0; end <= 1.0; end += 2.0 {
			wx := side * frameW * 0.48
			wz := zCenter + end*halfL*0.84
			wy := yBase - wheelR*0.85
			// Caster fork.
			pinSub.addBox(wx, yBase-wheelR*0.30, wz, wheelW*1.3, wheelR*0.7, wheelR*0.45)
			// Wheel cylinder along X.
			wheelSub.addCylinder(
				mtrbjV3(wx-wheelW*0.5, wy, wz),
				mtrbjV3(wx+wheelW*0.5, wy, wz),
				wheelR, wheelR, 14, true, true,
			)
			// Hub axle bolt.
			pinSub.addCylinder(
				mtrbjV3(wx-wheelW*0.65, wy, wz),
				mtrbjV3(wx+wheelW*0.65, wy, wz),
				wheelR*0.28, wheelR*0.28, 8, true, true,
			)
		}
	}
}

// mtrbjAddRevolveOpen revolves a (z, r) profile around the Z axis.
// If flipNormals is true, normals point inward (for inner duct liners).
func mtrbjAddRevolveOpen(sub *mtrbjSubmesh, profile [][2]float64, segs int, flipNormals bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := make([][]math3d.Vec3, len(profile))
	for i, zr := range profile {
		z, r := zr[0], zr[1]
		ring := make([]math3d.Vec3, segs)
		for s := 0; s < segs; s++ {
			ang := float64(s) * 2.0 * math.Pi / float64(segs)
			ring[s] = mtrbjV3(math.Cos(ang)*r, math.Sin(ang)*r, z)
		}
		rings[i] = ring
	}
	sub.addLoftDirected(rings, flipNormals)
}

func mtrbjAddBandRing(sub *mtrbjSubmesh, z0, z1, r0, r1 float64, segs int) {
	mtrbjAddRevolveOpen(sub, [][2]float64{
		{z0, r0 * 0.992},
		{z0, r0},
		{z1, r1},
		{z1, r1 * 0.992},
	}, segs, false)
}

func mtrbjAddTorusRing(sub *mtrbjSubmesh, zCenter, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	rings := make([][]math3d.Vec3, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i%majorSegs) * 2.0 * math.Pi / float64(majorSegs)
		cu, su := math.Cos(u), math.Sin(u)
		ring := make([]math3d.Vec3, minorSegs)
		for j := 0; j < minorSegs; j++ {
			v := float64(j) * 2.0 * math.Pi / float64(minorSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			r := majorR + minorR*cv
			ring[j] = mtrbjV3(cu*r, su*r, zCenter+minorR*sv)
		}
		rings[i] = ring
	}
	sub.addLoft(rings, false, false)
}

func mtrbjAllSubmeshes(mats *mtrbjMaterials) []*mtrbjSubmesh {
	return []*mtrbjSubmesh{
		mats.nacelle,
		mats.intakeLip,
		mats.darkMetal,
		mats.blades,
		mats.plumbing,
		mats.accent,
		mats.mount,
		mats.coreGlow,
	}
}

func mtrbjCenterAndGround(mats *mtrbjMaterials) {
	subs := mtrbjAllSubmeshes(mats)
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY := math.Inf(1)
	minZ, maxZ := math.Inf(1), math.Inf(-1)
	anyVert := false
	for _, s := range subs {
		for _, p := range s.positions {
			anyVert = true
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if !anyVert {
		return
	}
	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5
	for _, s := range subs {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32(float64(p.X) - cx),
				Y: float32(float64(p.Y) - minY),
				Z: float32(float64(p.Z) - cz),
			}
		}
	}
}

// mtrbjSubmesh accumulates geometry for one PBR material slot.
type mtrbjSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtrbjSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, mtrbjNormalizeVec3(n))
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *mtrbjSubmesh) addQuad(a, b, c, d, normal math3d.Vec3) {
	n := mtrbjNormalizeVec3(normal)
	cross := mtrbjCross(mtrbjSub(b, a), mtrbjSub(c, a))
	if mtrbjDot(cross, n) < 0 {
		b, d = d, b
	}
	i0 := m.addVertex(a, n, 0, 0)
	i1 := m.addVertex(b, n, 1, 0)
	i2 := m.addVertex(c, n, 1, 1)
	i3 := m.addVertex(d, n, 0, 1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mtrbjSubmesh) addBox(cx, cy, cz, w, h, d float64) {
	hw, hh, hd := w*0.5, h*0.5, d*0.5
	x0, x1 := cx-hw, cx+hw
	y0, y1 := cy-hh, cy+hh
	z0, z1 := cz-hd, cz+hd

	m.addQuad(mtrbjV3(x0, y0, z1), mtrbjV3(x1, y0, z1), mtrbjV3(x1, y1, z1), mtrbjV3(x0, y1, z1), mtrbjV3(0, 0, 1))
	m.addQuad(mtrbjV3(x1, y0, z0), mtrbjV3(x0, y0, z0), mtrbjV3(x0, y1, z0), mtrbjV3(x1, y1, z0), mtrbjV3(0, 0, -1))
	m.addQuad(mtrbjV3(x1, y0, z1), mtrbjV3(x1, y0, z0), mtrbjV3(x1, y1, z0), mtrbjV3(x1, y1, z1), mtrbjV3(1, 0, 0))
	m.addQuad(mtrbjV3(x0, y0, z0), mtrbjV3(x0, y0, z1), mtrbjV3(x0, y1, z1), mtrbjV3(x0, y1, z0), mtrbjV3(-1, 0, 0))
	m.addQuad(mtrbjV3(x0, y1, z1), mtrbjV3(x1, y1, z1), mtrbjV3(x1, y1, z0), mtrbjV3(x0, y1, z0), mtrbjV3(0, 1, 0))
	m.addQuad(mtrbjV3(x0, y0, z0), mtrbjV3(x1, y0, z0), mtrbjV3(x1, y0, z1), mtrbjV3(x0, y0, z1), mtrbjV3(0, -1, 0))
}

func (m *mtrbjSubmesh) addCylinder(a, b math3d.Vec3, rA, rB float64, segs int, capA, capB bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mtrbjSub(b, a)
	length := mtrbjLenVec3(axis)
	if length < 1e-6 {
		return
	}
	dir := mtrbjScale(axis, 1.0/length)
	u, v := mtrbjOrthoBasis(dir)
	slope := (rA - rB) / length

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mtrbjAdd(mtrbjScale(u, ca), mtrbjScale(v, sa))
		n := mtrbjNormalizeVec3(mtrbjAdd(radial, mtrbjScale(dir, slope)))
		pa := mtrbjAdd(a, mtrbjScale(radial, rA))
		pb := mtrbjAdd(b, mtrbjScale(radial, rB))
		m.addVertex(pa, n, float32(frac), 0)
		m.addVertex(pb, n, float32(frac), 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
	}

	if capA && rA > 1e-6 {
		nA := mtrbjScale(dir, -1)
		cIdx := m.addVertex(a, nA, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mtrbjAdd(mtrbjScale(u, ca), mtrbjScale(v, sa))
			m.addVertex(mtrbjAdd(a, mtrbjScale(radial, rA)), nA, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
	if capB && rB > 1e-6 {
		nB := dir
		cIdx := m.addVertex(b, nB, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mtrbjAdd(mtrbjScale(u, ca), mtrbjScale(v, sa))
			m.addVertex(mtrbjAdd(b, mtrbjScale(radial, rB)), nB, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

func (m *mtrbjSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 4 {
		segs = 4
	}
	if rings < 3 {
		rings = 3
	}
	base := uint32(len(m.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			px := cx + rx*nx
			py := cy + ry*ny
			pz := cz + rz*nz
			unx, uny, unz := mtrbjNormalize3(nx/rx, ny/ry, nz/rz)
			m.addVertex(mtrbjV3(px, py, pz), mtrbjV3(unx, uny, unz), float32(u), float32(v))
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				m.indices = append(m.indices, i0, i1, i2)
			}
			if r < rings-1 {
				m.indices = append(m.indices, i1, i3, i2)
			}
		}
	}
}

func (m *mtrbjSubmesh) addLoftDirected(rings [][]math3d.Vec3, inward bool) {
	if len(rings) < 2 || len(rings[0]) < 3 {
		return
	}
	ringLen := len(rings[0])
	ringCenter := func(ring []math3d.Vec3) math3d.Vec3 {
		var sx, sy, sz float64
		for _, p := range ring {
			sx += float64(p.X)
			sy += float64(p.Y)
			sz += float64(p.Z)
		}
		inv := 1.0 / float64(len(ring))
		return mtrbjV3(sx*inv, sy*inv, sz*inv)
	}
	// The rings make one skin, so one side of it is decided for all its faces: a flat step between two rings and the inside of a lip that turns back on itself have no outward direction of their own.
	type face struct{ a, b, c, d, n math3d.Vec3 }
	faces := make([]face, 0, (len(rings)-1)*ringLen)
	var outwardness float64
	for i := 0; i < len(rings)-1; i++ {
		r0 := rings[i]
		r1 := rings[i+1]
		cMid := mtrbjLerp(ringCenter(r0), ringCenter(r1), 0.5)
		for j := 0; j < ringLen; j++ {
			jn := (j + 1) % ringLen
			a, b, c, d := r0[j], r0[jn], r1[jn], r1[j]
			n := mtrbjAdd(mtrbjCross(mtrbjSub(b, a), mtrbjSub(c, a)), mtrbjCross(mtrbjSub(c, a), mtrbjSub(d, a)))
			if mtrbjLenVec3(n) < 1e-9 {
				continue
			}
			faceCenter := mtrbjScale(mtrbjAdd(mtrbjAdd(a, b), mtrbjAdd(c, d)), 0.25)
			outwardness += mtrbjDot(n, mtrbjSub(faceCenter, cMid))
			faces = append(faces, face{a, b, c, d, mtrbjNormalizeVec3(n)})
		}
	}
	side := 1.0
	if (outwardness < 0) != inward {
		side = -1
	}
	for _, q := range faces {
		m.addQuad(q.a, q.b, q.c, q.d, mtrbjScale(q.n, side))
	}
}

func (m *mtrbjSubmesh) addLoft(rings [][]math3d.Vec3, capStart, capEnd bool) {
	if len(rings) < 2 || len(rings[0]) < 3 {
		return
	}
	m.addLoftDirected(rings, false)

	ringCenter := func(ring []math3d.Vec3) math3d.Vec3 {
		var sx, sy, sz float64
		for _, p := range ring {
			sx += float64(p.X)
			sy += float64(p.Y)
			sz += float64(p.Z)
		}
		inv := 1.0 / float64(len(ring))
		return mtrbjV3(sx*inv, sy*inv, sz*inv)
	}
	if capStart {
		c0 := ringCenter(rings[0])
		c1 := ringCenter(rings[1])
		nStart := mtrbjNormalizeVec3(mtrbjSub(c0, c1))
		m.addCapFan(rings[0], c0, nStart)
	}
	if capEnd {
		last := len(rings) - 1
		cEnd := ringCenter(rings[last])
		cPrev := ringCenter(rings[last-1])
		nEnd := mtrbjNormalizeVec3(mtrbjSub(cEnd, cPrev))
		m.addCapFan(rings[last], cEnd, nEnd)
	}
}

func (m *mtrbjSubmesh) addCapFan(ring []math3d.Vec3, center, normal math3d.Vec3) {
	n := mtrbjNormalizeVec3(normal)
	cIdx := m.addVertex(center, n, 0.5, 0.5)
	ringLen := len(ring)
	for j := 0; j < ringLen; j++ {
		a := ring[j]
		b := ring[(j+1)%ringLen]
		cross := mtrbjCross(mtrbjSub(a, center), mtrbjSub(b, center))
		if mtrbjLenVec3(cross) < 1e-10 {
			continue
		}
		if mtrbjDot(cross, n) < 0 {
			a, b = b, a
		}
		ia := m.addVertex(a, n, float32(j)/float32(ringLen), 0)
		ib := m.addVertex(b, n, float32(j+1)/float32(ringLen), 1)
		m.indices = append(m.indices, cIdx, ia, ib)
	}
}

// Deterministic SplitMix64 PRNG.
type mtrbjRNG struct {
	state uint64
}

func mtrbjNewRNG(seed int64) *mtrbjRNG {
	return &mtrbjRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *mtrbjRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtrbjRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func mtrbjV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mtrbjAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mtrbjSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mtrbjScale(v math3d.Vec3, s float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(float64(v.X) * s), Y: float32(float64(v.Y) * s), Z: float32(float64(v.Z) * s)}
}

func mtrbjLerp(a, b math3d.Vec3, t float64) math3d.Vec3 {
	return mtrbjAdd(mtrbjScale(a, 1-t), mtrbjScale(b, t))
}

func mtrbjDot(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

func mtrbjCross(a, b math3d.Vec3) math3d.Vec3 {
	ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
	bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
	return mtrbjV3(ay*bz-az*by, az*bx-ax*bz, ax*by-ay*bx)
}

func mtrbjLenVec3(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mtrbjNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtrbjNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	nx, ny, nz := mtrbjNormalize3(float64(v.X), float64(v.Y), float64(v.Z))
	return mtrbjV3(nx, ny, nz)
}

func mtrbjOrthoBasis(n math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	up := mtrbjV3(0, 1, 0)
	if math.Abs(float64(n.Y)) > 0.92 {
		up = mtrbjV3(1, 0, 0)
	}
	u := mtrbjNormalizeVec3(mtrbjCross(up, n))
	v := mtrbjNormalizeVec3(mtrbjCross(n, u))
	return u, v
}

func mtrbjIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtrbjCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mtrbjWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshturbinejet-*.tmp")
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
