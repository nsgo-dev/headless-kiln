package cmdm

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestMechCLIAllTypesAndSceneJSON(t *testing.T) {
	dir := t.TempDir()
	palettes := scenewaterbody.MechPalettes()
	weapons := scenewaterbody.MechWeaponsList()

	for i, mType := range scenewaterbody.MechTypes() {
		pal := palettes[i%len(palettes)]
		weap := weapons[i%len(weapons)]
		outPath := filepath.Join(dir, mType+".glb")
		scenePath := filepath.Join(dir, mType+".scene.yaml")

		var out, errBuf bytes.Buffer
		code := Run([]string{
			"mech",
			"-type", mType,
			"-palette", pal,
			"-weapons", weap,
			"-seed", "7",
			"-scene", scenePath,
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("mech %s/%s/%s exited %d: stderr=%s stdout=%s", mType, pal, weap, code, errBuf.String(), out.String())
		}

		var doc mechResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json for %s: %v\n%s", mType, err, out.String())
		}
		if !doc.OK || doc.Command != "mech" || doc.Type != mType || doc.Palette != pal || doc.Weapons != weap {
			t.Fatalf("unexpected envelope for %s: %+v", mType, doc)
		}
		if doc.Triangles <= 0 || doc.Vertices <= 0 || !doc.HasUVs || !doc.HasTangents {
			t.Fatalf("expected valid geometry for %s: %+v", mType, doc)
		}
		if doc.SceneFile != scenePath {
			t.Fatalf("expected sceneFile=%q, got %q", scenePath, doc.SceneFile)
		}
		if len(doc.Nodes) < 8 {
			t.Fatalf("expected at least 8 articulated nodes for %s, got %d", mType, len(doc.Nodes))
		}

		rawGLB, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s: %v", outPath, err)
		}
		if len(rawGLB) != doc.Bytes {
			t.Fatalf("bytes mismatch for %s: disk=%d json=%d", mType, len(rawGLB), doc.Bytes)
		}
		parsed, err := gltf.Load(rawGLB, nil)
		if err != nil {
			t.Fatalf("gltf.Load %s: %v", mType, err)
		}
		names := make([]string, len(parsed.Nodes))
		for ni, n := range parsed.Nodes {
			names[ni] = n.Name
		}
		for _, want := range []string{"mech_root", "mech_pelvis", "mech_torso", "mech_head", "mech_arm_l", "mech_arm_r"} {
			if !slices.Contains(names, want) {
				t.Errorf("%s GLB missing node %q in %v", mType, want, names)
			}
		}

		rawScene, err := os.ReadFile(scenePath)
		if err != nil {
			t.Fatalf("read %s: %v", scenePath, err)
		}
		sceneDoc, err := sceneformat.ParseWith(rawScene, sceneformat.ParseOptions{File: scenePath})
		if err != nil {
			t.Fatalf("sceneformat.ParseWith %s: %v", mType, err)
		}
		if err := sceneformat.Validate(sceneDoc); err != nil {
			t.Fatalf("sceneformat.Validate %s: %v", mType, err)
		}
	}
}

func TestMechCLIDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "mech_a.glb")
	outB := filepath.Join(dir, "mech_b.glb")

	run := func(outPath string) {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"mech",
			"-type", "assault",
			"-height", "8.0",
			"-palette", "arctic",
			"-weapons", "heavy",
			"-seed", "19",
			"-o", outPath,
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("mech exited %d: stderr=%s", code, errBuf.String())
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
		t.Fatalf("mech CLI outputs are not byte-identical")
	}
}

func TestMechCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"mech"},
		{"mech", "-o", filepath.Join(dir, "bad.obj")},
		{"mech", "extra.yaml", "-o", filepath.Join(dir, "m.glb")},
		{"mech", "-type", "unknown", "-o", filepath.Join(dir, "m.glb")},
		{"mech", "-palette", "unknown", "-o", filepath.Join(dir, "m.glb")},
		{"mech", "-weapons", "unknown", "-o", filepath.Join(dir, "m.glb")},
		{"mech", "-height", "-2", "-o", filepath.Join(dir, "m.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
