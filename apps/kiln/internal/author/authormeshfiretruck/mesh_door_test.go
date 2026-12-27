package authormeshfiretruck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestMeshDoorAllStylesAndGLBRoundTrip(t *testing.T) {
	styles := []string{"panel", "dungeon", "double", "scifi", "gate"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshDoorOptions()
			opts.Style = style

			built, rep, err := BuildMeshDoor(opts)
			if err != nil {
				t.Fatalf("BuildMeshDoor(%s): %v", style, err)
			}
			if rep.Style != style || rep.Submeshes != 3 || !rep.IncludeFrame {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty geometry for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded BoundsMin[1]==0, got %g", style, rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-4 {
				t.Fatalf("%s: expected BoundsMax[1]≈%g, got %g", style, opts.Height, rep.BoundsMax[1])
			}

			// Verify unit normals and consistent outward winding on every part.
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 3 {
				t.Fatalf("%s: expected 1 drawable with 3 parts", style)
			}
			wantMats := []string{"frame", "door", "hardware"}
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name != wantMats[pi] {
					t.Fatalf("%s: part %d material = %q, want %q", style, pi, part.Material.Name, wantMats[pi])
				}
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %d: mismatched attribute lengths", style, pi)
				}
				for vi, n := range m.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-4 {
						t.Fatalf("%s part %d vert %d: normal not unit length (%g)", style, pi, vi, nLen)
					}
				}
				for ti := 0; ti+2 < len(m.Indices); ti += 3 {
					i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
					e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
					e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
					gx := e1y*e2z - e1z*e2y
					gy := e1z*e2x - e1x*e2z
					gz := e1x*e2y - e1y*e2x
					if gx*gx+gy*gy+gz*gz < 1e-18 {
						continue
					}
					vn := m.Normals[i0]
					dot := gx*float64(vn.X) + gy*float64(vn.Y) + gz*float64(vn.Z)
					if dot <= 0 {
						t.Fatalf("%s part %d tri %d: inverted winding (dot=%g)", style, pi, ti/3, dot)
					}
				}
			}

			// GLB write + gltf.Load round-trip.
			outPath := filepath.Join(dir, style+".glb")
			wrep, err := WriteMeshDoorGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshDoorGLB(%s): %v", style, err)
			}
			if wrep.Output != outPath || wrep.Triangles != rep.Triangles {
				t.Fatalf("unexpected write report: %+v", wrep)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != 3 {
				t.Fatalf("%s: expected 3 glTF materials, got %d", style, len(g.Materials))
			}
			if style == "scifi" {
				hwMat := g.Materials[2]
				if hwMat.EmissiveFactor.X <= 0 && hwMat.EmissiveFactor.Y <= 0 && hwMat.EmissiveFactor.Z <= 0 {
					t.Fatalf("scifi hardware material should have emissive glow, got %+v", hwMat.EmissiveFactor)
				}
			}
		})
	}
}

func TestMeshDoorOpenAngle(t *testing.T) {
	// Hinged panel and double doors expand Z bounding box when opened 90 degrees.
	for _, style := range []string{"panel", "double", "dungeon", "gate"} {
		closedOpts := DefaultMeshDoorOptions()
		closedOpts.Style = style
		closedOpts.OpenAngle = 0
		_, repClosed, err := BuildMeshDoor(closedOpts)
		if err != nil {
			t.Fatalf("%s closed: %v", style, err)
		}

		openOpts := closedOpts
		openOpts.OpenAngle = 90
		_, repOpen, err := BuildMeshDoor(openOpts)
		if err != nil {
			t.Fatalf("%s open: %v", style, err)
		}

		closedSpanZ := repClosed.BoundsMax[2] - repClosed.BoundsMin[2]
		openSpanZ := repOpen.BoundsMax[2] - repOpen.BoundsMin[2]
		if openSpanZ <= closedSpanZ+0.3 {
			t.Fatalf("%s: expected OpenAngle=90 to expand Z span (closed=%g, open=%g)", style, closedSpanZ, openSpanZ)
		}
		if math.Abs(repOpen.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s open: expected grounded BoundsMin[1]==0, got %g", style, repOpen.BoundsMin[1])
		}
	}

	// Sci-fi sliding door expands X bounding box when opened 90 degrees.
	scifiClosed := DefaultMeshDoorOptions()
	scifiClosed.Style = "scifi"
	_, repClosed, err := BuildMeshDoor(scifiClosed)
	if err != nil {
		t.Fatalf("scifi closed: %v", err)
	}
	scifiOpen := scifiClosed
	scifiOpen.OpenAngle = 90
	_, repOpen, err := BuildMeshDoor(scifiOpen)
	if err != nil {
		t.Fatalf("scifi open: %v", err)
	}
	closedSpanX := repClosed.BoundsMax[0] - repClosed.BoundsMin[0]
	openSpanX := repOpen.BoundsMax[0] - repOpen.BoundsMin[0]
	if openSpanX <= closedSpanX+0.2 {
		t.Fatalf("scifi: expected OpenAngle=90 to slide leaves apart in X (closed=%g, open=%g)", closedSpanX, openSpanX)
	}
}

func TestMeshDoorIncludeFrameFalse(t *testing.T) {
	withFrame := DefaultMeshDoorOptions()
	withFrame.IncludeFrame = true
	_, repWith, err := BuildMeshDoor(withFrame)
	if err != nil {
		t.Fatalf("with frame: %v", err)
	}

	noFrame := withFrame
	noFrame.IncludeFrame = false
	_, repWithout, err := BuildMeshDoor(noFrame)
	if err != nil {
		t.Fatalf("without frame: %v", err)
	}

	if repWithout.Submeshes != 2 {
		t.Fatalf("expected 2 submeshes without frame, got %d", repWithout.Submeshes)
	}
	if repWithout.Triangles >= repWith.Triangles {
		t.Fatalf("expected fewer triangles without frame (without=%d, with=%d)", repWithout.Triangles, repWith.Triangles)
	}
	if math.Abs(repWithout.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded BoundsMin[1]==0 without frame, got %g", repWithout.BoundsMin[1])
	}
}

func TestMeshDoorDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshDoorOptions()
	opts.Style = "dungeon"
	opts.OpenAngle = 35

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshDoorGLB(p1, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := WriteMeshDoorGLB(p2, opts); err != nil {
		t.Fatalf("second write: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read p1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read p2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestMeshDoorInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshDoorOptions)
	}{
		{"bad style", func(o *MeshDoorOptions) { o.Style = "portal" }},
		{"zero width", func(o *MeshDoorOptions) { o.Width = 0 }},
		{"neg height", func(o *MeshDoorOptions) { o.Height = -1 }},
		{"nan depth", func(o *MeshDoorOptions) { o.Depth = math.NaN() }},
		{"open angle too high", func(o *MeshDoorOptions) { o.OpenAngle = 125 }},
		{"open angle too low", func(o *MeshDoorOptions) { o.OpenAngle = -125 }},
		{"bad color", func(o *MeshDoorOptions) { o.Color = "wood" }},
		{"bad frame color", func(o *MeshDoorOptions) { o.FrameColor = "#12345" }},
		{"bad hardware color", func(o *MeshDoorOptions) { o.HardwareColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshDoorOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshDoor(opts); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshDoorGLB("", DefaultMeshDoorOptions()); err == nil {
		t.Fatalf("empty output path: expected error, got nil")
	}
}

// TestMeshDoorSciFiColors holds the scifi style to a metal door with a cyan strip of its own, and the colors given to replace them.
func TestMeshDoorSciFiColors(t *testing.T) {
	colors := func(opts MeshDoorOptions) map[string]math3d.Vec4 {
		t.Helper()
		built, _, err := BuildMeshDoor(opts)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]math3d.Vec4{}
		for _, p := range built.Drawables[0].Parts {
			m[p.Material.Name] = p.Material.BaseColor
		}
		return m
	}
	opts := DefaultMeshDoorOptions()
	opts.Style = "scifi"
	for name, c := range colors(opts) {
		if c.Z < c.X {
			t.Errorf("scifi %s is the warm color %v", name, c)
		}
	}
	opts.Color = "#ff0000"
	if c := colors(opts)["door"]; c.X != 1 || c.Z != 0 {
		t.Errorf("-leaf-color #ff0000 made the door %v", c)
	}
}
