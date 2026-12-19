package cmdt

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

func TestTrapCLIDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "flame_a.glb")
	outB := filepath.Join(dir, "flame_b.glb")

	run := func(outPath string) trapResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"trap",
			"-type", "flame-grate",
			"-theme", "industrial",
			"-armed", "0.8",
			"-scale", "1.2",
			"-seed", "9",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("trap exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc trapResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "trap" || resA.Type != "flame-grate" || resA.Theme != "industrial" {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil || len(resA.Materials) == 0 {
		t.Fatalf("expected valid geometry and bounds: %+v", resA)
	}
	if !slices.Contains(resA.Sockets, "socket_vfx_flame") {
		t.Fatalf("expected socket_vfx_flame in sockets: %+v", resA.Sockets)
	}
	if len(resA.Nodes) < 3 {
		t.Fatalf("expected at least 3 nodes (base, hazard, socket), got %+v", resA.Nodes)
	}
	if resA.Vertices != resB.Vertices || resA.Triangles != resB.Triangles || *resA.Bounds != *resB.Bounds {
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
		t.Fatalf("GLB outputs are not byte-identical")
	}
}

func TestTrapCLIAllTypesAndThemes(t *testing.T) {
	dir := t.TempDir()
	themes := sceneprop.TrapThemes()

	for i, tt := range sceneprop.TrapTypes() {
		theme := themes[i%len(themes)]
		outPath := filepath.Join(dir, tt+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"trap",
			"-type", tt,
			"-theme", theme,
			"-seed", "5",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("trap %s exited %d: stderr=%s", tt, code, errBuf.String())
		}
		var doc trapResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s): %v", tt, err)
		}
		if !doc.OK || doc.Type != tt || doc.Theme != theme || doc.Triangles <= 0 || !doc.HasTangents {
			t.Errorf("unexpected result for %s: %+v", tt, doc)
		}
		if doc.Mechanism.Node == "" || doc.Mechanism.Motion == "" {
			t.Errorf("missing mechanism info for %s: %+v", tt, doc.Mechanism)
		}
		info, err := os.Stat(outPath)
		if err != nil || info.Size() == 0 || int(info.Size()) != doc.Bytes {
			t.Errorf("GLB %s stat=%v err=%v jsonBytes=%d", outPath, info, err, doc.Bytes)
		}
	}
}

func TestTrapCLIArmedStates(t *testing.T) {
	dir := t.TempDir()
	runArmed := func(name, armed string) (trapResult, []byte) {
		outPath := filepath.Join(dir, name+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"trap",
			"-type", "pendulum-axe",
			"-theme", "temple",
			"-armed", armed,
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("trap armed=%s exited %d: %s", armed, code, errBuf.String())
		}
		var doc trapResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v", err)
		}
		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s: %v", outPath, err)
		}
		return doc, raw
	}

	res0, glb0 := runArmed("axe0", "0")
	res1, glb1 := runArmed("axe1", "1")
	if math.Abs(res0.Mechanism.Current-(-45.0)) > 1e-6 || math.Abs(res1.Mechanism.Current-45.0) > 1e-6 {
		t.Errorf("pendulum-axe current = (%v, %v), want (-45, 45)", res0.Mechanism.Current, res1.Mechanism.Current)
	}
	if bytes.Equal(glb0, glb1) {
		t.Errorf("expected armed=0 and armed=1 GLBs to differ")
	}
}

func TestTrapCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "trap.glb")

	cases := [][]string{
		{"trap", "-json"},
		{"trap", "-o", filepath.Join(dir, "trap.obj"), "-json"},
		{"trap", "-type", "bogus", "-o", outPath, "-json"},
		{"trap", "-theme", "bogus", "-o", outPath, "-json"},
		{"trap", "-armed", "2.0", "-o", outPath, "-json"},
		{"trap", "-scale", "0", "-o", outPath, "-json"},
		{"trap", "extra-arg", "-o", outPath, "-json"},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v exited %d, want ExitUsage (%d)", args, code, ExitUsage)
		}
		var doc clikit.Result
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Errorf("args %v invalid JSON error envelope: %v\n%s", args, err, out.String())
			continue
		}
		if doc.OK || doc.Command != "trap" || doc.Error == "" {
			t.Errorf("args %v unexpected error envelope: %+v", args, doc)
		}
	}
}
