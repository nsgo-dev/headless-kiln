package meshi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func minstWriteTestPropGLB(t *testing.T, path string) {
	t.Helper()
	tri := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.5, Y: 0, Z: -0.5},
			{X: 0.5, Y: 0, Z: -0.5},
			{X: 0, Y: 1, Z: 0.5},
		},
		Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		Indices: []uint32{0, 1, 2},
	}
	root := scene3d.NewNode("root")
	prop := scene3d.NewNode("prop")
	root.AddChild(prop)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": prop},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   prop,
				Object: "prop",
				Parts: []scenemodel.Part{
					{
						Mesh:       tri,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "PropMat",
							BaseColor: math3d.Vec4{X: 0.4, Y: 0.6, Z: 0.8, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test prop glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test prop glb: %v", err)
	}
}

func TestMeshInstCLILayoutAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "prop-grid.glb")
	minstWriteTestPropGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshinst", inPath,
		"-layout", "grid",
		"-cols", "3",
		"-rows", "2",
		"-spacing", "2.5",
		"-spacing-z", "4.0",
		"-random-yaw",
		"-scale-jitter", "0.15",
		"-seed", "7",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshinst exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc minstResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshinst" || doc.Output != outPath ||
		doc.InstanceCount != 6 || doc.MeshCount != 1 || doc.Layout != "grid" ||
		doc.InputBytes <= 0 || doc.OutputBytes <= 0 || doc.BytesPerInstance <= 0 {
		t.Fatalf("unexpected json report: %+v", doc)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(parsed.Meshes) != 1 {
		t.Fatalf("loaded Meshes = %d, want 1", len(parsed.Meshes))
	}
}

func TestMeshInstCLITransformsJSONAndCSV(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	minstWriteTestPropGLB(t, inPath)

	// JSON transforms
	jsonFile := filepath.Join(dir, "placements.json")
	if err := os.WriteFile(jsonFile, []byte(`[
  {"name":"a","translate":[1,0,2],"rotate":[0,45,0],"scale":[1.5,1.5,1.5]},
  {"name":"b","translate":[-2,1,0]}
]`), 0o644); err != nil {
		t.Fatalf("write json file: %v", err)
	}
	outJSON := filepath.Join(dir, "inst-json.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshinst", inPath,
		"-transforms", jsonFile,
		"-json",
		"-o", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshinst json transforms exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var docJSON minstResult
	if err := json.Unmarshal(stdout.Bytes(), &docJSON); err != nil {
		t.Fatalf("unmarshal json result: %v", err)
	}
	if !docJSON.OK || docJSON.InstanceCount != 2 || docJSON.MeshCount != 1 || docJSON.Layout != "transforms" {
		t.Fatalf("unexpected json transforms report: %+v", docJSON)
	}

	// CSV transforms
	csvFile := filepath.Join(dir, "placements.csv")
	if err := os.WriteFile(csvFile, []byte("tx,ty,tz,rx,ry,rz,sx,sy,sz,name\n0,0,0,0,0,0,1,1,1,first\n5,0,0,0,90,0,2,2,2,second\n"), 0o644); err != nil {
		t.Fatalf("write csv file: %v", err)
	}
	outCSV := filepath.Join(dir, "inst-csv.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshinst", inPath,
		"-transforms", csvFile,
		"-o", outCSV,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshinst csv transforms exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	csvBytes, err := os.ReadFile(outCSV)
	if err != nil {
		t.Fatalf("read csv output: %v", err)
	}
	parsed, err := gltf.Load(csvBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load csv output: %v", err)
	}
	if len(parsed.Meshes) != 1 {
		t.Fatalf("loaded csv Meshes = %d, want 1", len(parsed.Meshes))
	}
	foundSecond := false
	for _, n := range parsed.Nodes {
		if n.Name == "second" && math.Abs(float64(n.Translation.X-5)) < 1e-4 && math.Abs(float64(n.Scale.X-2)) < 1e-4 {
			foundSecond = true
		}
	}
	if !foundSecond {
		t.Fatalf("expected node 'second' at (5,0,0) scale 2 in %+v", parsed.Nodes)
	}
}

func TestMeshInstCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "out.glb")
	minstWriteTestPropGLB(t, inPath)

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"no_args", []string{"meshinst"}, ExitUsage},
		{"missing_output", []string{"meshinst", inPath}, ExitUsage},
		{"bad_layout", []string{"meshinst", inPath, "-layout", "hex", "-o", outPath}, ExitUsage},
		{"bad_cols", []string{"meshinst", inPath, "-cols", "0", "-o", outPath}, ExitUsage},
		{"bad_count", []string{"meshinst", inPath, "-layout", "circle", "-count", "-1", "-o", outPath}, ExitUsage},
		{"bad_jitter", []string{"meshinst", inPath, "-scale-jitter", "0.95", "-o", outPath}, ExitUsage},
		{"missing_input", []string{"meshinst", filepath.Join(dir, "missing.glb"), "-o", outPath, "-json"}, ExitFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != tc.wantCode {
				t.Fatalf("Run(%v) = %d, want %d (stderr=%s stdout=%s)", tc.args, code, tc.wantCode, stderr.String(), stdout.String())
			}
		})
	}
}
