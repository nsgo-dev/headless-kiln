package cmdsp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestSpaceCLIAllTypesAndFactionsJSON(t *testing.T) {
	dir := t.TempDir()
	factions := scenewaterbody.SpaceFactions()
	for i, sType := range scenewaterbody.SpaceTypes() {
		faction := factions[i%len(factions)]
		outPath := filepath.Join(dir, sType+"_"+faction+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"space",
			"-type", sType,
			"-faction", faction,
			"-emissive", "1.2",
			"-scale", "1.1",
			"-seed", "9",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("space %s/%s exited %d: stderr=%s stdout=%s", sType, faction, code, errBuf.String(), out.String())
		}

		var doc spaceResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json for %s: %v\n%s", sType, err, out.String())
		}
		if !doc.OK || doc.Command != "space" || doc.Type != sType || doc.Faction != faction {
			t.Fatalf("unexpected envelope for %s: %+v", sType, doc)
		}
		if doc.Triangles <= 0 || doc.Vertices <= 0 || !doc.HasTangents || len(doc.Materials) == 0 {
			t.Fatalf("expected valid geometry & materials for %s: %+v", sType, doc)
		}
		if len(doc.Sockets) == 0 {
			t.Fatalf("expected sockets for %s", sType)
		}

		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s: %v", outPath, err)
		}
		if len(raw) != doc.Bytes {
			t.Fatalf("bytes mismatch for %s: disk=%d json=%d", sType, len(raw), doc.Bytes)
		}
		parsed, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatalf("gltf.Load %s: %v", sType, err)
		}
		nodeNames := make([]string, len(parsed.Nodes))
		for ni, n := range parsed.Nodes {
			nodeNames[ni] = n.Name
		}
		for _, sock := range doc.Sockets {
			if !slices.Contains(nodeNames, sock.Name) {
				t.Errorf("%s GLB missing socket node %q in %v", sType, sock.Name, nodeNames)
			}
		}
	}
}

func TestSpaceCLIDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "space_a.glb")
	outB := filepath.Join(dir, "space_b.glb")

	run := func(outPath string) {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"space",
			"-type", "station-ring",
			"-faction", "empire",
			"-emissive", "1.5",
			"-scale", "1.0",
			"-seed", "42",
			"-o", outPath,
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("space exited %d: stderr=%s", code, errBuf.String())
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
		t.Fatalf("space CLI outputs are not byte-identical")
	}
}

func TestSpaceCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"space"},
		{"space", "-o", filepath.Join(dir, "bad.obj")},
		{"space", "extra.yaml", "-o", filepath.Join(dir, "s.glb")},
		{"space", "-type", "unknown", "-o", filepath.Join(dir, "s.glb")},
		{"space", "-faction", "unknown", "-o", filepath.Join(dir, "s.glb")},
		{"space", "-emissive", "-1", "-o", filepath.Join(dir, "s.glb")},
		{"space", "-scale", "0", "-o", filepath.Join(dir, "s.glb")},
		{"space", "-scale", "-2", "-o", filepath.Join(dir, "s.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
