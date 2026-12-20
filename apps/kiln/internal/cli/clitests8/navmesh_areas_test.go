package clitests8

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/navarea"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind3d"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind3d/navbake3d"
)

// navAreaTestGLB writes a 12 x 8 m level of 1 m cells in one node, one primitive per material: Stone pads at both ends of the bottom row, a Grass strip between them, and a Road loop round a Water pool that joins the pads the long way.
func navAreaTestGLB(t *testing.T, dir string) string {
	t.Helper()
	mats := []string{"Stone_Pad", "Grass_Field", "Road_Asphalt", "Water_Pool"}
	cellMat := func(x, z int) int {
		switch {
		case z < 2 && (x < 2 || x >= 10):
			return 0
		case z < 2:
			return 1
		case z >= 6 || x < 2 || x >= 10:
			return 2
		}
		return 3
	}
	var pos []float32
	for x := 0; x <= 12; x++ {
		for z := 0; z <= 8; z++ {
			pos = append(pos, float32(x), 0, float32(z))
		}
	}
	vi := func(x, z int) uint32 { return uint32(x*9 + z) }
	idx := make([][]uint32, len(mats))
	for x := range 12 {
		for z := range 8 {
			m := cellMat(x, z)
			idx[m] = append(idx[m], vi(x, z), vi(x, z+1), vi(x+1, z+1), vi(x, z), vi(x+1, z+1), vi(x+1, z))
		}
	}
	var bin []byte
	for _, f := range pos {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(f))
	}
	views := []any{map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": len(bin)}}
	accessors := []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": len(pos) / 3, "type": "VEC3", "min": []float32{0, 0, 0}, "max": []float32{12, 0, 8}}}
	var prims []any
	materials := make([]any, len(mats))
	for m, name := range mats {
		materials[m] = map[string]any{"name": name}
		off := len(bin)
		for _, i := range idx[m] {
			bin = binary.LittleEndian.AppendUint32(bin, i)
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": len(bin) - off})
		accessors = append(accessors, map[string]any{"bufferView": len(views) - 1, "componentType": 5125, "count": len(idx[m]), "type": "SCALAR"})
		prims = append(prims, map[string]any{"attributes": map[string]any{"POSITION": 0}, "indices": len(accessors) - 1, "material": m})
	}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []any{map[string]any{"nodes": []int{0}}},
		"nodes":       []any{map[string]any{"name": "Level", "mesh": 0}},
		"meshes":      []any{map[string]any{"primitives": prims}},
		"materials":   materials,
		"accessors":   accessors,
		"bufferViews": views,
		"buffers":     []any{map[string]any{"byteLength": len(bin)}},
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	var glb []byte
	glb = binary.LittleEndian.AppendUint32(glb, 0x46546C67)
	glb = binary.LittleEndian.AppendUint32(glb, 2)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(12+8+len(jb)+8+len(bin)))
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(jb)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x4E4F534A)
	glb = append(glb, jb...)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(bin)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x004E4942)
	glb = append(glb, bin...)
	p := filepath.Join(dir, "yard.glb")
	if err := os.WriteFile(p, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func runNavmeshAreas(t *testing.T, args ...string) clipose.NavmeshResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"navmesh"}, append(args, "-json")...), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("navmesh %v: exit %d\n%s%s", args, code, stdout.String(), stderr.String())
	}
	var res clipose.NavmeshResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func navPathAreaTypes(nm *scenescatter.NavMeshData, p scenescatter.NavPath) []string {
	var out []string
	for _, id := range p.PolyIDs {
		if a := nm.Polys[id].AreaType; !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	slices.Sort(out)
	return out
}

func TestNavMeshAreasCLI(t *testing.T) {
	dir := t.TempDir()
	level := navAreaTestGLB(t, dir)
	tagged := filepath.Join(dir, "tagged", "yard.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"surfacetype", level, "-auto", "-o", tagged}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("surfacetype: exit %d\n%s%s", code, stdout.String(), stderr.String())
	}
	start, goal := [3]float64{1, 0, 1}, [3]float64{11, 0, 1}

	plain := runNavmeshAreas(t, tagged)
	if plain.Materials != nil || plain.NavMesh.Areas != nil || plain.NavMesh.Polys[0].AreaType != "" || math.Abs(plain.TotalArea-96) > 1e-6 {
		t.Errorf("without area flags: materials %v, areas %v, %v m^2", plain.Materials, plain.NavMesh.Areas, plain.TotalArea)
	}

	res := runNavmeshAreas(t, tagged, "-areas")
	want := map[string][2]string{"Stone_Pad": {"stone", "walk"}, "Grass_Field": {"grass", "walk"}, "Road_Asphalt": {"concrete", "road"}, "Water_Pool": {"water", "unwalkable"}}
	if len(res.Materials) != len(want) {
		t.Fatalf("materials %+v", res.Materials)
	}
	for _, m := range res.Materials {
		if w := want[m.Name]; m.Surface != w[0] || m.Area != w[1] || m.From != "tag" {
			t.Errorf("material %+v, want surface %s area %s from the surfacetype tag", m, w[0], w[1])
		}
	}
	nm := res.NavMesh
	if nm.Stats.AreaExcluded != 64 || math.Abs(nm.TotalArea-64) > 1e-6 {
		t.Errorf("water: %d triangles excluded, %v m^2 walkable; want 64 and 64", nm.Stats.AreaExcluded, nm.TotalArea)
	}
	if p := nm.FindPath(start, goal); !p.Found || !slices.Equal(navPathAreaTypes(nm, p), []string{"walk"}) {
		t.Errorf("default costs: path over %v, want the grass", navPathAreaTypes(nm, p))
	}

	out := filepath.Join(dir, "nav", "yard.json")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	cheap := runNavmeshAreas(t, tagged, "-area-cost", "road=0.25", "-agent-radius", "0.3", "-o", out, "-engine", "godot,unity,unreal,nsgo")
	nm = cheap.NavMesh
	if nm.AgentRadius != 0.3 || nm.Areas[1].Name != "road" || nm.Areas[1].Cost != 0.25 {
		t.Errorf("agent radius %v, areas %+v", nm.AgentRadius, nm.Areas)
	}
	p := nm.FindPath(start, goal)
	if !p.Found || !slices.Contains(navPathAreaTypes(nm, p), "road") {
		t.Errorf("road at 0.25: path over %v, want the road loop", navPathAreaTypes(nm, p))
	}
	for _, w := range p.Waypoints {
		if w[0] < 0.3-1e-6 || w[0] > 11.7+1e-6 || w[2] < 0.3-1e-6 || w[2] > 7.7+1e-6 {
			t.Errorf("waypoint %v within the agent radius of the level's edge", w)
		}
	}
	for _, name := range []string{"yard.json", "yard.navmesh.tres", "yard.navmesh.tscn", "yard.navmesh.unity.json", "yard.navmesh.unity.cs", "yard.navmesh.unreal.json", "yard.navmesh.unreal.py", "yard.navmesh.yaml", "yard.navmesh.areas.json", "yard.navmesh.scene.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, "nav", name)); err != nil {
			t.Error(err)
		}
	}
	if len(cheap.Written) != 9 {
		t.Errorf("written %v", cheap.Written)
	}
	tres, err := os.ReadFile(filepath.Join(dir, "nav", "yard.navmesh.tres"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(tres), "PackedInt32Array("); got != len(nm.Polys) {
		t.Errorf("godot resource has %d polygons, want %d", got, len(nm.Polys))
	}

	// NSGo Game loads the mesh with its own navbake3d and finds the road loop too, with the areas file's costs in its filter.
	raw, err := os.ReadFile(filepath.Join(dir, "nav", "yard.navmesh.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	nf, err := navbake3d.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	rt := nf.Meshes[0].NavMesh()
	var areas navarea.NSGoAreas
	aj, err := os.ReadFile(filepath.Join(dir, "nav", "yard.navmesh.areas.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(aj, &areas); err != nil || len(areas.PolygonAreas) != rt.PolygonCount() {
		t.Fatalf("areas file: %v, %d areas for %d polygons", err, len(areas.PolygonAreas), rt.PolygonCount())
	}
	for i, id := range areas.PolygonAreas {
		rt.SetPolygonArea(i, pathfind3d.NavArea(id))
	}
	filter := pathfind3d.DefaultNavFilter()
	for _, a := range areas.Areas {
		filter.SetAreaCost(pathfind3d.NavArea(a.ID), a.Cost)
	}
	v := func(p [3]float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	np, ok := rt.FindPathWithFilter(v(start), v(goal), filter)
	if !ok {
		t.Fatal("NSGo Game found no path")
	}
	nl := 0.0
	for i := 1; i < len(np); i++ {
		nl += float64(np[i].Dist(np[i-1]))
	}
	if np[0].Dist(v(p.Waypoints[0])) > 1e-3 || np[len(np)-1].Dist(v(p.Waypoints[len(p.Waypoints)-1])) > 1e-3 || nl > p.Length+1e-3 || nl < 0.85*p.Length {
		t.Errorf("NSGo Game's path %v (%.3f m), kiln's %v (%.3f m)", np, nl, p.Waypoints, p.Length)
	}
	if !slices.ContainsFunc(cheap.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeNavmeshNSGo }) {
		t.Errorf("no navmesh-nsgo diagnostic about the areas file: %+v", cheap.Diagnostics)
	}

	wade := runNavmeshAreas(t, tagged, "-area-map", "water*=water")
	if wade.NavMesh.Stats.AreaExcluded != 0 || math.Abs(wade.TotalArea-96) > 1e-6 || wade.Materials[3].Area != "water" || wade.Materials[3].From != "map" {
		t.Errorf("wading: %d excluded, %v m^2, %+v", wade.NavMesh.Stats.AreaExcluded, wade.TotalArea, wade.Materials[3])
	}

	again := runNavmeshAreas(t, tagged, "-area-cost", "road=0.25", "-agent-radius", "0.3")
	a, _ := json.Marshal(again.NavMesh)
	b, _ := json.Marshal(cheap.NavMesh)
	if !bytes.Equal(a, b) {
		t.Error("the same flags gave a different mesh")
	}
}

func TestNavMeshAreasCLIUsage(t *testing.T) {
	dir := t.TempDir()
	level := navAreaTestGLB(t, dir)
	for _, args := range [][]string{
		{level, "-area-cost", "road"},
		{level, "-area-cost", "swamp=2"},
		{level, "-area-map", "Road*"},
		{level, "-agent-radius", "-1"},
		{level, "-engine", "cryengine", "-o", filepath.Join(dir, "n.json")},
		{level, "-engine", "godot"},
		{level, "-engine", "unreal", "-o", filepath.Join(dir, "n.json")},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"navmesh"}, args...), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("navmesh %v: exit %d, want usage\n%s", args, code, stderr.String())
		}
	}
}
