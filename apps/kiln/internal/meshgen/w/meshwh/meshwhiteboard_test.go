package meshwh

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshWhiteboardPresetsAndGeometry(t *testing.T) {
	presets := []struct {
		name         string
		wantFinish   string
		wantEmissive bool
		minSubmeshes int
	}{
		{name: "rolling", wantFinish: "aluminum", wantEmissive: false, minSubmeshes: 6},
		{name: "detective", wantFinish: "cork", wantEmissive: false, minSubmeshes: 6},
		{name: "chalkboard", wantFinish: "oak", wantEmissive: false, minSubmeshes: 5},
		{name: "heist", wantFinish: "black", wantEmissive: false, minSubmeshes: 7},
		{name: "flipchart", wantFinish: "aluminum", wantEmissive: false, minSubmeshes: 6},
		{name: "smartboard", wantFinish: "scifi", wantEmissive: true, minSubmeshes: 6},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "whiteboard",
				"-preset", tc.name,
				"-notes", "8",
				"-strings=true",
				"-markers=true",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mwbdResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.wantFinish {
				t.Fatalf("preset/finish = %s/%s, want %s/%s", doc.Preset, doc.Finish, tc.name, tc.wantFinish)
			}
			if doc.HasEmissive != tc.wantEmissive {
				t.Fatalf("hasEmissive = %t, want %t", doc.HasEmissive, tc.wantEmissive)
			}
			if doc.Submeshes < tc.minSubmeshes || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("expected realistic height > 1.0m, got %v", doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("glb materials = %d, want %d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshWhiteboardMeshValidity(t *testing.T) {
	for _, preset := range []string{"rolling", "detective", "chalkboard", "heist", "flipchart", "smartboard"} {
		built, rep, err := mwbdBuildScene(mwbdOptions{
			Preset:  preset,
			Scale:   1.25,
			Notes:   10,
			Strings: true,
			Markers: true,
			Seed:    9,
		})
		if err != nil {
			t.Fatalf("mwbdBuildScene(%s): %v", preset, err)
		}
		if rep.Vertices == 0 || rep.Triangles == 0 {
			t.Fatalf("preset %s produced empty mesh", preset)
		}
		for _, d := range built.Drawables {
			for pi, part := range d.Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("preset %s part %d mismatched attribute lengths", preset, pi)
				}
				if len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("preset %s part %d invalid index count %d", preset, pi, len(m.Indices))
				}
				nVerts := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("preset %s part %d index %d out of range [0,%d)", preset, pi, idx, nVerts)
					}
				}
				for vi, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("preset %s part %d vertex %d non-finite position %v", preset, pi, vi, p)
					}
				}
				for ni, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("preset %s part %d normal %d not unit length: len=%v", preset, pi, ni, l)
					}
				}
			}
		}
	}
}

func TestMeshWhiteboardFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-for-byte identical GLBs.
	opts := mwbdOptions{
		Preset:  "detective",
		Scale:   1.0,
		Notes:   8,
		Strings: true,
		Markers: true,
		Finish:  "oak",
		Seed:    1234,
	}
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	if _, err := mwbdWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mwbdWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected identical GLB bytes for same seed")
	}

	// Different seed alters geometry.
	optsSeed2 := opts
	optsSeed2.Seed = 5678
	outC := filepath.Join(dir, "c.glb")
	if _, err := mwbdWriteGLB(outC, optsSeed2); err != nil {
		t.Fatalf("write C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB bytes for different seed")
	}

	// Toggling -strings, -markers, and -notes changes geometry counts as expected.
	_, repWithAll, err := mwbdBuildScene(opts)
	if err != nil {
		t.Fatalf("build with all: %v", err)
	}
	optsNoStrings := opts
	optsNoStrings.Strings = false
	_, repNoStrings, err := mwbdBuildScene(optsNoStrings)
	if err != nil {
		t.Fatalf("build no strings: %v", err)
	}
	if repNoStrings.Triangles >= repWithAll.Triangles {
		t.Fatalf("expected -strings=false to reduce triangles (%d >= %d)", repNoStrings.Triangles, repWithAll.Triangles)
	}

	optsNoMarkers := opts
	optsNoMarkers.Markers = false
	_, repNoMarkers, err := mwbdBuildScene(optsNoMarkers)
	if err != nil {
		t.Fatalf("build no markers: %v", err)
	}
	if repNoMarkers.Triangles >= repWithAll.Triangles {
		t.Fatalf("expected -markers=false to reduce triangles (%d >= %d)", repNoMarkers.Triangles, repWithAll.Triangles)
	}

	optsZeroNotes := opts
	optsZeroNotes.Notes = 0
	_, repZeroNotes, err := mwbdBuildScene(optsZeroNotes)
	if err != nil {
		t.Fatalf("build zero notes: %v", err)
	}
	if repZeroNotes.Triangles >= repWithAll.Triangles {
		t.Fatalf("expected -notes=0 to reduce triangles (%d >= %d)", repZeroNotes.Triangles, repWithAll.Triangles)
	}

	// Scale doubles bounding box height.
	optsScaled := opts
	optsScaled.Scale = 2.0
	_, repScaled, err := mwbdBuildScene(optsScaled)
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-2.0*repWithAll.BoundsMax[1]) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", 2.0*repWithAll.BoundsMax[1], repScaled.BoundsMax[1])
	}

	// All explicit finishes build cleanly.
	for _, finish := range []string{"aluminum", "oak", "black", "cork", "scifi"} {
		o := opts
		o.Finish = finish
		_, rep, err := mwbdBuildScene(o)
		if err != nil {
			t.Fatalf("finish %s: %v", finish, err)
		}
		if rep.Finish != finish {
			t.Fatalf("finish = %s, want %s", rep.Finish, finish)
		}
	}
}

func TestMeshWhiteboardCLIPlainAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "heist.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "whiteboard",
		"-preset", "heist",
		"-finish", "black",
		"-scale", "1.1",
		"-notes", "12",
		"-strings=true",
		"-markers=true",
		"-out", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "preset=heist") || !strings.Contains(out, "finish=black") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}

	cases := [][]string{
		{"gen", "mesh", "whiteboard"},
		{"gen", "mesh", "whiteboard", "extra.glb", "-out", outPath},
		{"gen", "mesh", "whiteboard", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "whiteboard", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "whiteboard", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "whiteboard", "-notes", "-1", "-out", outPath},
		{"gen", "mesh", "whiteboard", "-notes", "17", "-out", outPath},
		{"gen", "mesh", "whiteboard", "-finish", "marble", "-out", outPath},
	}
	for _, args := range cases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
