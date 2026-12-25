package sceneimport

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendtest"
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

// simFiles returns the simulation fixtures' files below the directories dirs, held in memory so that a test can damage them.
func simFiles(t *testing.T, dirs ...string) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	root := os.DirFS(simFixtures)
	for _, dir := range dirs {
		if err := fs.WalkDir(root, dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := fs.ReadFile(root, p)
			out[p] = &fstest.MapFile{Data: data}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// TestBlendSimDamagedFrames reads disk caches of which some files are cut short, as an interrupted bake or an incomplete copy leaves them: the frames that read still play, the damaged ones are named in one report per cache, and a frame whose file is missing, which was never baked, is not reported.
func TestBlendSimDamagedFrames(t *testing.T) {
	cut := func(files fstest.MapFS, format string, frames ...int) {
		for _, f := range frames {
			p := fmt.Sprintf(format, f)
			if files[p] == nil {
				t.Fatalf("no file %s", p)
			}
			files[p].Data = files[p].Data[:len(files[p].Data)/2]
		}
	}
	const cloth, tank = "blendcache_clothdisk_b52/5368656574_%06d_00.bphys", "fluid_b52_tank/mesh/fluid_mesh_%04d.bobj.gz"
	const pool = "fluid_b52_pool/mesh/fluid_mesh_%04d.obj"
	for _, tc := range []struct {
		name, file, target string
		damage             func(files fstest.MapFS)
		report             string
		targets, kids      int
	}{
		{"middle", "clothdisk_b52", "Sheet", func(files fstest.MapFS) { cut(files, cloth, 6) }, "1 frames that cannot be read, which are left out: 6 (", 15, 0},
		{"end", "clothdisk_b52", "Sheet", func(files fstest.MapFS) { cut(files, cloth, 3, 10, 11, 12, 13, 14, 15, 16) }, "8 frames that cannot be read, which are left out: 3, 10-16 (", 8, 0},
		{"missing", "clothdisk_b52", "Sheet", func(files fstest.MapFS) { delete(files, fmt.Sprintf(cloth, 6)) }, "", 15, 0},
		{"tank", "fluid_b52", "Tank", func(files fstest.MapFS) { cut(files, tank, 4) }, "1 frames that cannot be read, which are left out: 4 (", 0, 4},
		{"pool", "fluid_b52", "Pool", func(files fstest.MapFS) { files[fmt.Sprintf(pool, 3)].Data = []byte("f 1 2 3\n") }, "1 frames that cannot be read, which are left out: 3 (", 0, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dirs := []string{"blendcache_clothdisk_b52"}
			if tc.kids > 0 {
				dirs = []string{"fluid_b52_tank", "fluid_b52_pool"}
			}
			files := simFiles(t, dirs...)
			tc.damage(files)
			data, err := os.ReadFile(simFixtures + "/" + tc.file + ".blend")
			if err != nil {
				t.Fatal(err)
			}
			_, _, rep, bi, err := readBlend(data, files, ".", BlendOptions{FileName: tc.file + ".blend"})
			if err != nil {
				t.Fatal(err)
			}
			var reports []string
			for _, d := range rep.Dropped {
				if strings.Contains(d.Detail, "cannot be read, which are left out") {
					reports = append(reports, d.Target+": "+d.Detail)
				}
			}
			if tc.report == "" && len(reports) != 0 || tc.report != "" && (len(reports) != 1 || !strings.HasPrefix(reports[0], tc.target+": ") || !strings.Contains(reports[0], tc.report)) {
				t.Errorf("reports %q, want one with %q", reports, tc.report)
			}
			if tc.targets > 0 {
				if _, d := simDraw(t, bi, tc.target); len(d.mesh.targets) != tc.targets {
					t.Errorf("%d morph targets, want %d", len(d.mesh.targets), tc.targets)
				}
			}
			for o, n := range bi.nodes {
				if o.Name == tc.target && len(n.kids) != tc.kids {
					t.Errorf("%d nodes below the domain, want %d", len(n.kids), tc.kids)
				}
			}
		})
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
			got := [2]bool{matrixAt(c, c.channels[ch], 3) == polymesh.Identity(), matrixAt(c, c.channels[ch], 4) == polymesh.Identity()}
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

const hairFixtures = "../../formats/blendhair/testdata"

// matrixAt returns the matrix channel ch of clip c gives its node at the clip's jth time, interpolating between the channel's own keys as glTF does when it has them.
func matrixAt(c ixClip, ch ixChannel, j int) polymesh.Mat4 {
	if ch.times == nil {
		return ch.matrices[j]
	}
	t := c.times[j]
	i, ok := slices.BinarySearch(ch.times, t)
	switch {
	case ok || i == 0:
		return ch.matrices[i]
	case i == len(ch.times):
		return ch.matrices[i-1]
	}
	a, b, u := ch.matrices[i-1], ch.matrices[i], (t-ch.times[i-1])/(ch.times[i]-ch.times[i-1])
	if a == b {
		return a
	}
	var m polymesh.Mat4
	for k := range m {
		m[k] = a[k]*(1-u) + b[k]*u
	}
	return m
}

// simVisible returns the nodes among nodes that the clip "simulation" shows at scene frame f, which it keys at f over the scene's frame rate, and whether it keys f at all.
func simVisible(t *testing.T, bi *blendImport, nodes []*ixNode, f int) (map[*ixNode]polymesh.Mat4, bool) {
	t.Helper()
	i := slices.IndexFunc(bi.ix.clips, func(c ixClip) bool { return c.name == simClipName })
	if i < 0 {
		t.Fatal("no simulation clip")
	}
	c := bi.ix.clips[i]
	fps := bi.sc.FPS
	if fps <= 0 {
		fps = 24
	}
	j := slices.IndexFunc(c.times, func(x float64) bool { return math.Abs(x*fps-float64(f)) < 1e-6 })
	if j < 0 {
		return nil, false
	}
	out := map[*ixNode]polymesh.Mat4{}
	for _, ch := range c.channels {
		if slices.Contains(nodes, ch.node) && matrixAt(c, ch, j) != hiddenNode {
			out[ch.node] = matrixAt(c, ch, j)
		}
	}
	return out, true
}

// TestBlendEmitterFrames reads the baked emitters of package blendhair's testdata/particles_b52.blend, saved at frame 7: below each emitter hangs a node <emitter>.<system> with a child for each cached frame drawing the particles alive there at the places Blender shows them at that frame, within 1e-4, the clip "simulation" shows each frame's child and no other at that frame, and the scene as posed shows the child of frame 7 with -pose current and none with particles at frame 0.
func TestBlendEmitterFrames(t *testing.T) {
	data, err := os.ReadFile(hairFixtures + "/particles_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(hairFixtures + "/particles_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	// Per emitter and frame, each living particle's index, state, size and place.
	var want map[string]map[string][][]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	for _, pose := range []string{PoseCurrent, PoseRest} {
		_, _, _, bi, err := readBlend(data, os.DirFS(hairFixtures), ".", BlendOptions{Pose: pose})
		if err != nil {
			t.Fatal(err)
		}
		for name, frames := range want {
			var o *blend.Object
			var pn *ixNode
			for ob, n := range bi.nodes {
				if ob.Name != name {
					continue
				}
				o = ob
				for _, k := range n.kids {
					if k.name == name+"."+name {
						pn = k
					}
				}
			}
			if pn == nil || len(pn.draws) != 0 {
				t.Fatalf("%s %s: no node %s.%s holding the frames: %+v", pose, name, name, name, pn)
			}
			for fs, ps := range frames {
				f, _ := strconv.Atoi(fs)
				var k *ixNode
				for _, kid := range pn.kids {
					if kid.name == fmt.Sprintf("%s.%s %d", name, name, f) {
						k = kid
					}
				}
				shown, keyed := simVisible(t, bi, pn.kids, f)
				if len(ps) == 0 {
					if k != nil && len(k.draws) > 0 {
						t.Errorf("%s %s frame %d: no particle is alive, %d drawn", pose, name, f, len(k.draws[0].points.pos))
					}
					for n := range shown {
						if len(n.draws) > 0 {
							t.Errorf("%s %s frame %d: no particle is alive, the clip shows %s", pose, name, f, n.name)
						}
					}
					continue
				}
				if k == nil || len(k.draws) != 1 || k.draws[0].points == nil {
					t.Fatalf("%s %s frame %d: child %+v", pose, name, f, k)
				}
				if _, ok := shown[k]; !keyed || !ok || len(shown) != 1 {
					t.Errorf("%s %s frame %d: the clip shows %v (keyed %v), want %s alone", pose, name, f, shown, keyed, k.name)
				}
				pos := k.draws[0].points.pos
				if len(pos) != len(ps) {
					t.Errorf("%s %s frame %d: %d particles, Blender %d", pose, name, f, len(pos), len(ps))
					continue
				}
				for j, p := range pos {
					w := o.World.Point(p)
					b := [3]float64{ps[j][3].(float64), ps[j][4].(float64), ps[j][5].(float64)}
					if math.Abs(w[0]-b[0]) > 1e-4 || math.Abs(w[1]-b[1]) > 1e-4 || math.Abs(w[2]-b[2]) > 1e-4 {
						t.Errorf("%s %s frame %d: particle %d at %v, Blender's at %v", pose, name, f, j, w, b)
						break
					}
				}
			}
			for _, k := range pn.kids {
				visible := k.m == polymesh.Identity()
				if pose == PoseCurrent && visible != (k.name == name+"."+name+" 7") || pose == PoseRest && visible && len(k.draws) > 0 {
					t.Errorf("%s %s: %s visible %v in the posed scene", pose, name, k.name, visible)
				}
			}
		}
	}
}

// TestBlendEmitterCopies reads the emitters of package blendhair's testdata/instances_b52.blend, which render their particles as an object or a collection, with -pose current: the clip "simulation" shows, at each frame the generator records, the copies Blender instances there, of the same objects and at the same world matrices within 1e-4, and hides the copies of particles not alive there. The emitters that pick their objects at random or size their particles at random, which kiln reports, are left out.
func TestBlendEmitterCopies(t *testing.T) {
	data, err := os.ReadFile(hairFixtures + "/instances_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(hairFixtures + "/instances_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	// Per emitter and frame, each copy's object, particle and world matrix by rows.
	var want map[string]map[string][][]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	_, _, _, bi, err := readBlend(data, os.DirFS(hairFixtures), ".", BlendOptions{Pose: PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	for name, frames := range want {
		if name == "Picked" || name == "Varied" {
			continue
		}
		at := slices.IndexFunc(bi.ix.roots, func(n *ixNode) bool { return n.name == name+"."+name })
		if at < 0 {
			t.Fatalf("%s: no node %s.%s", name, name, name)
		}
		root := bi.ix.roots[at]
		for fs, copies := range frames {
			f, _ := strconv.Atoi(fs)
			shown, keyed := simVisible(t, bi, root.kids, f)
			if !keyed {
				t.Fatalf("%s: the clip does not key frame %d", name, f)
			}
			var got []*ixNode
			for _, k := range root.kids {
				if _, ok := shown[k]; ok {
					got = append(got, k)
				}
			}
			if len(got) != len(copies) {
				t.Errorf("%s frame %d: %d copies shown, Blender %d", name, f, len(got), len(copies))
				continue
			}
			for j, w := range copies {
				m := shown[got[j]]
				if got[j].name != w[0].(string) {
					t.Errorf("%s frame %d: copy %d is of %s, Blender's of %s", name, f, j, got[j].name, w[0])
				}
				for r := range 4 {
					for c := range 4 {
						if math.Abs(m[4*c+r]-w[2+4*r+c].(float64)) > 1e-4 {
							t.Fatalf("%s frame %d: copy %d matrix %v, Blender's %v", name, f, j, m, w[2:])
						}
					}
				}
			}
		}
	}
}

// TestBlendSimulationInputs holds to Blender, at each frame, simulation zones without a bake that add up a value of their own frame: a keyed and a driven input of the modifier, the location of a keyed object, the height a modifier before them gives the mesh, another object's mesh that a zone of its own moves, that of an object which reads one, and an input that does not change. The clip holds every frame, and the model the frame the file was saved on.
func TestBlendSimulationInputs(t *testing.T) {
	data, err := os.ReadFile("testdata/nodereads/simanim_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile("testdata/nodereads/simanim_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	for _, pose := range []string{"", PoseCurrent} {
		_, _, _, bi, err := readBlend(data, os.DirFS("testdata/nodereads"), ".", BlendOptions{Pose: pose})
		if err != nil {
			t.Fatal(err)
		}
		for object := range want["1"] {
			_, d := simDraw(t, bi, object)
			if d.morph == nil || len(d.mesh.targets) != 6 {
				t.Fatalf("%s: %d targets, want one for each of 6 frames", object, len(d.mesh.targets))
			}
			x := func(i int, off float64) float64 {
				// The triangle's second vertex starts at X 1, the others at 0.
				if d.mesh.points[i] == 1 {
					off--
				}
				return d.mesh.pos[i][0] + off
			}
			for i := range d.mesh.pos {
				if got := x(i, 0); pose == PoseCurrent && math.Abs(got-want["5"][object]) > 1e-3 {
					t.Errorf("%s posed at frame 5: X %g, Blender %g", object, got, want["5"][object])
				}
				for f := 1; f <= 6; f++ {
					if got, w := x(i, d.mesh.targets[f-1].pos[i][0]), want[fmt.Sprint(f)][object]; math.Abs(got-w) > 1e-3 {
						t.Errorf("%s at frame %d, pose %q: X %g, Blender %g", object, f, pose, got, w)
					}
				}
			}
		}
	}
}

// readInstead makes the zone of simanim_b52.blend that reads the object from read the object to.
func readInstead(t *testing.T, f *blendtest.File, from, to string) {
	t.Helper()
	blocks := map[string]*blend.Block{}
	for _, e := range f.All("Object") {
		blocks[e.IDName()] = e.Block()
	}
	for _, e := range f.Inputs(t, "GeometryNodeObjectInfo", "Object") {
		if b := e.Ptr("value"); b == blocks[from].OldPtr {
			e.Point(t, "value", blocks[to])
			return
		}
	}
	t.Fatalf("no zone reads %s", from)
}

// TestBlendSimulationStepsOnce reads files whose simulations cannot go on from the frame before, over 40 frames: a tree with a node kiln does not know, and objects whose zones read themselves or each other. Each frame is stepped once, where stepping up to a frame inside each step up to it would double the time with every frame, and a failure is reported once.
func TestBlendSimulationStepsOnce(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(t *testing.T, f *blendtest.File)
		failed bool
	}{
		{"unknown node", func(t *testing.T, f *blendtest.File) {
			for _, e := range f.All("bNode") {
				if e.String("idname") == "GeometryNodeSetPosition" {
					e.Set(t, "idname[0]", 'X')
				}
			}
		}, true},
		// Reader reads Keyed and Second reads Reader.
		{"reads itself", func(t *testing.T, f *blendtest.File) { readInstead(t, f, "Keyed", "Reader") }, false},
		{"read each other", func(t *testing.T, f *blendtest.File) { readInstead(t, f, "Keyed", "Second") }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := blendtest.Open(t, "testdata/nodereads/simanim_b52.blend")
			f.First(t, "Scene", nil).Set(t, "r.efra", 40)
			c.change(t, f)
			type result struct {
				rep Report
				err error
			}
			done := make(chan result, 1)
			go func() {
				_, _, rep, _, err := readBlend(f.Raw, os.DirFS("testdata/nodereads"), ".", BlendOptions{Pose: PoseCurrent})
				done <- result{rep, err}
			}()
			select {
			case r := <-done:
				if r.err != nil {
					t.Fatal(r.err)
				}
				var of []string
				for _, d := range r.rep.Dropped {
					if d.Kind == "geometry_nodes" || d.Kind == "modifier" {
						of = append(of, d.Target)
					}
				}
				slices.Sort(of)
				if want := []string{"Constant", "Driven", "Follow", "Keyed", "Reader", "Second", "Upstream"}; c.failed && !slices.Equal(of, want) || !c.failed && len(of) > 0 {
					t.Errorf("reported %v: %+v", of, r.rep.Dropped)
				}
			case <-time.After(2 * time.Minute):
				t.Fatal("still stepping after two minutes")
			}
		})
	}
}

// diverging returns the first frame each object of rep's diverging meshes is reported to diverge from, failing when one is reported twice or not to hold the frame before.
func diverging(t *testing.T, rep Report) map[string]int {
	t.Helper()
	bad := map[string]int{}
	for _, d := range rep.Dropped {
		var from, at int
		if _, err := fmt.Sscanf(d.Detail, "the mesh diverges: from frame %d its positions or normals are infinite, not a number or too large for glTF; it holds the mesh of frame %d", &from, &at); err != nil || d.Kind != "simulation" || at != from-1 || bad[d.Target] != 0 {
			t.Errorf("reported %+v", d)
		}
		bad[d.Target] = from
	}
	return bad
}

// TestBlendSimulationDiverges raises the keyed input of simanim_b52.blend's zone, which two others read one after the other, until the three outgrow what glTF can hold: each plays Blender's places up to the last frame that fits and stays there, reported once with the first frame that does not, posed at the last frame too, while the other objects move as they did.
func TestBlendSimulationDiverges(t *testing.T) {
	const scale = 1.2e28
	js, err := os.ReadFile("testdata/nodereads/simanim_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	// Reader adds the mean X of Keyed each frame and Second that of Reader; beside values this large the third the triangle's own second vertex adds to a mean is nothing.
	for f, before := 1, (map[string]float64{}); f <= 6; f++ {
		row := want[fmt.Sprint(f)]
		row["Keyed"] *= scale
		row["Reader"] = before["Reader"] + row["Keyed"]
		row["Second"] = before["Second"] + row["Reader"]
		before = row
	}
	f := blendtest.Open(t, "testdata/nodereads/simanim_b52.blend")
	f.First(t, "Scene", nil).Set(t, "r.cfra", 6)
	// Keyed's keys are the squares of the frames 1 to 6, as no other action's are.
	keys := map[*blend.Block][]blendtest.Elem{}
	for _, e := range f.All("BezTriple") {
		if vec := e.Floats("vec"); vec[4] == vec[3]*vec[3] {
			keys[e.Block()] = append(keys[e.Block()], e)
		}
	}
	keyed := 0
	for _, es := range keys {
		if len(es) != 6 {
			continue
		}
		keyed++
		for _, e := range es {
			for _, y := range []int{1, 4, 7} {
				e.Set(t, fmt.Sprintf("vec[%d]", y), e.Floats("vec")[y]*scale)
			}
		}
	}
	if keyed != 1 {
		t.Fatalf("%d curves keyed to the squares of six frames, want 1", keyed)
	}
	for _, pose := range []string{"", PoseCurrent} {
		if _, _, err := ConvertBlend(f.Raw, os.DirFS("testdata/nodereads"), ".", BlendOptions{Pose: pose}); err != nil {
			t.Fatalf("pose %q: %v", pose, err)
		}
		_, _, rep, bi, err := readBlend(f.Raw, os.DirFS("testdata/nodereads"), ".", BlendOptions{Pose: pose})
		if err != nil {
			t.Fatal(err)
		}
		first := map[string]int{}
		for object := range want["1"] {
			held := 0
			place := func(f int) float64 {
				if x := want[fmt.Sprint(f)][object]; x <= maxPlace {
					held = f
				} else if first[object] == 0 {
					first[object] = f
				}
				return want[fmt.Sprint(held)][object]
			}
			_, d := simDraw(t, bi, object)
			for f := 1; f <= 6; f++ {
				w := place(f)
				for i, p := range d.mesh.pos {
					// The triangle's second vertex starts at X 1, the others at 0.
					if got := p[0] + d.mesh.targets[f-1].pos[i][0]; d.mesh.points[i] == 0 && math.Abs(got-w) > 1e-5*max(1, w) {
						t.Errorf("%s at frame %d, pose %q: X %g, want %g", object, f, pose, got, w)
					}
				}
			}
			for i, p := range d.mesh.pos {
				if w := place(6); pose == PoseCurrent && d.mesh.points[i] == 0 && math.Abs(p[0]-w) > 1e-5*max(1, w) {
					t.Errorf("%s posed at frame 6: X %g, want %g", object, p[0], w)
				}
			}
		}
		if got := diverging(t, rep); len(got) != 3 || !maps.Equal(got, first) {
			t.Errorf("pose %q: diverging from %v, want %v", pose, got, first)
		}
	}
}

// TestBlendSimulationOverflows lets two objects of simanim_b52.blend read each other for 200 frames, until their positions are infinite: the file converts, each of them is reported once and holds a finite mesh from the first frame that is not, and an object beside them moves as it did.
func TestBlendSimulationOverflows(t *testing.T) {
	const last = 200
	f := blendtest.Open(t, "testdata/nodereads/simanim_b52.blend")
	f.First(t, "Scene", nil).Set(t, "r.efra", last)
	f.First(t, "Scene", nil).Set(t, "r.cfra", last)
	readInstead(t, f, "Keyed", "Second")
	for _, pose := range []string{"", PoseCurrent} {
		if _, _, err := ConvertBlend(f.Raw, os.DirFS("testdata/nodereads"), ".", BlendOptions{Pose: pose}); err != nil {
			t.Fatalf("pose %q: %v", pose, err)
		}
		_, _, rep, bi, err := readBlend(f.Raw, os.DirFS("testdata/nodereads"), ".", BlendOptions{Pose: pose})
		if err != nil {
			t.Fatal(err)
		}
		bad := diverging(t, rep)
		if len(bad) != 2 || bad["Reader"] == 0 || bad["Second"] == 0 {
			t.Fatalf("pose %q: diverging from %v, want Reader and Second", pose, bad)
		}
		for name, from := range bad {
			_, d := simDraw(t, bi, name)
			ts := d.mesh.targets
			if len(ts) != last || from < 20 {
				t.Fatalf("%s: %d targets, diverging from frame %d", name, len(ts), from)
			}
			for f := from + 1; f <= last; f++ {
				if x := ts[f-1].pos[0][0]; !slices.Equal(ts[f-1].pos, ts[last-1].pos) || !(math.Abs(d.mesh.pos[0][0]+x) > 1) {
					t.Fatalf("%s at frame %d: %v off %v, not held", name, f, ts[f-1].pos, d.mesh.pos)
				}
			}
		}
		_, d := simDraw(t, bi, "Constant")
		for i, p := range d.mesh.pos {
			if x := p[0] + d.mesh.targets[last-1].pos[i][0]; d.mesh.points[i] == 0 && math.Abs(x-0.5*last) > 1e-3 {
				t.Errorf("Constant at frame %d: X %v, want %v", last, x, 0.5*last)
			}
		}
	}
}

// TestBlendSoundMesh grows a quad tenfold each frame until its positions overflow: it holds the last frame whose normals do not, long before the positions stop being finite, and goes on from a frame that is finite again. A mesh with no earlier frame loses the coordinates it cannot draw, and one whose normals only have no length is left as it is.
func TestBlendSoundMesh(t *testing.T) {
	quad := func(size float32) *blend.Mesh {
		return &blend.Mesh{Positions: [][3]float32{{0, 0, 0}, {size, 0, 0}, {size, size, 0}, {0, size, 0}, {float32(math.NaN()), 0, 0}}, CornerVerts: []int32{0, 1, 2, 3}, FaceOffsets: []int32{0, 4}}
	}
	type importer struct {
		*blendImport
		rep *Report
	}
	start := func() importer {
		rep := &Report{}
		return importer{&blendImport{bd: newBuilder(rep), sc: &blend.Scene{Version: 502}, held: map[heldKey]*heldMesh{}, diverged: map[*blend.Object]bool{}}, rep}
	}
	bi, o := start(), &blend.Object{Name: "Quad"}
	size, first := float32(1), 0
	var held *blend.Mesh
	for f := 1; f <= 60; f++ {
		m := quad(size)
		size *= 10
		got := bi.sound(o, m, float64(f), reportFailures)
		switch {
		case first == 0 && got == m:
			held = m
		case first == 0:
			first = f
			fallthrough
		default:
			if got != held {
				t.Fatalf("frame %d: size %v, want the mesh of frame %d", f, got.Positions[1][0], first-1)
			}
		}
	}
	// Frame f is 10^(f-1) wide.
	if first < 10 || first > 30 {
		t.Errorf("held from frame %d, want one whose positions are finite and normals not", first)
	}
	if want := fmt.Sprintf("the mesh diverges: from frame %d ", first); len(bi.rep.Dropped) != 1 || !strings.HasPrefix(bi.rep.Dropped[0].Detail, want) {
		t.Errorf("reported %+v, want one with %q", bi.rep.Dropped, want)
	}
	if m := quad(2); bi.sound(o, m, 61, reportFailures) != m || bi.sound(o, quad(float32(math.Inf(1))), 62, reportFailures) != m {
		t.Error("a frame that is finite again is not the one held")
	}

	bi = start()
	m := quad(float32(math.Inf(1)))
	got := bi.sound(o, m, 1, reportFailures)
	if !slices.Equal(got.Positions, make([][3]float32, 5)) || len(bi.rep.Dropped) != 1 || !strings.HasPrefix(bi.rep.Dropped[0].Detail, "5 coordinates") {
		t.Errorf("%v, reported %+v", got.Positions, bi.rep.Dropped)
	}
	if !math.IsInf(float64(m.Positions[1][0]), 1) {
		t.Error("the mesh itself changed")
	}
	bi = start()
	if m := quad(1e10); bi.sound(o, m, 1, reportFailures) != m || len(bi.rep.Dropped) != 0 {
		t.Errorf("a quad 1e10 wide changed: %+v", bi.rep.Dropped)
	}
}
