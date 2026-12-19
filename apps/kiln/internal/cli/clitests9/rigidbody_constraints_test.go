package clitests9

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

// rigidWallScene is a column of three touching blocks, a block far off to the side and a ball thrown at the column.
const rigidWallScene = `version: 4
name: Wall
layers:
  - name: main
    objects:
      - id: b1
        "y": 0.5
        mesh: box
      - id: b2
        "y": 1.505
        mesh: box
      - id: b3
        "y": 2.51
        mesh: box
      - id: lone
        x: 6
        "y": 0.5
        mesh: box
      - id: ball
        x: -3
        "y": 2.5
        mesh: sphere
`

func TestRigidbodyConnectBreaksOnlyWhenHit(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "wall.scene.yaml")
	clitest2.WriteFile(t, scenePath, rigidWallScene)
	still := clitest3.WriteRigidBodies(t, dir, "bodies:\n  - match: ball\n    type: none\n")
	thrown := clitest3.WriteRigidBodies(t, dir, "bodies:\n  - match: ball\n    shape: sphere\n    mass: 50\n    velocity: [12, 0, 0]\n")

	held := clitest4.RunRigidbody(t, scenePath, "-bodies", still, "-ground", "-frames", "36", "-connect", "fixed", "-connect-threshold", "2", "-o", filepath.Join(dir, "held.glb"))
	if len(held.Constraints) != 2 || held.Broken != 0 || held.Breaks != nil {
		t.Fatalf("want the column's 2 links held, got %+v broken %d", held.Constraints, held.Broken)
	}
	for _, c := range held.Constraints {
		if c.Type != "fixed" || c.Threshold != 2 || strings.Contains(c.A+c.B, "lone") {
			t.Fatalf("unexpected link %+v", c)
		}
	}

	hit := clitest4.RunRigidbody(t, scenePath, "-bodies", thrown, "-ground", "-frames", "36", "-connect", "fixed", "-connect-threshold", "2", "-o", filepath.Join(dir, "hit.glb"))
	if hit.Broken == 0 || len(hit.Breaks) == 0 || hit.Breaks[0].Count != len(hit.Breaks[0].Constraints) {
		t.Fatalf("the ball should break the column: %+v %+v", hit.Constraints, hit.Breaks)
	}
	for _, i := range hit.Breaks[0].Constraints {
		if hit.Constraints[i].BrokeAt != hit.Breaks[0].Frame {
			t.Fatalf("constraint %d reports frame %d, breaks list %d", i, hit.Constraints[i].BrokeAt, hit.Breaks[0].Frame)
		}
	}

	code, stdout, _ := clitest1.RunCapture(t, "rigidbody", scenePath, "-bodies", thrown, "-ground", "-frames", "36", "-connect", "fixed", "-connect-threshold", "2", "-o", filepath.Join(dir, "text.glb"))
	if code != clicore.ExitOK || !strings.Contains(stdout, "2 constraints, ") || !strings.Contains(stdout, "broke: connect[") {
		t.Fatalf("text report lacks the constraints: %d %s", code, stdout)
	}
}

func TestRigidbodyConstraintsFileAndEmptyListKeepsBytes(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "drop.scene.yaml")
	clitest2.WriteFile(t, scenePath, clitest3.RigidDropScene)
	plain := clitest3.WriteRigidBodies(t, dir, "bodies:\n  - match: floor\n    type: passive\n")
	empty := clitest3.WriteRigidBodies(t, dir, "bodies:\n  - match: floor\n    type: passive\nconstraints: []\n")
	a, b := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
	da := clitest4.RunRigidbody(t, scenePath, "-bodies", plain, "-frames", "24", "-o", a)
	db := clitest4.RunRigidbody(t, scenePath, "-bodies", empty, "-frames", "24", "-o", b)
	ra, _ := os.ReadFile(a)
	rb, _ := os.ReadFile(b)
	if !bytes.Equal(ra, rb) || da.Constraints != nil || db.Constraints != nil {
		t.Fatal("an empty constraints list changed the bake")
	}

	hinged := clitest3.WriteRigidBodies(t, dir, "bodies:\n  - match: floor\n    type: passive\nconstraints:\n  - {name: lid, a: floor, b: crate, type: hinge, pivot: [0, 2, 0.5], axis: [1, 0, 0], angle: [-0.5, 0.5], breakable: true, threshold: 1000}\n")
	doc := clitest4.RunRigidbody(t, scenePath, "-bodies", hinged, "-frames", "24", "-o", filepath.Join(dir, "c.glb"))
	if len(doc.Constraints) != 1 || doc.Constraints[0].Name != "lid" || doc.Constraints[0].A != "floor" || doc.Constraints[0].Threshold != 1000 || doc.Broken != 0 {
		t.Fatalf("unexpected constraint report %+v", doc.Constraints)
	}
}

func TestRigidbodyConstraintUsageErrors(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "drop.scene.yaml")
	clitest2.WriteFile(t, scenePath, clitest3.RigidDropScene)
	badType := clitest3.WriteRigidBodies(t, dir, "constraints:\n  - {a: floor, b: crate, type: rope}\n")
	badField := clitest3.WriteRigidBodies(t, dir, "constraints:\n  - {a: floor, b: crate, type: fixed, angle: [0, 1]}\n")
	for _, args := range [][]string{
		{"rigidbody", scenePath, "-connect", "glue"},
		{"rigidbody", scenePath, "-connect-threshold", "5"},
		{"rigidbody", scenePath, "-connect-pattern", "nearest"},
		{"rigidbody", scenePath, "-connect", "fixed", "-connect-pattern", "chain"},
		{"rigidbody", scenePath, "-connect", "fixed", "-connect-threshold", "-1"},
		{"rigidbody", scenePath, "-connect", "fixed", "-connect-tolerance", "-0.1"},
		{"rigidbody", scenePath, "-bodies", badType},
		{"rigidbody", scenePath, "-bodies", badField},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: want exit %d, got %d", args, clicore.ExitUsage, code)
		}
	}
	unmatched := clitest3.WriteRigidBodies(t, dir, "constraints:\n  - {a: floor, b: nothing, type: fixed}\n")
	if code, _, stderr := clitest1.RunCapture(t, "rigidbody", scenePath, "-bodies", unmatched, "-frames", "2", "-o", filepath.Join(dir, "x.glb")); code == clicore.ExitOK || !strings.Contains(stderr, "matches no rigid body") {
		t.Fatalf("want an unmatched constraint glob to fail, got %d %s", code, stderr)
	}
}
