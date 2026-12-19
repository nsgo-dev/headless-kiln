package sceneprop

import (
	"bytes"
	"math"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildTrapAllTypesAndGLBRoundTrip(t *testing.T) {
	expectedMovable := map[string]string{
		TrapTypeSpikeTrap:     "trap_hazard",
		TrapTypePendulumAxe:   "trap_hazard",
		TrapTypePressurePlate: "trap_trigger",
		TrapTypePortcullis:    "trap_hazard",
		TrapTypeLeverSwitch:   "trap_trigger",
		TrapTypeDartWall:      "trap_hazard",
		TrapTypeFlameGrate:    "trap_hazard",
		TrapTypeSpinningBlade: "trap_hazard",
	}
	expectedSocket := map[string]string{
		TrapTypeFlameGrate: "socket_vfx_flame",
		TrapTypeDartWall:   "socket_vfx_dart",
	}

	types := TrapTypes()
	if len(types) != 8 {
		t.Fatalf("TrapTypes() count = %d, want 8", len(types))
	}

	for _, tt := range types {
		t.Run(tt, func(t *testing.T) {
			sc, stats, err := BuildTrap(TrapSpec{
				Type:  tt,
				Theme: TrapThemeDungeon,
				Scale: 1.0,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildTrap(%s): %v", tt, err)
			}
			if stats.Type != tt || stats.Theme != TrapThemeDungeon {
				t.Errorf("unexpected type/theme: %+v", stats)
			}
			if math.Abs(stats.Armed-DefaultTrapArmed) > 1e-9 {
				t.Errorf("default armed = %v, want %v", stats.Armed, DefaultTrapArmed)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Errorf("empty geometry: verts=%d tris=%d", stats.Vertices, stats.Triangles)
			}
			if !stats.HasTangents {
				t.Errorf("expected tangents for %s", tt)
			}
			if len(stats.Materials) == 0 {
				t.Errorf("expected materials for %s", tt)
			}
			for axis := range 3 {
				if stats.Bounds.Max[axis] <= stats.Bounds.Min[axis] {
					t.Errorf("degenerate bounds on axis %d: %+v", axis, stats.Bounds)
				}
			}

			wantMovable := expectedMovable[tt]
			if stats.Mechanism.Node != wantMovable {
				t.Errorf("mechanism.node = %q, want %q", stats.Mechanism.Node, wantMovable)
			}

			glb, _, err := ExportTrapGLB(sc, stats)
			if err != nil {
				t.Fatalf("ExportTrapGLB(%s): %v", tt, err)
			}
			doc, err := gltf.LoadFS(fstest.MapFS{"trap.glb": {Data: glb}}, "trap.glb")
			if err != nil {
				t.Fatalf("gltf.LoadFS(%s): %v", tt, err)
			}

			// Verify trap_base -> movable node hierarchy in exported glTF.
			baseIdx := -1
			movableIdx := -1
			socketIdx := -1
			wantSock := expectedSocket[tt]
			for i, n := range doc.Nodes {
				switch n.Name {
				case "trap_base":
					baseIdx = i
				case wantMovable:
					movableIdx = i
				case wantSock:
					if wantSock != "" {
						socketIdx = i
					}
				}
			}
			if baseIdx < 0 {
				t.Fatalf("trap_base node missing in GLB for %s", tt)
			}
			if movableIdx < 0 {
				t.Fatalf("%s node missing in GLB for %s", wantMovable, tt)
			}
			if doc.Nodes[baseIdx].Mesh < 0 {
				t.Errorf("trap_base has no mesh in GLB for %s", tt)
			}
			if doc.Nodes[movableIdx].Mesh < 0 {
				t.Errorf("%s has no mesh in GLB for %s", wantMovable, tt)
			}
			if !slices.Contains(doc.Nodes[baseIdx].Children, movableIdx) {
				t.Errorf("%s (idx %d) is not a child of trap_base (children=%v)", wantMovable, movableIdx, doc.Nodes[baseIdx].Children)
			}
			if wantSock != "" {
				if socketIdx < 0 {
					t.Fatalf("expected socket %q missing in GLB for %s", wantSock, tt)
				}
				if doc.Nodes[socketIdx].Mesh >= 0 {
					t.Errorf("socket %q should be an empty node, got mesh=%d", wantSock, doc.Nodes[socketIdx].Mesh)
				}
				if !slices.Contains(doc.Nodes[baseIdx].Children, socketIdx) {
					t.Errorf("socket %q (idx %d) is not a child of trap_base", wantSock, socketIdx)
				}
			}
		})
	}
}

func TestBuildTrapAllThemes(t *testing.T) {
	themes := TrapThemes()
	if len(themes) != 4 {
		t.Fatalf("TrapThemes() count = %d, want 4", len(themes))
	}
	var glbs [][]byte
	for _, th := range themes {
		sc, stats, err := BuildTrap(TrapSpec{
			Type:  TrapTypeSpikeTrap,
			Theme: th,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildTrap(theme=%s): %v", th, err)
		}
		if stats.Theme != th {
			t.Errorf("stats.Theme = %q, want %q", stats.Theme, th)
		}
		glb, _, err := ExportTrapGLB(sc, stats)
		if err != nil {
			t.Fatalf("ExportTrapGLB(theme=%s): %v", th, err)
		}
		glbs = append(glbs, glb)
	}
	// Each theme must produce distinct GLB bytes (different PBR colors/metallic/roughness/emissive).
	for i := 0; i < len(glbs); i++ {
		for j := i + 1; j < len(glbs); j++ {
			if bytes.Equal(glbs[i], glbs[j]) {
				t.Errorf("themes %s and %s produced identical GLBs", themes[i], themes[j])
			}
		}
	}
}

func TestBuildTrapArmedChangesMovableTransform(t *testing.T) {
	for _, tt := range TrapTypes() {
		t.Run(tt, func(t *testing.T) {
			sc0, st0, err := BuildTrap(TrapSpec{Type: tt, Armed: 0, ArmedExplicit: true, Seed: 1})
			if err != nil {
				t.Fatalf("armed=0: %v", err)
			}
			sc1, st1, err := BuildTrap(TrapSpec{Type: tt, Armed: 1, ArmedExplicit: true, Seed: 1})
			if err != nil {
				t.Fatalf("armed=1: %v", err)
			}
			if st0.Armed != 0 || st1.Armed != 1 {
				t.Fatalf("armed values = (%v, %v), want (0, 1)", st0.Armed, st1.Armed)
			}
			if math.Abs(st1.Mechanism.Current-st0.Mechanism.Current) < 1e-4 {
				t.Errorf("mechanism.current did not change: %v -> %v", st0.Mechanism.Current, st1.Mechanism.Current)
			}

			glb0, _, err := ExportTrapGLB(sc0, st0)
			if err != nil {
				t.Fatalf("export armed=0: %v", err)
			}
			glb1, _, err := ExportTrapGLB(sc1, st1)
			if err != nil {
				t.Fatalf("export armed=1: %v", err)
			}

			doc0, err := gltf.LoadFS(fstest.MapFS{"a.glb": {Data: glb0}}, "a.glb")
			if err != nil {
				t.Fatalf("load armed=0: %v", err)
			}
			doc1, err := gltf.LoadFS(fstest.MapFS{"b.glb": {Data: glb1}}, "b.glb")
			if err != nil {
				t.Fatalf("load armed=1: %v", err)
			}

			var n0, n1 *gltf.Node
			for i := range doc0.Nodes {
				if doc0.Nodes[i].Name == st0.Mechanism.Node {
					n0 = &doc0.Nodes[i]
				}
			}
			for i := range doc1.Nodes {
				if doc1.Nodes[i].Name == st1.Mechanism.Node {
					n1 = &doc1.Nodes[i]
				}
			}
			if n0 == nil || n1 == nil {
				t.Fatalf("movable node %q missing in GLB", st0.Mechanism.Node)
			}

			switch st0.Mechanism.Motion {
			case "translate":
				dx := float64(n1.Translation.X - n0.Translation.X)
				dy := float64(n1.Translation.Y - n0.Translation.Y)
				dz := float64(n1.Translation.Z - n0.Translation.Z)
				dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
				if dist < 0.04 {
					t.Errorf("expected translation delta >= 0.04m for %s, got %.4f (t0=%v t1=%v)", tt, dist, n0.Translation, n1.Translation)
				}
			case "rotate":
				dot := math.Abs(float64(n0.Rotation.X*n1.Rotation.X + n0.Rotation.Y*n1.Rotation.Y + n0.Rotation.Z*n1.Rotation.Z + n0.Rotation.W*n1.Rotation.W))
				if dot > 0.99 {
					t.Errorf("expected distinct rotation quaternion for %s, got dot=%.4f (q0=%v q1=%v)", tt, dot, n0.Rotation, n1.Rotation)
				}
			default:
				t.Errorf("unexpected motion kind %q", st0.Mechanism.Motion)
			}
		})
	}
}

func TestBuildTrapDeterminismAndScale(t *testing.T) {
	spec := TrapSpec{
		Type:          TrapTypeFlameGrate,
		Theme:         TrapThemeTemple,
		Armed:         0.75,
		ArmedExplicit: true,
		Scale:         1.0,
		Seed:          42,
	}
	scA, stA, err := BuildTrap(spec)
	if err != nil {
		t.Fatalf("BuildTrap A: %v", err)
	}
	scB, stB, err := BuildTrap(spec)
	if err != nil {
		t.Fatalf("BuildTrap B: %v", err)
	}
	glbA, _, err := ExportTrapGLB(scA, stA)
	if err != nil {
		t.Fatalf("ExportTrapGLB A: %v", err)
	}
	glbB, _, err := ExportTrapGLB(scB, stB)
	if err != nil {
		t.Fatalf("ExportTrapGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("trap GLB export is not deterministic")
	}

	spec2 := spec
	spec2.Scale = 2.0
	_, st2, err := BuildTrap(spec2)
	if err != nil {
		t.Fatalf("BuildTrap scale=2: %v", err)
	}
	span1 := stA.Bounds.Max[0] - stA.Bounds.Min[0]
	span2 := st2.Bounds.Max[0] - st2.Bounds.Min[0]
	if math.Abs(span2-2*span1) > 1e-4 {
		t.Errorf("expected 2x X span: got %.4f vs 2*%.4f", span2, span1)
	}
}

func TestBuildTrapValidationErrors(t *testing.T) {
	cases := []TrapSpec{
		{Type: "unknown-trap"},
		{Type: TrapTypeSpikeTrap, Theme: "unknown-theme"},
		{Type: TrapTypeSpikeTrap, Armed: -0.1, ArmedExplicit: true},
		{Type: TrapTypeSpikeTrap, Armed: 1.5, ArmedExplicit: true},
		{Type: TrapTypeSpikeTrap, Scale: -1.0},
	}
	for i, tc := range cases {
		if _, _, err := BuildTrap(tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
