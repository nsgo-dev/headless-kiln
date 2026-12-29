package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mcntAssertMeshGeometryValid(t *testing.T, built *scenemodel.Built) {
	t.Helper()
	if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) == 0 {
		t.Fatalf("expected 1 drawable with parts, got %d drawables", len(built.Drawables))
	}
	for pi, part := range built.Drawables[0].Parts {
		m := part.Mesh
		if len(m.Positions) == 0 || len(m.Indices) == 0 {
			t.Fatalf("part %d (%s) has empty geometry", pi, part.Material.Name)
		}
		if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
			t.Fatalf("part %d (%s) attribute count mismatch: pos=%d nrm=%d uv=%d",
				pi, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
		}
		if len(m.Indices)%3 != 0 {
			t.Fatalf("part %d (%s) index count %d not divisible by 3", pi, part.Material.Name, len(m.Indices))
		}
		for i, n := range m.Normals {
			l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
			if math.IsNaN(l) || math.Abs(l-1.0) > 1e-4 {
				t.Fatalf("part %d (%s) normal[%d] not unit length: len=%v n=%+v", pi, part.Material.Name, i, l, n)
			}
		}
		for i, uv := range m.UVs {
			if !mcntIsFinite(float64(uv.X)) || !mcntIsFinite(float64(uv.Y)) {
				t.Fatalf("part %d (%s) non-finite UV[%d]: %+v", pi, part.Material.Name, i, uv)
			}
		}
		for ti := 0; ti < len(m.Indices); ti += 3 {
			i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			cross := mcntCross(mcntSub(p1, p0), mcntSub(p2, p0))
			gn, ok := mcntNormalize(cross)
			if !ok {
				continue
			}
			for _, idx := range []uint32{i0, i1, i2} {
				vn := m.Normals[idx]
				dot := float64(gn.X)*float64(vn.X) + float64(gn.Y)*float64(vn.Y) + float64(gn.Z)*float64(vn.Z)
				if dot <= 0 {
					t.Fatalf("part %d (%s) tri %d has inverted winding vs vertex normal: dot=%v gn=%+v vn=%+v",
						pi, part.Material.Name, ti/3, dot, gn, vn)
				}
			}
		}
	}
}

func TestMeshContainerAllStyles(t *testing.T) {
	cases := []struct {
		style         string
		wantLength    float64
		wantHeight    float64
		wantDoorAngle float64
		wantMinParts  int
		wantWood      bool
		wantEmissive  bool
	}{
		{"iso20", 6.06, 2.59, 0, 4, true, false},
		{"iso40", 12.19, 2.90, 0, 4, true, false},
		{"open", 6.06, 2.59, 110, 4, true, false},
		{"tank", 6.06, 2.59, 0, 3, false, false},
		{"scifi", 6.40, 2.75, 0, 4, false, true},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := DefaultMeshContainerOptions()
			opts.Style = tc.style
			built, rep, err := BuildMeshContainer(opts)
			if err != nil {
				t.Fatalf("BuildMeshContainer(%s) failed: %v", tc.style, err)
			}
			mcntAssertMeshGeometryValid(t, built)

			if rep.Style != tc.style {
				t.Fatalf("style=%q, want %q", rep.Style, tc.style)
			}
			if math.Abs(rep.Length-tc.wantLength) > 1e-6 || math.Abs(rep.Height-tc.wantHeight) > 1e-6 {
				t.Fatalf("dims=(%.3f, %.3f), want (%.3f, %.3f)", rep.Length, rep.Height, tc.wantLength, tc.wantHeight)
			}
			if math.Abs(rep.DoorAngle-tc.wantDoorAngle) > 1e-6 {
				t.Fatalf("doorAngle=%.2f, want %.2f", rep.DoorAngle, tc.wantDoorAngle)
			}
			if rep.Submeshes < tc.wantMinParts {
				t.Fatalf("submeshes=%d, want >= %d", rep.Submeshes, tc.wantMinParts)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("container not grounded at Y=0: BoundsMin[1]=%v", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < tc.wantHeight-0.05 {
				t.Fatalf("BoundsMax[1]=%v too low for height=%v", rep.BoundsMax[1], tc.wantHeight)
			}

			hasWood := false
			hasEmissive := false
			for _, p := range built.Drawables[0].Parts {
				if p.Material.Name == "container_wood_floor" {
					hasWood = true
				}
				if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
			}
			if hasWood != tc.wantWood {
				t.Fatalf("hasWood=%v, want %v", hasWood, tc.wantWood)
			}
			if hasEmissive != tc.wantEmissive {
				t.Fatalf("hasEmissive=%v, want %v", hasEmissive, tc.wantEmissive)
			}
		})
	}
}

func TestMeshContainerDoorAngle(t *testing.T) {
	closedOpts := DefaultMeshContainerOptions()
	closedOpts.Style = "iso20"
	closedOpts.DoorAngle = 0
	_, closedRep, err := BuildMeshContainer(closedOpts)
	if err != nil {
		t.Fatalf("closed iso20 failed: %v", err)
	}

	openOpts := closedOpts
	openOpts.DoorAngle = 90
	openOpts.DoorAngleSet = true
	builtOpen, openRep, err := BuildMeshContainer(openOpts)
	if err != nil {
		t.Fatalf("open iso20 failed: %v", err)
	}
	mcntAssertMeshGeometryValid(t, builtOpen)

	if openRep.BoundsMax[2] <= closedRep.BoundsMax[2]+0.5 {
		t.Fatalf("expected 90-deg open doors to extend BoundsMax[2]: closed=%v open=%v",
			closedRep.BoundsMax[2], openRep.BoundsMax[2])
	}

	// Explicit DoorAngle=0 with DoorAngleSet=true on style "open" must keep doors closed.
	explicitClosed := DefaultMeshContainerOptions()
	explicitClosed.Style = "open"
	explicitClosed.DoorAngle = 0
	explicitClosed.DoorAngleSet = true
	_, repExplicit, err := BuildMeshContainer(explicitClosed)
	if err != nil {
		t.Fatalf("explicit closed open-style failed: %v", err)
	}
	if repExplicit.DoorAngle != 0 {
		t.Fatalf("expected explicit DoorAngle=0 to stay 0, got %v", repExplicit.DoorAngle)
	}
}

func TestMeshContainerRibsScaling(t *testing.T) {
	for _, style := range []string{"iso20", "tank", "scifi"} {
		low := DefaultMeshContainerOptions()
		low.Style = style
		low.Ribs = 6
		_, lowRep, err := BuildMeshContainer(low)
		if err != nil {
			t.Fatalf("%s low ribs: %v", style, err)
		}

		high := low
		high.Ribs = 24
		_, highRep, err := BuildMeshContainer(high)
		if err != nil {
			t.Fatalf("%s high ribs: %v", style, err)
		}
		if highRep.Triangles <= lowRep.Triangles {
			t.Fatalf("%s expected more triangles with 24 ribs (%d) than 6 ribs (%d)",
				style, highRep.Triangles, lowRep.Triangles)
		}
	}
}

func TestMeshContainerDeterminismAndSeed(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshContainerOptions()
	opts.Style = "open"
	opts.Seed = 42

	p1 := filepath.Join(dir, "c1.glb")
	p2 := filepath.Join(dir, "c2.glb")
	if _, err := WriteMeshContainerGLB(p1, opts); err != nil {
		t.Fatalf("WriteMeshContainerGLB p1: %v", err)
	}
	if _, err := WriteMeshContainerGLB(p2, opts); err != nil {
		t.Fatalf("WriteMeshContainerGLB p2: %v", err)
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
		t.Fatalf("expected byte-identical GLB for identical seed")
	}

	gdoc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(gdoc.Materials) < 4 {
		t.Fatalf("expected >= 4 materials in GLB, got %d", len(gdoc.Materials))
	}

	// Different seed produces deterministic subtle variation while staying grounded.
	optsDiff := opts
	optsDiff.Seed = 999
	p3 := filepath.Join(dir, "c3.glb")
	rep3, err := WriteMeshContainerGLB(p3, optsDiff)
	if err != nil {
		t.Fatalf("WriteMeshContainerGLB p3: %v", err)
	}
	if math.Abs(rep3.BoundsMin[1]) > 1e-5 {
		t.Fatalf("seeded container not grounded: BoundsMin[1]=%v", rep3.BoundsMin[1])
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read p3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seed to produce subtle geometry variation")
	}
}

func TestMeshContainerValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshContainerOptions)
	}{
		{"unknown style", func(o *MeshContainerOptions) { o.Style = "wooden_crate" }},
		{"negative length", func(o *MeshContainerOptions) { o.Length = -1 }},
		{"too short length", func(o *MeshContainerOptions) { o.Length = 0.5 }},
		{"negative width", func(o *MeshContainerOptions) { o.Width = -2 }},
		{"too narrow width", func(o *MeshContainerOptions) { o.Width = 0.4 }},
		{"negative height", func(o *MeshContainerOptions) { o.Height = -1 }},
		{"door angle negative", func(o *MeshContainerOptions) { o.DoorAngle = -5 }},
		{"door angle too large", func(o *MeshContainerOptions) { o.DoorAngle = 165 }},
		{"ribs too small", func(o *MeshContainerOptions) { o.Ribs = 1 }},
		{"ribs too large", func(o *MeshContainerOptions) { o.Ribs = 100 }},
		{"bad body color", func(o *MeshContainerOptions) { o.BodyColor = "blue" }},
		{"bad trim color", func(o *MeshContainerOptions) { o.TrimColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshContainerOptions()
			tc.mod(&opts)
			_, _, err := BuildMeshContainer(opts)
			if err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
			// A malformed color is a wrong call, whose error starts with the flag.
			if !strings.HasPrefix(err.Error(), "gen mesh container:") && !(strings.HasSuffix(tc.name, "color") && strings.HasPrefix(err.Error(), "-")) {
				t.Fatalf("%s: expected gen mesh container: prefix, or the flag for a color, got %q", tc.name, err.Error())
			}
		})
	}

	if _, err := WriteMeshContainerGLB("", DefaultMeshContainerOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
