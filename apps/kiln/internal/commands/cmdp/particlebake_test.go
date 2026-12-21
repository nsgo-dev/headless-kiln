package cmdp

import (
	"bytes"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/gltfvalidate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// particlebakeEmitter writes the preset's kiln emitter definition to dir/<preset>.json.
func particlebakeEmitter(t *testing.T, dir, preset string) string {
	t.Helper()
	res, err := scenevfx.BuildEmitter(scenevfx.EmitterSpec{Preset: preset})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(res.Definition)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, preset+".json")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func runParticlebake(t *testing.T, args ...string) ParticlebakeResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"particlebake", "-json"}, args...), strings.NewReader(""), &stdout, &stderr)
	var doc ParticlebakeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("particlebake %v: %v\n%s\n%s", args, err, stdout.String(), stderr.String())
	}
	if code != ExitOK || !doc.OK {
		t.Fatalf("particlebake %v: exit %d %s\n%s", args, code, doc.Error, stderr.String())
	}
	return doc
}

// TestParticlebakeCLI bakes rain onto a box collider over a ground plane, writes every output and reads each back.
func TestParticlebakeCLI(t *testing.T) {
	dir := t.TempDir()
	in := particlebakeEmitter(t, dir, scenevfx.EmitterPresetRain)
	box := pcacheBoxGLB(t, dir)
	out := filepath.Join(dir, "bake")
	trails := filepath.Join(dir, "trails.png")
	doc := runParticlebake(t, in, "-out-dir", out, "-duration", "1.2", "-ground", "-0.6", "-sphere", "1.8,0,0,0.4", "-collider", box, "-trails", trails)
	s := doc.Stats
	if s.Frames != 37 || s.Colliders != 3 || s.ColliderTris != 12 || s.Contacts == 0 || s.Spawned+s.Dropped != s.Scheduled || s.DiedOfAge+s.KilledOnHit+s.AliveAtEnd != s.Spawned {
		t.Fatalf("stats %+v", s)
	}

	data, err := os.ReadFile(doc.PointsFile)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := scenevfx.ParseParticleCache(data)
	if err != nil {
		t.Fatal(err)
	}
	onBox := 0
	for _, f := range cache.Frames {
		for i := range f.Count {
			x, y, z := f.Position[3*i], f.Position[3*i+1], f.Position[3*i+2]
			if y < -0.6 {
				t.Fatalf("frame %d particle %d at y = %g below the ground", f.Frame, f.ID[i], y)
			}
			if math.Abs(x) < 0.99 && math.Abs(z) < 0.49 {
				if y < 0.5-1e-6 {
					t.Fatalf("frame %d particle %d at y = %g passed through the box top", f.Frame, f.ID[i], y)
				}
				if y < 0.52 {
					onBox++
				}
			}
		}
	}
	if onBox == 0 {
		t.Error("no particle rests on the box")
	}
	particlebakeConserved(t, cache)

	var meta scenevfx.ParticleVATMetadata
	vj, err := os.ReadFile(doc.VATFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(vj, &meta); err != nil || meta.Format != scenevfx.ParticleVATFormat || meta.Frames != 37 {
		t.Fatalf("vat.json %+v: %v", meta, err)
	}
	for _, name := range []string{meta.PosTexture, meta.ColorTexture} {
		f, err := os.Open(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil || cfg.Width != meta.TexWidth || cfg.Height != meta.TexHeight {
			t.Errorf("%s: %dx%d %v, want %dx%d", name, cfg.Width, cfg.Height, err, meta.TexWidth, meta.TexHeight)
		}
	}
	for _, name := range []string{meta.MeshFile, filepath.Base(doc.GLBFile)} {
		glb, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := gltf.Load(glb, nil); err != nil {
			t.Errorf("%s does not load: %v", name, err)
		}
		if rep := gltfvalidate.Validate(glb, name, gltfvalidate.Options{}); rep.Issues.NumErrors != 0 || rep.Issues.NumWarnings != 0 {
			var text bytes.Buffer
			gltfvalidate.WriteText(&text, rep)
			t.Errorf("%s does not validate:\n%s", name, text.String())
		}
	}
	if doc.GLB == nil || doc.GLB.Slots != meta.Slots {
		t.Errorf("glb %+v, vat has %d slots", doc.GLB, meta.Slots)
	}
	f, err := os.Open(trails)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if cfg, err := png.DecodeConfig(f); err != nil || cfg.Width != scenevfx.TrailSheetCols*scenevfx.TrailSheetTile {
		t.Errorf("trails %dx%d: %v", cfg.Width, cfg.Height, err)
	}

	// The same seed writes the same cache, and -seed another.
	again := runParticlebake(t, in, "-out-dir", filepath.Join(dir, "again"), "-duration", "1.2", "-ground", "-0.6", "-sphere", "1.8,0,0,0.4", "-collider", box, "-outputs", "points")
	if b, _ := os.ReadFile(again.PointsFile); !bytes.Equal(b, data) {
		t.Error("the same bake wrote a different points.json")
	}
	reseeded := runParticlebake(t, in, "-out-dir", filepath.Join(dir, "seed"), "-duration", "1.2", "-seed", "9", "-outputs", "points")
	if b, _ := os.ReadFile(reseeded.PointsFile); bytes.Equal(b, data) || reseeded.Seed != 9 {
		t.Error("-seed 9 wrote the seed 1 cache")
	}
}

// particlebakeConserved checks a reloaded cache accounts for every particle: the stats balance, every particle ended one way, those that died of age lived exactly their lifetime, and each frame holds exactly the particles alive at its time, at their age since spawning.
func particlebakeConserved(t *testing.T, c *scenevfx.ParticleCache) {
	t.Helper()
	s := c.Stats
	if s.Spawned+s.Dropped != s.Scheduled || s.DiedOfAge+s.KilledOnHit+s.AliveAtEnd != s.Spawned || len(c.Particles) != s.Spawned {
		t.Fatalf("stats %+v do not balance with %d particles", s, len(c.Particles))
	}
	causes := map[string]int{}
	byID := map[int]scenevfx.ParticleRecord{}
	for _, p := range c.Particles {
		causes[p.Cause]++
		byID[p.ID] = p
		if p.Cause == scenevfx.ParticleEndAge && math.Abs(p.End-p.Spawn-p.Lifetime) > 2e-6 {
			t.Fatalf("particle %d died at %g, want spawn %g + lifetime %g", p.ID, p.End, p.Spawn, p.Lifetime)
		}
	}
	if causes[scenevfx.ParticleEndAge] != s.DiedOfAge || causes[scenevfx.ParticleEndHit] != s.KilledOnHit || causes[scenevfx.ParticleEndAlive] != s.AliveAtEnd || len(byID) != s.Spawned {
		t.Fatalf("particle causes %v and %d ids, stats %+v", causes, len(byID), s)
	}
	const eps = 2e-6
	for _, f := range c.Frames {
		shown := map[int]bool{}
		for i, id := range f.ID {
			p, ok := byID[id]
			if !ok {
				t.Fatalf("frame %d shows particle %d the cache never spawned", f.Frame, id)
			}
			if math.Abs(f.Age[i]-(f.Time-p.Spawn)) > eps {
				t.Fatalf("frame %d particle %d age %g, want %g since spawning at %g", f.Frame, id, f.Age[i], f.Time-p.Spawn, p.Spawn)
			}
			shown[id] = true
		}
		for _, p := range c.Particles {
			// A spawn or end within rounding of the frame time could fall either side of it.
			if math.Abs(p.Spawn-f.Time) <= eps || p.Cause != scenevfx.ParticleEndAlive && math.Abs(p.End-f.Time) <= eps {
				continue
			}
			alive := p.Spawn < f.Time && (p.Cause == scenevfx.ParticleEndAlive || p.End > f.Time)
			if alive != shown[p.ID] {
				t.Fatalf("frame %d at %gs: particle %d (spawn %g, end %g, %s) alive %v, shown %v", f.Frame, f.Time, p.ID, p.Spawn, p.End, p.Cause, alive, shown[p.ID])
			}
		}
	}
}

func TestParticlebakeCLIUsage(t *testing.T) {
	dir := t.TempDir()
	in := particlebakeEmitter(t, dir, scenevfx.EmitterPresetSparks)
	out := filepath.Join(dir, "bake")
	for _, args := range [][]string{
		{in},
		{"-out-dir", out},
		{in, "-out-dir", out, "-outputs", "fbx"},
		{in, "-out-dir", out, "-outputs", ""},
		{in, "-out-dir", out, "-trails", "sheet.jpg"},
		{in, "-out-dir", out, "-sphere", "1,2,3"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"particlebake"}, args...), strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Errorf("particlebake %v: exit %d, want %d\n%s", args, code, ExitUsage, stderr.String())
		}
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"particlebake", in, "-out-dir", out, "-bounce", "2"}, strings.NewReader(""), &stdout, &stderr); code != ExitFailed {
		t.Errorf("-bounce 2: exit %d, want %d", code, ExitFailed)
	}
}
