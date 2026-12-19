package cmdc

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"os"
	"path/filepath"
	"testing"
)

func TestCloudCLIAllTypesAndDeterminismJSON(t *testing.T) {
	dir := t.TempDir()

	for _, kind := range sceneperf.CloudTypes() {
		t.Run(kind, func(t *testing.T) {
			outA := filepath.Join(dir, kind+"_a.glb")
			outB := filepath.Join(dir, kind+"_b.glb")

			run := func(outPath string) cloudResult {
				var out, errBuf bytes.Buffer
				code := Run([]string{
					"cloud",
					"-type", kind,
					"-mood", "sunset",
					"-normal-blend", "0.8",
					"-detail", "2",
					"-seed", "23",
					"-o", outPath,
					"-json",
				}, bytes.NewReader(nil), &out, &errBuf)
				if code != ExitOK {
					t.Fatalf("cloud %s exited %d: stderr=%s stdout=%s", kind, code, errBuf.String(), out.String())
				}
				var doc cloudResult
				if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
					t.Fatalf("decode json: %v\n%s", err, out.String())
				}
				return doc
			}

			resA := run(outA)
			resB := run(outB)
			if !resA.OK || resA.Command != "cloud" || resA.Type != kind || resA.Mood != "sunset" || resA.Seed != 23 {
				t.Fatalf("unexpected envelope: %+v", resA)
			}
			if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasUVs || !resA.HasNormals || !resA.HasTangents || resA.MaskAttribute != sceneperf.CloudMaskAttribute || resA.HasVertexColors != (kind == sceneperf.CloudTypeCirrus) {
				t.Fatalf("expected valid geometry and attributes: %+v", resA)
			}
			if resA.Vertices != resB.Vertices || resA.Triangles != resB.Triangles || resA.Bounds != resB.Bounds {
				t.Fatalf("non-deterministic stats: %+v vs %+v", resA, resB)
			}

			bytesA, err := os.ReadFile(outA)
			if err != nil {
				t.Fatalf("read outA: %v", err)
			}
			bytesB, err := os.ReadFile(outB)
			if err != nil {
				t.Fatalf("read outB: %v", err)
			}
			if !bytes.Equal(bytesA, bytesB) {
				t.Fatalf("%s GLB outputs are not byte-identical", kind)
			}
			if !bytes.Contains(bytesA, []byte(`"`+sceneperf.CloudMaskAttribute+`"`)) || bytes.Contains(bytesA, []byte(`"COLOR_0"`)) != resA.HasVertexColors {
				t.Fatalf("%s GLB must carry %s, and COLOR_0 only on alpha-blended parts", kind, sceneperf.CloudMaskAttribute)
			}
		})
	}
}

func TestCloudCLIMoodsAndStormGlow(t *testing.T) {
	dir := t.TempDir()

	for _, mood := range sceneperf.CloudMoods() {
		outPath := filepath.Join(dir, "mood_"+mood+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"cloud",
			"-type", "stylized-puff",
			"-mood", mood,
			"-width", "9.5",
			"-height", "5.2",
			"-puff-count", "8",
			"-seed", "7",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("cloud mood=%s exited %d: stderr=%s", mood, code, errBuf.String())
		}
		var doc cloudResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v", err)
		}
		if !doc.OK || doc.Mood != mood || doc.PuffCount != 8 {
			t.Fatalf("unexpected mood result: %+v", doc)
		}
	}

	// Verify storm-anvil with -storm-glow emits 2 meshes and storm_glow material.
	glowOut := filepath.Join(dir, "storm_glow.glb")
	var out, errBuf bytes.Buffer
	code := Run([]string{
		"cloud",
		"-type", "storm-anvil",
		"-storm-glow",
		"-seed", "11",
		"-o", glowOut,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("storm-anvil -storm-glow exited %d: stderr=%s", code, errBuf.String())
	}
	var doc cloudResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if !doc.OK || !doc.StormGlow || doc.Mood != sceneperf.CloudMoodStorm || len(doc.Materials) != 2 || doc.Materials[1] != "storm_glow" {
		t.Fatalf("unexpected storm-glow result: %+v", doc)
	}
}

func TestCloudCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"cloud"},
		{"cloud", "-o", filepath.Join(dir, "bad.obj")},
		{"cloud", "extra.yaml", "-o", filepath.Join(dir, "c.glb")},
		{"cloud", "-type", "unknown", "-o", filepath.Join(dir, "c.glb")},
		{"cloud", "-mood", "tropical", "-o", filepath.Join(dir, "c.glb")},
		{"cloud", "-width", "-2", "-o", filepath.Join(dir, "c.glb")},
		{"cloud", "-height", "-1", "-o", filepath.Join(dir, "c.glb")},
		{"cloud", "-puff-count", "999", "-o", filepath.Join(dir, "c.glb")},
		{"cloud", "-detail", "9", "-o", filepath.Join(dir, "c.glb")},
		{"cloud", "-normal-blend", "1.5", "-o", filepath.Join(dir, "c.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		if code := Run(args, bytes.NewReader(nil), &out, &errBuf); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, errBuf.String())
		}
	}
}
