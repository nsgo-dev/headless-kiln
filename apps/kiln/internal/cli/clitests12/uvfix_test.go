package clitests12

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestUVFixCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outFlip := filepath.Join(dir, "cube_flipv.glb")
	outScaled := filepath.Join(dir, "cube_scaled.glb")
	outNorm := filepath.Join(dir, "cube_norm.glb")
	outSwap := filepath.Join(dir, "cube_swap.glb")

	clitest2.WriteMergeTestCubeGLB(t, inPath, "cube", math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1})

	// 1. -flip-v -copy-to-uv2 -json
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"uvfix", inPath, "-flip-v", "-copy-to-uv2", "-o", outFlip, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("uvfix -flip-v -json exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clitexpack.UvfixResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw=%s", err, stdout.String())
	}
	if !doc.OK {
		t.Fatalf("expected ok=true, got %+v", doc)
	}
	if doc.Channel != 0 || doc.VerticesUpdated == 0 || doc.Bytes == 0 {
		t.Fatalf("unexpected report: %+v", doc)
	}
	raw, err := os.ReadFile(outFlip)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	gd, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	prim := gd.Meshes[0].Primitives[0]
	if len(prim.TexCoords0) == 0 || len(prim.TexCoords1) != len(prim.TexCoords0) {
		t.Fatalf("expected matching UV0 and UV1 after -copy-to-uv2, got %d and %d", len(prim.TexCoords0), len(prim.TexCoords1))
	}

	// 2. Push UVs out of [0,1] with -scale 3 -offset -1,0.5, then normalize back.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"uvfix", inPath, "-scale", "3", "-offset", "-1,0.5", "-o", outScaled, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("uvfix -scale exited %d: stderr=%s", code, stderr.String())
	}
	var scaledDoc clitexpack.UvfixResult
	if err := json.Unmarshal(stdout.Bytes(), &scaledDoc); err != nil {
		t.Fatalf("unmarshal scaled JSON: %v", err)
	}
	if scaledDoc.OutOfUnitAfter == 0 {
		t.Fatalf("expected OutOfUnitAfter > 0 after scale+offset, got 0")
	}

	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"uvfix", outScaled, "-normalize", "-margin", "0.05", "-o", outNorm, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("uvfix -normalize exited %d: stderr=%s", code, stderr.String())
	}
	var normDoc clitexpack.UvfixResult
	if err := json.Unmarshal(stdout.Bytes(), &normDoc); err != nil {
		t.Fatalf("unmarshal norm JSON: %v", err)
	}
	if normDoc.OutOfUnitBefore == 0 || normDoc.OutOfUnitAfter != 0 {
		t.Fatalf("normalize outOfUnit = %d -> %d, want >0 -> 0", normDoc.OutOfUnitBefore, normDoc.OutOfUnitAfter)
	}
	if math.Abs(normDoc.BoundsAfterMin[0]-0.05) > 1e-4 || math.Abs(normDoc.BoundsAfterMax[0]-0.95) > 1e-4 {
		t.Fatalf("normalize boundsAfter U = [%v, %v], want [0.05, 0.95]", normDoc.BoundsAfterMin[0], normDoc.BoundsAfterMax[0])
	}

	// 2b. -material and -keep-aspect (from the former kiln uvxform and kiln meshuvtransform) pick the cube's one material and stretch each axis to the unit square.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"uvfix", outScaled, "-normalize", "-keep-aspect=false", "-material", "0", "-o", outNorm, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("uvfix -material 0 -keep-aspect=false exited %d: stderr=%s", code, stderr.String())
	}
	var stretchDoc clitexpack.UvfixResult
	if err := json.Unmarshal(stdout.Bytes(), &stretchDoc); err != nil {
		t.Fatalf("unmarshal stretch JSON: %v", err)
	}
	if stretchDoc.VerticesUpdated == 0 || stretchDoc.BoundsAfterMin != [2]float64{0, 0} || stretchDoc.BoundsAfterMax != [2]float64{1, 1} {
		t.Fatalf("stretched bounds = %v..%v over %d vertices, want the unit square", stretchDoc.BoundsAfterMin, stretchDoc.BoundsAfterMax, stretchDoc.VerticesUpdated)
	}
	stdout.Reset()
	stderr.Reset()
	if code = cliassetgraph.Run([]string{"uvfix", inPath, "-flip-v", "-material", "5", "-o", outNorm}, nil, &stdout, &stderr); code == clicore.ExitOK {
		t.Fatal("uvfix -material 5 succeeded on a cube with one material")
	}

	// 3. Non-JSON text output with -swap-channels.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"uvfix", outFlip, "-swap-channels", "-o", outSwap}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("uvfix -swap-channels exited %d: stderr=%s", code, stderr.String())
	}
	if stdout.Len() == 0 {
		t.Fatalf("expected non-empty stdout summary")
	}

	// 4. Invalid flag errors.
	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"uvfix", inPath}},
		{"bad ext", []string{"uvfix", inPath, "-o", filepath.Join(dir, "out.obj")}},
		{"no input", []string{"uvfix", "-o", outFlip}},
		{"bad channel", []string{"uvfix", inPath, "-channel", "2", "-o", outFlip}},
		{"bad scale", []string{"uvfix", inPath, "-scale", "0", "-o", outFlip}},
		{"bad scale format", []string{"uvfix", inPath, "-scale", "1,2,3", "-o", outFlip}},
		{"bad offset", []string{"uvfix", inPath, "-offset", "abc", "-o", outFlip}},
		{"bad pivot", []string{"uvfix", inPath, "-pivot", "0.5", "-o", outFlip}},
		{"negative margin", []string{"uvfix", inPath, "-margin", "-0.1", "-o", outFlip}},
		{"margin half", []string{"uvfix", inPath, "-margin", "0.5", "-o", outFlip}},
		{"bad material", []string{"uvfix", inPath, "-material", "-2", "-o", outFlip}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var outBuf, errBuf bytes.Buffer
			got := cliassetgraph.Run(tc.args, nil, &outBuf, &errBuf)
			if got != clicore.ExitUsage {
				t.Fatalf("args %v exited %d, want ExitUsage (%d); stderr=%s", tc.args, got, clicore.ExitUsage, errBuf.String())
			}
		})
	}
}
