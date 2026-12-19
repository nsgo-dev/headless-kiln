package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestFractureCLIGLBExportAndMetadata(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	outPath := filepath.Join(dir, "crate-shattered.glb")

	// 2x2x2 cube centered at origin (volume = 8 m^3).
	box, err := cadcore.Box(2, 2, 2)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	writeCADPolyGLB(t, inPath, "crate", box)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"fracture", inPath,
		"-pieces", "8",
		"-seed", "42",
		"-density", "2400",
		"-inner-color", "#d96b38",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("fracture exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res fractureResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal fracture JSON: %v\n%s", err, stdout.String())
	}
	if !res.OK || !res.Watertight {
		t.Fatalf("expected ok & watertight fracture result: %+v", res)
	}
	if res.Pieces != 8 || len(res.Shards) != 8 {
		t.Fatalf("got %d pieces (%d shards), want 8", res.Pieces, len(res.Shards))
	}
	if math.Abs(res.TotalVolume-8.0) > 1e-3 {
		t.Errorf("TotalVolume = %v, want 8.0", res.TotalVolume)
	}
	if math.Abs(res.TotalMass-8.0*2400.0) > 1.0 {
		t.Errorf("TotalMass = %v, want %v", res.TotalMass, 8.0*2400.0)
	}
	if res.InnerColor != "#d96b38" {
		t.Errorf("InnerColor = %q, want #d96b38", res.InnerColor)
	}

	// Verify GLB contains named shard nodes with center-of-mass translations and fracture_inner material.
	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", outPath, err)
	}
	doc := parseGLBJSONChunk(t, glbBytes)

	nodeByName := make(map[string]glbNodeInspect)
	for _, n := range doc.Nodes {
		nodeByName[n.Name] = n
	}
	for _, sh := range res.Shards {
		if sh.Triangles <= 0 || sh.Volume <= 0 || sh.Mass <= 0 {
			t.Errorf("invalid shard metrics: %+v", sh)
		}
		if math.Abs(sh.Mass-sh.Volume*2400.0) > 1e-1 {
			t.Errorf("shard %s mass = %v, want %v", sh.Name, sh.Mass, sh.Volume*2400.0)
		}
		gn, ok := nodeByName[sh.Name]
		if !ok {
			t.Errorf("GLB missing node %q", sh.Name)
			continue
		}
		if len(gn.Translation) != 3 {
			t.Errorf("GLB node %q missing translation: %+v", sh.Name, gn)
			continue
		}
		for axis := range 3 {
			if math.Abs(gn.Translation[axis]-sh.CenterOfMass[axis]) > 1e-4 {
				t.Errorf("GLB node %q translation[%d] = %v, want COM %v",
					sh.Name, axis, gn.Translation[axis], sh.CenterOfMass[axis])
			}
		}
	}

	hasInnerMat := false
	for _, m := range doc.Materials {
		if m.Name == cadcore.FractureInnerMaterialName {
			hasInnerMat = true
		}
	}
	if !hasInnerMat {
		t.Errorf("GLB materials %+v missing %q", doc.Materials, cadcore.FractureInnerMaterialName)
	}
}

func TestFractureCLIImpactMarginExplodeAndOBJ(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "block.glb")
	box, err := cadcore.Box(2, 2, 2)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	writeCADPolyGLB(t, inPath, "block", box)

	outGLB := filepath.Join(dir, "impact.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"fracture", inPath,
		"-pieces", "10",
		"-seed", "7",
		"-impact", "0.8,0.8,0.8",
		"-impact-bias", "0.8",
		"-margin", "0.02",
		"-explode", "0.2",
		"-o", outGLB,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("fracture impact exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res fractureResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !res.OK || !res.Watertight {
		t.Fatalf("expected ok & watertight: %+v", res)
	}
	if res.TotalVolume >= res.InputVolume {
		t.Errorf("expected TotalVolume (%v) < InputVolume (%v) with -margin", res.TotalVolume, res.InputVolume)
	}
	if res.Impact == nil || math.Abs(res.Impact[0]-0.8) > 1e-6 {
		t.Errorf("expected Impact [0.8,0.8,0.8], got %v", res.Impact)
	}
	for _, sh := range res.Shards {
		dx := sh.Position[0] - sh.CenterOfMass[0]
		dy := sh.Position[1] - sh.CenterOfMass[1]
		dz := sh.Position[2] - sh.CenterOfMass[2]
		dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if math.Abs(dist-0.2) > 1e-4 {
			t.Errorf("shard %s explode offset = %v, want 0.2", sh.Name, dist)
		}
	}

	// OBJ export works too.
	outOBJ := filepath.Join(dir, "shattered.obj")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"fracture", inPath, "-pieces", "4", "-o", outOBJ}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("fracture obj exit=%d stderr=%s", code, stderr.String())
	}
	if _, err := os.Stat(outOBJ); err != nil {
		t.Errorf("expected obj output: %v", err)
	}
}

func TestFractureCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"fracture"},
		{"fracture", "a.glb", "b.glb"},
		{"fracture", "a.glb", "-pieces", "0"},
		{"fracture", "a.glb", "-impact-bias", "1.5"},
		{"fracture", "a.glb", "-margin", "-0.1"},
		{"fracture", "a.glb", "-explode", "-0.2"},
		{"fracture", "a.glb", "-density", "0"},
		{"fracture", "a.glb", "-inner-color", "nothex"},
		{"fracture", "a.glb", "-impact", "1,2"},
		{"fracture", "a.glb", "-o", "out.xyz"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

type glbNodeInspect struct {
	Name        string    `json:"name"`
	Translation []float64 `json:"translation"`
}

type glbMaterialInspect struct {
	Name string `json:"name"`
}

type glbDocInspect struct {
	Nodes     []glbNodeInspect     `json:"nodes"`
	Materials []glbMaterialInspect `json:"materials"`
}

func parseGLBJSONChunk(t *testing.T, data []byte) glbDocInspect {
	t.Helper()
	if len(data) < 20 {
		t.Fatalf("GLB too short: %d bytes", len(data))
	}
	if string(data[0:4]) != "glTF" {
		t.Fatalf("bad GLB magic: %q", string(data[0:4]))
	}
	chunkLen := binary.LittleEndian.Uint32(data[12:16])
	if int(20+chunkLen) > len(data) {
		t.Fatalf("GLB JSON chunk length %d exceeds file size %d", chunkLen, len(data))
	}
	var doc glbDocInspect
	if err := json.Unmarshal(data[20:20+chunkLen], &doc); err != nil {
		t.Fatalf("unmarshal GLB JSON chunk: %v", err)
	}
	return doc
}
