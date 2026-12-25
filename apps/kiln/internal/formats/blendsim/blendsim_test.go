package blendsim

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// readFixture reads testdata/<name>.blend with its disk caches beside it, and the object-space vertices Blender showed at each frame, by frame and object.
func readFixture(t *testing.T, name string) (*blend.Scene, map[string]map[string][][3]float64) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".blend"))
	if err != nil {
		t.Fatal(err)
	}
	open := func(p string) ([]byte, error) {
		return os.ReadFile(filepath.Join("testdata", strings.TrimPrefix(p, "//")))
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: open, FileName: name + ".blend"})
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile(filepath.Join("testdata", name+".json"))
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
	return sc, want
}

// smoothFlags reads whether Blender shaded each face of object name smooth at frame, from testdata/<file>.json.
func smoothFlags(t *testing.T, file, frame, name string) []bool {
	t.Helper()
	js, err := os.ReadFile(filepath.Join("testdata", file+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]map[string]json.RawMessage
	if err := json.Unmarshal(js, &raw); err != nil {
		t.Fatal(err)
	}
	var flags []bool
	if err := json.Unmarshal(raw[frame][name+".smooth"], &flags); err != nil {
		t.Fatal(err)
	}
	return flags
}

func object(t *testing.T, sc *blend.Scene, name string) *blend.Object {
	t.Helper()
	for _, o := range sc.Objects {
		if o.Name == name {
			return o
		}
	}
	t.Fatalf("no object %s", name)
	return nil
}

// TestModifiersMatchBlender evaluates baked cloth, held in the file and on disk, and a baked soft body at frames before, inside and after their caches, as Blender shows them.
func TestModifiersMatchBlender(t *testing.T) {
	for _, tc := range []struct{ file, object, kind string }{
		{"cloth_b52", "Sheet", "cloth"},
		{"clothdisk_b52", "Sheet", "cloth"},
		{"soft_b52", "Jelly", "softbody"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			sc, want := readFixture(t, tc.file)
			o := object(t, sc, tc.object)
			var md blend.Modifier
			for _, m := range o.Modifiers {
				if m.Kind == tc.kind {
					md = m
				}
			}
			for frame, obs := range want {
				at := *sc
				at.Frame, _ = parseFrame(frame)
				md.Scene = &at
				out, err := Modifiers[tc.kind](o, o.Mesh, md)
				if err != nil {
					t.Fatalf("frame %s: %v", frame, err)
				}
				w := obs[tc.object]
				if len(out.Positions) != len(w) {
					t.Fatalf("frame %s: %d vertices, Blender %d", frame, len(out.Positions), len(w))
				}
				for i, p := range out.Positions {
					for k := range 3 {
						if d := math.Abs(float64(p[k]) - w[i][k]); d > 1e-4 {
							t.Fatalf("frame %s vertex %d: %v, Blender %v", frame, i, p, w[i])
						}
					}
				}
			}
		})
	}
}

func parseFrame(s string) (float64, error) {
	var f float64
	err := json.Unmarshal([]byte(s), &f)
	return f, err
}

// TestDiskMatchesMemory reads every frame of the same cloth baked into the file and to .bphys files: the filtered Zstandard arrays must decode to the file's own.
func TestDiskMatchesMemory(t *testing.T) {
	open := func(name string) *Cache {
		sc, _ := readFixture(t, name)
		o := object(t, sc, "Sheet")
		c, err := ModifierCache(o, o.Modifiers[0])
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	mem, disk := open("cloth_b52"), open("clothdisk_b52")
	if !disk.Disk || disk.File(3) != "//blendcache_clothdisk_b52/5368656574_000003_00.bphys" {
		t.Fatalf("disk cache file %q", disk.File(3))
	}
	if got := disk.Frames(); len(got) != 16 || got[0] != 1 || got[15] != 16 {
		t.Fatalf("disk frames %v", got)
	}
	if got := mem.Frames(); len(got) != 16 {
		t.Fatalf("memory frames %v", got)
	}
	for _, f := range mem.Frames() {
		a, err := mem.Frame(f)
		if err != nil {
			t.Fatal(err)
		}
		b, err := disk.Frame(f)
		if err != nil {
			t.Fatal(err)
		}
		if a.Points != 25 || b.Points != 25 || b.Velocity == nil || b.AngularVelocity == nil {
			t.Fatalf("frame %d: %d and %d points", f, a.Points, b.Points)
		}
		for i := range a.Points {
			for k := range 3 {
				for _, pair := range [][2]float32{{a.Location[i][k], b.Location[i][k]}, {a.Velocity[i][k], b.Velocity[i][k]}, {a.AngularVelocity[i][k], b.AngularVelocity[i][k]}} {
					if math.Abs(float64(pair[0]-pair[1])) > 1e-5 {
						t.Fatalf("frame %d point %d: memory %v, disk %v", f, i, pair[0], pair[1])
					}
				}
			}
		}
	}
	// Between cached frames positions blend linearly.
	l5, _ := mem.Locations(5)
	l6, _ := mem.Locations(6)
	mid, err := mem.Locations(5.25)
	if err != nil {
		t.Fatal(err)
	}
	dmid, err := disk.Locations(5.25)
	if err != nil {
		t.Fatal(err)
	}
	for i := range mid {
		for k := range 3 {
			want := l5[i][k] + 0.25*(l6[i][k]-l5[i][k])
			if math.Abs(float64(mid[i][k]-want)) > 1e-6 || math.Abs(float64(dmid[i][k]-want)) > 1e-5 {
				t.Fatalf("point %d at 5.25: %v and %v, want %v", i, mid[i][k], dmid[i][k], want)
			}
		}
	}
}

// TestMemoryDamagedFrame counts one point more than a frame held in the file has data for: the other frames read, the damaged one is named, and once it is, the points at it are blended from the frames beside it.
func TestMemoryDamagedFrame(t *testing.T) {
	sc, _ := readFixture(t, "cloth_b52")
	o := object(t, sc, "Sheet")
	pc := o.Modifiers[0].Value.Get("point_cache")
	points := func(v blend.Value) []byte {
		return v.Block().Data[v.File().SDNA.Lookup("PTCacheMem").Field("totpoint").Offset:]
	}
	mem := pc.List("mem_cache")
	order := mem[5].File().Order
	n := order.Uint32(points(mem[5]))
	order.PutUint32(points(mem[5]), n+1)
	c, err := ModifierCache(o, o.Modifiers[0])
	if err != nil {
		t.Fatal(err)
	}
	at := int(mem[5].Int("frame"))
	if _, err := c.Locations(float64(at)); err == nil {
		t.Errorf("the damaged frame %d is read before Damaged reports it", at)
	}
	if bad := c.Damaged(); len(bad) != 1 || bad[0].Frame != at || bad[0].Err == nil || len(c.Frames()) != 15 {
		t.Fatalf("damaged frames %v beside %v", bad, c.Frames())
	}
	before, err := c.Frame(at - 1)
	if err != nil {
		t.Fatal(err)
	}
	after, err := c.Frame(at + 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Locations(float64(at))
	if err != nil {
		t.Fatal(err)
	}
	for i := range got {
		for k := range 3 {
			if want := (before.Location[i][k] + after.Location[i][k]) / 2; math.Abs(float64(got[i][k]-want)) > 1e-5 {
				t.Fatalf("point %d at %v, want halfway between the frames beside it, %v", i, got[i], want)
			}
		}
	}
	for _, m := range mem {
		order.PutUint32(points(m), n+1)
	}
	if _, err := ModifierCache(o, o.Modifiers[0]); err == nil || errors.Is(err, ErrNotBaked) {
		t.Errorf("a cache of damaged frames alone gives %v", err)
	}
}

func TestParseBPhysErrors(t *testing.T) {
	head := func(typeFlag uint32, mode byte) []byte {
		b := []byte("BPHYSICS")
		for _, v := range []uint32{typeFlag, 1, 1 << DataLocation} {
			b = append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
		}
		return append(b, mode, 4, 0, 0, 0, 1, 2, 3, 4)
	}
	for _, tc := range []struct {
		name string
		data []byte
		kind int
		want string
	}{
		{"magic", []byte("NOTPHYSICS0000000000"), -1, "not a Blender point cache"},
		{"kind", head(KindCloth|bphysCompressed, compressNone), KindSoftBody, "kind 2"},
		{"interleaved", head(KindCloth, compressNone), -1, "interleaved"},
		{"lzo", head(KindCloth|bphysCompressed, compressLZO), -1, "LZO"},
		{"unknown", head(KindCloth|bphysCompressed, 9), -1, "compression 9"},
		{"short", head(KindCloth|bphysCompressed, compressNone), -1, "ends inside"},
	} {
		_, err := ParseBPhys(tc.data, tc.kind)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestDiskCacheNeedsFileName(t *testing.T) {
	sc, _ := readFixture(t, "clothdisk_b52")
	o := object(t, sc, "Sheet")
	md := o.Modifiers[0]
	at := *sc
	at.FileName = ""
	md.Scene = &at
	if _, err := ModifierCache(o, md); err == nil || !strings.Contains(err.Error(), "file name") {
		t.Fatalf("error %v", err)
	}
	md.Open = func(string) ([]byte, error) { return nil, os.ErrNotExist }
	md.Scene = sc
	if _, err := Modifiers["cloth"](o, o.Mesh, md); !errors.Is(err, os.ErrNotExist) && (err == nil || !strings.Contains(err.Error(), "no frame")) {
		t.Fatalf("missing files: %v", err)
	}
}

// TestFluidMatchesBlender evaluates two baked liquid domains at frames before, inside and after their caches: Tank, turned, scaled unevenly, its mesh off its origin and cached as .bobj.gz, and Pool, cached as OBJ and shaded flat. Each is the liquid mesh Blender shows inside the cache and the domain's cube outside it, shaded as Blender shades it.
func TestFluidMatchesBlender(t *testing.T) {
	sc, want := readFixture(t, "fluid_b52")
	for _, name := range []string{"Tank", "Pool"} {
		o := object(t, sc, name)
		md := o.Modifiers[0]
		if got, bad := FluidFrames(md); len(bad) != 0 || len(got) != 4 || got[0] != 2 || got[3] != 5 {
			t.Fatalf("%s frames %v", name, got)
		}
		for f := 0; f <= 6; f++ {
			key := strconv.Itoa(f)
			at := *sc
			at.Frame = float64(f)
			md.Scene = &at
			out, err := Modifiers["fluid"](o, o.Mesh, md)
			if err != nil {
				t.Fatalf("%s frame %d: %v", name, f, err)
			}
			w := want[key][name]
			if len(out.Positions) != len(w) {
				t.Fatalf("%s frame %d: %d vertices, Blender %d", name, f, len(out.Positions), len(w))
			}
			for i, p := range out.Positions {
				for k := range 3 {
					if math.Abs(float64(p[k])-w[i][k]) > 1e-4 {
						t.Fatalf("%s frame %d vertex %d: %v, Blender %v", name, f, i, p, w[i])
					}
				}
			}
			flags := smoothFlags(t, "fluid_b52", key, name)
			if faces := len(out.FaceOffsets) - 1; len(flags) != faces {
				t.Fatalf("%s frame %d: %d faces, Blender %d", name, f, faces, len(flags))
			}
			if f >= 2 && f <= 5 && (out.SharpFaces != nil) == flags[0] {
				t.Fatalf("%s frame %d: sharp faces %v, Blender smooth %v", name, f, out.SharpFaces != nil, flags[0])
			}
		}
	}
}

// TestFluidKinds reads what Fluid modifiers kiln does not turn into a liquid mesh: flows keep their mesh, and a domain whose mesh file cannot be read is an error.
func TestFluidKinds(t *testing.T) {
	sc, _ := readFixture(t, "fluid_b52")
	water := object(t, sc, "TankWater")
	md := water.Modifiers[0]
	md.Scene = sc
	if out, err := Modifiers["fluid"](water, water.Mesh, md); err != nil || out != water.Mesh {
		t.Fatalf("flow: %v", err)
	}
	if got, _ := FluidFrames(md); got != nil {
		t.Fatalf("flow frames %v", got)
	}
	tank := object(t, sc, "Tank")
	md = tank.Modifiers[0]
	md.Scene = sc
	md.Open = func(string) ([]byte, error) { return []byte("not gzip"), nil }
	if _, err := Modifiers["fluid"](tank, tank.Mesh, md); err == nil {
		t.Fatal("a broken mesh file read")
	}
	if _, err := parseBOBJ(nil); err == nil {
		t.Fatal("an empty .bobj.gz read")
	}
	if _, err := parseLiquidOBJ([]byte("v 0 0 0\nf 1 2 3\n")); err == nil || !strings.Contains(err.Error(), "vertex 2") {
		t.Fatalf("OBJ face out of range: %v", err)
	}
}

// readRigid reads testdata/<name>.blend and the world matrix Blender gave each body at each frame, by frame and object.
func readRigid(t *testing.T, name string) (*blend.Scene, map[string]map[string]blend.Mat4) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".blend"))
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.ReadOptions(data, blend.Options{FileName: name + ".blend"})
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows map[string]map[string][16]float64
	if err := json.Unmarshal(js, &rows); err != nil {
		t.Fatal(err)
	}
	return sc, rigidMats(rows)
}

// rigidMats turns the rows of each body's world matrix at each frame, as the fixtures write them, into matrices.
func rigidMats(rows map[string]map[string][16]float64) map[string]map[string]blend.Mat4 {
	want := map[string]map[string]blend.Mat4{}
	for f, obs := range rows {
		want[f] = map[string]blend.Mat4{}
		for o, r := range obs {
			var m blend.Mat4
			for i := range 16 {
				m[4*(i%4)+i/4] = r[i]
			}
			want[f][o] = m
		}
	}
	return want
}

// TestRigidMatchesBlender places the bodies of a baked rigid body pile at frames before, inside and after its cache as Blender does, and leaves the passive ground where it is.
func TestRigidMatchesBlender(t *testing.T) {
	sc, want := readRigid(t, "rigid_b52")
	w, err := ReadRigidWorld(sc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if w == nil || w.Cache == nil || len(w.Bodies) != 5 || !w.Enabled {
		t.Fatalf("world %+v", w)
	}
	if w.Gravity[0] != 0 || w.Gravity[1] != 0 || math.Abs(w.Gravity[2]+9.81) > 1e-6 || w.Substeps != 10 {
		t.Errorf("gravity %v", w.Gravity)
	}
	for f, obs := range want {
		frame, err := strconv.ParseFloat(f, 64)
		if err != nil {
			t.Fatal(err)
		}
		for name, m := range obs {
			got, ok, err := w.BodyTransform(object(t, sc, name), frame)
			if err != nil {
				t.Fatal(err)
			}
			if name == "Ground" {
				if ok {
					t.Errorf("the cache moved the passive ground")
				}
				continue
			}
			if !ok {
				t.Fatalf("%s at frame %s: not cached", name, f)
			}
			for i := range 16 {
				if math.Abs(got[i]-m[i]) > 1e-4 {
					t.Fatalf("%s at frame %s: %v, Blender %v", name, f, got, m)
				}
			}
		}
	}
}

// TestRigidBlowUp reads a cache held in the file whose bodies Bullet gave NaN positions at frame 88: the bodies are where Blender shows them up to frame 87, BlowUps names the frame, and from it on each body holds its frame 87 pose instead of a matrix that is not a number.
func TestRigidBlowUp(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "blowup_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.ReadOptions(data, blend.Options{FileName: "blowup_b52.blend"})
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile(filepath.Join("testdata", "blowup_b52.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fix struct {
		Frames map[string]map[string][16]float64
		Blowup map[string]int
	}
	if err := json.Unmarshal(js, &fix); err != nil {
		t.Fatal(err)
	}
	w, err := ReadRigidWorld(sc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if w == nil || w.Cache == nil || w.Cache.Disk || len(w.Cache.Frames()) != 100 || len(w.Bodies) != 3 {
		t.Fatalf("world %+v", w)
	}
	near := func(what string, got, want blend.Mat4) {
		t.Helper()
		for i := range 16 {
			if math.IsNaN(got[i]) || math.Abs(got[i]-want[i]) > 1e-4 {
				t.Fatalf("%s: %v, want %v", what, got, want)
			}
		}
	}
	want := rigidMats(fix.Frames)
	for f, obs := range want {
		frame, err := strconv.ParseFloat(f, 64)
		if err != nil {
			t.Fatal(err)
		}
		for name, m := range obs {
			got, ok, err := w.BodyTransform(object(t, sc, name), frame)
			if err != nil || !ok {
				t.Fatalf("%s at frame %s: %v, %v", name, f, ok, err)
			}
			near(name+" at frame "+f, got, m)
		}
	}
	blown, err := w.BlowUps()
	if err != nil {
		t.Fatal(err)
	}
	if len(blown) != len(fix.Blowup) {
		t.Fatalf("blow-ups %v, Blender %v", blown, fix.Blowup)
	}
	for name, f := range fix.Blowup {
		o := object(t, sc, name)
		if blown[o] != f || f != 88 {
			t.Errorf("%s blows up at %d, Blender %d", name, blown[o], f)
		}
		last := want[strconv.Itoa(f-1)][name]
		for _, frame := range []float64{float64(f) - 0.5, float64(f), 95, 100, 120} {
			got, ok, err := w.BodyTransform(o, frame)
			if err != nil || !ok {
				t.Fatalf("%s at frame %g: %v, %v", name, frame, ok, err)
			}
			near(fmt.Sprintf("%s at frame %g", name, frame), got, last)
		}
	}
}

// TestRigidSettings reads the bodies of every shape and the constraints of every kind of an unbaked world, with the settings the fixture gives them.
func TestRigidSettings(t *testing.T) {
	sc, err := blend.ReadOptions(mustRead(t, "joints_b52.blend"), blend.Options{FileName: "joints_b52.blend"})
	if err != nil {
		t.Fatal(err)
	}
	w, err := ReadRigidWorld(sc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if w.Cache != nil {
		t.Fatal("an unbaked world has a cache")
	}
	bodies := map[string]*RigidBody{}
	for _, b := range w.Bodies {
		bodies[b.Object.Name] = b
	}
	for name, shape := range map[string]string{"Box": "box", "Sphere": "sphere", "Capsule": "capsule", "Cylinder": "cylinder", "Cone": "cone", "ConvexHull": "convex_hull", "Mesh": "mesh", "Compound": "compound", "CompoundPart": "sphere", "Ground": "convex_hull", "Pusher": "convex_hull"} {
		if b := bodies[name]; b == nil || b.Shape != shape {
			t.Errorf("%s: %+v, want shape %s", name, b, shape)
		}
	}
	if b := bodies["Cone"]; b.Mass != 5 || math.Abs(b.Friction-0.7) > 1e-6 || math.Abs(b.Restitution-0.3) > 1e-6 || math.Abs(b.LinearDamping-0.2) > 1e-6 || math.Abs(b.AngularDamping-0.3) > 1e-6 || b.Passive || !b.Enabled {
		t.Errorf("cone %+v", b)
	}
	if !bodies["Ground"].Passive || bodies["Ground"].Kinematic || !bodies["Pusher"].Passive || !bodies["Pusher"].Kinematic {
		t.Errorf("ground %+v, pusher %+v", bodies["Ground"], bodies["Pusher"])
	}
	if !bodies["Box"].Deactivation || bodies["Cone"].Deactivation || !bodies["Sphere"].UseMargin || math.Abs(bodies["Sphere"].Margin-0.1) > 1e-6 {
		t.Errorf("box %+v, sphere %+v", bodies["Box"], bodies["Sphere"])
	}
	if bodies["Capsule"].Collections != 1|1<<2 || bodies["Cone"].Collections != 1 || bodies["Cylinder"].MeshSource == bodies["Cone"].MeshSource {
		t.Errorf("capsule %+v, cylinder %+v", bodies["Capsule"], bodies["Cylinder"])
	}
	cons := map[string]*RigidConstraint{}
	for _, c := range w.Constraints {
		cons[c.Kind] = c
	}
	if len(cons) != 8 {
		t.Fatalf("constraints %v", cons)
	}
	for kind, pair := range map[string][2]string{"fixed": {"Box", "Pusher"}, "point": {"Sphere", "Capsule"}, "motor": {"Compound", "Box"}} {
		if c := cons[kind]; c.Body1 == nil || c.Body2 == nil || c.Body1.Name != pair[0] || c.Body2.Name != pair[1] || !c.Enabled {
			t.Errorf("%s joins %v and %v", kind, c.Body1, c.Body2)
		}
	}
	if cons["point"].DisableCollisions || !cons["fixed"].DisableCollisions {
		t.Error("disable_collisions")
	}
	if c := cons["hinge"]; c.LimitAng != [3]bool{false, false, true} || math.Abs(c.AngLower[2]+0.5) > 1e-6 || math.Abs(c.AngUpper[2]-0.75) > 1e-6 {
		t.Errorf("hinge %+v", c)
	}
	if c := cons["slider"]; c.LimitLin != [3]bool{true, false, false} || math.Abs(c.LinLower[0]+0.25) > 1e-6 || math.Abs(c.LinUpper[0]-0.5) > 1e-6 {
		t.Errorf("slider %+v", c)
	}
	if c := cons["generic"]; c.LimitLin != [3]bool{true, true, false} || c.LimitAng != [3]bool{false, false, true} || math.Abs(c.LinUpper[1]-0.2) > 1e-6 {
		t.Errorf("generic %+v", c)
	}
	if c := cons["generic_spring"]; c.SpringLin != [3]bool{true, false, false} || c.SpringAng != [3]bool{false, true, false} || c.StiffnessLin[0] != 40 || c.StiffnessAng[1] != 20 || c.DampingLin[0] != 0.5 || c.DampingAng[1] != 0.25 {
		t.Errorf("spring %+v", c)
	}
	if c := cons["motor"]; !c.MotorAng || c.MotorLin || c.MotorAngVelocity != 2 || c.MotorAngMaxImpulse != 3 || !c.Breaking || c.BreakingThreshold != 50 {
		t.Errorf("motor %+v", c)
	}
}

func mustRead(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}
