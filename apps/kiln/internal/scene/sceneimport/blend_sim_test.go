package sceneimport

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

const simFixtures = "../../formats/blendsim/testdata"

// readSim reads a baked simulation fixture of package blendsim and the object-space vertices Blender showed at each frame.
func readSim(t *testing.T, name string, opts BlendOptions) (*blendImport, Report, map[string]map[string][][3]float64) {
	t.Helper()
	data, err := os.ReadFile(simFixtures + "/" + name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(simFixtures), ".", opts)
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile(simFixtures + "/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]map[string]json.RawMessage
	if err := json.Unmarshal(js, &raw); err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string][][3]float64{}
	for f, obs := range raw {
		want[f] = map[string][][3]float64{}
		for name, v := range obs {
			// Beside each object's vertices the fixture keeps whether its faces are smooth.
			if strings.HasSuffix(name, ".smooth") {
				continue
			}
			var ps [][3]float64
			if err := json.Unmarshal(v, &ps); err != nil {
				t.Fatal(err)
			}
			want[f][name] = ps
		}
	}
	return bi, rep, want
}

func simDraw(t *testing.T, bi *blendImport, name string) (*blend.Object, ixDraw) {
	t.Helper()
	for o, d := range bi.draws {
		if o.Name == name {
			return o, d
		}
	}
	t.Fatalf("no drawable %s", name)
	return nil, ixDraw{}
}

func nearVertices(t *testing.T, what string, got func(i int) [3]float64, points []int, want [][3]float64) {
	t.Helper()
	for i, v := range points {
		g := got(i)
		for k := range 3 {
			if math.Abs(g[k]-want[v][k]) > 1e-4 {
				t.Fatalf("%s: vertex %d at %v, Blender %v", what, v, g, want[v])
			}
		}
	}
}

// TestBlendSimCurrentFrame reads baked cloth and soft bodies, in the file and on disk, posed at the frame the file was saved on (12): the meshes are where Blender shows them.
func TestBlendSimCurrentFrame(t *testing.T) {
	for _, tc := range []struct{ file, object string }{{"cloth_b52", "Sheet"}, {"clothdisk_b52", "Sheet"}, {"soft_b52", "Jelly"}} {
		bi, rep, want := readSim(t, tc.file, BlendOptions{Pose: PoseCurrent, FileName: tc.file + ".blend"})
		for _, d := range rep.Dropped {
			if d.Target == tc.object {
				t.Errorf("%s: %+v", tc.file, d)
			}
		}
		_, d := simDraw(t, bi, tc.object)
		nearVertices(t, tc.file+" frame 12", func(i int) [3]float64 { return d.mesh.pos[i] }, d.mesh.points, want["12"][tc.object])
	}
}

// TestBlendSimClip reads baked cloth in rest pose: the mesh is at frame 0, where the cache shows its first frame, and the clip "simulation" keys a morph target per cached frame, which moves the mesh to where Blender shows it at that frame.
func TestBlendSimClip(t *testing.T) {
	bi, rep, want := readSim(t, "clothdisk_b52", BlendOptions{FileName: "clothdisk_b52.blend"})
	_, d := simDraw(t, bi, "Sheet")
	nearVertices(t, "frame 0", func(i int) [3]float64 { return d.mesh.pos[i] }, d.mesh.points, want["0"]["Sheet"])
	if d.morph == nil || len(d.morph.names) != 16 || d.morph.names[11] != "Cloth 12" || len(d.mesh.targets) != 16 {
		t.Fatalf("morph %+v, %d targets", d.morph, len(d.mesh.targets))
	}
	for _, f := range []int{5, 12, 16} {
		tg := d.mesh.targets[f-1]
		nearVertices(t, "target "+d.morph.names[f-1], func(i int) [3]float64 {
			p := d.mesh.pos[i]
			return [3]float64{p[0] + tg.pos[i][0], p[1] + tg.pos[i][1], p[2] + tg.pos[i][2]}
		}, d.mesh.points, want[strings.TrimPrefix(d.morph.names[f-1], "Cloth ")]["Sheet"])
	}
	i := slices.IndexFunc(bi.ix.clips, func(c ixClip) bool { return c.name == simClipName })
	if i < 0 {
		t.Fatal("no simulation clip")
	}
	c := bi.ix.clips[i]
	if len(c.times) != 16 || math.Abs(c.times[11]-12.0/24) > 1e-9 || len(c.weights) != 1 {
		t.Fatalf("clip times %v, %d weight channels", c.times, len(c.weights))
	}
	if w := c.weights[0].values[11]; w[11] != 1 || slices.Max(append(slices.Clone(w[:11]), w[12:]...)) != 0 {
		t.Fatalf("weights at frame 12: %v", w)
	}
	if !slices.ContainsFunc(rep.ActiveClips, func(a ActiveClip) bool { return a.Name == simClipName }) {
		t.Fatalf("active clips %+v", rep.ActiveClips)
	}
}

// TestBlendSimMissingCache reads a disk cache without the .blend's file name, which names the cache's directory: the cloth is reported and the mesh read without it.
func TestBlendSimMissingCache(t *testing.T) {
	_, rep, _ := readSim(t, "clothdisk_b52", BlendOptions{})
	if !slices.ContainsFunc(rep.Dropped, func(d Drop) bool {
		return d.Target == "Sheet" && strings.Contains(d.Detail, "cloth modifier") && strings.Contains(d.Detail, "file name")
	}) {
		t.Fatalf("dropped %+v", rep.Dropped)
	}
}

// TestConvertBlendSim converts baked cloth to a GLB whose animation "simulation" weighs the cloth's morph targets, and baked liquid to one whose animation scales the liquid's frames.
func TestConvertBlendSim(t *testing.T) {
	for _, tc := range []struct {
		file    string
		targets int
	}{{"cloth_b52", 16}, {"fluid_b52", 0}} {
		data, err := os.ReadFile(simFixtures + "/" + tc.file + ".blend")
		if err != nil {
			t.Fatal(err)
		}
		_, rep, err := ConvertBlend(data, os.DirFS(simFixtures), ".", BlendOptions{FileName: tc.file + ".blend"})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(rep.Clips, simClipName) || rep.MorphTargets != tc.targets {
			t.Fatalf("%s: clips %v, %d morph targets", tc.file, rep.Clips, rep.MorphTargets)
		}
	}
}

// TestBlendSimFluid reads two baked liquid domains: below each domain's node hangs a child per cached frame and one for the domain's own mesh, the one Blender shows at the posed frame unscaled and the others scaled to nothing, and the clip "simulation" shows each frame's child from its frame until just before the next.
func TestBlendSimFluid(t *testing.T) {
	for _, pose := range []string{PoseCurrent, PoseRest} {
		bi, rep, want := readSim(t, "fluid_b52", BlendOptions{Pose: pose, FileName: "fluid_b52.blend"})
		// The domains' own particle systems, which hold the liquid's particles, are reported as any particle system is.
		for _, d := range rep.Dropped {
			if (d.Target == "Tank" || d.Target == "Pool") && !strings.Contains(d.Detail, `the particle system "Liquid" is left out`) {
				t.Errorf("%s: %+v", pose, d)
			}
		}
		shown := map[string]string{PoseCurrent: "3", PoseRest: "domain"}[pose]
		frame := map[string]string{PoseCurrent: "3", PoseRest: "0"}[pose]
		for _, name := range []string{"Tank", "Pool"} {
			var n *ixNode
			for o, nd := range bi.nodes {
				if o.Name == name {
					n = nd
				}
			}
			if n == nil || len(n.draws) != 0 || len(n.kids) != 5 {
				t.Fatalf("%s %s: node %+v", pose, name, n)
			}
			for _, k := range n.kids {
				visible := k.m == polymesh.Identity()
				if visible != (k.name == name+" "+shown) {
					t.Fatalf("%s: %s visible %v", pose, k.name, visible)
				}
				if visible {
					d := k.draws[0]
					nearVertices(t, pose+" "+k.name, func(i int) [3]float64 { return d.mesh.pos[i] }, d.mesh.points, want[frame][name])
				}
			}
		}
		i := slices.IndexFunc(bi.ix.clips, func(c ixClip) bool { return c.name == simClipName })
		if i < 0 {
			t.Fatalf("%s: no simulation clip", pose)
		}
		c := bi.ix.clips[i]
		if !slices.ContainsFunc(rep.ActiveClips, func(a ActiveClip) bool { return a.Name == simClipName }) {
			t.Fatalf("%s: active clips %+v", pose, rep.ActiveClips)
		}
		if len(c.times) != 7 || len(c.channels) != 10 || math.Abs(c.times[3]-(4-1e-3)/24) > 1e-9 {
			t.Fatalf("%s: clip times %v, %d channels", pose, c.times, len(c.channels))
		}
		// At 3.999 the frame 3 child shows, at 4 the frame 4 child.
		for ch, want := range map[int][2]bool{1: {true, false}, 2: {false, true}} {
			got := [2]bool{c.channels[ch].matrices[3] == polymesh.Identity(), c.channels[ch].matrices[4] == polymesh.Identity()}
			if got != want {
				t.Fatalf("%s: %s shown %v at 3.999 and 4, want %v", pose, c.channels[ch].node.name, got, want)
			}
		}
	}
}

// TestBlendPhysicsModifiersNotReported reads meshes carrying the Collision and Surface modifiers, which leave the mesh as it is, and reports nothing of them.
func TestBlendPhysicsModifiersNotReported(t *testing.T) {
	data, err := os.ReadFile(simFixtures + "/physics_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, _, err := readBlend(data, os.DirFS(simFixtures), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Dropped) != 0 {
		t.Fatalf("dropped %+v", rep.Dropped)
	}
}
