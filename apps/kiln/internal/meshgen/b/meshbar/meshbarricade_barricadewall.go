package meshbar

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
	mbrcwDefaultStyle  = "concrete"
	mbrcwDefaultDamage = 0.2
	mbrcwDefaultSeed   = int64(1)

	mbrcwMinWidth  = 0.8
	mbrcwMaxWidth  = 12.0
	mbrcwMinDepth  = 0.3
	mbrcwMaxDepth  = 6.0
	mbrcwMinHeight = 0.5
	mbrcwMaxHeight = 5.0
)

// mbrcwCommand builds the t-wall, sandbag-post and riot-shield styles of kiln gen mesh barricade, the models kiln gen mesh barricadewall made before it was merged into barricade.
var mbrcwCommand = &clikit.Command{
	Name:   "meshbarricade",
	Define: mbrcwDefine,
}

type mbrcwOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Damage   float64
	TopRail  string
	Viewport bool
	Struts   bool
	Lit      bool
	Material string
	Seed     int64
}

type mbrcwReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Damage    float64    `json:"damage"`
	TopRail   string     `json:"toprail"`
	Viewport  bool       `json:"viewport"`
	Struts    bool       `json:"struts"`
	Lit       bool       `json:"lit"`
	Material  string     `json:"material"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbrcwResult struct {
	clikit.Result
	mbrcwReport
}

func mbrcwStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "sandbag":
		return 3.0, 1.25, 1.65
	case "scifi":
		return 2.8, 1.15, 2.10
	default: // concrete
		return 3.2, 1.10, 1.85
	}
}

func mbrcwDefaultTopRail(style string) string {
	switch style {
	case "scifi":
		return "chevron"
	default:
		return "wire"
	}
}

func mbrcwDefaultMaterial(style string) string {
	switch style {
	case "sandbag":
		return "desert"
	case "scifi":
		return "tactical"
	default:
		return "weathered"
	}
}

func mbrcwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		damage   float64
		topRail  string
		viewport bool
		struts   bool
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbrcwDefaultStyle, "barricade wall `style`: concrete, sandbag, or scifi")
	fs.Float64Var(&width, "length", 0, "overall wall `width` in meters (0 uses style default; 0.8..12.0)")
	fs.Float64Var(&depth, "depth", 0, "overall wall `depth` in meters (0 uses style default; 0.3..6.0)")
	fs.Float64Var(&height, "height", 0, "overall wall `height` in meters (0 uses style default; 0.5..5.0)")
	fs.Float64Var(&damage, "damage", mbrcwDefaultDamage, "battle `damage` and wear level in [0.0, 1.0]")
	fs.StringVar(&topRail, "toprail", "", "top rail attachment: wire, chevron, or none (default: style default)")
	fs.BoolVar(&viewport, "viewport", true, "include recessed firing slit / viewing viewport embrasure")
	fs.BoolVar(&struts, "struts", true, "include deployable rear stabilizing struts / outriggers")
	fs.BoolVar(&lit, "lit", true, "enable glowing energy barrier field, perimeter beacons, or field lights")
	fs.StringVar(&material, "material", "", "surface `material` preset: weathered, desert, urban, military, or tactical (default: style default)")
	fs.Int64Var(&seed, "seed", mbrcwDefaultSeed, "deterministic PRNG `seed` for damage, sandbag stacking, and variations")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh barricade takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh barricade needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "concrete", "sandbag", "scifi":
		default:
			return clikit.Usagef("-style must be concrete, sandbag, or scifi, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		defW, defD, defH := mbrcwStyleDefaults(style)
		if !visited["length"] {
			width = defW
		} else if !mbrcwIsFinite(width) || width < mbrcwMinWidth || width > mbrcwMaxWidth {
			return clikit.Usagef("-length must be in [%.1f, %.1f], got %v", mbrcwMinWidth, mbrcwMaxWidth, width)
		}
		if !visited["depth"] {
			depth = defD
		} else if !mbrcwIsFinite(depth) || depth < mbrcwMinDepth || depth > mbrcwMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mbrcwMinDepth, mbrcwMaxDepth, depth)
		}
		if !visited["height"] {
			height = defH
		} else if !mbrcwIsFinite(height) || height < mbrcwMinHeight || height > mbrcwMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mbrcwMinHeight, mbrcwMaxHeight, height)
		}

		if !mbrcwIsFinite(damage) || damage < 0.0 || damage > 1.0 {
			return clikit.Usagef("-damage must be in [0.0, 1.0], got %v", damage)
		}

		topRail = strings.ToLower(strings.TrimSpace(topRail))
		if topRail == "" {
			topRail = mbrcwDefaultTopRail(style)
		}
		switch topRail {
		case "wire", "chevron", "none":
		default:
			return clikit.Usagef("-toprail must be wire, chevron, or none, got %q", topRail)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = mbrcwDefaultMaterial(style)
		}
		switch material {
		case "weathered", "desert", "urban", "military", "tactical":
		default:
			return clikit.Usagef("-material must be weathered, desert, urban, military, or tactical, got %q", material)
		}

		opts := mbrcwOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Damage:   damage,
			TopRail:  topRail,
			Viewport: viewport,
			Struts:   struts,
			Lit:      lit,
			Material: material,
			Seed:     seed,
		}

		rep, err := mbrcwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbrcwResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbarricade"},
			mbrcwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, damage=%.2f, toprail=%s, viewport=%t, struts=%t, lit=%t, material=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Damage, rep.TopRail, rep.Viewport, rep.Struts, rep.Lit, rep.Material, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mbrcwMaterials struct {
	primary      *mbrcwSubmesh // Concrete body, burlap sandbags, or sci-fi composite armor plates
	secondary    *mbrcwSubmesh // Concrete base footing, timber revetment posts/planks, or dark sci-fi chassis
	metal        *mbrcwSubmesh // Galvanized steel rebar loops, razor wire, stanchions, hydraulic pistons
	darkMetal    *mbrcwSubmesh // Anchor bolts, strut baseplates, frame brackets, spilled rubble/dirt
	hazardYellow *mbrcwSubmesh // High-visibility safety yellow chevron stripes
	hazardBlack  *mbrcwSubmesh // Matte charcoal black chevron stripes & rubber bumpers
	viewport     *mbrcwSubmesh // Armored ballistic glass / viewport liner
	emissive     *mbrcwSubmesh // Glowing energy barrier field, perimeter strobe beacons, or field lights
	accent       *mbrcwSubmesh // Secondary tactical status LEDs / marker strips
}

func mbrcwAllSubmeshes(mats *mbrcwMaterials) []*mbrcwSubmesh {
	return []*mbrcwSubmesh{
		mats.primary,
		mats.secondary,
		mats.metal,
		mats.darkMetal,
		mats.hazardYellow,
		mats.hazardBlack,
		mats.viewport,
		mats.emissive,
		mats.accent,
	}
}

type mbrcwPalette struct {
	primaryColor   math3d.Vec4
	primaryRough   float32
	primaryMetal   float32
	secondaryColor math3d.Vec4
	secondaryRough float32
	secondaryMetal float32
	metalColor     math3d.Vec4
	metalRough     float32
	metalMetal     float32
	darkMetalColor math3d.Vec4
	emissiveColor  math3d.Vec4
	emissiveGlow   math3d.Vec3
	accentColor    math3d.Vec4
	accentGlow     math3d.Vec3
}

func mbrcwResolvePalette(style, preset string, lit bool) mbrcwPalette {
	p := mbrcwPalette{
		primaryColor:   math3d.Vec4{X: 0.56, Y: 0.55, Z: 0.52, W: 1.0},
		primaryRough:   0.86,
		primaryMetal:   0.04,
		secondaryColor: math3d.Vec4{X: 0.38, Y: 0.37, Z: 0.35, W: 1.0},
		secondaryRough: 0.90,
		secondaryMetal: 0.05,
		metalColor:     math3d.Vec4{X: 0.48, Y: 0.49, Z: 0.50, W: 1.0},
		metalRough:     0.46,
		metalMetal:     0.78,
		darkMetalColor: math3d.Vec4{X: 0.16, Y: 0.16, Z: 0.18, W: 1.0},
		emissiveColor:  math3d.Vec4{X: 0.92, Y: 0.58, Z: 0.14, W: 1.0},
		emissiveGlow:   math3d.Vec3{X: 2.2, Y: 1.25, Z: 0.22},
		accentColor:    math3d.Vec4{X: 0.90, Y: 0.22, Z: 0.15, W: 1.0},
		accentGlow:     math3d.Vec3{X: 2.1, Y: 0.30, Z: 0.18},
	}

	switch style {
	case "sandbag":
		p.primaryColor = math3d.Vec4{X: 0.62, Y: 0.54, Z: 0.40, W: 1.0} // woven burlap
		p.primaryRough = 0.93
		p.primaryMetal = 0.01
		p.secondaryColor = math3d.Vec4{X: 0.36, Y: 0.25, Z: 0.16, W: 1.0} // rough pine timber
		p.secondaryRough = 0.85
		p.secondaryMetal = 0.02
		p.darkMetalColor = math3d.Vec4{X: 0.26, Y: 0.21, Z: 0.16, W: 1.0} // trench earth & iron ties
		p.emissiveColor = math3d.Vec4{X: 0.48, Y: 0.92, Z: 0.38, W: 1.0}  // chem-light green
		p.emissiveGlow = math3d.Vec3{X: 0.65, Y: 2.15, Z: 0.45}
		p.accentColor = math3d.Vec4{X: 0.96, Y: 0.72, Z: 0.28, W: 1.0} // warm field lantern
		p.accentGlow = math3d.Vec3{X: 2.2, Y: 1.45, Z: 0.42}
	case "scifi":
		p.primaryColor = math3d.Vec4{X: 0.24, Y: 0.28, Z: 0.34, W: 1.0} // ballistic composite armor
		p.primaryRough = 0.38
		p.primaryMetal = 0.56
		p.secondaryColor = math3d.Vec4{X: 0.12, Y: 0.14, Z: 0.18, W: 1.0} // anodized chassis
		p.secondaryRough = 0.44
		p.secondaryMetal = 0.68
		p.metalColor = math3d.Vec4{X: 0.62, Y: 0.66, Z: 0.72, W: 1.0} // titanium pistons
		p.metalRough = 0.28
		p.metalMetal = 0.88
		p.emissiveColor = math3d.Vec4{X: 0.18, Y: 0.82, Z: 0.98, W: 1.0} // energy barrier cyan
		p.emissiveGlow = math3d.Vec3{X: 0.35, Y: 2.10, Z: 2.85}
		p.accentColor = math3d.Vec4{X: 0.98, Y: 0.54, Z: 0.12, W: 1.0} // tactical amber status LED
		p.accentGlow = math3d.Vec3{X: 2.4, Y: 1.10, Z: 0.18}
	}

	// Apply material preset tinting.
	switch preset {
	case "desert":
		if style == "concrete" {
			p.primaryColor = math3d.Vec4{X: 0.72, Y: 0.65, Z: 0.52, W: 1.0}
			p.secondaryColor = math3d.Vec4{X: 0.54, Y: 0.47, Z: 0.37, W: 1.0}
		} else if style == "scifi" {
			p.primaryColor = math3d.Vec4{X: 0.62, Y: 0.54, Z: 0.40, W: 1.0}
			p.secondaryColor = math3d.Vec4{X: 0.26, Y: 0.22, Z: 0.18, W: 1.0}
			p.emissiveColor = math3d.Vec4{X: 0.98, Y: 0.68, Z: 0.18, W: 1.0}
			p.emissiveGlow = math3d.Vec3{X: 2.45, Y: 1.55, Z: 0.30}
		}
	case "urban":
		if style == "sandbag" {
			p.primaryColor = math3d.Vec4{X: 0.45, Y: 0.44, Z: 0.42, W: 1.0}
			p.secondaryColor = math3d.Vec4{X: 0.25, Y: 0.24, Z: 0.24, W: 1.0}
		} else if style == "scifi" {
			p.primaryColor = math3d.Vec4{X: 0.19, Y: 0.20, Z: 0.22, W: 1.0}
			p.secondaryColor = math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.12, W: 1.0}
		} else {
			p.primaryColor = math3d.Vec4{X: 0.44, Y: 0.45, Z: 0.47, W: 1.0}
			p.secondaryColor = math3d.Vec4{X: 0.28, Y: 0.29, Z: 0.31, W: 1.0}
		}
	case "military":
		if style == "concrete" {
			p.primaryColor = math3d.Vec4{X: 0.45, Y: 0.48, Z: 0.39, W: 1.0}
			p.secondaryColor = math3d.Vec4{X: 0.31, Y: 0.33, Z: 0.27, W: 1.0}
		} else if style == "sandbag" {
			p.primaryColor = math3d.Vec4{X: 0.37, Y: 0.41, Z: 0.29, W: 1.0}
			p.secondaryColor = math3d.Vec4{X: 0.27, Y: 0.22, Z: 0.16, W: 1.0}
		} else {
			p.primaryColor = math3d.Vec4{X: 0.26, Y: 0.32, Z: 0.23, W: 1.0}
			p.secondaryColor = math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.13, W: 1.0}
			p.emissiveColor = math3d.Vec4{X: 0.32, Y: 0.94, Z: 0.46, W: 1.0}
			p.emissiveGlow = math3d.Vec3{X: 0.42, Y: 2.35, Z: 0.85}
		}
	case "tactical":
		if style == "concrete" {
			p.primaryColor = math3d.Vec4{X: 0.35, Y: 0.38, Z: 0.42, W: 1.0}
			p.secondaryColor = math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.26, W: 1.0}
		} else if style == "sandbag" {
			p.primaryColor = math3d.Vec4{X: 0.32, Y: 0.34, Z: 0.36, W: 1.0}
			p.secondaryColor = math3d.Vec4{X: 0.20, Y: 0.19, Z: 0.20, W: 1.0}
		}
	case "weathered":
		if style == "sandbag" {
			p.primaryColor = math3d.Vec4{X: 0.52, Y: 0.47, Z: 0.37, W: 1.0}
		} else if style == "scifi" {
			p.primaryColor = math3d.Vec4{X: 0.34, Y: 0.36, Z: 0.38, W: 1.0}
			p.primaryRough = 0.56
		}
	}

	if !lit {
		p.emissiveGlow = math3d.Vec3{}
		p.accentGlow = math3d.Vec3{}
		p.emissiveColor = math3d.Vec4{X: 0.14, Y: 0.18, Z: 0.22, W: 1.0}
		p.accentColor = math3d.Vec4{X: 0.18, Y: 0.18, Z: 0.20, W: 1.0}
	}

	return p
}

func mbrcwBuild(opts mbrcwOptions) (*scenemodel.Built, mbrcwReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbrcwDefaultStyle
	}
	switch style {
	case "concrete", "sandbag", "scifi":
	default:
		return nil, mbrcwReport{}, fmt.Errorf("gen mesh barricade: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mbrcwStyleDefaults(style)
	w := opts.Width
	if w == 0 {
		w = defW
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	}
	h := opts.Height
	if h == 0 {
		h = defH
	}
	if !mbrcwIsFinite(w) || w < mbrcwMinWidth || w > mbrcwMaxWidth {
		return nil, mbrcwReport{}, fmt.Errorf("gen mesh barricade: width out of range: %v", w)
	}
	if !mbrcwIsFinite(d) || d < mbrcwMinDepth || d > mbrcwMaxDepth {
		return nil, mbrcwReport{}, fmt.Errorf("gen mesh barricade: depth out of range: %v", d)
	}
	if !mbrcwIsFinite(h) || h < mbrcwMinHeight || h > mbrcwMaxHeight {
		return nil, mbrcwReport{}, fmt.Errorf("gen mesh barricade: height out of range: %v", h)
	}
	if !mbrcwIsFinite(opts.Damage) || opts.Damage < 0.0 || opts.Damage > 1.0 {
		return nil, mbrcwReport{}, fmt.Errorf("gen mesh barricade: damage out of range: %v", opts.Damage)
	}

	topRail := strings.ToLower(strings.TrimSpace(opts.TopRail))
	if topRail == "" {
		topRail = mbrcwDefaultTopRail(style)
	}
	switch topRail {
	case "wire", "chevron", "none":
	default:
		return nil, mbrcwReport{}, fmt.Errorf("gen mesh barricade: unsupported toprail %q", opts.TopRail)
	}

	material := strings.ToLower(strings.TrimSpace(opts.Material))
	if material == "" {
		material = mbrcwDefaultMaterial(style)
	}
	switch material {
	case "weathered", "desert", "urban", "military", "tactical":
	default:
		return nil, mbrcwReport{}, fmt.Errorf("gen mesh barricade: unsupported material %q", opts.Material)
	}

	resolvedOpts := mbrcwOptions{
		Style:    style,
		Width:    w,
		Depth:    d,
		Height:   h,
		Damage:   opts.Damage,
		TopRail:  topRail,
		Viewport: opts.Viewport,
		Struts:   opts.Struts,
		Lit:      opts.Lit,
		Material: material,
		Seed:     opts.Seed,
	}

	mats := &mbrcwMaterials{
		primary:      &mbrcwSubmesh{},
		secondary:    &mbrcwSubmesh{},
		metal:        &mbrcwSubmesh{},
		darkMetal:    &mbrcwSubmesh{},
		hazardYellow: &mbrcwSubmesh{},
		hazardBlack:  &mbrcwSubmesh{},
		viewport:     &mbrcwSubmesh{},
		emissive:     &mbrcwSubmesh{},
		accent:       &mbrcwSubmesh{},
	}
	rng := mbrcwNewRNG(resolvedOpts.Seed)

	switch style {
	case "concrete":
		mbrcwBuildConcrete(mats, resolvedOpts, rng)
	case "sandbag":
		mbrcwBuildSandbag(mats, resolvedOpts, rng)
	case "scifi":
		mbrcwBuildSciFi(mats, resolvedOpts, rng)
	}

	mbrcwFitAndGround(mats, w, h, d)

	pal := mbrcwResolvePalette(style, material, resolvedOpts.Lit)

	emissiveRough := float32(0.18)
	if !resolvedOpts.Lit {
		emissiveRough = 0.34
	}

	matDefs := []struct {
		sub *mbrcwSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.primary,
			mat: scenemodel.Material{
				Name:        "barricade_primary",
				DoubleSided: true,
				BaseColor:   pal.primaryColor,
				Roughness:   pal.primaryRough,
				Metallic:    pal.primaryMetal,
			},
		},
		{
			sub: mats.secondary,
			mat: scenemodel.Material{
				Name:      "barricade_secondary",
				BaseColor: pal.secondaryColor,
				Roughness: pal.secondaryRough,
				Metallic:  pal.secondaryMetal,
			},
		},
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name:      "barricade_steel_hardware",
				BaseColor: pal.metalColor,
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			sub: mats.darkMetal,
			mat: scenemodel.Material{
				Name:      "barricade_dark_anchor",
				BaseColor: pal.darkMetalColor,
				Roughness: 0.72,
				Metallic:  0.32,
			},
		},
		{
			sub: mats.hazardYellow,
			mat: scenemodel.Material{
				Name:      "barricade_hazard_yellow",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.72, Z: 0.08, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.hazardBlack,
			mat: scenemodel.Material{
				Name:      "barricade_hazard_black",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0},
				Roughness: 0.58,
				Metallic:  0.14,
			},
		},
		{
			sub: mats.viewport,
			mat: scenemodel.Material{
				Name:      "barricade_ballistic_viewport",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.16, Z: 0.21, W: 1.0},
				Roughness: 0.12,
				Metallic:  0.22,
			},
		},
		{
			sub: mats.emissive,
			mat: scenemodel.Material{
				Name:      "barricade_energy_field",
				BaseColor: pal.emissiveColor,
				Roughness: emissiveRough,
				Metallic:  0.10,
				Emissive:  pal.emissiveGlow,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "barricade_status_beacon",
				BaseColor: pal.accentColor,
				Roughness: emissiveRough,
				Metallic:  0.08,
				Emissive:  pal.accentGlow,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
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
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("barricadewall")
	if err := root.AddChild(node); err != nil {
		return nil, mbrcwReport{}, fmt.Errorf("gen mesh barricade: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"barricadewall": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "barricadewall",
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

	rep := mbrcwReport{
		Style:     style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Damage:    resolvedOpts.Damage,
		TopRail:   topRail,
		Viewport:  resolvedOpts.Viewport,
		Struts:    resolvedOpts.Struts,
		Lit:       resolvedOpts.Lit,
		Material:  material,
		Seed:      resolvedOpts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbrcwCleanVec3(bMin),
		BoundsMax: mbrcwCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbrcwWriteGLB(outPath string, opts mbrcwOptions) (mbrcwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbrcwReport{}, errors.New("gen mesh barricade: output path is required")
	}
	built, rep, err := mbrcwBuild(opts)
	if err != nil {
		return mbrcwReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbrcwReport{}, fmt.Errorf("gen mesh barricade: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbrcwReport{}, fmt.Errorf("gen mesh barricade: mkdir: %w", err)
	}
	if err := mbrcwWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbrcwReport{}, fmt.Errorf("gen mesh barricade: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Style 1: Reinforced Concrete Jersey / T-Wall Barrier with Rebar Loops
// ============================================================================

func mbrcwBuildConcrete(mats *mbrcwMaterials, opts mbrcwOptions, rng *mbrcwRNG) {
	// Canonical build dimensions (scaled to requested width/height/depth at the end).
	const (
		w     = 3.20
		wallH = 1.42
		baseD = 0.72
		kneeD = 0.44
		topD  = 0.24
	)
	halfW := w * 0.5

	// Stepped Jersey / T-wall cross-section in YZ (counter-clockwise looking from +X).
	// Base plinth -> lower deflection slope -> upper steeper wall -> beveled crown.
	baseProfile := [][2]float64{
		{0.00, -baseD * 0.5},
		{0.14, -baseD * 0.5},
		{0.34, -kneeD * 0.5},
		{wallH - 0.06, -topD * 0.5},
		{wallH, -topD * 0.38},
		{wallH, topD * 0.38},
		{wallH - 0.06, topD * 0.5},
		{0.34, kneeD * 0.5},
		{0.14, baseD * 0.5},
		{0.00, baseD * 0.5},
	}

	// Extrude wall in longitudinal slices along X to support organic edge chipping/spalling.
	const slices = 16
	damage := opts.Damage
	for i := 0; i < slices; i++ {
		x0 := -halfW + w*float64(i)/float64(slices)
		x1 := -halfW + w*float64(i+1)/float64(slices)
		prof0 := make([][2]float64, len(baseProfile))
		prof1 := make([][2]float64, len(baseProfile))
		copy(prof0, baseProfile)
		copy(prof1, baseProfile)

		// Apply subtle spalling dents along the top crown and upper slopes when damaged.
		if damage > 0.02 {
			if i > 0 && i < slices-1 && rng.float64() < 0.25+0.45*damage {
				dip := (0.015 + 0.065*damage) * (0.4 + 0.6*rng.float64())
				prof0[4][0] -= dip
				prof0[5][0] -= dip
				prof1[4][0] -= dip * 0.75
				prof1[5][0] -= dip * 0.75
				if rng.float64() < 0.5 {
					prof0[6][1] -= dip * 0.45
				} else {
					prof0[3][1] += dip * 0.45
				}
			}
		}

		capLeft := i == 0
		capRight := i == slices-1
		mbrcwAddExtrudedProfile(mats.primary, x0, x1, prof0, prof1, capLeft, capRight)
	}

	// Darkened concrete base footing pads with forklift / drainage scupper gaps.
	for _, xCenter := range []float64{-halfW + 0.38, 0.0, halfW - 0.38} {
		mats.secondary.addBox(xCenter, 0.04, 0.0, 0.68, 0.08, baseD+0.04)
	}

	// Interlocking tongue-and-groove vertical end keys on left (-X) and right (+X).
	mats.secondary.addBox(-halfW-0.035, 0.68, 0.0, 0.07, 0.96, 0.13)
	mats.secondary.addBox(halfW+0.025, 0.68, -0.09, 0.05, 0.96, 0.06)
	mats.secondary.addBox(halfW+0.025, 0.68, 0.09, 0.05, 0.96, 0.06)

	// Dual recessed lifting-lug pockets and arched steel rebar lifting loops along the top crown.
	for _, lx := range []float64{-halfW * 0.58, halfW * 0.58} {
		mats.secondary.addBox(lx, wallH-0.01, 0.0, 0.22, 0.04, 0.14)
		// Bent rebar U-loop rising above the crown.
		loopPts := make([]math3d.Vec3, 0, 9)
		for k := 0; k <= 8; k++ {
			t := float64(k) / 8.0
			ang := t * math.Pi
			px := lx - 0.065*math.Cos(ang)
			py := wallH + 0.01 + 0.11*math.Sin(ang)
			loopPts = append(loopPts, mbrcwV3(px, py, 0.0))
		}
		mbrcwAddTubePath(mats.metal, loopPts, 0.014, 8, true)
	}

	// Horizontal structural reinforcement ribs along the lower slope.
	for _, rx := range []float64{-halfW * 0.72, 0.0, halfW * 0.72} {
		mats.secondary.addBox(rx, 0.24, baseD*0.30, 0.12, 0.26, 0.10)
		mats.secondary.addBox(rx, 0.24, -baseD*0.30, 0.12, 0.26, 0.10)
	}

	// Recessed firing slit / viewing viewport embrasure.
	if opts.Viewport {
		vpY := 1.04
		vpW := 0.84
		vpH := 0.20
		vpZ := topD * 0.52
		// Heavy steel embrasure surround (top lintel, bottom sill, left/right jambs).
		mats.darkMetal.addBox(0, vpY+vpH*0.5+0.03, 0, vpW+0.16, 0.06, vpZ*2+0.08)
		mats.darkMetal.addBox(0, vpY-vpH*0.5-0.03, 0, vpW+0.16, 0.06, vpZ*2+0.08)
		mats.darkMetal.addBox(-vpW*0.5-0.04, vpY, 0, 0.08, vpH, vpZ*2+0.08)
		mats.darkMetal.addBox(vpW*0.5+0.04, vpY, 0, 0.08, vpH, vpZ*2+0.08)
		// Central ballistic divider mullion and recessed armored viewport glazing.
		mats.metal.addBox(0, vpY, 0, 0.045, vpH, vpZ*2+0.06)
		mats.viewport.addBox(0, vpY, 0, vpW-0.02, vpH-0.02, vpZ*1.65)
		// Corner rivets on the front armor bezel.
		for _, sx := range []float64{-vpW*0.5 - 0.04, vpW*0.5 + 0.04} {
			for _, sy := range []float64{vpY - vpH*0.5 - 0.03, vpY + vpH*0.5 + 0.03} {
				mats.metal.addSphere(sx, sy, vpZ+0.042, 0.015, 0.015, 0.012, 6, 4)
			}
		}
	}

	// Battle damage: exposed twisted rebar cages, spall craters, and concrete rubble chunks.
	if damage > 0.05 {
		rebarCount := 2 + int(math.Round(damage*6.0))
		for i := 0; i < rebarCount; i++ {
			rx := (rng.float64()*1.7 - 0.85) * halfW
			ry := 0.48 + rng.float64()*(wallH-0.62)
			rz := topD*0.42 + 0.04
			if rng.float64() < 0.35 {
				rz = -rz
			}
			// Spalled dark concrete crater recess.
			mats.darkMetal.addSphere(rx, ry, rz, 0.07+0.08*damage, 0.06+0.06*damage, 0.035, 8, 5)
			// Bent exposed rebar rod protruding from the spall.
			bendX := (rng.float64() - 0.5) * 0.14
			bendY := (rng.float64() - 0.3) * 0.12
			outZ := 0.10 + 0.12*damage
			if rz < 0 {
				outZ = -outZ
			}
			p0 := mbrcwV3(rx-0.04, ry, rz)
			p1 := mbrcwV3(rx+bendX*0.5, ry+bendY*0.5, rz+outZ*0.6)
			p2 := mbrcwV3(rx+bendX, ry+bendY, rz+outZ)
			mbrcwAddTubePath(mats.metal, []math3d.Vec3{p0, p1, p2}, 0.009, 6, true)
		}

		rubbleCount := 4 + int(math.Round(damage*10.0))
		for i := 0; i < rubbleCount; i++ {
			cx := (rng.float64()*2.0 - 1.0) * (halfW - 0.12)
			cz := (baseD*0.5 + 0.06 + rng.float64()*0.18)
			if rng.float64() < 0.45 {
				cz = -cz
			}
			rad := 0.035 + rng.float64()*0.065*damage
			mats.primary.addSphere(cx, rad*0.62, cz, rad*1.25, rad*0.75, rad, 6, 4)
		}
	}

	// Deployable rear stabilizing struts on the defender (-Z) side.
	if opts.Struts {
		for _, sx := range []float64{-halfW * 0.62, halfW * 0.62} {
			footZ := -baseD*0.5 - 0.36
			// Heavy steel ground anchor plate with 4 anchor bolts.
			mats.darkMetal.addBox(sx, 0.025, footZ, 0.24, 0.05, 0.26)
			for _, bx := range []float64{-0.08, 0.08} {
				for _, bz := range []float64{-0.09, 0.09} {
					mats.metal.addCylinder(mbrcwV3(sx+bx, 0.05, footZ+bz), mbrcwV3(sx+bx, 0.08, footZ+bz), 0.014, 0.014, 6, true, true)
				}
			}
			// Upper wall mounting bracket.
			mats.darkMetal.addBox(sx, 1.08, -topD*0.5-0.05, 0.20, 0.20, 0.08)
			// Primary angled compression strut.
			mats.metal.addCylinder(mbrcwV3(sx, 0.05, footZ), mbrcwV3(sx, 1.08, -topD*0.5-0.05), 0.036, 0.036, 8, true, true)
			// Horizontal tie-back bar from base footing to anchor plate.
			mats.darkMetal.addBox(sx, 0.08, -baseD*0.5-0.18, 0.08, 0.05, 0.36)
		}
	}

	// Top rail attachment (wire, chevron, or none).
	switch opts.TopRail {
	case "wire":
		mbrcwAddRazorWireTopRail(mats, w-0.16, wallH, 0.0, 0.38, 12, rng)
	case "chevron":
		mbrcwAddChevronTopRail(mats, w-0.24, wallH+0.12, 0.0, 0.22, 0.09, 9)
	}

	// Perimeter corner warning beacons (lit when -lit=true).
	for _, bx := range []float64{-halfW + 0.16, halfW - 0.16} {
		mats.darkMetal.addCylinder(mbrcwV3(bx, wallH, 0.0), mbrcwV3(bx, wallH+0.06, 0.0), 0.038, 0.032, 8, true, true)
		mats.emissive.addCylinder(mbrcwV3(bx, wallH+0.06, 0.0), mbrcwV3(bx, wallH+0.13, 0.0), 0.030, 0.026, 8, true, true)
		mats.accent.addSphere(bx, wallH+0.135, 0.0, 0.025, 0.018, 0.025, 8, 5)
	}
}

// ============================================================================
// Style 2: Stacked Sandbag & Timber Trench Barricade
// ============================================================================

func mbrcwBuildSandbag(mats *mbrcwMaterials, opts mbrcwOptions, rng *mbrcwRNG) {
	const (
		w       = 3.00
		bagW    = 0.48
		bagH    = 0.19
		bagD    = 0.32
		courses = 6
	)
	halfW := w * 0.5
	damage := opts.Damage

	// Stacked running-bond courses of plump woven burlap sandbags (2 rows deep).
	for c := 0; c < courses; c++ {
		y := float64(c)*bagH*0.92 + bagH*0.5
		// Slight batter inward as wall rises.
		rowOffset := 0.012 * float64(c)
		for row := 0; row < 2; row++ {
			zBase := -bagD*0.48 + float64(row)*(bagD*0.96)
			if row == 0 {
				zBase += rowOffset
			} else {
				zBase -= rowOffset
			}
			// Stagger alternating courses and rows.
			stagger := 0.0
			if (c+row)%2 == 1 {
				stagger = bagW * 0.5
			}
			count := int(math.Floor((w-stagger)/bagW)) + 1
			startX := -halfW + bagW*0.5 + stagger*0.5
			for i := 0; i < count; i++ {
				bx := startX + float64(i)*bagW*0.96
				if bx-bagW*0.42 < -halfW-0.06 || bx+bagW*0.42 > halfW+0.06 {
					continue
				}
				// Leave firing embrasure gap in courses 3-4 at center when viewport is enabled.
				if opts.Viewport && (c == 3 || c == 4) && math.Abs(bx) < 0.40 {
					continue
				}
				// Organic deterministic jitter + damage slump.
				jx := (rng.float64() - 0.5) * (0.018 + 0.04*damage)
				jy := (rng.float64() - 0.5) * (0.010 + 0.03*damage)
				jz := (rng.float64() - 0.5) * (0.018 + 0.045*damage)
				yaw := (rng.float64() - 0.5) * (0.08 + 0.24*damage)
				pitch := (rng.float64() - 0.5) * (0.04 + 0.16*damage)

				// Occasional slumped/burst bag on high damage.
				scaleY := 1.0
				if damage > 0.3 && c >= courses-2 && rng.float64() < 0.22*damage {
					scaleY = 0.72
					jy -= 0.03
				}
				mbrcwAddPillowedBag(mats.primary, bx+jx, y+jy, zBase+jz, bagW*0.50, bagH*0.52*scaleY, bagD*0.50, yaw, pitch)
			}
		}
	}

	wallTopY := float64(courses)*bagH*0.92 + 0.06

	// Heavy vertical timber revetment posts driven along the rear (-Z) face and ends.
	postXs := []float64{-halfW + 0.10, -0.52, 0.52, halfW - 0.10}
	for _, px := range postXs {
		postH := wallTopY + 0.18
		if damage > 0.1 {
			postH -= rng.float64() * 0.08 * damage
		}
		mats.secondary.addCylinder(mbrcwV3(px, 0.0, -bagD-0.07), mbrcwV3(px, postH, -bagD-0.07), 0.072, 0.064, 8, true, true)
		// Iron tie-band collars securing posts.
		mats.metal.addCylinder(mbrcwV3(px, 0.42, -bagD-0.07), mbrcwV3(px, 0.46, -bagD-0.07), 0.078, 0.078, 8, true, true)
		mats.metal.addCylinder(mbrcwV3(px, 0.96, -bagD-0.07), mbrcwV3(px, 1.00, -bagD-0.07), 0.078, 0.078, 8, true, true)
	}

	// Horizontal timber retaining planks behind the sandbags and rear duckboard firestep.
	for _, py := range []float64{0.24, 0.58, 0.92} {
		mats.secondary.addBox(0.0, py, -bagD-0.01, w-0.12, 0.15, 0.05)
	}
	// Timber firestep duckboard along the defender side (-Z).
	mats.secondary.addBox(0.0, 0.08, -bagD-0.30, w-0.24, 0.05, 0.36)
	for _, sx := range []float64{-halfW + 0.34, 0.0, halfW - 0.34} {
		mats.secondary.addBox(sx, 0.03, -bagD-0.30, 0.10, 0.06, 0.38)
	}

	// Timber-framed firing embrasure / loophole lintel & armored shutter.
	if opts.Viewport {
		vpY := 3.5*bagH*0.92 + bagH*0.45
		vpW := 0.78
		vpH := bagH * 1.75
		// Heavy overhead timber lintel and sill beams spanning the gap.
		mats.secondary.addBox(0.0, vpY+vpH*0.5+0.045, 0.0, vpW+0.36, 0.09, bagD*2.05)
		mats.secondary.addBox(0.0, vpY-vpH*0.5-0.04, 0.0, vpW+0.30, 0.08, bagD*2.02)
		// Side timber jamb posts.
		mats.secondary.addBox(-vpW*0.5-0.04, vpY, 0.0, 0.08, vpH, bagD*1.96)
		mats.secondary.addBox(vpW*0.5+0.04, vpY, 0.0, 0.08, vpH, bagD*1.96)
		// Slotted ballistic steel viewing plate inside the embrasure.
		mats.darkMetal.addBox(0.0, vpY+0.07, 0.0, vpW-0.02, 0.08, 0.04)
		mats.viewport.addBox(0.0, vpY-0.02, 0.0, vpW-0.04, 0.11, 0.025)
	}

	// Damage: spilled dirt mounds and tumbled sandbags at the base.
	if damage > 0.05 {
		moundCount := 3 + int(math.Round(damage*6.0))
		for i := 0; i < moundCount; i++ {
			mx := (rng.float64()*2.0 - 1.0) * (halfW - 0.18)
			mz := bagD + 0.10 + rng.float64()*0.18
			r := 0.10 + rng.float64()*0.14*damage
			mats.darkMetal.addSphere(mx, r*0.35, mz, r*1.4, r*0.55, r*1.2, 8, 5)
		}
		if damage > 0.35 {
			mbrcwAddPillowedBag(mats.primary, -halfW*0.42, 0.09, bagD+0.24, bagW*0.46, bagH*0.44, bagD*0.46, 0.42, 0.12)
		}
	}

	// Deployable angled timber raker shores / stabilizing struts on the defender (-Z) side.
	if opts.Struts {
		for _, sx := range []float64{-halfW + 0.36, halfW - 0.36} {
			stakeZ := -bagD - 0.56
			// Driven ground stake.
			mats.secondary.addCylinder(mbrcwV3(sx, 0.0, stakeZ), mbrcwV3(sx, 0.28, stakeZ), 0.048, 0.042, 7, true, true)
			// Diagonal timber raker prop.
			mats.secondary.addCylinder(mbrcwV3(sx, 0.08, stakeZ), mbrcwV3(sx, wallTopY-0.18, -bagD-0.07), 0.050, 0.046, 7, true, true)
			// Iron lashing bolt.
			mats.metal.addBox(sx, 0.14, stakeZ+0.03, 0.11, 0.04, 0.08)
		}
	}

	// Top rail attachment.
	switch opts.TopRail {
	case "wire":
		mbrcwAddRazorWireTopRail(mats, w-0.18, wallTopY, 0.04, 0.36, 11, rng)
	case "chevron":
		mbrcwAddChevronTopRail(mats, w-0.30, wallTopY+0.12, 0.0, 0.20, 0.07, 8)
	}

	// Tactical chem-lights & field lantern beacons mounted on outer timber posts.
	for _, bx := range []float64{-halfW + 0.10, halfW - 0.10} {
		mats.darkMetal.addBox(bx, wallTopY+0.06, -bagD-0.14, 0.06, 0.12, 0.06)
		mats.emissive.addCylinder(mbrcwV3(bx, wallTopY-0.02, -bagD-0.16), mbrcwV3(bx, wallTopY+0.12, -bagD-0.16), 0.018, 0.018, 8, true, true)
		mats.accent.addSphere(bx, wallTopY+0.15, -bagD-0.14, 0.024, 0.024, 0.024, 8, 5)
	}
}

// ============================================================================
// Style 3: Deployable Sci-Fi Energy / Ballistic Riot Shield Wall
// ============================================================================

func mbrcwBuildSciFi(mats *mbrcwMaterials, opts mbrcwOptions, rng *mbrcwRNG) {
	const (
		w          = 2.80
		lowerH     = 1.18
		totalH     = 1.98
		baseD      = 0.62
		bulkheadD  = 0.26
		pylonW     = 0.28
		fieldSpanW = w - pylonW*2 - 0.08
	)
	halfW := w * 0.5
	damage := opts.Damage

	// Armored base plinth with recessed power-cell bay and leveling foot pads.
	mats.secondary.addBox(0.0, 0.10, 0.0, w-0.10, 0.20, baseD)
	for _, fx := range []float64{-halfW + 0.26, 0.0, halfW - 0.26} {
		mats.darkMetal.addBox(fx, 0.03, baseD*0.5+0.05, 0.34, 0.06, 0.16)
		mats.darkMetal.addBox(fx, 0.03, -baseD*0.5-0.05, 0.34, 0.06, 0.16)
	}

	// Recessed glowing power-cell core module on the rear (-Z) plinth face.
	mats.darkMetal.addBox(0.0, 0.24, -baseD*0.32, 0.72, 0.24, 0.22)
	mats.emissive.addCylinder(mbrcwV3(-0.24, 0.24, -baseD*0.42), mbrcwV3(0.24, 0.24, -baseD*0.42), 0.042, 0.042, 10, true, true)

	// Lower sloped ballistic composite armor bulkhead (angled glacis + vertical rib plates).
	glacisProf := [][2]float64{
		{0.18, -bulkheadD * 0.58},
		{0.52, -bulkheadD * 0.50},
		{lowerH, -bulkheadD * 0.44},
		{lowerH, bulkheadD * 0.44},
		{0.52, bulkheadD * 0.68},
		{0.18, bulkheadD * 0.92},
	}
	mbrcwAddExtrudedProfile(mats.primary, -fieldSpanW*0.5, fieldSpanW*0.5, glacisProf, glacisProf, true, true)

	// Bolted front ballistic reinforcement armor panels (3 modular plates across width).
	panelW := (fieldSpanW - 0.14) / 3.0
	for i := 0; i < 3; i++ {
		px := -fieldSpanW*0.5 + 0.07 + panelW*(float64(i)+0.5)
		tilt := 0.0
		dz := 0.0
		if damage > 0.1 && rng.float64() < 0.4+0.4*damage {
			tilt = (rng.float64() - 0.5) * 0.12 * damage
			dz = rng.float64() * 0.025 * damage
		}
		mats.primary.addOrientedBox(mbrcwV3(px, 0.78, bulkheadD*0.54+dz), panelW-0.05, 0.64, 0.06, tilt, 0.0, 0.0)
		// Panel fasteners.
		for _, sx := range []float64{-panelW * 0.38, panelW * 0.38} {
			mats.metal.addSphere(px+sx, 1.02, bulkheadD*0.58+dz, 0.015, 0.015, 0.012, 6, 4)
			mats.metal.addSphere(px+sx, 0.54, bulkheadD*0.58+dz, 0.015, 0.015, 0.012, 6, 4)
		}
	}

	// Flanking vertical energy-emitter pylons with stacked cooling fins and status LEDs.
	for _, side := range []float64{-1.0, 1.0} {
		px := side * (halfW - pylonW*0.5)
		// Main pylon chassis.
		mats.secondary.addBox(px, totalH*0.5, 0.0, pylonW, totalH-0.08, bulkheadD+0.14)
		// Armored outer shoulder shroud.
		mats.primary.addBox(px+side*0.04, totalH*0.56, 0.0, pylonW*0.86, totalH*0.72, bulkheadD+0.06)
		// Stacked horizontal heat-sink cooling fins along outer edge.
		for f := 0; f < 6; f++ {
			fy := 0.42 + float64(f)*0.24
			finOff := 0.0
			if damage > 0.25 && rng.float64() < 0.3*damage {
				finOff = (rng.float64() - 0.5) * 0.04 * damage
			}
			mats.metal.addBox(px+side*(pylonW*0.52), fy+finOff, 0.0, 0.06, 0.035, bulkheadD+0.02)
		}
		// Vertical tactical status LED strip on front and rear of each pylon.
		mats.accent.addBox(px, totalH*0.62, bulkheadD*0.5+0.075, 0.045, 0.62, 0.02)
		mats.accent.addBox(px, totalH*0.62, -bulkheadD*0.5-0.075, 0.045, 0.62, 0.02)
		// Emitter projector lenses facing inward toward the barrier field.
		for _, ey := range []float64{lowerH + 0.14, totalH - 0.18} {
			mats.metal.addCylinder(
				mbrcwV3(px-side*pylonW*0.48, ey, 0.0),
				mbrcwV3(px-side*(pylonW*0.56), ey, 0.0),
				0.048, 0.038, 10, true, true,
			)
			mats.emissive.addSphere(px-side*(pylonW*0.56), ey, 0.0, 0.028, 0.032, 0.032, 8, 5)
		}
	}

	// Upper and lower plasma emitter rails spanning between pylons.
	mats.secondary.addBox(0.0, lowerH+0.04, 0.0, fieldSpanW+0.06, 0.08, bulkheadD*0.85)
	mats.secondary.addBox(0.0, totalH-0.06, 0.0, fieldSpanW+0.12, 0.09, bulkheadD*0.78)
	mats.metal.addBox(0.0, lowerH+0.085, 0.0, fieldSpanW, 0.025, 0.10)
	mats.metal.addBox(0.0, totalH-0.11, 0.0, fieldSpanW, 0.025, 0.10)

	// Upper glowing energy barrier field spanning between emitter rails.
	fieldBot := lowerH + 0.10
	fieldTop := totalH - 0.12
	fieldH := fieldTop - fieldBot
	fieldMidY := 0.5 * (fieldBot + fieldTop)
	// Main projected energy shield curtain.
	mats.emissive.addBox(0.0, fieldMidY, 0.0, fieldSpanW-0.04, fieldH-0.02, 0.028)
	// Projected hexagonal/vertical energy rib nodes across the barrier field.
	const ribs = 5
	for i := 1; i < ribs; i++ {
		rx := -fieldSpanW*0.5 + fieldSpanW*float64(i)/float64(ribs)
		mats.emissive.addBox(rx, fieldMidY, 0.0, 0.024, fieldH, 0.044)
	}
	mats.emissive.addBox(0.0, fieldMidY, 0.0, fieldSpanW-0.02, 0.028, 0.042)

	// Armored viewing viewport / tactical firing port integrated into upper bulkhead.
	if opts.Viewport {
		vpY := lowerH - 0.18
		vpW := 0.86
		vpH := 0.18
		mats.darkMetal.addBox(0.0, vpY+vpH*0.5+0.028, 0.0, vpW+0.14, 0.055, bulkheadD+0.16)
		mats.darkMetal.addBox(0.0, vpY-vpH*0.5-0.028, 0.0, vpW+0.14, 0.055, bulkheadD+0.16)
		mats.darkMetal.addBox(-vpW*0.5-0.035, vpY, 0.0, 0.07, vpH, bulkheadD+0.16)
		mats.darkMetal.addBox(vpW*0.5+0.035, vpY, 0.0, 0.07, vpH, bulkheadD+0.16)
		mats.viewport.addBox(0.0, vpY, 0.0, vpW-0.02, vpH-0.02, bulkheadD+0.06)
		// Targeting bezel corner pips.
		mats.accent.addBox(-vpW*0.44, vpY, bulkheadD*0.5+0.082, 0.03, 0.08, 0.015)
		mats.accent.addBox(vpW*0.44, vpY, bulkheadD*0.5+0.082, 0.03, 0.08, 0.015)
	}

	// Battle damage: impact scorch craters and hanging conduit cables.
	if damage > 0.05 {
		scorchCount := 2 + int(math.Round(damage*5.0))
		for i := 0; i < scorchCount; i++ {
			sx := (rng.float64()*1.6 - 0.8) * (fieldSpanW * 0.5)
			sy := 0.34 + rng.float64()*(lowerH-0.46)
			mats.darkMetal.addSphere(sx, sy, bulkheadD*0.58, 0.055+0.05*damage, 0.045+0.04*damage, 0.022, 8, 5)
		}
		if damage > 0.25 {
			// Hanging severed power conduit looping out of the left pylon.
			cx := -halfW + pylonW + 0.02
			cablePts := []math3d.Vec3{
				mbrcwV3(cx, lowerH-0.12, -bulkheadD*0.48),
				mbrcwV3(cx+0.14, lowerH-0.36, -bulkheadD*0.62),
				mbrcwV3(cx+0.26, lowerH-0.52, -bulkheadD*0.56),
				mbrcwV3(cx+0.34, lowerH-0.38, -bulkheadD*0.46),
			}
			mbrcwAddTubePath(mats.darkMetal, cablePts, 0.014, 6, true)
		}
	}

	// Deployable hydraulic rear stabilizing outrigger struts.
	if opts.Struts {
		for _, side := range []float64{-1.0, 1.0} {
			sx := side * (halfW - pylonW*0.5)
			footZ := -baseD*0.5 - 0.42
			// Heavy articulated anchor pad.
			mats.darkMetal.addBox(sx, 0.035, footZ, 0.26, 0.07, 0.28)
			mats.secondary.addBox(sx, 0.09, footZ, 0.14, 0.08, 0.14)
			// Upper clevis mount on rear of pylon.
			mats.darkMetal.addBox(sx, 1.12, -bulkheadD*0.5-0.09, 0.16, 0.18, 0.10)
			// Hydraulic outer cylinder housing (upper half).
			pTop := mbrcwV3(sx, 1.12, -bulkheadD*0.5-0.09)
			pFoot := mbrcwV3(sx, 0.09, footZ)
			pMid := mbrcwLerp(pTop, pFoot, 0.56)
			mats.secondary.addCylinder(pTop, pMid, 0.048, 0.046, 10, true, true)
			// Chrome telescoping hydraulic piston rod (lower half).
			mats.metal.addCylinder(pMid, pFoot, 0.028, 0.028, 10, true, true)
			// Lower stabilizing link bar.
			mats.darkMetal.addCylinder(mbrcwV3(sx, 0.12, -baseD*0.45), mbrcwV3(sx, 0.09, footZ), 0.026, 0.026, 8, true, true)
		}
	}

	// Top rail attachment.
	switch opts.TopRail {
	case "chevron":
		mbrcwAddChevronTopRail(mats, w-0.14, totalH+0.09, 0.0, 0.18, 0.14, 10)
	case "wire":
		mbrcwAddRazorWireTopRail(mats, w-0.20, totalH, 0.0, 0.32, 10, rng)
	}
}

// ============================================================================
// Shared Tactical Attachments (Razor-Wire Coil & Hazard Chevron Top Rail)
// ============================================================================

func mbrcwAddRazorWireTopRail(mats *mbrcwMaterials, spanW, baseY, centerZ, coilH float64, loops int, rng *mbrcwRNG) {
	halfW := spanW * 0.5
	// Angled Y-bracket stanchions along the top crown.
	stanchionCount := 4
	for i := 0; i < stanchionCount; i++ {
		t := float64(i) / float64(stanchionCount-1)
		sx := -halfW + t*spanW
		mats.darkMetal.addBox(sx, baseY+0.02, centerZ, 0.09, 0.04, 0.11)
		mats.metal.addCylinder(mbrcwV3(sx, baseY+0.03, centerZ), mbrcwV3(sx, baseY+coilH*0.42, centerZ), 0.016, 0.014, 6, true, true)
		mats.metal.addCylinder(mbrcwV3(sx, baseY+coilH*0.38, centerZ), mbrcwV3(sx, baseY+coilH*0.92, centerZ+0.13), 0.013, 0.011, 6, true, true)
		mats.metal.addCylinder(mbrcwV3(sx, baseY+coilH*0.38, centerZ), mbrcwV3(sx, baseY+coilH*0.92, centerZ-0.13), 0.013, 0.011, 6, true, true)
	}

	// Horizontal tension support wires.
	for _, dz := range []float64{-0.12, 0.0, 0.12} {
		wy := baseY + coilH*0.86
		if dz == 0 {
			wy = baseY + coilH*0.44
		}
		mats.metal.addCylinder(mbrcwV3(-halfW, wy, centerZ+dz), mbrcwV3(halfW, wy, centerZ+dz), 0.005, 0.005, 5, true, true)
	}

	// Helical concertina razor-wire coil spanning the top rail.
	coilRadius := coilH * 0.44
	coilCenterY := baseY + coilRadius + 0.05
	steps := loops * 12
	pts := make([]math3d.Vec3, 0, steps+1)
	for i := 0; i <= steps; i++ {
		frac := float64(i) / float64(steps)
		ang := frac * float64(loops) * 2.0 * math.Pi
		px := -halfW + frac*spanW
		jitter := (rng.float64() - 0.5) * 0.008
		py := coilCenterY + (coilRadius+jitter)*math.Sin(ang)
		pz := centerZ + (coilRadius*0.82+jitter)*math.Cos(ang)
		pts = append(pts, mbrcwV3(px, py, pz))
	}
	mbrcwAddTubePath(mats.metal, pts, 0.0075, 5, true)

	// Razor barb tabs spaced along the coil.
	for i := 2; i < len(pts)-2; i += 6 {
		p := pts[i]
		mats.metal.addBox(float64(p.X), float64(p.Y), float64(p.Z), 0.016, 0.026, 0.012)
	}
}

func mbrcwAddChevronTopRail(mats *mbrcwMaterials, spanW, centerY, centerZ, railH, railD float64, stripes int) {
	if stripes < 4 {
		stripes = 4
	}
	// Backing steel rail frame.
	mats.darkMetal.addBox(0.0, centerY, centerZ, spanW+0.06, railH+0.03, railD*0.72)
	// Mounting brackets underneath.
	for _, bx := range []float64{-spanW * 0.36, 0.0, spanW * 0.36} {
		mats.darkMetal.addBox(bx, centerY-railH*0.5-0.03, centerZ, 0.09, 0.06, railD*0.88)
	}

	// Alternating yellow and black chevron blocks along both front (+Z) and rear (-Z) faces.
	stripeW := spanW / float64(stripes)
	for i := 0; i < stripes; i++ {
		sx := -spanW*0.5 + stripeW*(float64(i)+0.5)
		target := mats.hazardYellow
		if i%2 == 1 {
			target = mats.hazardBlack
		}
		target.addOrientedBox(mbrcwV3(sx, centerY, centerZ), stripeW*0.92, railH*0.86, railD, 0.0, 0.0, 0.18)
	}
}

// ============================================================================
// Geometry Primitives & Math Helpers
// ============================================================================

func mbrcwFitAndGround(mats *mbrcwMaterials, targetW, targetH, targetD float64) {
	subs := mbrcwAllSubmeshes(mats)
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	count := 0
	for _, s := range subs {
		for _, p := range s.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
			count++
		}
	}
	if count == 0 {
		return
	}

	curW := math.Max(maxX-minX, 1e-6)
	curH := math.Max(maxY-minY, 1e-6)
	curD := math.Max(maxZ-minZ, 1e-6)
	sx := targetW / curW
	sy := targetH / curH
	sz := targetD / curD
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)

	for _, s := range subs {
		for i, p := range s.positions {
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := s.normals[i]
			nx, ny, nz := mbrcwNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
			s.normals[i] = mbrcwV3(nx, ny, nz)
		}
	}
}

type mbrcwSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbrcwSubmesh) addVertex(pos, norm math3d.Vec3, u, v float32) uint32 {
	nx, ny, nz := mbrcwNormalize3(float64(norm.X), float64(norm.Y), float64(norm.Z))
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, pos)
	m.normals = append(m.normals, mbrcwV3(nx, ny, nz))
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *mbrcwSubmesh) addQuad(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	e1 := mbrcwSub(p1, p0)
	e2 := mbrcwSub(p2, p0)
	n := mbrcwCross(e1, e2)
	if mbrcwLenVec3(n) < 1e-10 {
		n = mbrcwCross(mbrcwSub(p2, p0), mbrcwSub(p3, p0))
	}
	if mbrcwLenVec3(n) < 1e-10 {
		return
	}
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mbrcwSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mbrcwV3(x0, y0, z1), mbrcwV3(x1, y0, z1), mbrcwV3(x1, y1, z1), mbrcwV3(x0, y1, z1), 0, 0, 1, 1)
	// -Z back
	m.addQuad(mbrcwV3(x1, y0, z0), mbrcwV3(x0, y0, z0), mbrcwV3(x0, y1, z0), mbrcwV3(x1, y1, z0), 0, 0, 1, 1)
	// +X right
	m.addQuad(mbrcwV3(x1, y0, z1), mbrcwV3(x1, y0, z0), mbrcwV3(x1, y1, z0), mbrcwV3(x1, y1, z1), 0, 0, 1, 1)
	// -X left
	m.addQuad(mbrcwV3(x0, y0, z0), mbrcwV3(x0, y0, z1), mbrcwV3(x0, y1, z1), mbrcwV3(x0, y1, z0), 0, 0, 1, 1)
	// +Y top
	m.addQuad(mbrcwV3(x0, y1, z1), mbrcwV3(x1, y1, z1), mbrcwV3(x1, y1, z0), mbrcwV3(x0, y1, z0), 0, 0, 1, 1)
	// -Y bottom
	m.addQuad(mbrcwV3(x0, y0, z0), mbrcwV3(x1, y0, z0), mbrcwV3(x1, y0, z1), mbrcwV3(x0, y0, z1), 0, 0, 1, 1)
}

func (m *mbrcwSubmesh) addOrientedBox(center math3d.Vec3, sx, sy, sz, rotX, rotY, rotZ float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		// Rotate Z, then X, then Y.
		cz, szr := math.Cos(rotZ), math.Sin(rotZ)
		x1 := lx*cz - ly*szr
		y1 := lx*szr + ly*cz
		z1 := lz

		cx, sxr := math.Cos(rotX), math.Sin(rotX)
		y2 := y1*cx - z1*sxr
		z2 := y1*sxr + z1*cx
		x2 := x1

		cy, syr := math.Cos(rotY), math.Sin(rotY)
		x3 := x2*cy + z2*syr
		z3 := -x2*syr + z2*cy
		y3 := y2

		return mbrcwV3(float64(center.X)+x3, float64(center.Y)+y3, float64(center.Z)+z3)
	}

	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p110 := xf(hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p011 := xf(-hx, hy, hz)
	p111 := xf(hx, hy, hz)

	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1)
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1)
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1)
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1)
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1)
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1)
}

func (m *mbrcwSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		return
	}
	diff := mbrcwSub(p1, p0)
	length := mbrcwLenVec3(diff)
	if length < 1e-6 {
		return
	}
	dir := mbrcwScale(diff, 1.0/length)
	u, v := mbrcwOrthoBasis(dir)

	base := uint32(len(m.positions))
	slope := (r0 - r1) / length
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mbrcwAdd(mbrcwScale(u, ca), mbrcwScale(v, sa))
		norm := mbrcwNormalizeVec3(mbrcwAdd(radial, mbrcwScale(dir, slope)))
		q0 := mbrcwAdd(p0, mbrcwScale(radial, r0))
		q1 := mbrcwAdd(p1, mbrcwScale(radial, r1))
		m.addVertex(q0, norm, float32(frac), 0)
		m.addVertex(q1, norm, float32(frac), 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mbrcwScale(dir, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbrcwAdd(mbrcwScale(u, ca), mbrcwScale(v, sa))
			q := mbrcwAdd(p0, mbrcwScale(radial, r0))
			m.addVertex(q, n0, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(p1, dir, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbrcwAdd(mbrcwScale(u, ca), mbrcwScale(v, sa))
			q := mbrcwAdd(p1, mbrcwScale(radial, r1))
			m.addVertex(q, dir, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

func (m *mbrcwSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 4 || rings < 3 {
		return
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
			px := cx + rx*sp*ct
			py := cy + ry*cp
			pz := cz + rz*sp*st
			nx := sp * ct / math.Max(rx, 1e-6)
			ny := cp / math.Max(ry, 1e-6)
			nz := sp * st / math.Max(rz, 1e-6)
			m.addVertex(mbrcwV3(px, py, pz), mbrcwV3(nx, ny, nz), float32(u), float32(v))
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

// mbrcwAddExtrudedProfile extrudes a 2D closed (y, z) polygon from x0 to x1 along +X.
func mbrcwAddExtrudedProfile(m *mbrcwSubmesh, x0, x1 float64, prof0, prof1 [][2]float64, capLeft, capRight bool) {
	n := len(prof0)
	if n < 3 || len(prof1) != n {
		return
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := mbrcwV3(x0, prof0[i][0], prof0[i][1])
		p1 := mbrcwV3(x1, prof1[i][0], prof1[i][1])
		p2 := mbrcwV3(x1, prof1[j][0], prof1[j][1])
		p3 := mbrcwV3(x0, prof0[j][0], prof0[j][1])
		m.addQuad(p1, p0, p3, p2, 1, float32(i)/float32(n), 0, float32(i+1)/float32(n))
	}

	if capLeft {
		var cy, cz float64
		for _, pt := range prof0 {
			cy += pt[0]
			cz += pt[1]
		}
		cy /= float64(n)
		cz /= float64(n)
		norm := mbrcwV3(-1, 0, 0)
		cIdx := m.addVertex(mbrcwV3(x0, cy, cz), norm, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i, pt := range prof0 {
			m.addVertex(mbrcwV3(x0, pt[0], pt[1]), norm, float32(i)/float32(n), 0.5)
		}
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			m.indices = append(m.indices, cIdx, ringBase+uint32(j), ringBase+uint32(i))
		}
	}
	if capRight {
		var cy, cz float64
		for _, pt := range prof1 {
			cy += pt[0]
			cz += pt[1]
		}
		cy /= float64(n)
		cz /= float64(n)
		norm := mbrcwV3(1, 0, 0)
		cIdx := m.addVertex(mbrcwV3(x1, cy, cz), norm, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i, pt := range prof1 {
			m.addVertex(mbrcwV3(x1, pt[0], pt[1]), norm, float32(i)/float32(n), 0.5)
		}
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			m.indices = append(m.indices, cIdx, ringBase+uint32(i), ringBase+uint32(j))
		}
	}
}

// mbrcwAddPillowedBag builds a plump pillowed sandbag with pinched sewn ends.
func mbrcwAddPillowedBag(m *mbrcwSubmesh, cx, cy, cz, rx, ry, rz, yaw, pitch float64) {
	const segs = 10
	const rings = 6
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
	cpit, spit := math.Cos(pitch), math.Sin(pitch)

	xf := func(lx, ly, lz float64) math3d.Vec3 {
		// Pitch around X, yaw around Y.
		y1 := ly*cpit - lz*spit
		z1 := ly*spit + lz*cpit
		x1 := lx
		x2 := x1*cyaw + z1*syaw
		z2 := -x1*syaw + z1*cyaw
		return mbrcwV3(cx+x2, cy+y1, cz+z2)
	}
	xfNorm := func(nx, ny, nz float64) math3d.Vec3 {
		y1 := ny*cpit - nz*spit
		z1 := ny*spit + nz*cpit
		x1 := nx
		x2 := x1*cyaw + z1*syaw
		z2 := -x1*syaw + z1*cyaw
		return mbrcwNormalizeVec3(mbrcwV3(x2, y1, z2))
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
			// Superellipsoid-like pillowing: slightly squared sides + pinched sewn ends.
			ux := sp * ct
			uy := cp
			uz := sp * st
			pinch := 1.0 - 0.16*ux*ux
			lx := rx * mbrcwSignedPow(ux, 0.82)
			ly := ry * mbrcwSignedPow(uy, 0.78) * pinch
			lz := rz * mbrcwSignedPow(uz, 0.84) * (1.0 - 0.08*uy*uy)
			pos := xf(lx, ly, lz)
			norm := xfNorm(ux/math.Max(rx, 1e-6), uy/math.Max(ry, 1e-6), uz/math.Max(rz, 1e-6))
			m.addVertex(pos, norm, float32(u), float32(v))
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

func mbrcwAddTubePath(m *mbrcwSubmesh, pts []math3d.Vec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		c0 := capEnds && i == 0
		c1 := capEnds && i == len(pts)-2
		m.addCylinder(pts[i], pts[i+1], radius, radius, segs, c0, c1)
	}
}

func mbrcwSignedPow(v, p float64) float64 {
	if v < 0 {
		return -math.Pow(-v, p)
	}
	return math.Pow(v, p)
}

// Deterministic SplitMix64 PRNG.
type mbrcwRNG struct {
	state uint64
}

func mbrcwNewRNG(seed int64) *mbrcwRNG {
	return &mbrcwRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *mbrcwRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbrcwRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func mbrcwV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mbrcwAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mbrcwSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mbrcwScale(v math3d.Vec3, s float64) math3d.Vec3 {
	return math3d.Vec3{
		X: float32(float64(v.X) * s),
		Y: float32(float64(v.Y) * s),
		Z: float32(float64(v.Z) * s),
	}
}

func mbrcwLerp(a, b math3d.Vec3, t float64) math3d.Vec3 {
	return mbrcwAdd(mbrcwScale(a, 1-t), mbrcwScale(b, t))
}

func mbrcwCross(a, b math3d.Vec3) math3d.Vec3 {
	ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
	bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
	return mbrcwV3(ay*bz-az*by, az*bx-ax*bz, ax*by-ay*bx)
}

func mbrcwLenVec3(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mbrcwNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbrcwNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	nx, ny, nz := mbrcwNormalize3(float64(v.X), float64(v.Y), float64(v.Z))
	return mbrcwV3(nx, ny, nz)
}

func mbrcwOrthoBasis(n math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	up := mbrcwV3(0, 1, 0)
	if math.Abs(float64(n.Y)) > 0.92 {
		up = mbrcwV3(1, 0, 0)
	}
	u := mbrcwNormalizeVec3(mbrcwCross(up, n))
	v := mbrcwNormalizeVec3(mbrcwCross(n, u))
	return u, v
}

func mbrcwIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbrcwCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbrcwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbarricade-*.tmp")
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
