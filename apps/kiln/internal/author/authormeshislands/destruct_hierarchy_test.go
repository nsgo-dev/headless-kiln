package authormeshislands

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// destructWall is a 2 m wide, 2 m tall, 0.2 m thick concrete slab standing on y = 0.
func destructWall(t *testing.T) *cadcore.PolyMesh {
	t.Helper()
	m, err := cadcore.Box(2, 2, 0.2)
	if err != nil {
		t.Fatal(err)
	}
	m.Translate(cadcore.Vec3{Y: 1})
	return m
}

func buildDestructWall(t *testing.T, exports ...string) *DestructKitResult {
	t.Helper()
	ground, err := ParseDestructAnchor("ground")
	if err != nil {
		t.Fatal(err)
	}
	kit, err := BuildDestructibleKit(destructWall(t), DestructKitOptions{
		Name:             "wall",
		Material:         "concrete",
		Seed:             3,
		Levels:           2,
		LevelPieces:      []int{8, 4},
		Anchor:           ground,
		Connectivity:     true,
		DamageThresholds: []float64{500, 50},
		Exports:          exports,
	})
	if err != nil {
		t.Fatal(err)
	}
	return kit
}

// TestDestructHierarchyWall checks a two-level wall: chunk counts per level, parents whose children fill them, symmetric connected neighbours per level, and ground anchors passed down to children.
func TestDestructHierarchyWall(t *testing.T) {
	kit := buildDestructWall(t)
	m := kit.Manifest
	if m.Levels != 2 || len(m.LevelChunkCounts) != 2 || m.LevelChunkCounts[0] != 8 || m.LevelChunkCounts[1] != 32 {
		t.Fatalf("levels %d, counts %v; want 2 levels of 8 and 32", m.Levels, m.LevelChunkCounts)
	}
	if m.ChunkCount != 40 || len(m.Chunks) != 40 {
		t.Fatalf("chunk count %d (%d records), want 40", m.ChunkCount, len(m.Chunks))
	}
	byName := map[string]DestructChunkRecord{}
	for _, c := range m.Chunks {
		byName[c.Name] = c
	}
	childVol := map[string]float64{}
	for _, c := range m.Chunks {
		switch c.Level {
		case 1:
			if c.Parent != "" {
				t.Errorf("%s: level 1 with parent %q", c.Name, c.Parent)
			}
		case 2:
			p, ok := byName[c.Parent]
			if !ok || p.Level != 1 || !strings.HasPrefix(c.Name, c.Parent+"_") {
				t.Fatalf("%s: parent %q is not a level-1 chunk", c.Name, c.Parent)
			}
			for k := range 3 {
				if c.CenterOfMass[k] < p.AABBMin[k]-1e-6 || c.CenterOfMass[k] > p.AABBMax[k]+1e-6 {
					t.Errorf("%s: center of mass %v outside parent %s bounds", c.Name, c.CenterOfMass, p.Name)
				}
			}
			childVol[c.Parent] += c.Volume
		default:
			t.Fatalf("%s: level %d", c.Name, c.Level)
		}
		if c.Anchored == nil {
			t.Fatalf("%s: anchored not recorded", c.Name)
		}
	}
	var total float64
	for _, c := range m.Chunks {
		if c.Level != 1 {
			continue
		}
		total += c.Volume
		if math.Abs(childVol[c.Name]-c.Volume) > 1e-4*c.Volume {
			t.Errorf("%s: children volume %v, want %v", c.Name, childVol[c.Name], c.Volume)
		}
	}
	if math.Abs(total-0.8) > 1e-4 {
		t.Errorf("level-1 volume %v, want 0.8", total)
	}

	for level := 1; level <= 2; level++ {
		var names []string
		for _, c := range m.Chunks {
			if c.Level == level {
				names = append(names, c.Name)
			}
		}
		for _, n := range names {
			for _, nb := range byName[n].Neighbours {
				o, ok := byName[nb.ID]
				if !ok || o.Level != level {
					t.Fatalf("%s: neighbour %s is not on level %d", n, nb.ID, level)
				}
				back := false
				for _, r := range o.Neighbours {
					if r.ID == n && r.Area == nb.Area && r.BondStrength == nb.BondStrength {
						back = true
					}
				}
				if !back {
					t.Errorf("%s -> %s is not symmetric", n, nb.ID)
				}
				if nb.Area <= 0 || nb.BondStrength <= 0 {
					t.Errorf("%s -> %s: area %v strength %v", n, nb.ID, nb.Area, nb.BondStrength)
				}
				// Auto strength scales with area.
				if want := m.MaterialPreset.BreakThreshold * DestructBondStressPerThreshold * nb.Area; math.Abs(nb.BondStrength-want) > 1e-4*want {
					t.Errorf("%s -> %s: strength %v, want %v", n, nb.ID, nb.BondStrength, want)
				}
			}
		}
		seen := map[string]bool{names[0]: true}
		queue := []string{names[0]}
		for len(queue) > 0 {
			n := queue[0]
			queue = queue[1:]
			for _, nb := range byName[n].Neighbours {
				if !seen[nb.ID] {
					seen[nb.ID] = true
					queue = append(queue, nb.ID)
				}
			}
		}
		if len(seen) != len(names) {
			t.Errorf("level %d: %d of %d chunks connected", level, len(seen), len(names))
		}
	}

	anchored := 0
	for _, c := range m.Chunks {
		if c.Level == 1 {
			touches := c.AABBMin[1] <= 1e-6
			if *c.Anchored != touches {
				t.Errorf("%s: anchored %v, touches ground %v", c.Name, *c.Anchored, touches)
			}
			if touches {
				anchored++
			}
			continue
		}
		if *c.Anchored != *byName[c.Parent].Anchored {
			t.Errorf("%s: anchored %v, parent %v", c.Name, *c.Anchored, *byName[c.Parent].Anchored)
		}
	}
	if anchored == 0 || anchored == 8 {
		t.Errorf("%d of 8 level-1 chunks anchored", anchored)
	}
	if m.Anchor != "ground" || len(m.DamageThresholds) != 2 {
		t.Errorf("anchor %q, thresholds %v", m.Anchor, m.DamageThresholds)
	}

	// fractured.glb nests the levels under one root, and only the leaves draw.
	doc := parseHierarchyGLB(t, kit.FracturedGLB)
	parent := map[string]string{}
	meshes := map[string]bool{}
	for _, n := range doc.Nodes {
		for _, c := range n.Children {
			parent[doc.Nodes[c].Name] = n.Name
		}
		if n.Mesh != nil {
			meshes[n.Name] = true
		}
	}
	for _, c := range m.Chunks {
		want := c.Parent
		if want == "" {
			want = "wall"
		}
		if parent[c.Name] != want {
			t.Errorf("GLB node %s under %q, want %q", c.Name, parent[c.Name], want)
		}
		if meshes[c.Name] != (c.Level == 2) {
			t.Errorf("GLB node %s draws %v at level %d", c.Name, meshes[c.Name], c.Level)
		}
	}
}

type hierarchyGLB struct {
	Nodes []struct {
		Name     string `json:"name"`
		Mesh     *int   `json:"mesh"`
		Children []int  `json:"children"`
	} `json:"nodes"`
}

func parseHierarchyGLB(t *testing.T, glb []byte) hierarchyGLB {
	t.Helper()
	n := int(binary.LittleEndian.Uint32(glb[12:16]))
	var doc hierarchyGLB
	if err := json.Unmarshal(glb[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// TestDestructHierarchyDeterminism builds the wall twice, exports included.
func TestDestructHierarchyDeterminism(t *testing.T) {
	a := buildDestructWall(t, DestructExportEngines...)
	b := buildDestructWall(t, DestructExportEngines...)
	if !bytes.Equal(a.ManifestJSON, b.ManifestJSON) || !bytes.Equal(a.FracturedGLB, b.FracturedGLB) || len(a.Exports) != len(b.Exports) {
		t.Fatal("two builds differ")
	}
	for i := range a.Exports {
		if a.Exports[i].Name != b.Exports[i].Name || !bytes.Equal(a.Exports[i].Data, b.Exports[i].Data) {
			t.Errorf("export %s differs", a.Exports[i].Name)
		}
	}
}

// TestDestructLegacyManifestUnchanged holds the single-level manifest to the fields it had before levels existed.
func TestDestructLegacyManifestUnchanged(t *testing.T) {
	kit, err := BuildDestructibleKit(destructWall(t), DestructKitOptions{Name: "wall", Chunks: 6, Seed: 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"level", "parent", "anchored", "neighbours", "levels", "levelChunkCounts", "exportFiles", "bondStressPa"} {
		if bytes.Contains(kit.ManifestJSON, []byte(`"`+key+`"`)) {
			t.Errorf("legacy manifest has %q", key)
		}
	}
	if len(kit.Exports) != 0 {
		t.Errorf("legacy kit exports %d files", len(kit.Exports))
	}
}

// TestDestructUnrealFBXHierarchy reads the Unreal FBX back: root, level-1 Null models and level-2 Mesh models connected as the chunks nest, beside a sidecar and import script naming them.
func TestDestructUnrealFBXHierarchy(t *testing.T) {
	kit := buildDestructWall(t, "unreal")
	files := map[string][]byte{}
	for _, f := range kit.Exports {
		files[f.Name] = f.Data
	}
	fbx, ok := files["wall.fbx"]
	if !ok || files["wall.unreal.json"] == nil || files["wall_unreal_import.py"] == nil {
		t.Fatalf("unreal export files %v", kit.Manifest.ExportFiles)
	}
	models, parents := readFBXModelTree(t, fbx)
	for _, c := range kit.Manifest.Chunks {
		class, ok := models[c.Name]
		if !ok {
			t.Fatalf("FBX has no model %s", c.Name)
		}
		want := c.Parent
		if want == "" {
			want = "wall"
		}
		if parents[c.Name] != want {
			t.Errorf("FBX model %s under %q, want %q", c.Name, parents[c.Name], want)
		}
		if wantClass := map[int]string{1: "Null", 2: "Mesh"}[c.Level]; class != wantClass {
			t.Errorf("FBX model %s is %s, want %s", c.Name, class, wantClass)
		}
	}
	if parents["wall"] != "" {
		t.Errorf("FBX root wall under %q", parents["wall"])
	}
	var sc DestructSidecar
	if err := json.Unmarshal(files["wall.unreal.json"], &sc); err != nil {
		t.Fatal(err)
	}
	if sc.Model != "wall.fbx" || len(sc.Chunks) != 40 || len(sc.Bonds) == 0 || len(sc.DamageThresholds) != 2 || len(sc.Manual) == 0 {
		t.Errorf("sidecar %+v", sc)
	}
	if !bytes.Contains(files["wall_unreal_import.py"], []byte(`"wall.unreal.json"`)) {
		t.Error("import script does not name its sidecar")
	}
}

// readFBXModelTree returns each Model's class and the name of the Model it is connected to ("" for the scene root).
func readFBXModelTree(t *testing.T, data []byte) (map[string]string, map[string]string) {
	t.Helper()
	type rec struct {
		name     string
		props    []any
		children []*rec
	}
	pos := 27
	u32 := func() uint32 { v := binary.LittleEndian.Uint32(data[pos:]); pos += 4; return v }
	var node func() *rec
	node = func() *rec {
		end, nprops, _ := u32(), u32(), u32()
		nl := int(data[pos])
		pos++
		if end == 0 && nprops == 0 && nl == 0 {
			return nil
		}
		r := &rec{name: string(data[pos : pos+nl])}
		pos += nl
		for range nprops {
			code := data[pos]
			pos++
			switch code {
			case 'C':
				pos++
			case 'Y':
				pos += 2
			case 'I', 'F':
				r.props = append(r.props, nil)
				pos += 4
			case 'L':
				r.props = append(r.props, int64(binary.LittleEndian.Uint64(data[pos:])))
				pos += 8
			case 'D':
				pos += 8
			case 'S', 'R':
				n := int(u32())
				r.props = append(r.props, string(data[pos:pos+n]))
				pos += n
			case 'b', 'i', 'l', 'f', 'd':
				_, enc, clen := u32(), u32(), int(u32())
				if enc == 1 {
					zr, err := zlib.NewReader(bytes.NewReader(data[pos : pos+clen]))
					if err != nil {
						t.Fatal(err)
					}
					_, _ = io.Copy(io.Discard, zr)
				}
				pos += clen
			default:
				t.Fatalf("FBX property code %q", code)
			}
			if code == 'C' || code == 'Y' || code == 'D' || code == 'b' || code == 'i' || code == 'l' || code == 'f' || code == 'd' {
				r.props = append(r.props, nil)
			}
		}
		for pos < int(end) {
			c := node()
			if c == nil {
				break
			}
			r.children = append(r.children, c)
		}
		pos = int(end)
		return r
	}
	names := map[int64]string{}
	classes := map[string]string{}
	parents := map[string]string{}
	var conns []*rec
	for {
		r := node()
		if r == nil {
			break
		}
		switch r.name {
		case "Objects":
			for _, o := range r.children {
				if o.name == "Model" {
					name, _, _ := strings.Cut(o.props[1].(string), "\x00\x01")
					names[o.props[0].(int64)] = name
					classes[name] = o.props[2].(string)
				}
			}
		case "Connections":
			conns = r.children
		}
	}
	for _, c := range conns {
		child, ok := names[c.props[1].(int64)]
		if !ok {
			continue
		}
		parents[child] = names[c.props[2].(int64)]
	}
	return classes, parents
}

// TestDestructNSGoSceneStandsAndBreaks loads the NSGo export with NSGo Game: the wall stands on its anchors for two seconds, then an impulse far above the bond strength breaks the bonds of the chunk it hits.
func TestDestructNSGoSceneStandsAndBreaks(t *testing.T) {
	kit := buildDestructWall(t, "nsgo")
	dir := t.TempDir()
	for _, f := range kit.Exports {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "wall.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(dir)))
	if err != nil {
		t.Fatal(err)
	}
	ph, err := scenemodel.BuildPhysics(built, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(ph.Joints) == 0 {
		t.Fatal("no bonds became joints")
	}
	start := map[string]physics3d.Vec3{}
	var top string
	topY := math.Inf(-1)
	for _, c := range kit.Manifest.Chunks {
		if c.Level != 1 {
			continue
		}
		b := ph.Bodies[c.Name]
		if b == nil {
			t.Fatalf("no body for %s", c.Name)
		}
		if *c.Anchored != b.Static {
			t.Errorf("%s: static %v, anchored %v", c.Name, b.Static, *c.Anchored)
		}
		start[c.Name] = b.Pos
		if !b.Static && c.CenterOfMass[1] > topY {
			top, topY = c.Name, c.CenterOfMass[1]
		}
	}
	broken := 0
	for range 120 {
		ph.Step(time.Second / 60)
		broken += len(ph.World.JointBreakEvents())
	}
	if broken != 0 {
		t.Errorf("%d bonds broke under gravity alone", broken)
	}
	for name, p := range start {
		if d := ph.Bodies[name].Pos.Sub(p).Len(); d > 0.01 {
			t.Errorf("%s moved %.4f m standing", name, d)
		}
	}
	// A push well under the bond strength leaves every bond whole.
	ph.Bodies[top].ApplyImpulse(physics3d.Vec3{Z: 20})
	for range 10 {
		ph.Step(time.Second / 60)
		broken += len(ph.World.JointBreakEvents())
	}
	if broken != 0 {
		t.Fatalf("%d bonds broke under a 20 N*s push", broken)
	}
	ph.Bodies[top].ApplyImpulse(physics3d.Vec3{Z: 2e5})
	for range 10 {
		ph.Step(time.Second / 60)
		broken += len(ph.World.JointBreakEvents())
	}
	if broken == 0 {
		t.Errorf("an impulse on %s broke no bonds", top)
	}
}
