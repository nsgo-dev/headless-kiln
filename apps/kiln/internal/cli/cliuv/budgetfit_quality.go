package cliuv

import (
	"cmp"
	"flag"
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepreflight"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
	"github.com/nsgo-dev/nsgo-game/pkg/quality"
	"github.com/nsgo-dev/nsgo/core"
)

// bfDefaultMaxParticles is the live particle cap NSGo Game's Emitter3D uses when MaxParticles is 0 or less.
const bfDefaultMaxParticles = 256

// bfQualityFlags are budgetfit's -quality-* flags, which turn the fitted profiles into an NSGo Game quality configuration.
type bfQualityFlags struct {
	config       string
	tiers        string
	atlases      string
	particles    string
	shadowPasses int
}

var bfQualityFlagNames = []string{"quality-tiers", "quality-atlases", "quality-particles", "quality-shadow-passes"}

func (q *bfQualityFlags) define(fs *flag.FlagSet) {
	fs.StringVar(&q.config, "quality-config", "", "also write an NSGo Game quality configuration (pkg/quality) to this YAML `file`: low, medium and high presets measured against the -quality-tiers profiles' budgets and device rules that start each -profile platform at the preset it fits")
	fs.StringVar(&q.tiers, "quality-tiers", "", "`tiers` low=<profile>,medium=<profile>,high=<profile>: the -profile each preset must fit (default: the profiles from the tightest budget to the loosest, the middle one for medium)")
	fs.StringVar(&q.atlases, "quality-atlases", "", "comma-separated full-scale sprite atlas `files` (.json or .png) whose <stem>@<scale>x.png variants set each preset's atlas_scale by texture memory, as NSGo Game's assets.WithAtlasScale loads them")
	fs.StringVar(&q.particles, "quality-particles", "", "comma-separated NSGo Game 3D particle `files` (*.particles3d.yaml, or *.effect.yaml whose emitters3d gate on minQuality) whose particle counts set each preset's particle_scale by triangles")
	fs.IntVar(&q.shadowPasses, "quality-shadow-passes", 1, "shadow map `passes` that draw every part again when a preset turns shadows on: 1 for one directional map, the cascade count for a cascaded one, 0 when nothing casts shadows")
}

// BudgetfitQuality is what -quality-config measured and wrote: the presets, the platform each preset was fitted to, and where each -profile platform lands.
type BudgetfitQuality struct {
	File      string              `json:"file"`
	Tiers     []BudgetfitTier     `json:"tiers"`
	Platforms []BudgetfitPlatform `json:"platforms"`
	Atlases   []BudgetfitAtlas    `json:"atlases,omitempty"`
	Emitters  []BudgetfitEmitter  `json:"emitters,omitempty"`
	Notes     []string            `json:"notes,omitempty"`
}

// BudgetfitTier is one preset, fitted to the budget of Profile: Why says where each field came from and Over which budgets it still exceeds at its cheapest.
type BudgetfitTier struct {
	Level   string                    `json:"level"`
	Profile string                    `json:"profile"`
	Limits  authorglb.GLBBudgetLimits `json:"limits"`
	Preset  BudgetfitPreset           `json:"preset"`
	Cost    BudgetfitQualityCost      `json:"cost"`
	Why     []string                  `json:"why"`
	Over    []string                  `json:"over,omitempty"`
}

// BudgetfitPreset is a quality.Preset as the written file holds it.
type BudgetfitPreset struct {
	ResolutionScale float32 `json:"resolutionScale"`
	ParticleScale   float32 `json:"particleScale"`
	AtlasScale      float32 `json:"atlasScale"`
	Effects         bool    `json:"effects"`
	Shadows         bool    `json:"shadows"`
	SSR             bool    `json:"ssr"`
	Bloom           bool    `json:"bloom"`
	AutoExposure    bool    `json:"autoExposure"`
}

// BudgetfitQualityCost is what one platform's fitted model, the atlases and the emitters cost under one preset.
type BudgetfitQualityCost struct {
	VRAMBytes         int64 `json:"vramBytes"`
	AtlasBytes        int64 `json:"atlasBytes"`
	Triangles         int   `json:"triangles"`
	ParticleTriangles int   `json:"particleTriangles"`
	Particles         int   `json:"particles"`
	DrawCalls         int   `json:"drawCalls"`
	Emitters          int   `json:"emitters"`
}

// BudgetfitPlatform is where one -profile platform lands: the most capable preset whose cost fits its budget, and the device rules that start it there.
type BudgetfitPlatform struct {
	Profile string                   `json:"profile"`
	Level   string                   `json:"level"`
	Fits    bool                     `json:"fits"`
	Why     string                   `json:"why"`
	Levels  []BudgetfitPlatformLevel `json:"levels"`
	Devices []string                 `json:"devices,omitempty"`
}

// BudgetfitPlatformLevel is one preset's cost on a platform, from high to low.
type BudgetfitPlatformLevel struct {
	Level string               `json:"level"`
	Cost  BudgetfitQualityCost `json:"cost"`
	Over  []string             `json:"over,omitempty"`
}

// BudgetfitAtlas is a sprite atlas and the reduced variants NSGo Game can load in its place.
type BudgetfitAtlas struct {
	File     string                  `json:"file"`
	Variants []BudgetfitAtlasVariant `json:"variants"`
}

// BudgetfitAtlasVariant is one scale of an atlas image and the RGBA8 bytes NSGo Game uploads for it, without mipmaps.
type BudgetfitAtlasVariant struct {
	Scale  float32 `json:"scale"`
	File   string  `json:"file"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
	Bytes  int64   `json:"bytes"`
}

// BudgetfitEmitter is one 3D particle emitter: its live particle cap and the lowest preset it plays at.
type BudgetfitEmitter struct {
	File         string `json:"file"`
	Name         string `json:"name"`
	MaxParticles int    `json:"maxParticles"`
	MinQuality   string `json:"minQuality,omitempty"`
}

// bfQualityInput is what -quality-config measures besides the fitted models.
type bfQualityInput struct {
	flags    bfQualityFlags
	tiers    [3]string
	atlases  []BudgetfitAtlas
	emitters []BudgetfitEmitter
	notes    []string
}

// prepareBudgetfitQuality checks the -quality-* flags against the profiles and loads the atlases and emitters, so a bad input fails before any fitting.
func prepareBudgetfitQuality(fs *flag.FlagSet, q bfQualityFlags, names []string, limits []authorglb.GLBBudgetLimits) (*bfQualityInput, error) {
	if strings.TrimSpace(q.config) == "" {
		var set []string
		fs.Visit(func(f *flag.Flag) {
			if slices.Contains(bfQualityFlagNames, f.Name) {
				set = append(set, "-"+f.Name)
			}
		})
		if len(set) > 0 {
			return nil, clicore.Usagef("%s apply only with -quality-config <file.yaml>", strings.Join(set, ", "))
		}
		return nil, nil
	}
	if q.shadowPasses < 0 || q.shadowPasses > 8 {
		return nil, clicore.Usagef("-quality-shadow-passes must be in [0, 8], got %d", q.shadowPasses)
	}
	in := &bfQualityInput{flags: q}
	var err error
	if in.tiers, err = parseBudgetfitTiers(q.tiers, names, limits); err != nil {
		return nil, err
	}
	for _, p := range bfSplitList(q.atlases) {
		a, err := loadBudgetfitAtlas(p)
		if err != nil {
			return nil, err
		}
		in.atlases = append(in.atlases, a)
	}
	for _, p := range bfSplitList(q.particles) {
		es, notes, err := loadBudgetfitEmitters(p)
		if err != nil {
			return nil, err
		}
		in.emitters = append(in.emitters, es...)
		in.notes = append(in.notes, notes...)
	}
	return in, nil
}

func bfSplitList(s string) []string {
	var out []string
	for raw := range strings.SplitSeq(s, ",") {
		if v := strings.TrimSpace(raw); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// parseBudgetfitTiers returns the profile of each level, low first: those -quality-tiers names, or the profiles ordered by budget.
func parseBudgetfitTiers(raw string, names []string, limits []authorglb.GLBBudgetLimits) ([3]string, error) {
	var out [3]string
	if strings.TrimSpace(raw) == "" {
		order := make([]int, len(names))
		for i := range order {
			order[i] = i
		}
		unlimited := func(v int64) int64 {
			if v <= 0 {
				return math.MaxInt64
			}
			return v
		}
		slices.SortStableFunc(order, func(a, b int) int {
			la, lb := limits[a], limits[b]
			return cmp.Or(cmp.Compare(unlimited(la.MaxVRAMBytes), unlimited(lb.MaxVRAMBytes)), cmp.Compare(unlimited(int64(la.MaxTriangles)), unlimited(int64(lb.MaxTriangles))), cmp.Compare(unlimited(int64(la.MaxDrawCalls)), unlimited(int64(lb.MaxDrawCalls))))
		})
		out[quality.Low], out[quality.Medium], out[quality.High] = names[order[0]], names[order[(len(order)-1)/2]], names[order[len(order)-1]]
		return out, nil
	}
	seen := [3]bool{}
	for part := range strings.SplitSeq(raw, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			return out, clicore.Usagef("-quality-tiers: want level=profile, got %q", part)
		}
		l, err := quality.ParseLevel(k)
		if err != nil {
			return out, clicore.Usagef("-quality-tiers: %v", err)
		}
		if seen[l] {
			return out, clicore.Usagef("-quality-tiers names %s twice", l)
		}
		v = strings.ToLower(strings.TrimSpace(v))
		if !slices.Contains(names, v) {
			return out, clicore.Usagef("-quality-tiers: %s=%s is not one of the -profile profiles (%s)", l, v, strings.Join(names, ", "))
		}
		seen[l], out[l] = true, v
	}
	for _, l := range quality.Levels() {
		if !seen[l] {
			return out, clicore.Usagef("-quality-tiers sets no %s profile; set low, medium and high", l)
		}
	}
	return out, nil
}

// bfAtlasSuffix is the @<scale>x suffix NSGo Game's assets package appends to an atlas name for scale s.
func bfAtlasSuffix(s float32) string {
	return "@" + strconv.FormatFloat(float64(s), 'f', -1, 32) + "x"
}

// loadBudgetfitAtlas measures a full-scale atlas image and every <stem>@<scale>x.png beside it that NSGo Game resolves for a scale in (0, 1).
func loadBudgetfitAtlas(path string) (BudgetfitAtlas, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".json" && ext != ".png" {
		return BudgetfitAtlas{}, clicore.Usagef("-quality-atlases: %s is not an atlas .json or .png", path)
	}
	stem := path[:len(path)-len(ext)]
	base := filepath.Base(stem)
	if at := strings.LastIndexByte(base, '@'); at > 0 && strings.HasSuffix(base, "x") {
		if _, err := strconv.ParseFloat(base[at+1:len(base)-1], 32); err == nil {
			return BudgetfitAtlas{}, clicore.Usagef("-quality-atlases: %s already carries an @<scale>x suffix, so NSGo Game resolves no reduced variant of it; pass the full-scale atlas, named %s.png beside its variants", path, base[:at])
		}
	}
	a := BudgetfitAtlas{File: path}
	full, err := measureBudgetfitAtlasImage(stem+".png", 1)
	if err != nil {
		return a, err
	}
	a.Variants = append(a.Variants, full)
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return a, err
	}
	for _, e := range entries {
		name := e.Name()
		rest, ok := strings.CutPrefix(name, base+"@")
		if !ok || e.IsDir() {
			continue
		}
		num, ok := strings.CutSuffix(rest, "x.png")
		if !ok {
			continue
		}
		v, err := strconv.ParseFloat(num, 32)
		s := float32(v)
		if err != nil || !(s > 0 && s < 1) || bfAtlasSuffix(s) != "@"+num+"x" {
			continue
		}
		m, err := measureBudgetfitAtlasImage(filepath.Join(filepath.Dir(path), name), s)
		if err != nil {
			return a, err
		}
		a.Variants = append(a.Variants, m)
	}
	slices.SortStableFunc(a.Variants, func(x, y BudgetfitAtlasVariant) int { return cmp.Compare(y.Scale, x.Scale) })
	return a, nil
}

func measureBudgetfitAtlasImage(path string, scale float32) (BudgetfitAtlasVariant, error) {
	f, err := os.Open(path)
	if err != nil {
		return BudgetfitAtlasVariant{}, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return BudgetfitAtlasVariant{}, fmt.Errorf("%s: %w", path, err)
	}
	return BudgetfitAtlasVariant{Scale: scale, File: path, Width: cfg.Width, Height: cfg.Height, Bytes: int64(cfg.Width) * int64(cfg.Height) * 4}, nil
}

// loadBudgetfitEmitters reads the 3D emitters of an NSGo Game particle file: a *.effect.yaml's emitters3d, inline or by file relative to the effect, or a 3D emitter definition.
func loadBudgetfitEmitters(path string) ([]BudgetfitEmitter, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	if !strings.HasSuffix(strings.ToLower(path), ".effect.yaml") {
		cfg, err := particles.UnmarshalConfig3DYAML(data)
		if err != nil {
			return nil, nil, clicore.Usagef("-quality-particles %s: %v", path, err)
		}
		e, note := budgetfitEmitter(path, filepath.Base(path), cfg, "")
		return []BudgetfitEmitter{e}, note, nil
	}
	eff, err := particles.UnmarshalEffectYAML(data)
	if err != nil {
		return nil, nil, clicore.Usagef("-quality-particles %s: %v", path, err)
	}
	var out []BudgetfitEmitter
	var notes []string
	if len(eff.Emitters) > 0 {
		notes = append(notes, fmt.Sprintf("%s: %d 2D emitters draw on a canvas, outside the 3D draw call and triangle budgets, and are not counted", path, len(eff.Emitters)))
	}
	for i, em := range eff.Emitters3D {
		name := fmt.Sprintf("%s emitters3d[%d]", filepath.Base(path), i)
		var cfg particles.Emitter3DConfig
		if em.Config != nil {
			cfg = *em.Config
		} else {
			if cfg, err = particles.LoadConfig3DFile(filepath.Join(filepath.Dir(path), filepath.FromSlash(em.File))); err != nil {
				return nil, nil, clicore.Usagef("-quality-particles %s: emitters3d[%d]: %v", path, i, err)
			}
			name += " " + em.File
		}
		e, note := budgetfitEmitter(path, name, cfg, em.MinQuality)
		out = append(out, e)
		notes = append(notes, note...)
	}
	return out, notes, nil
}

// budgetfitEmitter returns the live particle cap of cfg as NSGo Game's Emitter3D holds it: MaxParticles, 256 when unset, or MaxTotalParticles when sub-emitters share a larger one.
func budgetfitEmitter(file, name string, cfg particles.Emitter3DConfig, minQuality string) (BudgetfitEmitter, []string) {
	n := cfg.MaxParticles
	if n <= 0 {
		n = bfDefaultMaxParticles
	}
	var notes []string
	if len(cfg.SubEmitters) > 0 {
		if cfg.MaxTotalParticles > n {
			n = cfg.MaxTotalParticles
		} else if cfg.MaxTotalParticles <= 0 {
			notes = append(notes, fmt.Sprintf("%s: its sub-emitters share NSGo Game's default hierarchy budget, which Kiln does not count; set maxTotalParticles to count them", name))
		}
	}
	return BudgetfitEmitter{File: file, Name: name, MaxParticles: n, MinQuality: minQuality}, notes
}

// bfPlays reports whether e plays at level l, as particles.EffectPlayer compares minQuality.
func bfPlays(e BudgetfitEmitter, l quality.Level) bool {
	if e.MinQuality == "" {
		return true
	}
	m, err := quality.ParseLevel(e.MinQuality)
	return err != nil || l >= m
}

// bfModel is a fitted model's share of a platform's budget.
type bfModel struct {
	vram  int64
	tris  int
	draws int
}

// cost is what model m, the atlases and the emitters cost under preset p at level l.
func (in *bfQualityInput) cost(m bfModel, l quality.Level, p quality.Preset) BudgetfitQualityCost {
	c := BudgetfitQualityCost{VRAMBytes: m.vram, Triangles: m.tris, DrawCalls: m.draws}
	if p.Shadows {
		c.Triangles += m.tris * in.flags.shadowPasses
		c.DrawCalls += m.draws * in.flags.shadowPasses
	}
	c.AtlasBytes = in.atlasBytes(p.AtlasScale)
	c.VRAMBytes += c.AtlasBytes
	for _, e := range in.emitters {
		if bfPlays(e, l) {
			c.Particles += p.Particles(e.MaxParticles)
			c.Emitters++
		}
	}
	c.ParticleTriangles = 2 * c.Particles
	c.Triangles += c.ParticleTriangles
	c.DrawCalls += c.Emitters
	return c
}

// atlasBytes is the texture memory of every atlas at scale s: the variant of that scale, or the full atlas NSGo Game falls back to when there is none.
func (in *bfQualityInput) atlasBytes(s float32) int64 {
	var total int64
	for _, a := range in.atlases {
		v := a.Variants[0]
		for _, o := range a.Variants {
			if o.Scale == s {
				v = o
			}
		}
		total += v.Bytes
	}
	return total
}

// atlasScales lists the scales some atlas has a variant of, from 1 down.
func (in *bfQualityInput) atlasScales() []float32 {
	out := []float32{1}
	for _, a := range in.atlases {
		for _, v := range a.Variants {
			if !slices.Contains(out, v.Scale) {
				out = append(out, v.Scale)
			}
		}
	}
	slices.SortFunc(out, func(a, b float32) int { return cmp.Compare(b, a) })
	return out
}

// bfOver lists the budgets of limits cost c exceeds.
func bfOver(c BudgetfitQualityCost, limits authorglb.GLBBudgetLimits) []string {
	var out []string
	if limits.MaxVRAMBytes > 0 && c.VRAMBytes > limits.MaxVRAMBytes {
		out = append(out, fmt.Sprintf("vram %.2f MiB > %.2f MiB", bfMiB(c.VRAMBytes), bfMiB(limits.MaxVRAMBytes)))
	}
	if limits.MaxTriangles > 0 && c.Triangles > limits.MaxTriangles {
		out = append(out, fmt.Sprintf("triangles %d > %d", c.Triangles, limits.MaxTriangles))
	}
	if limits.MaxDrawCalls > 0 && c.DrawCalls > limits.MaxDrawCalls {
		out = append(out, fmt.Sprintf("draw calls %d > %d", c.DrawCalls, limits.MaxDrawCalls))
	}
	return out
}

func bfMiB(b int64) float64 { return float64(b) / (1024 * 1024) }

// fitPreset fits the preset of level l to limits with model m: the largest atlas variant within the VRAM budget, shadows when their extra pass leaves the triangles for NSGo Game's default particle share at l, and the largest particle scale, in hundredths, within the triangles left.
func (in *bfQualityInput) fitPreset(l quality.Level, m bfModel, limits authorglb.GLBBudgetLimits) (quality.Preset, []string) {
	def := quality.DefaultPreset(l)
	p := quality.Preset{ResolutionScale: def.ResolutionScale, Effects: def.Effects, ParticleScale: 1, AtlasScale: 1}
	var why []string

	scales := in.atlasScales()
	switch {
	case len(in.atlases) == 0:
		why = append(why, "atlas_scale 1: no -quality-atlases given")
	default:
		p.AtlasScale = scales[len(scales)-1]
		for _, s := range scales {
			if limits.MaxVRAMBytes <= 0 || m.vram+in.atlasBytes(s) <= limits.MaxVRAMBytes {
				p.AtlasScale = s
				break
			}
		}
		why = append(why, fmt.Sprintf("atlas_scale %s: atlases %.2f MiB beside the model's %.2f MiB, VRAM budget %s", bfScale(p.AtlasScale), bfMiB(in.atlasBytes(p.AtlasScale)), bfMiB(m.vram), bfLimitMiB(limits.MaxVRAMBytes)))
	}

	probe := p
	probe.ParticleScale = def.ParticleScale
	probe.Shadows = true
	sc := in.cost(m, l, probe)
	p.Shadows = len(bfOver(BudgetfitQualityCost{Triangles: sc.Triangles, DrawCalls: sc.DrawCalls}, limits)) == 0
	switch {
	case in.flags.shadowPasses == 0:
		why = append(why, "shadows on: -quality-shadow-passes 0 counts no shadow pass")
	case p.Shadows:
		why = append(why, fmt.Sprintf("shadows on: with %d shadow pass(es) and particles at %s it comes to %d draw calls and %d triangles, within %s draw calls and %s triangles", in.flags.shadowPasses, bfScale(def.ParticleScale), sc.DrawCalls, sc.Triangles, bfLimit(limits.MaxDrawCalls), bfLimit(limits.MaxTriangles)))
	default:
		why = append(why, fmt.Sprintf("shadows off: with %d shadow pass(es) and particles at %s it would come to %d draw calls and %d triangles, over %s draw calls or %s triangles", in.flags.shadowPasses, bfScale(def.ParticleScale), sc.DrawCalls, sc.Triangles, bfLimit(limits.MaxDrawCalls), bfLimit(limits.MaxTriangles)))
	}

	full := in.cost(m, l, p)
	switch {
	case full.Emitters == 0:
		why = append(why, "particle_scale 1: no -quality-particles emitter plays at "+l.String())
	case limits.MaxTriangles <= 0 || full.Triangles <= limits.MaxTriangles:
		why = append(why, fmt.Sprintf("particle_scale 1: %d particles from %d emitter(s), %d triangles in all, within %s", full.Particles, full.Emitters, full.Triangles, bfLimit(limits.MaxTriangles)))
	default:
		room := limits.MaxTriangles - (full.Triangles - full.ParticleTriangles)
		k := 1
		if room > 0 {
			k = max(1, min(99, int(math.Floor(100*float64(room)/float64(full.ParticleTriangles)))))
		}
		for k > 1 {
			probe := p
			probe.ParticleScale = float32(k) / 100
			if in.cost(m, l, probe).Triangles <= limits.MaxTriangles {
				break
			}
			k--
		}
		p.ParticleScale = float32(k) / 100
		c := in.cost(m, l, p)
		why = append(why, fmt.Sprintf("particle_scale %s: %d of %d particles fit the %d triangles the model leaves of %d", bfScale(p.ParticleScale), c.Particles, full.Particles, max(room, 0), limits.MaxTriangles))
	}
	why = append(why, fmt.Sprintf("resolution_scale %s, effects, bloom, ssr and auto_exposure %s: NSGo Game's %s defaults, since Kiln's budgets measure no fill rate or post-processing", bfScale(p.ResolutionScale), bfOnOff(p.Effects), l))
	return p, why
}

func bfScale(s float32) string { return strconv.FormatFloat(float64(s), 'f', -1, 32) }

func bfOnOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func bfLimit(v int) string {
	if v <= 0 {
		return "unlimited"
	}
	return strconv.Itoa(v)
}

func bfLimitMiB(v int64) string {
	if v <= 0 {
		return "unlimited"
	}
	return fmt.Sprintf("%.2f MiB", bfMiB(v))
}

// bfDeviceRules returns the device rules that start platform profile at level l, and false for a profile no NSGo device rule can name.
func bfDeviceRules(profile string, l quality.Level) ([]quality.DeviceRule, bool) {
	switch scenepreflight.PlatformProfile(profile) {
	case scenepreflight.PlatformWeb:
		return []quality.DeviceRule{{OS: core.OSWeb, Idiom: quality.IdiomPhone, Level: l}, {OS: core.OSWeb, Idiom: quality.IdiomTablet, Level: l}, {OS: core.OSWeb, Idiom: quality.IdiomDesktop, Level: l}}, true
	case scenepreflight.PlatformMobile:
		return []quality.DeviceRule{{Idiom: quality.IdiomPhone, Level: l}, {Idiom: quality.IdiomTablet, Level: l}}, true
	case scenepreflight.PlatformDesktop:
		return []quality.DeviceRule{{Idiom: quality.IdiomDesktop, Level: l}}, true
	}
	return nil, false
}

// bfDeviceRuleOrder places the browser rules first, since a rule that names only an idiom also matches a browser of that idiom and the first match wins.
var bfDeviceRuleOrder = []scenepreflight.PlatformProfile{scenepreflight.PlatformWeb, scenepreflight.PlatformMobile, scenepreflight.PlatformDesktop}

func bfDescribeRule(r quality.DeviceRule) string {
	var parts []string
	if r.OS != "" {
		parts = append(parts, "os "+string(r.OS))
	}
	if r.Model != "" {
		parts = append(parts, "model "+r.Model)
	}
	if r.Idiom != quality.IdiomAny {
		parts = append(parts, "idiom "+string(r.Idiom))
	}
	return strings.Join(parts, ", ")
}

// buildBudgetfitQuality fits the three presets to their tier profiles' fitted models, lands every profile on the most capable preset that fits it, and returns the configuration and its report.
func buildBudgetfitQuality(in *bfQualityInput, profiles []BudgetfitProfileReport) (quality.Config, BudgetfitQuality, []diag.Diagnostic) {
	rep := BudgetfitQuality{File: in.flags.config, Atlases: in.atlases, Emitters: in.emitters, Notes: slices.Clone(in.notes), Tiers: []BudgetfitTier{}, Platforms: []BudgetfitPlatform{}}
	byName := map[string]BudgetfitProfileReport{}
	for _, p := range profiles {
		byName[p.Profile] = p
	}
	model := func(p BudgetfitProfileReport) bfModel {
		return bfModel{vram: p.After.VRAMBytes, tris: p.After.Triangles, draws: p.After.DrawCalls}
	}
	var presets [3]quality.Preset
	var whys [3][]string
	for _, l := range quality.Levels() {
		p := byName[in.tiers[l]]
		presets[l], whys[l] = in.fitPreset(l, model(p), p.Limits)
	}
	// A lower preset never costs more than the one above it, so stepping down always saves.
	for _, l := range []quality.Level{quality.Medium, quality.Low} {
		lo, hi := &presets[l], presets[l+1]
		if lo.AtlasScale > hi.AtlasScale || lo.ParticleScale > hi.ParticleScale || (lo.Shadows && !hi.Shadows) {
			whys[l] = append(whys[l], fmt.Sprintf("capped at %s's atlas_scale %s, particle_scale %s and shadows %s, so stepping down never costs more", l+1, bfScale(hi.AtlasScale), bfScale(hi.ParticleScale), bfOnOff(hi.Shadows)))
		}
		lo.AtlasScale, lo.ParticleScale, lo.Shadows = min(lo.AtlasScale, hi.AtlasScale), min(lo.ParticleScale, hi.ParticleScale), lo.Shadows && hi.Shadows
	}
	for i := range presets {
		effects := presets[i].Effects
		ssr, bloom, exposure := effects, effects, effects
		presets[i].SSR, presets[i].Bloom, presets[i].AutoExposure = &ssr, &bloom, &exposure
	}

	var ds []diag.Diagnostic
	for _, l := range quality.Levels() {
		p := byName[in.tiers[l]]
		c := in.cost(model(p), l, presets[l])
		t := BudgetfitTier{Level: l.String(), Profile: p.Profile, Limits: p.Limits, Preset: bfReportPreset(presets[l]), Cost: c, Why: whys[l], Over: bfOver(c, p.Limits)}
		if len(t.Over) > 0 {
			ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeQualityPresetOverBudget, Stage: diag.StageInspect, File: in.flags.config, Field: "presets." + l.String(), Object: p.Profile,
				Message: fmt.Sprintf("the %s preset exceeds its own budget, %s's, at its cheapest: %s", l, p.Profile, strings.Join(t.Over, ", ")),
				Fix:     fmt.Sprintf("reduce what no preset scales (the model's own draw calls and triangles, or emitters that play at %s), add a smaller atlas variant, or give the %s tier a looser profile with -quality-tiers", l, l)})
		}
		rep.Tiers = append(rep.Tiers, t)
	}
	// Report the tiers from high to low, the order a platform tries them.
	slices.Reverse(rep.Tiers)

	rules := map[string][]quality.DeviceRule{}
	for _, p := range profiles {
		pl := BudgetfitPlatform{Profile: p.Profile, Level: quality.Low.String()}
		var tried []string
		for l := quality.High; ; l-- {
			c := in.cost(model(p), l, presets[l])
			over := bfOver(c, p.Limits)
			pl.Levels = append(pl.Levels, BudgetfitPlatformLevel{Level: l.String(), Cost: c, Over: over})
			if len(over) == 0 && !pl.Fits {
				pl.Fits, pl.Level = true, l.String()
				pl.Why = fmt.Sprintf("%s fits: vram %.2f MiB of %s, %d of %s triangles, %d of %s draw calls", l, bfMiB(c.VRAMBytes), bfLimitMiB(p.Limits.MaxVRAMBytes), c.Triangles, bfLimit(p.Limits.MaxTriangles), c.DrawCalls, bfLimit(p.Limits.MaxDrawCalls))
				if len(tried) > 0 {
					pl.Why = strings.Join(tried, "; ") + "; " + pl.Why
				}
			} else if !pl.Fits {
				tried = append(tried, fmt.Sprintf("%s is over (%s)", l, strings.Join(over, ", ")))
			}
			if l == quality.Low {
				break
			}
		}
		if !pl.Fits {
			pl.Why = strings.Join(tried, "; ") + "; it starts at low, the cheapest"
			ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeQualityNoPresetFits, Stage: diag.StageInspect, File: in.flags.config, Object: p.Profile,
				Message: fmt.Sprintf("no preset fits %s's budget: even low costs %s", p.Profile, strings.Join(pl.Levels[len(pl.Levels)-1].Over, ", ")),
				Fix:     fmt.Sprintf("fit the low preset to %s with -quality-tiers low=%s, or cut what no preset scales: the model's own draw calls and triangles, or the emitters that play at low", p.Profile, p.Profile)})
		}
		lvl, _ := quality.ParseLevel(pl.Level)
		if rs, ok := bfDeviceRules(p.Profile, lvl); ok {
			rules[p.Profile] = rs
			for _, r := range rs {
				pl.Devices = append(pl.Devices, bfDescribeRule(r))
			}
		} else {
			rep.Notes = append(rep.Notes, fmt.Sprintf("%s: no device rule, since no NSGo OS or idiom names this platform; it starts where quality.Classify places it", p.Profile))
		}
		rep.Platforms = append(rep.Platforms, pl)
	}
	cfg := quality.Config{Version: quality.FormatVersion, Presets: quality.Presets{Low: presets[quality.Low], Medium: presets[quality.Medium], High: presets[quality.High]}}
	for _, name := range bfDeviceRuleOrder {
		cfg.Devices = append(cfg.Devices, rules[string(name)]...)
	}
	return cfg, rep, ds
}

func bfReportPreset(p quality.Preset) BudgetfitPreset {
	return BudgetfitPreset{ResolutionScale: p.ResolutionScale, ParticleScale: p.ParticleScale, AtlasScale: p.AtlasScale, Effects: p.Effects, Shadows: p.Shadows, SSR: p.AllowSSR(), Bloom: p.AllowBloom(), AutoExposure: p.AllowAutoExposure()}
}

// writeBudgetfitQuality builds the quality configuration from the fitted profiles and writes it.
func writeBudgetfitQuality(in *bfQualityInput, profiles []BudgetfitProfileReport) (*BudgetfitQuality, []diag.Diagnostic, error) {
	cfg, rep, ds := buildBudgetfitQuality(in, profiles)
	data, err := quality.EncodeConfig(cfg)
	if err != nil {
		return nil, ds, fmt.Errorf("quality config: %w", err)
	}
	if err := WriteBytesAtomic(in.flags.config, data); err != nil {
		return nil, ds, err
	}
	return &rep, ds, nil
}

func printBudgetfitQuality(a *cliassemble2.App, q *BudgetfitQuality) {
	fmt.Fprintf(a.Stdout, "quality config -> %s\n", q.File)
	for _, t := range q.Tiers {
		p := t.Preset
		fmt.Fprintf(a.Stdout, "  %s (%s): atlas %s, particles %s, shadows %s, effects %s, resolution %s; vram %.2f MiB, tris %d, draws %d\n", t.Level, t.Profile, bfScale(p.AtlasScale), bfScale(p.ParticleScale), bfOnOff(p.Shadows), bfOnOff(p.Effects), bfScale(p.ResolutionScale), bfMiB(t.Cost.VRAMBytes), t.Cost.Triangles, t.Cost.DrawCalls)
	}
	for _, p := range q.Platforms {
		fmt.Fprintf(a.Stdout, "  %s -> %s: %s\n", p.Profile, p.Level, p.Why)
	}
	for _, n := range q.Notes {
		fmt.Fprintf(a.Stdout, "  note: %s\n", n)
	}
}
