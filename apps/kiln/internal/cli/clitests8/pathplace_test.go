package clitests8

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestCLIPathPlaceEndToEndAndManifest(t *testing.T) {
	dir := t.TempDir()
	outScene := filepath.Join(dir, "street_lamps.scene.yaml")
	outManifest := filepath.Join(dir, "instances.json")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"pathplace", "streetlamp.glb",
		"-points", "0,0,0;12,0,0",
		"-spacing", "4",
		"-side", "both",
		"-side-offset", "2.5",
		"-face-inward",
		"-manifest", outManifest,
		"-o", outScene,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln pathplace exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var resp struct {
		Version        int                             `json:"version"`
		Command        string                          `json:"command"`
		OK             bool                            `json:"ok"`
		Asset          string                          `json:"asset"`
		Output         string                          `json:"output"`
		Manifest       string                          `json:"manifest"`
		ArcLength      float64                         `json:"arcLength"`
		Side           string                          `json:"side"`
		SideOffset     float64                         `json:"sideOffset"`
		TotalInstances int                             `json:"totalInstances"`
		Instances      []scenespline.PathPlaceInstance `json:"instances"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal stdout JSON: %v\n%s", err, stdout.String())
	}
	if !resp.OK || resp.Command != "pathplace" {
		t.Fatalf("unexpected JSON response: %+v", resp)
	}
	if resp.TotalInstances != 8 {
		t.Fatalf("expected 8 paired instances (4 stations x 2 sides), got %d", resp.TotalInstances)
	}

	// Verify output .scene.yaml parses and validates.
	rawScene, err := os.ReadFile(outScene)
	if err != nil {
		t.Fatalf("read output scene: %v", err)
	}
	doc, err := sceneformat.ParseWith(rawScene, sceneformat.ParseOptions{File: outScene})
	if err != nil {
		t.Fatalf("parse output scene: %v", err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("validate output scene: %v", err)
	}
	if len(doc.Layers) == 0 || len(doc.Layers[0].Objects) != 8 {
		t.Fatalf("expected 8 scene objects, got %+v", doc.Layers)
	}

	// Verify manifest JSON fields.
	rawManifest, err := os.ReadFile(outManifest)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var mf scenespline.PathPlaceManifest
	if err := json.Unmarshal(rawManifest, &mf); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	if mf.TotalInstances != 8 || len(mf.Instances) != 8 {
		t.Fatalf("manifest instance count mismatch: %+v", mf)
	}
	for i := 0; i < len(mf.Instances); i += 2 {
		l := mf.Instances[i]
		r := mf.Instances[i+1]
		if l.Index != i || r.Index != i+1 {
			t.Errorf("unexpected indices %d, %d", l.Index, r.Index)
		}
		if l.Side != "left" || r.Side != "right" {
			t.Errorf("expected left/right pair at %d, got %q/%q", i, l.Side, r.Side)
		}
		if math.Abs(l.RotationDeg[1]-0) > 1e-2 || math.Abs(math.Abs(r.RotationDeg[1])-180) > 1e-2 {
			t.Errorf("pair %d inward yaws = (%v, %v), want (0, +/-180)", i/2, l.RotationDeg[1], r.RotationDeg[1])
		}
		if math.Abs(l.Tangent[0]-1) > 1e-3 {
			t.Errorf("expected +X tangent, got %v", l.Tangent)
		}
	}
}

func TestCLIPathPlaceSceneInPreservesExistingObjects(t *testing.T) {
	dir := t.TempDir()
	inScene := filepath.Join(dir, "base.scene.yaml")
	outScene := filepath.Join(dir, "merged.scene.yaml")

	fov := float32(60)
	base := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Base Level",
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "hero_cam",
						X:    0,
						Y:    4,
						PosZ: 10,
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Current: true,
						},
					},
					{
						ID:    "road_mesh",
						Model: "road.glb",
					},
				},
			},
		},
	}
	baseYAML, err := sceneformat.Encode(base)
	if err != nil {
		t.Fatalf("encode base scene: %v", err)
	}
	if err := os.WriteFile(inScene, baseYAML, 0o644); err != nil {
		t.Fatalf("write base scene: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"pathplace", "tree.glb",
		"-points", "0,0,0;5,0,2;10,0,0",
		"-count", "5",
		"-side", "alternate",
		"-side-offset", "3",
		"-yaw-jitter", "25",
		"-scale-range", "0.9,1.2",
		"-pos-jitter", "0.2",
		"-seed", "7",
		"-scene-in", inScene,
		"-o", outScene,
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln pathplace -scene-in exited %d: stderr=%s", code, stderr.String())
	}

	raw, err := os.ReadFile(outScene)
	if err != nil {
		t.Fatalf("read merged scene: %v", err)
	}
	merged, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: outScene})
	if err != nil {
		t.Fatalf("parse merged scene: %v", err)
	}
	if err := sceneformat.Validate(merged); err != nil {
		t.Fatalf("validate merged scene: %v", err)
	}
	objs := merged.Layers[0].Objects
	if len(objs) != 7 {
		t.Fatalf("expected 7 objects (2 base + 5 trees), got %d", len(objs))
	}
	if objs[0].ID != "hero_cam" || objs[0].Camera == nil {
		t.Errorf("camera object not preserved: %+v", objs[0])
	}
	if objs[1].ID != "road_mesh" || objs[1].Model != "road.glb" {
		t.Errorf("existing model not preserved: %+v", objs[1])
	}

	// Determinism check: running again produces identical bytes.
	outScene2 := filepath.Join(dir, "merged2.scene.yaml")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"pathplace", "tree.glb",
		"-points", "0,0,0;5,0,2;10,0,0",
		"-count", "5",
		"-side", "alternate",
		"-side-offset", "3",
		"-yaw-jitter", "25",
		"-scale-range", "0.9,1.2",
		"-pos-jitter", "0.2",
		"-seed", "7",
		"-scene-in", inScene,
		"-o", outScene2,
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("second run failed: %s", stderr.String())
	}
	raw2, err := os.ReadFile(outScene2)
	if err != nil {
		t.Fatalf("read merged2: %v", err)
	}
	if !bytes.Equal(raw, raw2) {
		t.Fatalf("second deterministic run produced different YAML")
	}
}

func TestCLIPathPlaceUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.scene.yaml")

	cases := []struct {
		name string
		args []string
	}{
		{"missing asset", []string{"pathplace", "-points", "0,0,0;5,0,0", "-o", out}},
		{"missing points", []string{"pathplace", "a.glb", "-o", out}},
		{"missing out", []string{"pathplace", "a.glb", "-points", "0,0,0;5,0,0"}},
		{"spacing and count", []string{"pathplace", "a.glb", "-points", "0,0,0;5,0,0", "-spacing", "2", "-count", "3", "-o", out}},
		{"bad side", []string{"pathplace", "a.glb", "-points", "0,0,0;5,0,0", "-side", "top", "-o", out}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr); code != clicore.ExitUsage {
				t.Fatalf("expected ExitUsage (%d) for %s, got %d (stderr=%s)", clicore.ExitUsage, tc.name, code, stderr.String())
			}
		})
	}
}
