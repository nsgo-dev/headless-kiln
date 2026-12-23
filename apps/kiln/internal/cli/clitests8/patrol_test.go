package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/patrolnsgo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind3d/navbake3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestPatrolCLISceneYAMLAndGLBOutputs(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "tactical_arena.scene.yaml")
	// Combat arena with:
	// - Main floor [0,17] x [-0.5,0] x [0,8]
	// - Partition wall at x=[8,9] with doorway z=[3,5] (choke point)
	// - Waist-high crate at x=[3,5], z=[3,5], y=[0,1.0] (low-cover)
	// - Tall wall at x=[12,13], z=[2.5,5.5], y=[0,2.5] (high-cover)
	// - Elevated balcony at x=[0,2.5], z=[0,8], y=[2.7,3.0] (vantage)
	yaml := strings.Join([]string{
		"version: 4",
		"name: tactical_arena",
		"layers:",
		"  - name: main",
		"    objects:",
		"      - id: floor",
		"        mesh: box",
		"        x: 8.5",
		"        \"y\": -0.25",
		"        posZ: 4.0",
		"        scaleX: 17.0",
		"        scaleY: 0.5",
		"        scaleZ: 8.0",
		"      - id: part_north",
		"        mesh: box",
		"        x: 8.5",
		"        \"y\": 1.5",
		"        posZ: 1.5",
		"        scaleX: 1.0",
		"        scaleY: 3.0",
		"        scaleZ: 3.0",
		"      - id: part_south",
		"        mesh: box",
		"        x: 8.5",
		"        \"y\": 1.5",
		"        posZ: 6.5",
		"        scaleX: 1.0",
		"        scaleY: 3.0",
		"        scaleZ: 3.0",
		"      - id: low_crate",
		"        mesh: box",
		"        x: 4.0",
		"        \"y\": 0.5",
		"        posZ: 4.0",
		"        scaleX: 2.0",
		"        scaleY: 1.0",
		"        scaleZ: 2.0",
		"      - id: high_wall",
		"        mesh: box",
		"        x: 12.5",
		"        \"y\": 1.25",
		"        posZ: 4.0",
		"        scaleX: 1.0",
		"        scaleY: 2.5",
		"        scaleZ: 3.0",
		"      - id: balcony",
		"        mesh: box",
		"        x: 1.25",
		"        \"y\": 2.85",
		"        posZ: 4.0",
		"        scaleX: 2.5",
		"        scaleY: 0.3",
		"        scaleZ: 8.0",
		"",
	}, "\n")
	if err := os.WriteFile(scenePath, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}

	outJSON := filepath.Join(dir, "tactical.json")
	dbgGLB := filepath.Join(dir, "tactical_debug.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"patrol", scenePath,
		"-cell-size", "0.5",
		"-max-slope", "45",
		"-agent-height", "1.8",
		"-waypoint-spacing", "2.5",
		"-o", outJSON,
		"-debug-mesh", dbgGLB,
		"-engine", "nsgo",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("Run exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.PatrolResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal stdout json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "patrol" {
		t.Fatalf("unexpected envelope: %+v", doc.JSONResult)
	}
	if doc.Stats.LowCoverCount == 0 || doc.Stats.HighCoverCount == 0 {
		t.Fatalf("expected both low and high cover, got stats=%+v", doc.Stats)
	}
	if doc.VantagePoints == 0 {
		t.Fatalf("expected vantage points > 0")
	}
	if doc.ChokePoints == 0 {
		t.Fatalf("expected choke points > 0")
	}
	if doc.Stats.ClosedLoopCount == 0 {
		t.Fatalf("expected closed patrol loop > 0, got stats=%+v", doc.Stats)
	}

	// Verify tactical.json parses cleanly.
	raw, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read tactical.json: %v", err)
	}
	var parsed scenelighting.TacticalAIData
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal tactical.json: %v", err)
	}
	if len(parsed.CoverPoints) != doc.CoverPoints || len(parsed.VantagePoints) != doc.VantagePoints ||
		len(parsed.ChokePoints) != doc.ChokePoints || len(parsed.PatrolRoutes) != doc.PatrolRoutes {
		t.Fatalf("tactical.json counts mismatch stdout report")
	}

	// Verify the NSGo Game scene holds every cover point and a guard per patrol route.
	if want := filepath.Join(dir, "tactical_arena.patrol.scene.yaml"); doc.Scene != want {
		t.Fatalf("scene = %q, want %q", doc.Scene, want)
	}
	sceneData, err := os.ReadFile(doc.Scene)
	if err != nil {
		t.Fatal(err)
	}
	ns, err := sceneformat.ParseWith(sceneData, sceneformat.ParseOptions{Components: patrolnsgo.Registry()})
	if err != nil {
		t.Fatalf("parse %s: %v", doc.Scene, err)
	}
	if cps, err := sceneformat.ExtractCoverPoints3D(ns); err != nil || len(cps) != doc.CoverPoints {
		t.Fatalf("%d cover points in the scene (%v), want %d", len(cps), err, doc.CoverPoints)
	}
	if n := bytes.Count(sceneData, []byte("path_agent:")); n != doc.PatrolRoutes {
		t.Fatalf("%d guards for %d patrol routes", n, doc.PatrolRoutes)
	}
	// The guards walk the navigation mesh the scene names, beside it.
	if want := filepath.Join(dir, ns.NavMesh); ns.NavMesh != "tactical_arena.patrol.navmesh.yaml" || doc.NavMesh != want {
		t.Fatalf("navMesh %q, report %q, want %q", ns.NavMesh, doc.NavMesh, want)
	}
	if _, err := navbake3d.LoadFS(os.DirFS(dir), ns.NavMesh); err != nil {
		t.Fatal(err)
	}

	// Verify tactical_debug.glb loads cleanly as a valid GLB.
	info, err := os.Stat(dbgGLB)
	if err != nil || info.Size() == 0 {
		t.Fatalf("debug GLB missing or empty: err=%v", err)
	}
	dbgSc, ds, _, err := clispatial.LoadModelFile(dbgGLB, clicore.ModelVars{})
	if err != nil || len(sceneclothedit3.WorldMeshes(dbgSc)) == 0 {
		t.Fatalf("loadModelFile(%s) failed: err=%v diags=%v", dbgGLB, err, ds)
	}

	// Verify GLB input works end-to-end (export scene to GLB first, then run kiln patrol on it).
	levelGLB := filepath.Join(dir, "arena.glb")
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"export", scenePath, "-o", levelGLB}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("export arena.glb failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"patrol", levelGLB, "-waypoint-spacing", "2.5", "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("patrol on GLB failed: exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var glbDoc clipose.PatrolResult
	if err := json.Unmarshal(stdout.Bytes(), &glbDoc); err != nil {
		t.Fatalf("unmarshal glb stdout json: %v", err)
	}
	if !glbDoc.OK || glbDoc.Stats.LowCoverCount == 0 || glbDoc.Stats.HighCoverCount == 0 ||
		glbDoc.VantagePoints == 0 || glbDoc.ChokePoints == 0 || glbDoc.Stats.ClosedLoopCount == 0 {
		t.Fatalf("GLB run unexpected result: %+v", glbDoc.Stats)
	}
}

func TestPatrolCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"patrol"},
		{"patrol", "a.glb", "-cell-size", "0"},
		{"patrol", "a.glb", "-max-slope", "90"},
		{"patrol", "a.glb", "-agent-height", "-1"},
		{"patrol", "a.glb", "-max-step", "-0.1"},
		{"patrol", "a.glb", "-waypoint-spacing", "0"},
		{"patrol", "a.glb", "-debug-mesh", "bad.obj"},
		{"patrol", "a.glb", "-engine", "unity"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
