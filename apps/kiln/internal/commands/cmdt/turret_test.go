package cmdt

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestTurretCLIAllTypesAndThemesJSON(t *testing.T) {
	dir := t.TempDir()
	for i, tType := range scenewaterbody.TurretTypes() {
		theme := scenewaterbody.TurretThemes()[i%len(scenewaterbody.TurretThemes())]
		outPath := filepath.Join(dir, tType+"_"+theme+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"turret",
			"-type", tType,
			"-theme", theme,
			"-yaw", "35",
			"-pitch", "15",
			"-scale", "1.1",
			"-seed", "7",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("turret %s/%s exited %d: stderr=%s stdout=%s", tType, theme, code, errBuf.String(), out.String())
		}
		var doc turretResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json for %s: %v\n%s", tType, err, out.String())
		}
		if !doc.OK || doc.Command != "turret" || doc.Type != tType || doc.Theme != theme {
			t.Fatalf("unexpected envelope for %s: %+v", tType, doc)
		}
		if doc.Triangles <= 0 || doc.Vertices <= 0 || !doc.HasTangents {
			t.Fatalf("expected valid geometry for %s: %+v", tType, doc)
		}
		if len(doc.Nodes) < 4 || len(doc.Sockets) == 0 {
			t.Fatalf("expected articulated nodes and sockets for %s: nodes=%d sockets=%d", tType, len(doc.Nodes), len(doc.Sockets))
		}
		if doc.YawPivot[1] <= 0 || doc.PitchPivot[1] <= doc.YawPivot[1] {
			t.Fatalf("expected valid yaw/pitch pivots for %s: yaw=%v pitch=%v", tType, doc.YawPivot, doc.PitchPivot)
		}

		// Verify exported GLB parses and contains the articulated hierarchy.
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
		for _, want := range []string{"turret_base", "turret_yaw", "turret_pitch"} {
			if !slices.Contains(names, want) {
				t.Errorf("%s GLB missing node %q in %v", tType, want, names)
			}
		}
	}
}

func TestTurretCLIDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "turret_a.glb")
	outB := filepath.Join(dir, "turret_b.glb")

	run := func(outPath string) {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"turret",
			"-type", "gun-turret",
			"-theme", "scifi",
			"-yaw", "-30",
			"-pitch", "20",
			"-scale", "1.0",
			"-seed", "99",
			"-o", outPath,
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("turret exited %d: stderr=%s", code, errBuf.String())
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
		t.Fatalf("turret CLI outputs are not byte-identical")
	}
}

func TestTurretCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"turret"},
		{"turret", "-o", filepath.Join(dir, "bad.obj")},
		{"turret", "extra.yaml", "-o", filepath.Join(dir, "t.glb")},
		{"turret", "-type", "unknown", "-o", filepath.Join(dir, "t.glb")},
		{"turret", "-theme", "unknown", "-o", filepath.Join(dir, "t.glb")},
		{"turret", "-scale", "-1", "-o", filepath.Join(dir, "t.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
