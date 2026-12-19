package scenewaterbody

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestTurretGenAllTypesAndGLBHierarchy(t *testing.T) {
	types := TurretTypes()
	if len(types) != 6 {
		t.Fatalf("expected 6 turret types, got %d: %v", len(types), types)
	}

	wantSockets := map[string][]string{
		TurretTypeGunTurret:       {"socket_muzzle_l", "socket_muzzle_r"},
		TurretTypeMissilePod:      {"socket_muzzle"},
		TurretTypeRadarDish:       {"socket_muzzle"},
		TurretTypeShieldGenerator: {"socket_vfx_core"},
		TurretTypeLaserPylon:      {"socket_muzzle"},
		TurretTypeFlakCannon:      {"socket_muzzle_tl", "socket_muzzle_tr", "socket_muzzle_bl", "socket_muzzle_br"},
	}

	for _, tType := range types {
		t.Run(tType, func(t *testing.T) {
			sc, stats, err := BuildTurret(TurretSpec{Type: tType, Theme: TurretThemeMilitary, Seed: 1})
			if err != nil {
				t.Fatalf("BuildTurret(%s): %v", tType, err)
			}
			if stats.Type != tType || stats.Theme != TurretThemeMilitary {
				t.Fatalf("unexpected type/theme: %+v", stats)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry: %+v", stats)
			}
			if !stats.HasTangents {
				t.Fatalf("expected glTF tangents on %s", tType)
			}
			if len(sc.Built.Drawables) != 3 {
				t.Fatalf("expected 3 articulated drawables (base/yaw/pitch), got %d", len(sc.Built.Drawables))
			}

			// Every turret rests flush on Y = 0 at rest pose and has positive height.
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s MinY = %.6f, want 0", tType, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.8 {
				t.Errorf("%s MaxY = %.6f, expected positive height", tType, stats.Bounds.Max[1])
			}
			// Symmetric across X = 0 at yaw = 0, pitch = 0.
			cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
			if math.Abs(cx) > 1e-2 {
				t.Errorf("%s X center = %.6f (min=%.5f, max=%.5f), want symmetric across X=0", tType, cx, stats.Bounds.Min[0], stats.Bounds.Max[0])
			}

			// Verify unit normals, UVs, and tangents on all drawables and parts.
			for _, d := range sc.Built.Drawables {
				for pi, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d normals count mismatch", d.Object, pi)
					}
					if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d UVs count mismatch", d.Object, pi)
					}
					if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d tangents count mismatch", d.Object, pi)
					}
					for vi, n := range p.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %d normal %d not unit length: %.6f", d.Object, pi, vi, nLen)
						}
					}
				}
			}

			// Verify sockets list matches expected.
			gotSockNames := make([]string, len(stats.Sockets))
			for i, s := range stats.Sockets {
				gotSockNames[i] = s.Name
			}
			if !slices.Equal(gotSockNames, wantSockets[tType]) {
				t.Fatalf("sockets = %v, want %v", gotSockNames, wantSockets[tType])
			}

			// Export to GLB and parse back to verify the glTF node hierarchy!
			glb, report, err := ExportTurretGLB(sc, stats)
			if err != nil {
				t.Fatalf("ExportTurretGLB(%s): %v", tType, err)
			}
			if len(glb) == 0 || report.Nodes != 3+len(wantSockets[tType]) {
				t.Fatalf("unexpected GLB export report: bytes=%d report=%+v", len(glb), report)
			}

			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tType, err)
			}
			nodeByName := make(map[string]int, len(doc.Nodes))
			for i, n := range doc.Nodes {
				nodeByName[n.Name] = i
			}

			baseIdx, okBase := nodeByName["turret_base"]
			yawIdx, okYaw := nodeByName["turret_yaw"]
			pitchIdx, okPitch := nodeByName["turret_pitch"]
			if !okBase || !okYaw || !okPitch {
				t.Fatalf("missing articulated nodes in GLB: base=%v yaw=%v pitch=%v (nodes=%d)", okBase, okYaw, okPitch, len(doc.Nodes))
			}

			// Verify parent -> child links: turret_base -> turret_yaw -> turret_pitch -> socket_*.
			if !slices.Contains(doc.Nodes[baseIdx].Children, yawIdx) {
				t.Fatalf("turret_yaw (%d) is not a child of turret_base (%d): children=%v", yawIdx, baseIdx, doc.Nodes[baseIdx].Children)
			}
			if !slices.Contains(doc.Nodes[yawIdx].Children, pitchIdx) {
				t.Fatalf("turret_pitch (%d) is not a child of turret_yaw (%d): children=%v", pitchIdx, yawIdx, doc.Nodes[yawIdx].Children)
			}
			if doc.Nodes[baseIdx].Mesh < 0 || doc.Nodes[yawIdx].Mesh < 0 || doc.Nodes[pitchIdx].Mesh < 0 {
				t.Fatalf("expected mesh on base, yaw, and pitch nodes")
			}

			for _, wantSock := range wantSockets[tType] {
				sIdx, ok := nodeByName[wantSock]
				if !ok {
					t.Fatalf("missing socket node %q in GLB", wantSock)
				}
				if !slices.Contains(doc.Nodes[pitchIdx].Children, sIdx) {
					t.Fatalf("socket %q (%d) is not a child of turret_pitch (%d): children=%v", wantSock, sIdx, pitchIdx, doc.Nodes[pitchIdx].Children)
				}
				if doc.Nodes[sIdx].Mesh >= 0 {
					t.Fatalf("socket %q should be an empty node (Mesh < 0), got %d", wantSock, doc.Nodes[sIdx].Mesh)
				}
			}
		})
	}
}

func TestTurretGenAllThemes(t *testing.T) {
	themes := TurretThemes()
	if len(themes) != 5 {
		t.Fatalf("expected 5 turret themes, got %d: %v", len(themes), themes)
	}

	armorColors := make(map[math3d.Vec4]string)
	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			sc, stats, err := BuildTurret(TurretSpec{
				Type:  TurretTypeGunTurret,
				Theme: theme,
				Seed:  1,
			})
			if err != nil {
				t.Fatalf("BuildTurret theme %s: %v", theme, err)
			}
			if stats.Theme != theme {
				t.Fatalf("stats.Theme = %q, want %q", stats.Theme, theme)
			}
			glb, _, err := ExportTurretGLB(sc, stats)
			if err != nil {
				t.Fatalf("ExportTurretGLB theme %s: %v", theme, err)
			}
			if len(glb) == 0 {
				t.Fatalf("empty GLB for theme %s", theme)
			}
			// Find armor material base color and ensure every theme has a distinct armor color.
			var armorCol math3d.Vec4
			found := false
			for _, p := range sc.Built.Drawables[0].Parts {
				if p.Material.Name == "armor" {
					armorCol = p.Material.BaseColor
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("theme %s missing armor material", theme)
			}
			if prev, dup := armorColors[armorCol]; dup {
				t.Errorf("theme %s shares identical armor BaseColor with %s", theme, prev)
			}
			armorColors[armorCol] = theme
		})
	}
}

func TestTurretGenYawAndPitchRotations(t *testing.T) {
	// Compare rest pose (0, 0) against aimed poses: yaw=+90 deg, pitch=+30 deg.
	_, restStats, err := BuildTurret(TurretSpec{
		Type: TurretTypeMissilePod,
		Seed: 1,
	})
	if err != nil {
		t.Fatalf("BuildTurret rest: %v", err)
	}
	scYaw, yawStats, err := BuildTurret(TurretSpec{
		Type:   TurretTypeMissilePod,
		YawDeg: 90,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("BuildTurret yaw 90: %v", err)
	}
	scPitch, pitchStats, err := BuildTurret(TurretSpec{
		Type:     TurretTypeMissilePod,
		PitchDeg: 30,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("BuildTurret pitch 30: %v", err)
	}

	restMuzzle := restStats.Sockets[0].WorldPosition
	yawMuzzle := yawStats.Sockets[0].WorldPosition
	pitchMuzzle := pitchStats.Sockets[0].WorldPosition

	// At rest, missile-pod muzzle sits on +Z (X ~= 0, Z > 0).
	if math.Abs(restMuzzle[0]) > 1e-4 || restMuzzle[2] <= 0.3 {
		t.Fatalf("rest muzzle expected on +Z, got %v", restMuzzle)
	}
	// At yaw = +90 deg around +Y, +Z rotates to +X (X ~= restMuzzle.Z, Z ~= 0, Y unchanged).
	if math.Abs(yawMuzzle[0]-restMuzzle[2]) > 1e-3 || math.Abs(yawMuzzle[2]) > 1e-3 || math.Abs(yawMuzzle[1]-restMuzzle[1]) > 1e-3 {
		t.Fatalf("yaw=90 muzzle = %v, want (~%.4f, ~%.4f, ~0)", yawMuzzle, restMuzzle[2], restMuzzle[1])
	}
	// At pitch = +30 deg, barrel elevates upward (+Y increases, +Z decreases by cos(30)).
	if pitchMuzzle[1] <= restMuzzle[1]+0.1 {
		t.Fatalf("pitch=+30 should elevate muzzle Y above rest: rest=%v pitch=%v", restMuzzle, pitchMuzzle)
	}
	if pitchMuzzle[2] >= restMuzzle[2] {
		t.Fatalf("pitch=+30 should shorten horizontal Z projection: rest=%v pitch=%v", restMuzzle, pitchMuzzle)
	}

	// Verify GLB round-trip preserves the quaternion rotations on turret_yaw and turret_pitch.
	glbYaw, _, err := ExportTurretGLB(scYaw, yawStats)
	if err != nil {
		t.Fatalf("ExportTurretGLB yaw: %v", err)
	}
	docYaw, err := gltf.Load(glbYaw, nil)
	if err != nil {
		t.Fatalf("gltf.Load yaw: %v", err)
	}
	foundYawRot := false
	for _, n := range docYaw.Nodes {
		if n.Name == "turret_yaw" {
			wantQ := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(90*math.Pi/180))
			if !n.Rotation.ApproxEqual(wantQ, 1e-4) {
				t.Fatalf("GLB turret_yaw rotation = %v, want %v", n.Rotation, wantQ)
			}
			foundYawRot = true
		}
	}
	if !foundYawRot {
		t.Fatalf("turret_yaw not found in GLB")
	}

	glbPitch, _, err := ExportTurretGLB(scPitch, pitchStats)
	if err != nil {
		t.Fatalf("ExportTurretGLB pitch: %v", err)
	}
	docPitch, err := gltf.Load(glbPitch, nil)
	if err != nil {
		t.Fatalf("gltf.Load pitch: %v", err)
	}
	foundPitchRot := false
	for _, n := range docPitch.Nodes {
		if n.Name == "turret_pitch" {
			wantQ := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(-30*math.Pi/180))
			if !n.Rotation.ApproxEqual(wantQ, 1e-4) {
				t.Fatalf("GLB turret_pitch rotation = %v, want %v", n.Rotation, wantQ)
			}
			foundPitchRot = true
		}
	}
	if !foundPitchRot {
		t.Fatalf("turret_pitch not found in GLB")
	}
}

func TestTurretGenDeterminismAndValidation(t *testing.T) {
	spec := TurretSpec{
		Type:     TurretTypeFlakCannon,
		Theme:    TurretThemeStealth,
		YawDeg:   -45,
		PitchDeg: 22.5,
		Scale:    1.25,
		Seed:     42,
	}
	sc1, st1, err := BuildTurret(spec)
	if err != nil {
		t.Fatalf("BuildTurret 1: %v", err)
	}
	sc2, st2, err := BuildTurret(spec)
	if err != nil {
		t.Fatalf("BuildTurret 2: %v", err)
	}
	if st1.Vertices != st2.Vertices || st1.Triangles != st2.Triangles || st1.Bounds != st2.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", st1, st2)
	}
	glb1, _, err := ExportTurretGLB(sc1, st1)
	if err != nil {
		t.Fatalf("ExportTurretGLB 1: %v", err)
	}
	glb2, _, err := ExportTurretGLB(sc2, st2)
	if err != nil {
		t.Fatalf("ExportTurretGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("expected byte-identical GLB outputs")
	}

	// Validation errors.
	badSpecs := []TurretSpec{
		{Type: "unknown"},
		{Type: TurretTypeGunTurret, Theme: "neon"},
		{Type: TurretTypeGunTurret, Scale: -1},
		{Type: TurretTypeGunTurret, Scale: math.NaN()},
		{Type: TurretTypeGunTurret, YawDeg: math.Inf(1)},
		{Type: TurretTypeGunTurret, PitchDeg: math.NaN()},
	}
	for _, bs := range badSpecs {
		if _, _, err := BuildTurret(bs); err == nil {
			t.Errorf("expected error for invalid spec %+v", bs)
		}
	}
}
