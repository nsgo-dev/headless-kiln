package cmdt

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestTrainCLIAllTypesAndThemesJSON(t *testing.T) {
	dir := t.TempDir()
	types := scenewaterbody.TrainTypes()
	themes := scenewaterbody.TrainThemes()
	cargos := scenewaterbody.TrainCargoModes()

	for i, tType := range types {
		theme := themes[i%len(themes)]
		cargo := cargos[i%len(cargos)]
		outPath := filepath.Join(dir, tType+"_"+theme+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"train",
			"-type", tType,
			"-theme", theme,
			"-cargo", cargo,
			"-scale", "1.0",
			"-seed", "7",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("train %s/%s exited %d: stderr=%s stdout=%s", tType, theme, code, errBuf.String(), out.String())
		}
		var doc trainResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json for %s: %v\n%s", tType, err, out.String())
		}
		if !doc.OK || doc.Command != "train" || doc.Type != tType || doc.Theme != theme || doc.Cargo != cargo {
			t.Fatalf("unexpected envelope for %s: %+v", tType, doc)
		}
		wantGauge := scenewaterbody.DefaultTrainGaugeForType(tType)
		if math.Abs(doc.Gauge-wantGauge) > 1e-4 {
			t.Errorf("%s gauge = %.4f, want %.4f", tType, doc.Gauge, wantGauge)
		}
		if doc.Triangles <= 0 || doc.Vertices <= 0 || !doc.HasTangents {
			t.Fatalf("expected valid geometry for %s: %+v", tType, doc)
		}
		if math.Abs(doc.Bounds.Min[1]) > 1e-3 {
			t.Errorf("%s MinY = %.6f, want 0", tType, doc.Bounds.Min[1])
		}
		if len(doc.Sockets) != 2 {
			t.Fatalf("expected 2 coupler sockets for %s, got %d", tType, len(doc.Sockets))
		}

		// Verify exported GLB parses and contains the articulated hierarchy and coupler sockets.
		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s: %v", outPath, err)
		}
		if len(raw) != doc.Bytes {
			t.Fatalf("bytes mismatch for %s: disk=%d json=%d", tType, len(raw), doc.Bytes)
		}
		parsed, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatalf("gltf.Load %s: %v", tType, err)
		}
		names := make([]string, len(parsed.Nodes))
		for ni, n := range parsed.Nodes {
			names[ni] = n.Name
		}
		for _, want := range []string{"train_body", "bogie_front", "bogie_rear", "wheel_axle_0", "wheel_axle_1", "socket_coupler_front", "socket_coupler_rear"} {
			if !slices.Contains(names, want) {
				t.Errorf("%s GLB missing node %q in %v", tType, want, names)
			}
		}
	}
}

func TestTrainCLIDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "train_a.glb")
	outB := filepath.Join(dir, "train_b.glb")

	run := func(outPath string) {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"train",
			"-type", "minecart",
			"-theme", "rusty",
			"-cargo", "gems",
			"-gauge", "0.6",
			"-scale", "1.0",
			"-seed", "99",
			"-o", outPath,
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("train exited %d: stderr=%s", code, errBuf.String())
		}
	}
	run(outA)
	run(outB)

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("train CLI outputs are not byte-identical")
	}
}

func TestTrainCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"train"},
		{"train", "-o", filepath.Join(dir, "bad.obj")},
		{"train", "extra.yaml", "-o", filepath.Join(dir, "t.glb")},
		{"train", "-type", "unknown", "-o", filepath.Join(dir, "t.glb")},
		{"train", "-theme", "unknown", "-o", filepath.Join(dir, "t.glb")},
		{"train", "-cargo", "unknown", "-o", filepath.Join(dir, "t.glb")},
		{"train", "-gauge", "-1", "-o", filepath.Join(dir, "t.glb")},
		{"train", "-scale", "-1", "-o", filepath.Join(dir, "t.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
