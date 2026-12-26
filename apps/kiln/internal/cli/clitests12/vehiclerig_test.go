package clitests12

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/vehicle3d"
)

// The generator's wheel radii at scale 1: wheelR in buildVehicleRover and buildVehicleCart.
const (
	roverWheelRadius = 0.44
	cartWheelRadius  = 0.56
)

type vehiclerigDoc struct {
	clitexpack.VehiclerigResult
	Error string `json:"error"`
}

func genVehicle(t *testing.T, dir, typ string, seed int) string {
	t.Helper()
	out := filepath.Join(dir, typ+strconv.Itoa(seed)+".glb")
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "vehicle", "-type", typ, "-seed", strconv.Itoa(seed), "-o", out); code != 0 {
		t.Fatalf("vehicle -type %s: exit %d: %s", typ, code, stderr)
	}
	return out
}

func runVehiclerig(t *testing.T, args ...string) vehiclerigDoc {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"vehiclerig", "-json"}, args...)...)
	var doc vehiclerigDoc
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("vehiclerig %v: exit %d, bad JSON %q: %v (stderr %s)", args, code, stdout, err, stderr)
	}
	if code != 0 {
		t.Fatalf("vehiclerig %v: exit %d: %s", args, code, doc.Error)
	}
	return doc
}

// loadDrawables loads a GLB and returns its drawables by node name.
func loadDrawables(t *testing.T, path string) map[string]*scenemodel.Drawable {
	t.Helper()
	sc, _, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v", path, err)
	}
	out := map[string]*scenemodel.Drawable{}
	for _, d := range sc.Built.Drawables {
		out[d.Node.Name] = d
	}
	return out
}

// checkWheelPivot checks that a wheel node sits at its hub and its mesh is centred on the node: the tread reaches the radius about the local axle and spans the width symmetrically.
func checkWheelPivot(t *testing.T, d *scenemodel.Drawable, w authormeshislands.VehicleRigWheel) {
	t.Helper()
	pos := d.Node.Local.Pos
	for k, v := range []float32{pos.X, pos.Y, pos.Z} {
		if !clitest2.Near(float64(v), w.Hub[k], 1e-4) {
			t.Fatalf("%s: node at %v, hub %v", w.Name, pos, w.Hub)
		}
	}
	maxR, aLo, aHi := 0.0, math.Inf(1), math.Inf(-1)
	for _, p := range d.Parts {
		for _, v := range p.Mesh.Positions {
			maxR = max(maxR, math.Hypot(float64(v.Y), float64(v.Z)))
		}
	}
	for _, p := range d.Parts {
		for _, v := range p.Mesh.Positions {
			if math.Hypot(float64(v.Y), float64(v.Z)) >= 0.97*w.Radius {
				aLo, aHi = min(aLo, float64(v.X)), max(aHi, float64(v.X))
			}
		}
	}
	if !clitest2.Near(maxR, w.Radius, 0.02*w.Radius) {
		t.Errorf("%s: mesh reaches %.4f from its pivot, radius %.4f", w.Name, maxR, w.Radius)
	}
	if !clitest2.Near(aLo+aHi, 0, 1e-3) || !clitest2.Near(aHi-aLo, w.Width, 1e-3) {
		t.Errorf("%s: tread spans [%.4f, %.4f] about the pivot, width %.4f", w.Name, aLo, aHi, w.Width)
	}
}

func TestVehiclerigAutoFindsGeneratorWheels(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		typ    string
		seed   int
		radius float64
		axles  []float64 // hub Z per axle, front first
		trackX float64
		codes  []string
	}{
		{"rover", 2, roverWheelRadius, []float64{1.34, -1.28}, 0.96, []string{"FL", "FR", "RL", "RR"}},
		{"rover", 1, roverWheelRadius, []float64{1.44, 0.02, -1.42}, 0.96, []string{"FL", "FR", "ML", "MR", "RL", "RR"}},
		{"cart", 1, cartWheelRadius, []float64{-0.15}, 0.84, []string{"FL", "FR"}},
	} {
		t.Run(tc.typ+strconv.Itoa(tc.seed), func(t *testing.T) {
			in := genVehicle(t, dir, tc.typ, tc.seed)
			out := filepath.Join(dir, tc.typ+strconv.Itoa(tc.seed)+".rig.glb")
			doc := runVehiclerig(t, in, "-convention", "nsgo", "-o", out)
			if len(doc.Wheels) != len(tc.codes) {
				t.Fatalf("found %d wheels, want %d: %+v", len(doc.Wheels), len(tc.codes), doc.Wheels)
			}
			draws := loadDrawables(t, out)
			if _, ok := draws["body"]; !ok {
				t.Fatalf("no body node in %v", draws)
			}
			for i, w := range doc.Wheels {
				if w.Code != tc.codes[i] {
					t.Errorf("wheel %d is %s, want %s", i, w.Code, tc.codes[i])
				}
				if math.Abs(w.Radius-tc.radius) > 0.02*tc.radius {
					t.Errorf("%s radius %.4f, generator %.4f", w.Code, w.Radius, tc.radius)
				}
				// The generator faces +Z, so +X is the vehicle's left.
				wantX := tc.trackX
				if w.Side == "right" {
					wantX = -wantX
				}
				if !clitest2.Near(w.Hub[0], wantX, 0.01) || !clitest2.Near(w.Hub[1], tc.radius, 0.01) || !clitest2.Near(w.Hub[2], tc.axles[i/2], 0.01) {
					t.Errorf("%s hub %v, want (%.2f, %.2f, %.2f)", w.Code, w.Hub, wantX, tc.radius, tc.axles[i/2])
				}
				if w.Name != w.Axle+"-"+w.Side {
					t.Errorf("%s named %q", w.Code, w.Name)
				}
				d := draws[w.Name]
				if d == nil {
					t.Fatalf("no node %q", w.Name)
				}
				checkWheelPivot(t, d, w)
			}
		})
	}
}

func TestVehiclerigRejectsWheellessVehicle(t *testing.T) {
	in := genVehicle(t, t.TempDir(), "spaceship", 1)
	code, _, stderr := clitest1.RunCapture(t, "vehiclerig", in, "-convention", "nsgo")
	if code == 0 || !strings.Contains(stderr, "-wheels") {
		t.Fatalf("exit %d, stderr %q; want a failure that points at -wheels", code, stderr)
	}
}

func TestVehiclerigConfigRoundTrips(t *testing.T) {
	dir := t.TempDir()
	in := genVehicle(t, dir, "rover", 2)
	for _, drive := range []string{"fwd", "rwd", "awd"} {
		cfgPath := filepath.Join(dir, drive+".vehicle.yaml")
		doc := runVehiclerig(t, in, "-convention", "nsgo", "-drive", drive, "-config", cfgPath, "-o", filepath.Join(dir, drive+".glb"))
		data, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := vehicle3d.ParseConfig(data)
		if err != nil {
			t.Fatalf("%s: %v", drive, err)
		}
		again, err := vehicle3d.EncodeConfig(cfg)
		if err != nil || !bytes.Equal(again, data) {
			t.Fatalf("%s: config does not round-trip (%v)", drive, err)
		}
		if len(cfg.Wheels) != len(doc.Wheels) {
			t.Fatalf("%s: %d config wheels, %d found", drive, len(cfg.Wheels), len(doc.Wheels))
		}
		for i, wc := range cfg.Wheels {
			w := doc.Wheels[i]
			front := w.Axle == "front"
			wantDrive := drive == "awd" || (drive == "fwd") == front
			if wc.Name != w.Name || wc.Steer != front || wc.Drive != wantDrive || !wc.Brake {
				t.Errorf("%s: wheel %+v for %s", drive, wc, w.Code)
			}
			if !clitest2.Near(float64(wc.Radius), w.Radius, 1e-6) || !clitest2.Near(float64(wc.RestLength), w.RestLength, 1e-6) {
				t.Errorf("%s: %s radius %v rest %v, report %v %v", drive, w.Code, wc.Radius, wc.RestLength, w.Radius, w.RestLength)
			}
			// Chassis space faces -Z with +X right: the front-left wheel sits at -X, -Z.
			if (wc.Anchor[0] < 0) != (w.Side == "left") || (wc.Anchor[2] < 0) != front {
				t.Errorf("%s: %s anchor %v", drive, w.Code, wc.Anchor)
			}
		}
	}
}

func decodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func renderSmall(t *testing.T, in, out string) image.Image {
	t.Helper()
	if code, _, stderr := clitest1.RunCapture(t, "render", in, "-size", "64x36", "-device", "cpu", "-o", out); code != 0 {
		t.Fatalf("render %s: exit %d: %s", in, code, stderr)
	}
	return decodePNG(t, out)
}

func TestVehiclerigUnrealSkeleton(t *testing.T) {
	dir := t.TempDir()
	in := genVehicle(t, dir, "rover", 2)
	out := filepath.Join(dir, "unreal.glb")
	doc := runVehiclerig(t, in, "-convention", "unreal", "-skeleton", "-o", out)
	if doc.Root != "Root" {
		t.Fatalf("root %q", doc.Root)
	}
	draws := loadDrawables(t, out)
	var skinned *scenemodel.Drawable
	for _, d := range draws {
		if d.Skin != nil {
			skinned = d
		}
	}
	if skinned == nil || len(draws) != 1 {
		t.Fatalf("want one skinned mesh, got %d drawables", len(draws))
	}
	var names []string
	for _, j := range skinned.Skin.Joints {
		names = append(names, j.Name)
	}
	want := "Root wheel_front_left wheel_front_right wheel_rear_left wheel_rear_right"
	if strings.Join(names, " ") != want {
		t.Fatalf("bones %v, want %s", names, want)
	}
	for i, w := range doc.Wheels {
		j := skinned.Skin.Joints[i+1]
		if j.Parent() != skinned.Skin.Joints[0] {
			t.Errorf("%s is not a child of Root", j.Name)
		}
		p := j.Local.Pos
		if !clitest2.Near(float64(p.X), w.Hub[0], 1e-4) || !clitest2.Near(float64(p.Y), w.Hub[1], 1e-4) || !clitest2.Near(float64(p.Z), w.Hub[2], 1e-4) {
			t.Errorf("%s at %v, hub %v", j.Name, p, w.Hub)
		}
	}
	// Every vertex follows exactly one bone, so the wheels spin without deforming.
	for _, p := range skinned.Parts {
		for v, wt := range p.Skin.Weights {
			if wt.X != 1 || wt.Y != 0 || wt.Z != 0 || wt.W != 0 {
				t.Fatalf("vertex %d weights %v", v, wt)
			}
		}
	}
	// The rigged vehicle draws where the input did.
	a := renderSmall(t, in, filepath.Join(dir, "in.png"))
	b := renderSmall(t, out, filepath.Join(dir, "out.png"))
	if d := imageMaxDiff(a, b); d > 3 {
		t.Fatalf("rigged render differs from the input by up to %d per channel", d)
	}
}

func imageMaxDiff(a, b image.Image) int {
	if a.Bounds() != b.Bounds() {
		return 255
	}
	worst := 0
	r := a.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			ar, ag, ab, aa := a.At(x, y).RGBA()
			br, bg, bb, ba := b.At(x, y).RGBA()
			for _, d := range []int{int(ar>>8) - int(br>>8), int(ag>>8) - int(bg>>8), int(ab>>8) - int(bb>>8), int(aa>>8) - int(ba>>8)} {
				worst = max(worst, max(d, -d))
			}
		}
	}
	return worst
}

func TestVehiclerigExplicitWheelsUnity(t *testing.T) {
	dir := t.TempDir()
	in := genVehicle(t, dir, "rover", 2)
	named := filepath.Join(dir, "named.glb")
	auto := runVehiclerig(t, in, "-convention", "nsgo", "-o", named)
	out := filepath.Join(dir, "unity.glb")
	doc := runVehiclerig(t, named, "-convention", "unity", "-wheels", "FL=front-left,FR=front-right,RL=rear-left,RR=rear-right", "-o", out)
	if len(doc.Wheels) != 4 || doc.Body != "Body" {
		t.Fatalf("wheels %+v body %q", doc.Wheels, doc.Body)
	}
	for i, w := range doc.Wheels {
		a := auto.Wheels[i]
		if w.Code != a.Code || w.Source != a.Name || w.Name != "Wheel_"+w.Code || w.Collider != "WheelCollider_"+w.Code {
			t.Errorf("wheel %+v from %+v", w, a)
		}
		for k := range 3 {
			if !clitest2.Near(w.Hub[k], a.Hub[k], 1e-4) {
				t.Errorf("%s hub %v, auto %v", w.Code, w.Hub, a.Hub)
			}
		}
		// The whole named wheel includes the tread lugs, whose corners stand a little proud of the drum the automatic fit used.
		if !clitest2.Near(w.Radius, a.Radius, 0.01*a.Radius) || w.Triangles != a.Triangles {
			t.Errorf("%s radius %v tris %d, auto %v %d", w.Code, w.Radius, w.Triangles, a.Radius, a.Triangles)
		}
	}
	draws := loadDrawables(t, out)
	for _, w := range doc.Wheels {
		if d := draws[w.Name]; d == nil {
			t.Errorf("no node %s", w.Name)
		} else {
			checkWheelPivot(t, d, w)
		}
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	sockets, err := authorcrowd.ListSockets(data)
	if err != nil {
		t.Fatal(err)
	}
	at := map[string][3]float64{}
	for _, s := range sockets {
		at[s.Name] = s.WorldPosition
	}
	for _, w := range doc.Wheels {
		p, ok := at[w.Collider]
		if !ok || !clitest2.Near(p[0], w.Hub[0], 1e-4) || !clitest2.Near(p[1], w.Hub[1], 1e-4) || !clitest2.Near(p[2], w.Hub[2], 1e-4) {
			t.Errorf("%s at %v (found %v), hub %v", w.Collider, p, ok, w.Hub)
		}
	}
}

func TestVehiclerigForwardAxis(t *testing.T) {
	dir := t.TempDir()
	in := genVehicle(t, dir, "rover", 2)
	doc := runVehiclerig(t, in, "-convention", "nsgo", "-forward", "-z", "-o", filepath.Join(dir, "back.glb"))
	// Facing -Z, the generator's rear axle is the front and -X is the left.
	fl := doc.Wheels[0]
	if fl.Code != "FL" || !clitest2.Near(fl.Hub[2], -1.28, 0.01) || !clitest2.Near(fl.Hub[0], -0.96, 0.01) {
		t.Fatalf("FL %+v", fl)
	}
}

func TestVehiclerigDeterministic(t *testing.T) {
	dir := t.TempDir()
	in := genVehicle(t, dir, "rover", 1)
	var glbs, cfgs [2][]byte
	for i := range 2 {
		out := filepath.Join(dir, "d"+strconv.Itoa(i)+".glb")
		cfg := filepath.Join(dir, "d"+strconv.Itoa(i)+".vehicle.yaml")
		runVehiclerig(t, in, "-convention", "unreal", "-skeleton", "-config", cfg, "-o", out)
		var err error
		if glbs[i], err = os.ReadFile(out); err != nil {
			t.Fatal(err)
		}
		if cfgs[i], err = os.ReadFile(cfg); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(glbs[0], glbs[1]) || !bytes.Equal(cfgs[0], cfgs[1]) {
		t.Fatal("two runs wrote different files")
	}
}

func TestVehiclerigUsage(t *testing.T) {
	in := genVehicle(t, t.TempDir(), "rover", 2)
	for _, args := range [][]string{
		{in},
		{in, "-convention", "godot"},
		{in, "-convention", "unity", "-skeleton"},
		{in, "-convention", "nsgo", "-wheels", "FX=a"},
		{in, "-convention", "nsgo", "-wheels", "FL=a,FR=a"},
		{in, "-convention", "nsgo", "-forward", "up"},
		{in, "-convention", "nsgo", "-drive", "4wd"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"vehiclerig"}, args...)...); code != 2 {
			t.Errorf("vehiclerig %v: exit %d, want 2", args[1:], code)
		}
	}
	code, _, stderr := clitest1.RunCapture(t, "vehiclerig", in, "-convention", "nsgo", "-wheels", "FL=nope", "-o", filepath.Join(t.TempDir(), "x.glb"))
	if code == 0 || !strings.Contains(stderr, "nope") {
		t.Errorf("unknown node: exit %d, %q", code, stderr)
	}
}
