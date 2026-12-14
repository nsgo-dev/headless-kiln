package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

func makeCLIDeformBeam(width, height float64, segY int) render3d.Mesh {
	hw := width * 0.5
	ring := [][2]float64{
		{-hw, -hw},
		{hw, -hw},
		{hw, hw},
		{-hw, hw},
	}
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32

	faceNorms := []math3d.Vec3{{Z: -1}, {X: 1}, {Z: 1}, {X: -1}}
	for f := range 4 {
		pA := ring[f]
		pB := ring[(f+1)%4]
		base := uint32(len(pos))
		for iy := 0; iy <= segY; iy++ {
			v := float64(iy) / float64(segY)
			y := v * height
			pos = append(pos,
				math3d.Vec3{X: float32(pA[0]), Y: float32(y), Z: float32(pA[1])},
				math3d.Vec3{X: float32(pB[0]), Y: float32(y), Z: float32(pB[1])},
			)
			nrm = append(nrm, faceNorms[f], faceNorms[f])
			uvs = append(uvs, math3d.Vec2{X: 0, Y: float32(v)}, math3d.Vec2{X: 1, Y: float32(v)})
		}
		for iy := 0; iy < segY; iy++ {
			r0 := base + uint32(iy*2)
			r1 := r0 + 2
			idx = append(idx, r0, r1+1, r0+1, r0, r1, r1+1)
		}
	}
	bOff := uint32(len(pos))
	for k, c := range ring {
		pos = append(pos, math3d.Vec3{X: float32(c[0]), Y: 0, Z: float32(c[1])})
		nrm = append(nrm, math3d.Vec3{Y: -1})
		uvs = append(uvs, math3d.Vec2{X: float32(k & 1), Y: float32((k >> 1) & 1)})
	}
	idx = append(idx, bOff+0, bOff+1, bOff+2, bOff+0, bOff+2, bOff+3)

	tOff := uint32(len(pos))
	for k, c := range ring {
		pos = append(pos, math3d.Vec3{X: float32(c[0]), Y: float32(height), Z: float32(c[1])})
		nrm = append(nrm, math3d.Vec3{Y: 1})
		uvs = append(uvs, math3d.Vec2{X: float32(k & 1), Y: float32((k >> 1) & 1)})
	}
	idx = append(idx, tOff+0, tOff+3, tOff+2, tOff+0, tOff+2, tOff+1)

	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestDeformCLIGLBRoundTripAllOps(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "beam.glb")
	writeTransformedTestGLB(t, inPath, "beam", makeCLIDeformBeam(0.4, 2.0, 12), math3d.TransformIdentity())

	ops := []struct {
		name string
		args []string
	}{
		{"bend", []string{"-op", "bend", "-axis", "y", "-angle", "90"}},
		{"taper", []string{"-op", "taper", "-axis", "y", "-factor", "0.5"}},
		{"twist", []string{"-op", "twist", "-axis", "y", "-angle", "90"}},
		{"inflate", []string{"-op", "inflate", "-factor", "0.15"}},
		{"spherify", []string{"-op", "spherify", "-factor", "1.0"}},
		{"wave", []string{"-op", "wave", "-axis", "y", "-amplitude", "0.15", "-frequency", "1.0", "-phase", "0.25"}},
		{"noise", []string{"-op", "noise", "-amplitude", "0.12", "-frequency", "2.0", "-seed", "7"}},
	}

	for _, tc := range ops {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, "beam-"+tc.name+".glb")
			argv := append([]string{"deform", inPath}, tc.args...)
			argv = append(argv, "-o", outPath, "-json")

			var stdout, stderr bytes.Buffer
			code := Run(argv, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("kiln deform %s exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc deformResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "deform" || doc.Op != tc.name {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Parts != 1 || doc.Vertices == 0 || doc.Triangles == 0 {
				t.Fatalf("unexpected mesh counts: %+v", doc.SimpleDeformReport)
			}
			if doc.MaxDisplacement <= 1e-4 || doc.MeanDisplacement <= 1e-5 {
				t.Fatalf("expected non-zero displacement for %s, got max=%v mean=%v", tc.name, doc.MaxDisplacement, doc.MeanDisplacement)
			}
			if doc.Bytes == 0 {
				t.Fatalf("expected non-zero GLB bytes")
			}

			reloaded, ds, err := loadMeshInput(outPath)
			if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
				t.Fatalf("reload deformed GLB failed: err=%v ds=%v", err, ds)
			}
			if len(reloaded.Built.Drawables) == 0 || len(reloaded.Built.Drawables[0].Parts) == 0 {
				t.Fatalf("reloaded GLB missing drawable parts")
			}
			mesh := reloaded.Built.Drawables[0].Parts[0].Mesh
			if len(mesh.UVs) != len(mesh.Positions) || len(mesh.Normals) != len(mesh.Positions) {
				t.Fatalf("reloaded GLB missing UVs or normals: pos=%d uv=%d nrm=%d", len(mesh.Positions), len(mesh.UVs), len(mesh.Normals))
			}
		})
	}
}

func TestDeformCLIKeepGroundedAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "beam.glb")
	outPath := filepath.Join(dir, "beam-grounded.glb")
	writeTransformedTestGLB(t, inPath, "beam", makeCLIDeformBeam(0.5, 2.0, 8), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := Run([]string{"deform", inPath, "-op", "inflate", "-factor", "0.2", "-keep-grounded", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln deform exit=%d stderr=%s", code, stderr.String())
	}
	var doc deformResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if !doc.KeepGrounded {
		t.Fatalf("expected keepGrounded=true")
	}
	if math.Abs(doc.AfterBounds.Min[1]-doc.BeforeBounds.Min[1]) > 1e-4 {
		t.Fatalf("keep-grounded minY mismatch: before=%v after=%v", doc.BeforeBounds.Min[1], doc.AfterBounds.Min[1])
	}

	// Verify non-JSON text output mode.
	stdout.Reset()
	stderr.Reset()
	outText := filepath.Join(dir, "beam-bend.glb")
	code = Run([]string{"deform", inPath, "-op", "bend", "-limits", "0.25,0.75", "-o", outText}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln deform text exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "op=bend") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
}

func TestDeformCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "beam.glb")
	writeTransformedTestGLB(t, inPath, "beam", makeCLIDeformBeam(0.5, 1.0, 4), math3d.TransformIdentity())

	cases := [][]string{
		{"deform"},
		{"deform", inPath},
		{"deform", inPath, "-op", "bogus"},
		{"deform", inPath, "-op", "bend", "-axis", "q"},
		{"deform", inPath, "-op", "bend", "-limits", "0.8,0.2"},
		{"deform", inPath, "-op", "spherify", "-factor", "2.0"},
	}
	for _, argv := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(argv, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", argv, code, ExitUsage, stderr.String())
		}
	}

	// Verify -json emits a valid failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"deform", inPath, "-op", "bogus", "-json"}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage, got %d", code)
	}
	var doc result
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid json on error: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Command != "deform" || doc.Error == "" {
		t.Fatalf("unexpected json error envelope: %+v", doc)
	}
}
