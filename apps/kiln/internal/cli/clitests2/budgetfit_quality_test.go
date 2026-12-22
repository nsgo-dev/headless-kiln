package clitests2

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
	"github.com/nsgo-dev/nsgo-game/pkg/quality"
	"github.com/nsgo-dev/nsgo/core"
)

type budgetFitQualityDoc struct {
	OK          bool                    `json:"ok"`
	Error       string                  `json:"error"`
	Diagnostics []diag.Diagnostic       `json:"diagnostics"`
	Quality     *cliuv.BudgetfitQuality `json:"quality"`
}

func runBudgetFitQuality(t *testing.T, args ...string) budgetFitQualityDoc {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"budgetfit"}, append(args, "-json")...), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("budgetfit exit %d (stderr=%s stdout=%s)", code, stderr.String(), stdout.String())
	}
	var doc budgetFitQualityDoc
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v (%s)", err, stdout.String())
	}
	if doc.Quality == nil {
		t.Fatalf("no quality report: %s", stdout.String())
	}
	return doc
}

func writeQualityPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeQualityEmitter(t *testing.T, path string, maxParticles int) particles.Emitter3DConfig {
	t.Helper()
	cfg := particles.Emitter3DConfig{Rate: 50, MaxParticles: maxParticles, LifetimeMin: time.Second, LifetimeMax: time.Second, SizeMin: 0.1, SizeMax: 0.2}
	data, err := particles.MarshalConfig3DYAML(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return cfg
}

// writeQualityFixture writes a 12-triangle crate of one draw call, a hud atlas of 2 MiB with 0.5 MiB and 0.125 MiB variants, a sparks emitter of 1000 particles that plays at every level and an effect whose 500-particle emitter plays only at high, with mobile, web and desktop budgets that put each on its own preset.
func writeQualityFixture(t *testing.T, dir string) []string {
	t.Helper()
	in := filepath.Join(dir, "crate.glb")
	writeTexturedCubeGLB(t, in, 64)
	writeQualityPNG(t, filepath.Join(dir, "hud.png"), 1024, 512)
	writeQualityPNG(t, filepath.Join(dir, "hud@0.5x.png"), 512, 256)
	writeQualityPNG(t, filepath.Join(dir, "hud@0.25x.png"), 256, 128)
	writeQualityPNG(t, filepath.Join(dir, "hud@0.50x.png"), 8, 8)
	sparks := filepath.Join(dir, "sparks.particles3d.yaml")
	cfg := writeQualityEmitter(t, sparks, 1000)
	cfg.MaxParticles = 500
	eff, err := particles.MarshalEffectYAML(particles.Effect{Emitters3D: []particles.EffectEmitter3D{{Config: &cfg, MinQuality: "high"}}})
	if err != nil {
		t.Fatal(err)
	}
	effect := filepath.Join(dir, "fx.effect.yaml")
	if err := os.WriteFile(effect, eff, 0o644); err != nil {
		t.Fatal(err)
	}
	budget := filepath.Join(dir, "budget.yaml")
	if err := os.WriteFile(budget, []byte("mobile:\n  maxTriangles: 1200\n  maxDrawCalls: 3\n  maxVramMB: 1.5\nweb:\n  maxTriangles: 3000\n  maxDrawCalls: 4\n  maxVramMB: 3\ndesktop:\n  maxTriangles: 20000\n  maxDrawCalls: 8\n  maxVramMB: 8\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return []string{in, "-profile", "desktop,mobile,web", "-budget-file", budget, "-out-dir", filepath.Join(dir, "out"), "-quality-config", filepath.Join(dir, "out", "quality.yaml"), "-quality-atlases", filepath.Join(dir, "hud.json"), "-quality-particles", sparks + "," + effect}
}

func TestBudgetFitQualityConfig(t *testing.T) {
	dir := t.TempDir()
	doc := runBudgetFitQuality(t, writeQualityFixture(t, dir)...)
	q := doc.Quality
	if len(doc.Diagnostics) != 0 {
		t.Errorf("diagnostics = %+v, want none", doc.Diagnostics)
	}

	data, err := os.ReadFile(q.File)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := quality.ParseConfig(data)
	if err != nil {
		t.Fatalf("NSGo Game refuses the written config: %v\n%s", err, data)
	}
	if again, err := quality.EncodeConfig(cfg); err != nil || !bytes.Equal(again, data) {
		t.Fatalf("EncodeConfig(ParseConfig(file)) = %q, %v, want the file unchanged:\n%s", again, err, data)
	}

	// The tiers default to the profiles from the tightest budget to the loosest, and each preset is measured against its own.
	type want struct {
		profile         string
		atlas, particle float32
		shadows         bool
	}
	for l, w := range map[quality.Level]want{
		quality.High:   {"desktop", 1, 1, true},
		quality.Medium: {"web", 1, 1, true},
		// 2 MiB of full atlas is over 1.5 MiB, so low loads hud@0.5x; 1176 of 1200 triangles are left beside the crate's 24 with its shadow pass, room for 580 of the 1000 sparks.
		quality.Low: {"mobile", 0.5, 0.58, true},
	} {
		p := cfg.Presets.For(l)
		if p.AtlasScale != w.atlas || p.ParticleScale != w.particle || p.Shadows != w.shadows {
			t.Errorf("%s preset = %+v, want atlas %v, particles %v, shadows %v", l, p, w.atlas, w.particle, w.shadows)
		}
		def := quality.DefaultPreset(l)
		if p.ResolutionScale != def.ResolutionScale || p.Effects != def.Effects || p.AllowBloom() != def.Effects || p.AllowSSR() != def.Effects || p.AllowAutoExposure() != def.Effects {
			t.Errorf("%s preset = %+v, want NSGo Game's resolution and effects for %s", l, p, l)
		}
		tier := q.Tiers[2-int(l)]
		if tier.Level != l.String() || tier.Profile != w.profile || len(tier.Over) != 0 {
			t.Errorf("tier %d = %+v, want %s fitted to %s within budget", 2-int(l), tier, l, w.profile)
		}
	}
	if low := q.Tiers[2]; low.Cost.AtlasBytes != 512*256*4 || low.Cost.Particles != 580 || low.Cost.Emitters != 1 || low.Cost.DrawCalls != 3 || low.Cost.Triangles != 24+1160 {
		t.Errorf("low cost = %+v, want hud@0.5x, 580 sparks and the crate drawn twice", low.Cost)
	}
	if high := q.Tiers[0]; high.Cost.Emitters != 2 || high.Cost.Particles != 1500 {
		t.Errorf("high cost = %+v, want both emitters at full count", high.Cost)
	}
	if a := q.Atlases; len(a) != 1 || len(a[0].Variants) != 3 || a[0].Variants[1].Scale != 0.5 || a[0].Variants[2].Scale != 0.25 {
		t.Errorf("atlases = %+v, want hud at 1, 0.5 and 0.25 and not hud@0.50x, which NSGo Game never loads", a)
	}

	landed := map[string]string{}
	for _, p := range q.Platforms {
		landed[p.Profile] = p.Level
		if !p.Fits || p.Why == "" {
			t.Errorf("platform %+v does not fit or say why", p)
		}
	}
	if landed["desktop"] != "high" || landed["web"] != "medium" || landed["mobile"] != "low" {
		t.Errorf("platforms landed %v, want desktop high, web medium, mobile low", landed)
	}
	if web := q.Platforms[2]; !strings.Contains(web.Why, "high is over (triangles 3024 > 3000)") {
		t.Errorf("web why = %q, want high over on triangles", web.Why)
	}

	// NSGo Game's own selection: the first device rule that matches wins, ahead of Classify.
	for _, c := range []struct {
		name string
		d    quality.Device
		want quality.Level
	}{
		{"browser on a phone", quality.Device{OS: core.OSWeb, Idiom: core.IdiomPhone}, quality.Medium},
		{"browser on a desktop", quality.Device{OS: core.OSWeb, Idiom: core.IdiomDesktop, CPUs: 16}, quality.Medium},
		{"Android phone", quality.Device{OS: core.OSAndroid, Idiom: core.IdiomPhone, Model: "Google Pixel 8"}, quality.Low},
		{"recent iPad", quality.Device{OS: core.OSIOS, Idiom: core.IdiomTablet, Model: "iPad14,1"}, quality.Low},
		{"two-core Windows desktop", quality.Device{OS: core.OSWindows, Idiom: core.IdiomDesktop, CPUs: 2}, quality.High},
		{"Android TV", quality.Device{OS: core.OSAndroid, Idiom: core.IdiomTV}, quality.Low},
	} {
		if got := cfg.StartLevel(c.d); got != c.want {
			t.Errorf("%s starts at %s, want %s", c.name, got, c.want)
		}
	}
	sel, err := quality.NewSelector(cfg, quality.Device{OS: core.OSWeb, Idiom: core.IdiomTablet})
	if err != nil {
		t.Fatal(err)
	}
	if sel.Level() != quality.Medium || sel.AtlasScale() != 1 {
		t.Errorf("selector on a browser tablet = %s %+v, want medium", sel.Level(), sel.Preset())
	}
	low, err := quality.NewSelector(cfg, quality.Device{OS: core.OSAndroid, Idiom: core.IdiomPhone})
	if err != nil {
		t.Fatal(err)
	}
	if low.Level() != quality.Low || low.AtlasScale() != 0.5 {
		t.Errorf("selector on an Android phone = %s, atlas %v, want low at hud@0.5x", low.Level(), low.AtlasScale())
	}

	// The same inputs write the same bytes and the same report.
	dir2 := t.TempDir()
	doc2 := runBudgetFitQuality(t, writeQualityFixture(t, dir2)...)
	data2, err := os.ReadFile(doc2.Quality.File)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, data2) {
		t.Errorf("a second run wrote another config:\n%s\nvs\n%s", data, data2)
	}
	report := func(q *cliuv.BudgetfitQuality) string {
		js, err := json.Marshal([]any{q.Tiers, q.Platforms})
		if err != nil {
			t.Fatal(err)
		}
		return string(js)
	}
	if report(q) != report(doc2.Quality) {
		t.Errorf("a second run reported otherwise:\n%s\nvs\n%s", report(q), report(doc2.Quality))
	}
}

func TestBudgetFitQualityDiagnostics(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crate.glb")
	writeTexturedCubeGLB(t, in, 64)
	sparks := filepath.Join(dir, "sparks.particles3d.yaml")
	writeQualityEmitter(t, sparks, 0)
	budget := filepath.Join(dir, "budget.yaml")
	// The crate's one draw call and the sparks' one leave tight over its single draw call whatever a preset scales.
	if err := os.WriteFile(budget, []byte("roomy:\n  maxDrawCalls: 10\n  maxTriangles: 10000\ntight:\n  maxDrawCalls: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "quality.yaml")
	doc := runBudgetFitQuality(t, in, "-profile", "roomy,tight", "-budget-file", budget, "-out-dir", dir, "-quality-config", out, "-quality-particles", sparks, "-quality-tiers", "low=tight,medium=roomy,high=roomy")
	codes := map[string]diag.Diagnostic{}
	for _, d := range doc.Diagnostics {
		codes[d.Code] = d
	}
	if d, ok := codes[diag.CodeQualityPresetOverBudget]; !ok || d.Field != "presets.low" || d.Object != "tight" || d.Severity != diag.Warning || !strings.Contains(d.Message, "draw calls 2 > 1") {
		t.Errorf("preset over budget = %+v, want the low preset over tight's draw calls", d)
	}
	if d, ok := codes[diag.CodeQualityNoPresetFits]; !ok || d.Object != "tight" || !strings.Contains(d.Message, "draw calls 2 > 1") {
		t.Errorf("no preset fits = %+v, want tight", d)
	}
	if len(doc.Diagnostics) != 2 {
		t.Errorf("diagnostics = %+v, want two", doc.Diagnostics)
	}
	tight := doc.Quality.Platforms[1]
	if tight.Profile != "tight" || tight.Fits || tight.Level != "low" || len(tight.Levels) != 3 {
		t.Errorf("tight = %+v, want low without a fit", tight)
	}
	// The sparks' unset maxParticles counts as NSGo Game's 256.
	if e := doc.Quality.Emitters; len(e) != 1 || e[0].MaxParticles != 256 {
		t.Errorf("emitters = %+v, want 256 particles", e)
	}
	if !slices.ContainsFunc(doc.Quality.Notes, func(n string) bool { return strings.HasPrefix(n, "roomy: no device rule") }) {
		t.Errorf("notes = %q, want roomy without a device rule", doc.Quality.Notes)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := quality.ParseConfig(data)
	if err != nil {
		t.Fatalf("ParseConfig: %v\n%s", err, data)
	}
	if len(cfg.Devices) != 0 || cfg.Presets.Low.Shadows {
		t.Errorf("config = %+v, want no device rules and low without shadows", cfg)
	}
}

func TestBudgetFitQualityUsage(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crate.glb")
	writeTexturedCubeGLB(t, in, 16)
	writeQualityPNG(t, filepath.Join(dir, "hud@1x.png"), 16, 16)
	out := filepath.Join(dir, "q.yaml")
	for _, args := range [][]string{
		{"-quality-tiers", "low=mobile,medium=mobile,high=mobile"},
		{"-quality-shadow-passes", "2"},
		{"-quality-config", out, "-quality-tiers", "low=mobile,medium=mobile,high=desktop"},
		{"-quality-config", out, "-quality-tiers", "low=mobile,medium=mobile"},
		{"-quality-config", out, "-quality-atlases", filepath.Join(dir, "hud@1x.png")},
		{"-quality-config", out, "-quality-atlases", filepath.Join(dir, "missing.json")},
		{"-quality-config", out, "-quality-particles", in},
		{"-quality-config", out, "-quality-shadow-passes", "-1"},
	} {
		var stdout, stderr bytes.Buffer
		full := append([]string{"budgetfit", in, "-profile", "mobile", "-out-dir", dir}, args...)
		if code := cliassetgraph.Run(full, nil, &stdout, &stderr); code == clicore.ExitOK {
			t.Errorf("budgetfit %v succeeded, want a failure", args)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a refused run wrote the quality config")
	}
}
