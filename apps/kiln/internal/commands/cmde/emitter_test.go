package cmde

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

func TestEmitterCLIAllPresetsJSONAndPreviewDeterminism(t *testing.T) {
	dir := t.TempDir()

	for _, preset := range scenevfx.EmitterPresets() {
		t.Run(preset, func(t *testing.T) {
			jsonA := filepath.Join(dir, preset+"_a.json")
			jsonB := filepath.Join(dir, preset+"_b.json")
			glbA := filepath.Join(dir, preset+"_a.glb")
			glbB := filepath.Join(dir, preset+"_b.glb")

			runOnce := func(outJSON, outGLB string) emitterCLIResult {
				var out, errBuf bytes.Buffer
				args := []string{
					"emitter",
					"-preset", preset,
					"-seed", "42",
					"-scale", "1.2",
					"-o", outJSON,
					"-mesh", outGLB,
					"-json",
				}
				code := Run(args, bytes.NewReader(nil), &out, &errBuf)
				if code != ExitOK {
					t.Fatalf("emitter %s exited %d: stderr=%s stdout=%s", preset, code, errBuf.String(), out.String())
				}
				var doc emitterCLIResult
				if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
					t.Fatalf("decode cli json: %v\n%s", err, out.String())
				}
				return doc
			}

			resA := runOnce(jsonA, glbA)
			resB := runOnce(jsonB, glbB)

			if !resA.OK || resA.Command != "emitter" || resA.Preset != preset {
				t.Fatalf("unexpected CLI envelope: %+v", resA)
			}
			if resA.ActiveParticles <= 0 || resA.Preview == nil || resA.Preview.Triangles != resA.ActiveParticles*2 {
				t.Fatalf("unexpected preview stats: %+v", resA)
			}
			if resA.MeshBytes == 0 || resA.Bytes == 0 {
				t.Fatalf("expected non-zero outputs: json=%d glb=%d", resA.Bytes, resA.MeshBytes)
			}
			if *resA.Preview != *resB.Preview || resA.Bounds != resB.Bounds {
				t.Fatalf("non-deterministic CLI output: %+v vs %+v", resA, resB)
			}

			// Verify byte-identical JSON and GLB files.
			rawJSONA, err := os.ReadFile(jsonA)
			if err != nil {
				t.Fatalf("read jsonA: %v", err)
			}
			rawJSONB, err := os.ReadFile(jsonB)
			if err != nil {
				t.Fatalf("read jsonB: %v", err)
			}
			if !bytes.Equal(rawJSONA, rawJSONB) {
				t.Fatalf("emitter JSON for %s is not byte-identical", preset)
			}

			rawGLBA, err := os.ReadFile(glbA)
			if err != nil {
				t.Fatalf("read glbA: %v", err)
			}
			rawGLBB, err := os.ReadFile(glbB)
			if err != nil {
				t.Fatalf("read glbB: %v", err)
			}
			if !bytes.Equal(rawGLBA, rawGLBB) {
				t.Fatalf("preview GLB for %s is not byte-identical", preset)
			}

			// Verify engine-neutral emitter JSON spec completeness.
			var def scenevfx.EmitterDefinition
			if err := json.Unmarshal(rawJSONA, &def); err != nil {
				t.Fatalf("unmarshal emitter definition: %v", err)
			}
			if def.Version != scenevfx.EmitterSpecVersion || def.Preset != preset || def.Shape.Type == "" {
				t.Fatalf("incomplete emitter definition: %+v", def)
			}
			if len(def.ColorOverLife) < 2 || len(def.SizeOverLife) < 2 {
				t.Fatalf("expected color and size curves in emitter json: %+v", def)
			}
			if def.BlendMode != scenevfx.EmitterBlendAdditive && def.BlendMode != scenevfx.EmitterBlendAlpha {
				t.Fatalf("invalid blendMode %q", def.BlendMode)
			}
		})
	}
}

func TestEmitterCLIJSONOnlyAndOverrides(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "custom.json")

	var stdout, stderr bytes.Buffer
	args := []string{
		"emitter",
		"-preset", "fire",
		"-shape", "ring",
		"-time", "0.9",
		"-count", "50",
		"-rate", "45",
		"-lifetime", "1.4",
		"-speed", "2.5",
		"-gravity", "1.8",
		"-spread", "20",
		"-scale", "1.0",
		"-seed", "11",
		"-o", out,
	}
	if code := Run(args, bytes.NewReader(nil), &stdout, &stderr); code != ExitOK {
		t.Fatalf("emitter failed (%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if stdout.Len() == 0 {
		t.Fatalf("expected human summary on stdout")
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read custom.json: %v", err)
	}
	var def scenevfx.EmitterDefinition
	if err := json.Unmarshal(raw, &def); err != nil {
		t.Fatalf("decode custom.json: %v", err)
	}
	if def.Shape.Type != "ring" || def.Emission.MaxParticles != 50 || def.Emission.Rate != 45 || def.SnapshotTime != 0.9 {
		t.Fatalf("overrides not applied: %+v", def)
	}
}

func TestEmitterCLIUsageAndFailureErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "em.json")

	cases := [][]string{
		{"emitter"},
		{"emitter", "-preset", "sparks"},
		{"emitter", "-o", filepath.Join(dir, "em.yaml")},
		{"emitter", "-o", out, "-mesh", filepath.Join(dir, "em.obj")},
		{"emitter", "-o", out, "-count", "0"},
		{"emitter", "-o", out, "-lifetime", "0"},
		{"emitter", "-o", out, "extra_arg"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, bytes.NewReader(nil), &stdout, &stderr); code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}

	// Unknown preset returns clean -json failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"emitter", "-preset", "laser-disco", "-o", out, "-json"}, bytes.NewReader(nil), &stdout, &stderr); code != ExitFailed {
		t.Fatalf("expected ExitFailed, got %d", code)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("expected valid json failure envelope: %v\n%s", err, stdout.String())
	}
	if env.OK || env.Command != "emitter" || env.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", env)
	}
}
