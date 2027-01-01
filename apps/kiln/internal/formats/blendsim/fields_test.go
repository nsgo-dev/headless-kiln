package blendsim

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// blenderField is a force field's settings as Blender's Python reads them, with its world matrix row by row.
type blenderField struct {
	Type, Shape, FalloffType, ZDirection string
	Strength, Flow, Noise, Size          float64
	Seed                                 int64
	LinearDrag, QuadraticDrag            float64
	HarmonicDamping, FalloffPower        float64
	UseMaxDistance, UseMinDistance       bool
	DistanceMax, DistanceMin             float64
	Matrix                               [4][4]float64
}

func (f *blenderField) UnmarshalJSON(b []byte) error {
	var raw struct {
		Type            string        `json:"type"`
		Shape           string        `json:"shape"`
		FalloffType     string        `json:"falloff_type"`
		ZDirection      string        `json:"z_direction"`
		Strength        float64       `json:"strength"`
		Flow            float64       `json:"flow"`
		Noise           float64       `json:"noise"`
		Size            float64       `json:"size"`
		Seed            int64         `json:"seed"`
		LinearDrag      float64       `json:"linear_drag"`
		QuadraticDrag   float64       `json:"quadratic_drag"`
		HarmonicDamping float64       `json:"harmonic_damping"`
		FalloffPower    float64       `json:"falloff_power"`
		UseMaxDistance  bool          `json:"use_max_distance"`
		UseMinDistance  bool          `json:"use_min_distance"`
		DistanceMax     float64       `json:"distance_max"`
		DistanceMin     float64       `json:"distance_min"`
		Matrix          [4][4]float64 `json:"matrix"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*f = blenderField(raw)
	return nil
}

func readFields(t *testing.T) (*blend.Scene, map[string]blenderField) {
	t.Helper()
	sc, err := ReadFile(filepath.Join("testdata", "fields_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]blenderField
	if err := json.Unmarshal(mustRead(t, "fields_b52.json"), &want); err != nil {
		t.Fatal(err)
	}
	return sc, want
}

// wantField is the force field kiln takes for Blender's field f.
func wantField(f blenderField) scenesculpt.ForceField {
	m := f.Matrix
	dir := [3]float64{m[0][2], m[2][2], -m[1][2]}
	n := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	out := scenesculpt.ForceField{
		Type: strings.ToLower(f.Type), Shape: scenesculpt.ForceShapePoint, Falloff: scenesculpt.ForceFalloffNone,
		Origin: [3]float64{m[0][3], m[2][3], -m[1][3]}, Direction: [3]float64{dir[0] / n, dir[1] / n, dir[2] / n},
		Strength: f.Strength, Noise: f.Noise, Seed: f.Seed,
	}
	switch out.Type {
	case scenesculpt.ForceFieldDrag:
		out.Strength, out.Linear, out.Quadratic = 0, f.LinearDrag, f.QuadraticDrag
	case scenesculpt.ForceFieldHarmonic:
		out.Damping = f.HarmonicDamping
	case scenesculpt.ForceFieldTurbulence:
		out.Size = f.Size
	}
	if f.Shape == "PLANE" {
		out.Shape = scenesculpt.ForceShapePlane
	}
	if f.FalloffPower != 0 || f.UseMaxDistance || f.UseMinDistance {
		out.Falloff, out.Power = strings.ToLower(f.FalloffType), f.FalloffPower
		if f.UseMinDistance {
			out.MinDistance = f.DistanceMin
		}
		if f.UseMaxDistance {
			out.MaxDistance = f.DistanceMax
		}
	}
	return out
}

func near(a, b float64) bool { return math.Abs(a-b) <= 1e-5*max(1, math.Abs(b)) }

func sameField(a, b scenesculpt.ForceField) bool {
	for i := range 3 {
		if !near(a.Origin[i], b.Origin[i]) || !near(a.Direction[i], b.Direction[i]) {
			return false
		}
	}
	for _, p := range [][2]float64{{a.Strength, b.Strength}, {a.Noise, b.Noise}, {a.Size, b.Size}, {a.Linear, b.Linear}, {a.Quadratic, b.Quadratic}, {a.Damping, b.Damping}, {a.Power, b.Power}, {a.MinDistance, b.MinDistance}, {a.MaxDistance, b.MaxDistance}} {
		if !near(p[0], p[1]) {
			return false
		}
	}
	return a.Type == b.Type && a.Shape == b.Shape && a.Falloff == b.Falloff && a.Seed == b.Seed
}

func TestFieldsMatchBlender(t *testing.T) {
	sc, want := readFields(t)
	fields, notes := ReadFields(sc)
	got := map[string]Field{}
	for _, f := range fields {
		got[f.Object.Name] = f
	}
	for name, bf := range want {
		f, ok := got[name]
		if bf.Type == "MAGNET" {
			if ok {
				t.Errorf("%s: kiln has no magnetic field, got %+v", name, f.Field)
			}
			continue
		}
		if !ok {
			t.Errorf("%s: missing", name)
			continue
		}
		if w := wantField(bf); !sameField(f.Field, w) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, f.Field, w)
		}
	}
	if len(got) != len(want)-1 {
		t.Errorf("read %d fields, want %d", len(got), len(want)-1)
	}
	for _, n := range []string{"MagnetField: kiln's simulations have no Magnetic", "WindField: the field's flow 0.5", "ForceField: the field acts on both sides of its plane, where Blender has it act on its positive side"} {
		if !slices.ContainsFunc(notes, func(s string) bool { return strings.HasPrefix(s, n) }) {
			t.Errorf("no note %q in %q", n, notes)
		}
	}
}

func TestFieldsWeigh(t *testing.T) {
	sc, _ := readFields(t)
	fields, _ := ReadFields(sc)
	strength := func(fs []Field, name string) float64 {
		for _, f := range fs {
			if f.Object.Name == name {
				return f.Field.Strength
			}
		}
		return math.NaN()
	}
	soft, g := Weigh(fields, object(t, sc, "Jelly").Value.Get("soft").Get("effector_weights"))
	if s := strength(soft, "WindField"); !near(s, 1) || g != 1 {
		t.Errorf("soft body: wind strength %v, gravity %v, want 1 and 1", s, g)
	}
	if s := strength(soft, "VortexField"); !near(s, -1.5) {
		t.Errorf("soft body: vortex strength %v, want -1.5", s)
	}
	rigid, g := Weigh(fields, sc.Value.Get("rigidbody_world").Get("effector_weights"))
	if s := strength(rigid, "WindField"); !near(s, 1.6) || !near(g, 0.5) {
		t.Errorf("rigid world: wind strength %v, gravity %v, want 1.6 and 0.5", s, g)
	}
	if len(rigid) != len(fields) {
		t.Errorf("rigid world weighs %d of %d fields", len(rigid), len(fields))
	}
	if out, g := Weigh(fields, blend.Value{}); len(out) != len(fields) || g != 1 {
		t.Errorf("no weights: %d fields, gravity %v", len(out), g)
	}
}

func TestReadLiquid(t *testing.T) {
	sc, _ := readFields(t)
	ls, notes := ReadLiquid(sc)
	if ls == nil {
		t.Fatal("no liquid domain")
	}
	roles := map[string]string{"Tank": LiquidDomain, "Water": LiquidLiquid, "Tap": LiquidInflow, "Rock": LiquidObstacle}
	if len(ls.Roles) != len(roles) {
		t.Errorf("roles %v, want %v", ls.Roles, roles)
	}
	for k, v := range roles {
		if ls.Roles[k] != v {
			t.Errorf("%s: role %q, want %q", k, ls.Roles[k], v)
		}
	}
	if ls.Resolution != 16 || ls.Frames != 24 || ls.FPS != 24 {
		t.Errorf("resolution %d, frames %d, fps %v, want 16, 24 and 24", ls.Resolution, ls.Frames, ls.FPS)
	}
	if !near(ls.Viscosity, 1.5e-3) {
		t.Errorf("viscosity %v, want 1.5e-3", ls.Viscosity)
	}
	if !near(ls.Gravity[0], 0) || !near(ls.Gravity[1], -9.81) || !near(ls.Gravity[2], 0) {
		t.Errorf("gravity %v, want (0, -9.81, 0)", ls.Gravity)
	}
	if v := ls.Velocity; v == nil || !near(v[0], 1) || !near(v[1], 0.5) || !near(v[2], 0) {
		t.Errorf("velocity %v, want (1, 0.5, 0)", v)
	}
	for _, n := range []string{"Drain: kiln liquidsim has no outflow", "Guide: kiln liquidsim has no guide effectors", "WindField: kiln liquidsim has no force fields"} {
		if !slices.ContainsFunc(notes, func(s string) bool { return strings.HasPrefix(s, n) }) {
			t.Errorf("no note %q in %q", n, notes)
		}
	}
	cloth, err := ReadFile(filepath.Join("testdata", "cloth_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	if ls, _ := ReadLiquid(cloth); ls != nil {
		t.Errorf("cloth scene has a liquid domain: %+v", ls)
	}
}

// TestReadLiquidActions reads the actions that move a liquid's effector, a board's own and that of the cart it rides, and the frame the domain's cache starts at.
func TestReadLiquidActions(t *testing.T) {
	sc, err := ReadFile(filepath.Join("testdata", "liquid_push_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	ls, notes := ReadLiquid(sc)
	if ls == nil {
		t.Fatal("no liquid domain")
	}
	got := slices.Sorted(slices.Values(ls.Actions))
	if !slices.Equal(got, []string{"BoardAction", "CartAction"}) || ls.Start != 5 || ls.Frames != 12 || len(notes) != 0 {
		t.Errorf("actions %v from frame %d for %d, notes %v, want the board's and the cart's from 5 for 12 and no note", got, ls.Start, ls.Frames, notes)
	}
}

// TestReadFileOnlyRegularFiles reads files beside a .blend file through the scene ReadFile returns: a file there is read, and a link to a device, whose reads may never end, is refused, as a pipe is.
func TestReadFileOnlyRegularFiles(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "fields_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, b := range map[string][]byte{"scene.blend": data, "cache.bphys": []byte("BPHYSICS")} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sc, err := ReadFile(filepath.Join(dir, "scene.blend"))
	if err != nil {
		t.Fatal(err)
	}
	if b, err := sc.ReadFile(sc.Value, "//cache.bphys"); err != nil || string(b) != "BPHYSICS" {
		t.Errorf("cache.bphys: read %q, %v", b, err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Symlink(os.DevNull, filepath.Join(dir, "device.bphys")); err != nil {
		t.Fatal(err)
	}
	if b, err := sc.ReadFile(sc.Value, "//device.bphys"); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("a device: read %q, %v, want it refused", b, err)
	}
}
