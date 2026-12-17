package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

func makeCLISmoothNoisySphere(subdiv int, radius, amp float64) render3d.Mesh {
	phi := (1.0 + math.Sqrt(5.0)) / 2.0
	rawVerts := [][3]float64{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	norm3 := func(v [3]float64) [3]float64 {
		l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		return [3]float64{v[0] / l, v[1] / l, v[2] / l}
	}
	verts := make([][3]float64, len(rawVerts))
	for i, v := range rawVerts {
		verts[i] = norm3(v)
	}
	tris := [][3]uint32{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}
	type edge struct{ a, b uint32 }
	for range subdiv {
		midCache := make(map[edge]uint32)
		getMid := func(a, b uint32) uint32 {
			if a > b {
				a, b = b, a
			}
			e := edge{a, b}
			if idx, ok := midCache[e]; ok {
				return idx
			}
			va, vb := verts[a], verts[b]
			m := norm3([3]float64{0.5 * (va[0] + vb[0]), 0.5 * (va[1] + vb[1]), 0.5 * (va[2] + vb[2])})
			idx := uint32(len(verts))
			verts = append(verts, m)
			midCache[e] = idx
			return idx
		}
		next := make([][3]uint32, 0, len(tris)*4)
		for _, t := range tris {
			ab := getMid(t[0], t[1])
			bc := getMid(t[1], t[2])
			ca := getMid(t[2], t[0])
			next = append(next,
				[3]uint32{t[0], ab, ca},
				[3]uint32{t[1], bc, ab},
				[3]uint32{t[2], ca, bc},
				[3]uint32{ab, bc, ca},
			)
		}
		tris = next
	}

	pos := make([]math3d.Vec3, len(verts))
	nrm := make([]math3d.Vec3, len(verts))
	uvs := make([]math3d.Vec2, len(verts))
	for i, v := range verts {
		noise := 1.0
		if i%2 == 1 {
			noise = -1.0
		}
		r := radius + amp*noise
		pos[i] = math3d.Vec3{X: float32(v[0] * r), Y: float32(v[1] * r), Z: float32(v[2] * r)}
		nrm[i] = math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
		uvs[i] = math3d.Vec2{X: float32(0.5 + math.Atan2(v[2], v[0])/(2*math.Pi)), Y: float32(0.5 - v[1]*0.5)}
	}
	idx := make([]uint32, 0, len(tris)*3)
	for _, t := range tris {
		idx = append(idx, t[0], t[1], t[2])
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestSmoothCLIAllModes(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "noisy.glb")
	writeTransformedTestGLB(t, inPath, "noisy", makeCLISmoothNoisySphere(2, 1.0, 0.1), math3d.TransformIdentity())

	cases := []struct {
		name string
		mode string
		args []string
	}{
		{"taubin", "taubin", []string{"-mode", "taubin", "-iterations", "8", "-factor", "0.5"}},
		{"laplacian", "laplacian", []string{"-mode", "laplacian", "-iterations", "8", "-factor", "0.5", "-preserve-volume"}},
		{"hc", "hc", []string{"-mode", "hc", "-iterations", "8", "-factor", "0.5", "-alpha", "0.1", "-beta", "0.5"}},
		{"sharpen", "sharpen", []string{"-mode", "sharpen", "-iterations", "8", "-factor", "0.5"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, "out-"+tc.name+".glb")
			argv := append([]string{"smooth", inPath}, tc.args...)
			argv = append(argv, "-o", outPath, "-json")

			var stdout, stderr bytes.Buffer
			code := Run(argv, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("kiln smooth %s exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc smoothResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "smooth" || string(doc.Mode) != tc.mode {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.VerticesTotal == 0 || doc.VerticesMoved == 0 {
				t.Fatalf("expected non-zero moved vertices: %+v", doc.SmoothReport)
			}
			if doc.MaxDisplacement <= 1e-4 || doc.MeanDisplacement <= 1e-5 {
				t.Fatalf("expected non-zero displacement: %+v", doc.SmoothReport)
			}
			if doc.VolumeBefore <= 0 || doc.VolumeAfter <= 0 {
				t.Fatalf("expected positive volumes: before=%v after=%v", doc.VolumeBefore, doc.VolumeAfter)
			}
			if doc.Bytes == 0 {
				t.Fatalf("expected non-zero GLB bytes")
			}

			reloaded, ds, err := loadMeshInput(outPath)
			if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
				t.Fatalf("reload smoothed GLB failed: err=%v ds=%v", err, ds)
			}
			if len(reloaded.Built.Drawables) == 0 || len(reloaded.Built.Drawables[0].Parts) == 0 {
				t.Fatalf("reloaded GLB missing drawable parts")
			}
		})
	}

	// Verify byte determinism across two identical runs.
	outA := filepath.Join(dir, "det-a.glb")
	outB := filepath.Join(dir, "det-b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"smooth", inPath, "-mode", "taubin", "-iterations", "6", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}
	bA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bA, bB) {
		t.Fatalf("expected deterministic GLB bytes, got %d vs %d", len(bA), len(bB))
	}
}

func TestSmoothCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "noisy.glb")
	writeTransformedTestGLB(t, inPath, "noisy", makeCLISmoothNoisySphere(1, 1.0, 0.1), math3d.TransformIdentity())

	cases := []struct {
		name    string
		args    []string
		wantSub string
	}{
		{"missing_input", []string{"smooth"}, "smooth takes one model or scene file"},
		{"invalid_mode", []string{"smooth", inPath, "-mode", "bogus", "-o", filepath.Join(dir, "x.glb")}, "unknown smooth mode"},
		{"invalid_iterations_low", []string{"smooth", inPath, "-iterations", "0", "-o", filepath.Join(dir, "x.glb")}, "-iterations must be between"},
		{"invalid_iterations_high", []string{"smooth", inPath, "-iterations", "999", "-o", filepath.Join(dir, "x.glb")}, "-iterations must be between"},
		{"invalid_factor", []string{"smooth", inPath, "-factor", "1.5", "-o", filepath.Join(dir, "x.glb")}, "-factor must be in [0, 1]"},
		{"invalid_axes", []string{"smooth", inPath, "-axes", "xyw", "-o", filepath.Join(dir, "x.glb")}, "invalid smooth axes"},
		{"invalid_hard_angle", []string{"smooth", inPath, "-hard-angle", "200", "-o", filepath.Join(dir, "x.glb")}, "-hard-angle must be in [0, 180]"},
		{"invalid_ext", []string{"smooth", inPath, "-o", filepath.Join(dir, "x.txt")}, "must end with"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(append(tc.args, "-json"), nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d; stderr=%s stdout=%s", ExitUsage, code, stderr.String(), stdout.String())
			}
			var doc result
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("expected valid JSON error envelope, got %v\n%s", err, stdout.String())
			}
			if doc.OK || !strings.Contains(doc.Error, tc.wantSub) {
				t.Fatalf("expected error containing %q, got %+v", tc.wantSub, doc)
			}
		})
	}
}
