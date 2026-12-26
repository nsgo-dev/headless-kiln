package clipose

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

var MatswapCommand = &cliassemble2.Command{
	Name:    "matswap",
	Args:    "<model" + clicore.ModelArgExts + ">",
	Summary: "List a model's PBR material slots, or change them with presets, calibrated library materials, parameters and textures",
	Define:  defineMatSwap,
}

type MatswapResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	Input     string `json:"input"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	authorbuild.MatSwapReport
	// Audit is what -list measures of how the model draws its slots.
	Audit *MatswapAudit `json:"audit,omitempty"`
}

// MatswapAudit counts how a model draws its material slots.
type MatswapAudit struct {
	ActiveCount    int `json:"activeCount"`
	UnusedCount    int `json:"unusedCount"`
	DuplicateCount int `json:"duplicateCount"`
	DrawCalls      int `json:"drawCalls"`
	Triangles      int `json:"triangles"`
	// Warnings name unused slots, duplicate materials and rigid parts that could be joined, each with the command that fixes it.
	Warnings []string `json:"warnings,omitempty"`
}

// matswapOverrides are the flags that set one material override, for the base materials or for one -variant.
type matswapOverrides struct {
	slot             string
	preset           string
	library          string
	roughnessDelta   float64
	emissiveScale    float64
	colorHex         string
	tintHex          string
	alpha            float64
	metallic         float64
	roughness        float64
	emissiveHex      string
	emissiveStrength float64
	alphaMode        string
	doubleSidedStr   string
	stripTextures    bool
	rename           string
	alphaCutoff      float64
	baseColorTex     string
	normalTex        string
	ormTex           string
}

// matswapOverrideFlags names the flags matswapOverrides defines; -slot is left out because it selects rather than overrides.
var matswapOverrideFlags = []string{"preset", "library", "roughness-delta", "emissive-scale", "color", "tint", "alpha", "metallic", "roughness", "emissive", "emissive-strength", "alpha-mode", "alpha-cutoff", "double-sided", "strip-textures", "rename", "basecolor-tex", "normal-tex", "orm-tex"}

// define registers m's flags on fs; with args set, each records itself there as it is parsed.
func (m *matswapOverrides) Define(fs *flag.FlagSet, args *[]matswapArg) {
	str := func(p *string, name, value, usage string) {
		*p = value
		fs.Var(&recordedString{p: p, name: name, args: args}, name, usage)
	}
	num := func(p *float64, name string, value float64, usage string) {
		*p = value
		fs.Var(&recordedFloat{p: p, name: name, args: args}, name, usage)
	}
	str(&m.slot, "slot", "*", "target material slot `selector`: *, exact name, substring/glob or index list (e.g. 0,2)")
	str(&m.preset, "preset", "", "built-in PBR skin `preset`: "+strings.Join(authorbuild.MatSwapPresetNames(), ", "))
	str(&m.library, "library", "", "calibrated library `material` from kiln matlib -list that replaces the targeted slots' materials, textures included, before the other flags apply: "+strings.Join(authornormal.MaterialPresetNames(), ", "))
	num(&m.roughnessDelta, "roughness-delta", 0, "-library: roughness `delta` added to the library material's, clamped to [0, 1]")
	num(&m.emissiveScale, "emissive-scale", 1, "-library: `multiplier` (>= 0) of the library material's emission")
	str(&m.colorHex, "color", "", "base color override `#RRGGBB` or RRGGBB, or #RRGGBBAA to set the alpha too unless -alpha does")
	str(&m.tintHex, "tint", "", "non-destructive base color tint multiplier `#RRGGBB` or RRGGBB")
	num(&m.alpha, "alpha", 1, "base color alpha override in `[0, 1]`")
	num(&m.metallic, "metallic", 0, "metallic factor override in `[0, 1]`")
	num(&m.roughness, "roughness", 0, "roughness factor override in `[0, 1]`")
	str(&m.emissiveHex, "emissive", "", "emissive color RGB override `#RRGGBB` or RRGGBB")
	num(&m.emissiveStrength, "emissive-strength", 1, "emissive intensity `multiplier` (>= 0, default 1.0 when -emissive is set)")
	str(&m.alphaMode, "alpha-mode", "", "glTF alpha `mode`: opaque, mask or blend")
	num(&m.alphaCutoff, "alpha-cutoff", 0.5, "glTF alpha `cutoff` in [0, 1] below which -alpha-mode mask discards")
	str(&m.doubleSidedStr, "double-sided", "", "double-sided shading `flag`: true or false")
	fs.Var(&recordedBool{p: &m.stripTextures, name: "strip-textures", args: args}, "strip-textures", "remove baseColorTexture from targeted slots so color overrides show cleanly")
	str(&m.rename, "rename", "", "new `name` for the targeted slots, or for the material -create adds")
	str(&m.baseColorTex, "basecolor-tex", "", "PNG or JPEG base color texture `file` to embed, which the base color multiplies, so set -color '#ffffff' to show it as it is")
	str(&m.normalTex, "normal-tex", "", "PNG or JPEG tangent-space normal map `file` to embed, green up")
	str(&m.ormTex, "orm-tex", "", "PNG or JPEG texture `file` to embed with occlusion in red, roughness in green and metallic in blue, which -roughness and -metallic multiply, so set both to 1 to use it as it is")
}

// options validates m, whose flags named in set were given, into material swap options.
func (m *matswapOverrides) Options(set map[string]bool) (authorbuild.MatSwapOptions, error) {
	parsedPreset, err := authorbuild.ParseMatSwapPreset(m.preset)
	if err != nil {
		return authorbuild.MatSwapOptions{}, clicore.Usagef("-preset: %v", err)
	}
	parsedAlphaMode, err := authorbuild.ParseMatSwapAlphaMode(m.alphaMode)
	if err != nil {
		return authorbuild.MatSwapOptions{}, clicore.Usagef("-alpha-mode: %v", err)
	}

	var library *authorbuild.MatSwapLibrary
	if set["library"] {
		var err error
		if library, err = matswapLibrary(m.library, m.roughnessDelta, m.emissiveScale, set["emissive-scale"]); err != nil {
			return authorbuild.MatSwapOptions{}, err
		}
	} else {
		for _, f := range []string{"roughness-delta", "emissive-scale"} {
			if set[f] {
				return authorbuild.MatSwapOptions{}, clicore.Usagef("-%s adjusts a -library material", f)
			}
		}
	}

	var doubleSided bool
	if set["double-sided"] {
		switch strings.ToLower(strings.TrimSpace(m.doubleSidedStr)) {
		case "true":
			doubleSided = true
		case "false":
			doubleSided = false
		default:
			return authorbuild.MatSwapOptions{}, clicore.Usagef("-double-sided must be true or false, got %q", m.doubleSidedStr)
		}
	}

	if set["alpha"] && (math.IsNaN(m.alpha) || math.IsInf(m.alpha, 0) || m.alpha < 0 || m.alpha > 1) {
		return authorbuild.MatSwapOptions{}, clicore.Usagef("-alpha must be in [0, 1], got %v", m.alpha)
	}
	if set["metallic"] && (math.IsNaN(m.metallic) || math.IsInf(m.metallic, 0) || m.metallic < 0 || m.metallic > 1) {
		return authorbuild.MatSwapOptions{}, clicore.Usagef("-metallic must be in [0, 1], got %v", m.metallic)
	}
	if set["roughness"] && (math.IsNaN(m.roughness) || math.IsInf(m.roughness, 0) || m.roughness < 0 || m.roughness > 1) {
		return authorbuild.MatSwapOptions{}, clicore.Usagef("-roughness must be in [0, 1], got %v", m.roughness)
	}
	if set["emissive-strength"] && (math.IsNaN(m.emissiveStrength) || math.IsInf(m.emissiveStrength, 0) || m.emissiveStrength < 0) {
		return authorbuild.MatSwapOptions{}, clicore.Usagef("-emissive-strength must be >= 0, got %v", m.emissiveStrength)
	}
	if set["alpha-cutoff"] && (math.IsNaN(m.alphaCutoff) || math.IsInf(m.alphaCutoff, 0) || m.alphaCutoff < 0 || m.alphaCutoff > 1) {
		return authorbuild.MatSwapOptions{}, clicore.Usagef("-alpha-cutoff must be in [0, 1], got %v", m.alphaCutoff)
	}

	var maps [3]*authorbuild.MatSwapTexture
	for i, f := range []struct{ name, path string }{{"basecolor-tex", m.baseColorTex}, {"normal-tex", m.normalTex}, {"orm-tex", m.ormTex}} {
		if !set[f.name] {
			continue
		}
		var err error
		if maps[i], err = authorbuild.LoadMatSwapTexture(f.path); err != nil {
			return authorbuild.MatSwapOptions{}, fmt.Errorf("-%s: %w", f.name, err)
		}
	}

	return authorbuild.MatSwapOptions{
		Slot:                m.slot,
		Preset:              parsedPreset,
		Library:             library,
		Color:               m.colorHex,
		Tint:                m.tintHex,
		Alpha:               m.alpha,
		HasAlpha:            set["alpha"],
		Metallic:            m.metallic,
		HasMetallic:         set["metallic"],
		Roughness:           m.roughness,
		HasRoughness:        set["roughness"],
		Emissive:            m.emissiveHex,
		EmissiveStrength:    m.emissiveStrength,
		HasEmissiveStrength: set["emissive-strength"],
		DoubleSided:         doubleSided,
		HasDoubleSided:      set["double-sided"],
		AlphaMode:           parsedAlphaMode,
		StripTextures:       m.stripTextures,
		Rename:              m.rename,
		AlphaCutoff:         m.alphaCutoff,
		HasAlphaCutoff:      set["alpha-cutoff"],
		BaseColorTex:        maps[0],
		NormalTex:           maps[1],
		ORMTex:              maps[2],
	}, nil
}

// matswapLibrary resolves the calibrated library material name with its roughness and emission adjustments into the material -library gives the targeted slots.
func matswapLibrary(name string, roughnessDelta, emissiveScale float64, emissiveScaleSet bool) (*authorbuild.MatSwapLibrary, error) {
	preset, ok := authornormal.LookupMaterialPreset(name)
	if !ok {
		return nil, clicore.Usagef("-library: unknown material %q (want one of %s)", name, strings.Join(authornormal.MaterialPresetNames(), ", "))
	}
	mat, err := authornormal.ResolveMaterialPreset(preset, authornormal.MaterialAdjustOptions{
		RoughnessDelta:   roughnessDelta,
		EmissiveScale:    emissiveScale,
		HasEmissiveScale: emissiveScaleSet,
	})
	if err != nil {
		return nil, clicore.Usagef("%v", err)
	}
	alphaMode, err := authorbuild.ParseMatSwapAlphaMode(preset.AlphaMode)
	if err != nil {
		return nil, err
	}
	return &authorbuild.MatSwapLibrary{
		Name:               preset.Name,
		BaseColor:          [4]float64{float64(mat.BaseColor.X), float64(mat.BaseColor.Y), float64(mat.BaseColor.Z), float64(mat.BaseColor.W)},
		Metallic:           float64(mat.Metallic),
		Roughness:          float64(mat.Roughness),
		IOR:                float64(mat.IOR),
		Transmission:       float64(mat.Transmission),
		Clearcoat:          float64(mat.Clearcoat),
		ClearcoatRoughness: float64(mat.ClearcoatRoughness),
		AlphaMode:          alphaMode,
		AlphaCutoff:        float64(mat.AlphaCutoff),
		DoubleSided:        mat.DoubleSided,
		Emissive:           [3]float64{float64(mat.Emissive.X), float64(mat.Emissive.Y), float64(mat.Emissive.Z)},
	}, nil
}

// matswapTagShading tags the materials named in rep that a -library material with a character shading role replaced, as kiln material -engine reads them.
func matswapTagShading(glb []byte, rep authorbuild.MatSwapReport) ([]byte, error) {
	if rep.Library == "" {
		return glb, nil
	}
	preset, ok := authornormal.LookupMaterialPreset(rep.Library)
	if !ok || preset.Shading == nil {
		return glb, nil
	}
	var names []string
	for _, s := range rep.Slots {
		if s.Modified {
			names = append(names, s.Name)
		}
	}
	return authornormal.TagShadingGLB(glb, names, preset.Shading.Role)
}

// matswapArg is one override flag as given on the command line, kept in order so each -variant takes the flags after it.
type matswapArg struct{ name, value string }

// recordedString, recordedFloat and recordedBool are string, float and bool flags that, with args set, also record each value in command-line order. Their zero values print as the standard flags' do, so help leaves out the same defaults.
type recordedString struct {
	p    *string
	name string
	args *[]matswapArg
}

func (r *recordedString) String() string {
	if r == nil || r.p == nil {
		return ""
	}
	return *r.p
}

func (r *recordedString) Set(s string) error {
	*r.p = s
	record(r.args, r.name, s)
	return nil
}

type recordedFloat struct {
	p    *float64
	name string
	args *[]matswapArg
}

func (r *recordedFloat) String() string {
	if r == nil || r.p == nil {
		return "0"
	}
	return strconv.FormatFloat(*r.p, 'g', -1, 64)
}

func (r *recordedFloat) Set(s string) error {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return errors.New("parse error")
	}
	*r.p = v
	record(r.args, r.name, s)
	return nil
}

type recordedBool struct {
	p    *bool
	name string
	args *[]matswapArg
}

func (r *recordedBool) String() string {
	if r == nil || r.p == nil {
		return "false"
	}
	return strconv.FormatBool(*r.p)
}

func (r *recordedBool) Set(s string) error {
	v, err := strconv.ParseBool(s)
	if err != nil {
		return errors.New("parse error")
	}
	*r.p = v
	record(r.args, r.name, s)
	return nil
}

func (r *recordedBool) IsBoolFlag() bool { return true }

func record(args *[]matswapArg, name, value string) {
	if args != nil {
		*args = append(*args, matswapArg{name, value})
	}
}

// variantFlag is -variant: it records its name in the same order as the override flags.
type variantFlag struct {
	names []string
	args  *[]matswapArg
}

func (v *variantFlag) String() string { return strings.Join(v.names, ",") }

func (v *variantFlag) Set(s string) error {
	if strings.TrimSpace(s) == "" {
		return errors.New("needs a name")
	}
	v.names = append(v.names, s)
	*v.args = append(*v.args, matswapArg{"variant", s})
	return nil
}

// matswapGroup parses args, the override flags of the base materials or of one variant, on a fresh flag set.
func matswapGroup(args []matswapArg) (authorbuild.MatSwapOptions, error) {
	var m matswapOverrides
	fs := flag.NewFlagSet("matswap", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	m.Define(fs, nil)
	set := map[string]bool{}
	for _, a := range args {
		if err := fs.Set(a.name, a.value); err != nil {
			return authorbuild.MatSwapOptions{}, clicore.Usagef("-%s: %v", a.name, err)
		}
		set[a.name] = true
	}
	return m.Options(set)
}

func defineMatSwap(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		list   bool
		create bool
		m      matswapOverrides
		out    string
		asJSON bool
		order  []matswapArg
	)
	variants := variantFlag{args: &order}

	fs.BoolVar(&list, "list", false, "list every material slot's PBR parameters, textures, parts and triangles, the draw calls, and warnings about unused and duplicate slots, and exit (no -o required)")
	m.Define(fs, &order)
	fs.BoolVar(&create, "create", false, "when the model has no materials, add one named by -rename (default material) and assign it to every primitive before the overrides apply")
	fs.Var(&variants, "variant", "add a KHR_materials_variants `name` to the one output GLB, repeatable: the -slot and override flags after it, up to the next -variant, make its materials from copies of the slots they pick, and the flags before the first -variant change the base materials")
	fs.StringVar(&out, "o", "", "output GLB `file` (required unless -list is set)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("matswap takes one model file, got %d arguments", len(args))
		}
		inPath := args[0]

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		if list {
			for _, name := range append(append([]string{}, matswapOverrideFlags...), "variant", "create", "o") {
				if set[name] {
					return clicore.Usagef("-%s is not used with -list", name)
				}
			}
			src, done, err := a.KitIO().ModelGLB("matswap", inPath)
			if err != nil {
				return err
			}
			defer done()
			inBytes, err := os.ReadFile(src)
			if err != nil {
				return fmt.Errorf("read %s: %w", inPath, err)
			}
			rep, err := authorbuild.ListGLBMaterials(inBytes)
			if err != nil {
				return err
			}
			audit := matswapAudit(src, rep.Slots)
			doc := MatswapResult{
				JSONResult: clicore.JSONResult{
					Version:     clicore.JsonVersion,
					Command:     "matswap",
					Diagnostics: []diag.Diagnostic{},
				},
				Operation:     "list",
				Input:         inPath,
				MatSwapReport: rep,
				Audit:         &audit,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				printMatSwapList(w, rep, audit)
			})
		}

		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("matswap requires -o <output.glb> (or -list to inspect slots)")
		}
		if strings.ToLower(filepath.Ext(out)) != ".glb" {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}

		var swap func([]byte) ([]byte, authorbuild.MatSwapReport, error)
		if len(variants.names) > 0 {
			base, vars, err := matswapVariantGroups(order)
			if err != nil {
				return err
			}
			swap = func(in []byte) ([]byte, authorbuild.MatSwapReport, error) {
				out, rep, err := authorbuild.SwapGLBMaterialVariants(in, base, vars)
				if err != nil {
					return nil, rep, err
				}
				if out, err = matswapTagShading(out, rep); err != nil {
					return nil, rep, err
				}
				for i, v := range vars {
					if v.Options.Library == nil {
						continue
					}
					slots := make([]authorbuild.MatSwapSlotReport, len(rep.Variants[i].Slots))
					for k, sl := range rep.Variants[i].Slots {
						sl.Modified = true
						slots[k] = sl
					}
					if out, err = matswapTagShading(out, authorbuild.MatSwapReport{Library: v.Options.Library.Name, Slots: slots}); err != nil {
						return nil, rep, err
					}
				}
				return out, rep, nil
			}
		} else {
			opts, err := m.Options(set)
			if err != nil {
				return err
			}
			if !opts.HasAnyOverride() {
				return clicore.Usagef("matswap requires -preset, -library or at least one PBR override flag (-color, -tint, -alpha, -metallic, -roughness, -emissive, -emissive-strength, -alpha-mode, -alpha-cutoff, -double-sided, -strip-textures, -rename, -basecolor-tex, -normal-tex, -orm-tex)")
			}
			swap = func(in []byte) ([]byte, authorbuild.MatSwapReport, error) {
				out, rep, err := authorbuild.SwapGLBMaterials(in, opts)
				if err != nil {
					return nil, rep, err
				}
				out, err = matswapTagShading(out, rep)
				return out, rep, err
			}
		}

		src, done, err := a.KitIO().ModelGLB("matswap", inPath)
		if err != nil {
			return err
		}
		defer done()
		inBytes, err := os.ReadFile(src)
		if err != nil {
			return fmt.Errorf("read %s: %w", inPath, err)
		}
		created := false
		if create {
			if inBytes, created, err = authorbuild.EnsureGLBMaterial(inBytes, matswapBaseRename(order)); err != nil {
				return err
			}
		}
		outBytes, rep, err := swap(inBytes)
		if err != nil {
			return err
		}
		if created {
			rep.MaterialsCreated = 1
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}

		doc := MatswapResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "matswap",
				Diagnostics: []diag.Diagnostic{},
			},
			Operation:     "swap",
			Input:         inPath,
			File:          out,
			Bytes:         len(outBytes),
			MatSwapReport: rep,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			printMatSwapSummary(w, out, len(outBytes), rep)
		})
	}
}

// matswapBaseRename returns the -rename given before the first -variant, which names the material -create adds; variants rename only their copies.
func matswapBaseRename(order []matswapArg) string {
	name := ""
	for _, a := range order {
		if a.name == "variant" {
			break
		}
		if a.name == "rename" {
			name = a.value
		}
	}
	return name
}

// matswapVariantGroups splits the override flags, in command-line order, at each -variant: those before the first change the base materials, nil when there are none, and each variant takes those after it.
func matswapVariantGroups(order []matswapArg) (*authorbuild.MatSwapOptions, []authorbuild.MatSwapVariant, error) {
	var (
		base   *authorbuild.MatSwapOptions
		vars   []authorbuild.MatSwapVariant
		groups [][]matswapArg
		names  []string
		head   []matswapArg
	)
	for _, a := range order {
		if a.name == "variant" {
			names = append(names, a.value)
			groups = append(groups, nil)
			continue
		}
		if len(groups) == 0 {
			head = append(head, a)
		} else {
			groups[len(groups)-1] = append(groups[len(groups)-1], a)
		}
	}
	if len(head) > 0 {
		opts, err := matswapGroup(head)
		if err != nil {
			return nil, nil, err
		}
		if !opts.HasAnyOverride() {
			return nil, nil, clicore.Usagef("-slot before the first -variant needs an override flag to apply to the base materials")
		}
		base = &opts
	}
	for i, g := range groups {
		opts, err := matswapGroup(g)
		if err != nil {
			return nil, nil, err
		}
		if !opts.HasAnyOverride() {
			return nil, nil, clicore.Usagef("-variant %s needs -preset, -library or at least one PBR override flag after it", names[i])
		}
		vars = append(vars, authorbuild.MatSwapVariant{Name: names[i], Options: opts})
	}
	return base, vars, nil
}

// matswapAudit measures how the .glb at path draws the material slots of its report, filling in each slot's parts and triangles. A model that does not load has only a warning saying so, as its slots are listed from the file alone.
func matswapAudit(path string, slots []authorbuild.MatSwapSlotReport) MatswapAudit {
	sc, ds, err := climesh.LoadMeshInput(path)
	if err == nil && (diag.HasErrors(ds) || sc == nil || sc.Built == nil) {
		err = errors.New("kiln check says why")
		for _, d := range ds {
			if d.Severity == diag.Error {
				err = errors.New(d.Message)
				break
			}
		}
	}
	if err != nil {
		return MatswapAudit{Warnings: []string{fmt.Sprintf("the model does not load, so its draw calls are not counted: %v", err)}}
	}
	rep := scenelod.ListMaterials(sc.Built)
	for _, s := range rep.Slots {
		if s.GLTFIndex < 0 || s.GLTFIndex >= len(slots) {
			continue
		}
		slot := &slots[s.GLTFIndex]
		slot.Parts += s.Parts
		slot.Triangles += s.Triangles
		slot.Unused = s.Unused
	}
	return MatswapAudit{
		ActiveCount:    rep.ActiveCount,
		UnusedCount:    rep.UnusedCount,
		DuplicateCount: rep.DuplicateCount,
		DrawCalls:      rep.DrawCalls,
		Triangles:      rep.Triangles,
		Warnings:       rep.Warnings,
	}
}

func printMatSwapList(w io.Writer, rep authorbuild.MatSwapReport, audit MatswapAudit) {
	if len(rep.Slots) == 0 {
		fmt.Fprintln(w, "no materials")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "INDEX\tNAME\tBASE COLOR\tALPHA\tMETALLIC\tROUGHNESS\tEMISSIVE\tALPHA MODE\tDOUBLE SIDED\tTEXTURES\tPARTS\tTRIANGLES")
	for _, s := range rep.Slots {
		b := s.Before
		textures := "-"
		if len(b.Textures) > 0 {
			textures = strings.Join(b.Textures, ",")
		}
		emissive := b.EmissiveHex
		if b.EmissiveStrength > 1 {
			emissive += "*" + strconv.FormatFloat(b.EmissiveStrength, 'g', 3, 64)
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%.2f\t%.2f\t%.2f\t%s\t%s\t%t\t%s\t%d\t%d\n",
			s.Index, s.Name, b.BaseColorHex, b.Alpha, b.Metallic, b.Roughness, emissive, b.AlphaMode, b.DoubleSided, textures, s.Parts, s.Triangles)
	}
	_ = tw.Flush()
	fmt.Fprintf(w, "materials: %d (%d active, %d unused, %d duplicate), draw calls: %d, triangles: %d\n",
		rep.MaterialsTotal, audit.ActiveCount, audit.UnusedCount, audit.DuplicateCount, audit.DrawCalls, audit.Triangles)
	for _, m := range audit.Warnings {
		fmt.Fprintf(w, "warning: %s\n", m)
	}
}

func printMatSwapSummary(w io.Writer, out string, size int, rep authorbuild.MatSwapReport) {
	if len(rep.Variants) > 0 && rep.SlotSelector == "" {
		fmt.Fprintf(w, "wrote %s (%d bytes): %d variants over %d unchanged materials\n",
			out, size, len(rep.Variants), rep.MaterialsTotal)
	} else if rep.Library != "" {
		fmt.Fprintf(w, "wrote %s (%d bytes): modified %d/%d materials (library=%s, slot=%s)\n",
			out, size, rep.MaterialsModified, rep.MaterialsTotal, rep.Library, rep.SlotSelector)
	} else if rep.Preset != "" {
		fmt.Fprintf(w, "wrote %s (%d bytes): modified %d/%d materials (preset=%s, slot=%s)\n",
			out, size, rep.MaterialsModified, rep.MaterialsTotal, rep.Preset, rep.SlotSelector)
	} else {
		fmt.Fprintf(w, "wrote %s (%d bytes): modified %d/%d materials (slot=%s)\n",
			out, size, rep.MaterialsModified, rep.MaterialsTotal, rep.SlotSelector)
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "INDEX\tNAME\tMODIFIED\tBASE COLOR\tMETALLIC\tROUGHNESS\tEMISSIVE\tALPHA MODE\tDOUBLE SIDED")
	for _, s := range rep.Slots {
		st := s.Before
		if s.After != nil {
			st = *s.After
		}
		fmt.Fprintf(tw, "%d\t%s\t%t\t%s\t%.2f\t%.2f\t%s\t%s\t%t\n",
			s.Index, s.Name, s.Modified, st.BaseColorHex, st.Metallic, st.Roughness, st.EmissiveHex, st.AlphaMode, st.DoubleSided)
	}
	_ = tw.Flush()
	for _, v := range rep.Variants {
		fmt.Fprintf(w, "variant %d %s: %d materials, %d primitives\n", v.Index, v.Name, len(v.Slots), v.Primitives)
		for _, s := range v.Slots {
			st := *s.After
			fmt.Fprintf(tw, "  %d\t%s\t%s\t%.2f\t%.2f\t%s\t%s\t%t\n", s.Index, s.Name, st.BaseColorHex, st.Metallic, st.Roughness, st.EmissiveHex, st.AlphaMode, st.DoubleSided)
		}
		_ = tw.Flush()
	}
}
