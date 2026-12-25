package blendsim

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// The force field settings (PartDeflect) kiln reads, as Blender 5.2 writes them: forcefield's types, shape's and falloff's values, zdir's, and flag's bits.
const (
	fieldForce      = 1
	fieldVortex     = 2
	fieldWind       = 4
	fieldHarmonic   = 7
	fieldTurbulence = 11
	fieldDrag       = 12

	fieldShapePoint = 0
	fieldShapePlane = 1

	fieldFalloffSphere = 0
	fieldFalloffTube   = 1

	fieldUseMax         = 1 << 0
	fieldUseMin         = 1 << 8
	fieldAbsorption     = 1 << 13
	fieldSmokeDensity   = 1 << 17
	fieldGravityFalloff = 1 << 18
)

// fieldTypeNames names Blender's force field types, by their DNA values, for reports.
var fieldTypeNames = map[int64]string{1: "Force", 2: "Vortex", 3: "Magnetic", 4: "Wind", 5: "Curve Guide", 6: "Texture", 7: "Harmonic", 8: "Charge", 9: "Lennard-Jones", 10: "Boid", 11: "Turbulence", 12: "Drag", 13: "Fluid Flow"}

// Field is an object's force field as kiln's simulations take it, in the frame of the GLB kiln makes of the .blend, whose Y is Blender's Z.
type Field struct {
	Object *blend.Object
	// Kind is the field's Blender type (PartDeflect.forcefield), which effector weights weigh it by.
	Kind  int64
	Field scenesculpt.ForceField
}

// ReadFields reads the force fields of scene sc's objects at the places the file saves them: those kiln's simulations have, and what they approximate or leave out. A field of another type, or of no strength, is reported and left out.
func ReadFields(sc *blend.Scene) ([]Field, []string) {
	var out []Field
	var notes []string
	for _, o := range sc.Objects {
		f, ok, n := readField(o)
		notes = append(notes, n...)
		if ok {
			out = append(out, Field{Object: o, Kind: o.Value.Get("pd").Int("forcefield"), Field: f})
		}
	}
	return out, notes
}

// readField reads object o's force field, false when it has none kiln's simulations take.
func readField(o *blend.Object) (scenesculpt.ForceField, bool, []string) {
	pd := o.Value.Get("pd")
	if !pd.Valid() {
		return scenesculpt.ForceField{}, false, nil
	}
	kind := pd.Int("forcefield")
	if kind == 0 {
		return scenesculpt.ForceField{}, false, nil
	}
	var notes []string
	note := func(format string, args ...any) { notes = append(notes, o.Name+": "+fmt.Sprintf(format, args...)) }
	types := map[int64]string{fieldForce: scenesculpt.ForceFieldForce, fieldVortex: scenesculpt.ForceFieldVortex, fieldWind: scenesculpt.ForceFieldWind, fieldHarmonic: scenesculpt.ForceFieldHarmonic, fieldTurbulence: scenesculpt.ForceFieldTurbulence, fieldDrag: scenesculpt.ForceFieldDrag}
	t, ok := types[kind]
	if !ok {
		name := fieldTypeNames[kind]
		if name == "" {
			name = fmt.Sprintf("type %d", kind)
		}
		note("kiln's simulations have no %s force field, and it is left out", name)
		return scenesculpt.ForceField{}, false, notes
	}
	w := o.World
	axis := toGLB([3]float64{w[8], w[9], w[10]})
	if n := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2]); n > 0 {
		axis = [3]float64{axis[0] / n, axis[1] / n, axis[2] / n}
	}
	f := scenesculpt.ForceField{
		Type: t, Shape: scenesculpt.ForceShapePoint, Origin: toGLB([3]float64{w[12], w[13], w[14]}), Direction: axis,
		Strength: pd.Float("f_strength"), Noise: pd.Float("f_noise"), Seed: pd.Int("seed"),
	}
	switch t {
	case scenesculpt.ForceFieldDrag:
		// A drag field keeps its linear drag in the strength and its quadratic drag in the damping.
		f.Strength, f.Linear, f.Quadratic = 0, max(0, pd.Float("f_strength")), max(0, pd.Float("f_damp"))
		if f.Linear == 0 && f.Quadratic == 0 {
			note("the drag field drags nothing and is left out")
			return f, false, notes
		}
	case scenesculpt.ForceFieldHarmonic:
		// A harmonic field keeps its damping in f_damp and its rest length in f_size.
		f.Damping = max(0, pd.Float("f_damp"))
		if r := pd.Float("f_size"); r != 0 {
			note("the harmonic field's rest length %.6g is left out, so it pulls to its centre", r)
		}
	case scenesculpt.ForceFieldTurbulence:
		f.Size = pd.Float("f_size")
		if f.Size <= 0 {
			f.Size = 1
		}
	}
	if f.Type != scenesculpt.ForceFieldDrag && f.Strength == 0 {
		note("the field has no strength and is left out")
		return f, false, notes
	}
	if v := pd.Float("f_flow"); v != 0 && t != scenesculpt.ForceFieldDrag && t != scenesculpt.ForceFieldHarmonic {
		note("the field's flow %.6g, which kiln's simulations do not take, is left out", v)
	}
	switch s := pd.Int("shape"); s {
	case fieldShapePoint:
	case fieldShapePlane:
		f.Shape = scenesculpt.ForceShapePlane
	default:
		note("the field's %s shape is measured from its origin as a point", map[int64]string{2: "Surface", 3: "Every Point", 4: "Line"}[s])
	}
	flag := pd.Int("flag")
	power := pd.Float("f_power")
	if power != 0 || flag&(fieldUseMax|fieldUseMin) != 0 {
		f.Falloff, f.Power = scenesculpt.ForceFalloffSphere, max(0, power)
		switch pd.Int("falloff") {
		case fieldFalloffSphere:
		case fieldFalloffTube:
			f.Falloff = scenesculpt.ForceFalloffTube
			if pd.Float("f_power_r") != 0 || pd.Float("maxrad") != 0 || pd.Float("minrad") != 0 {
				note("the tube falloff's radial power and distances are left out, as kiln's tube falloff weakens the field by its distance from the axis alone")
			}
		default:
			note("the field's cone falloff is taken as a sphere falloff")
		}
		if flag&fieldUseMin != 0 {
			f.MinDistance = max(0, pd.Float("mindist"))
		}
		if flag&fieldUseMax != 0 {
			f.MaxDistance = max(f.MinDistance, pd.Float("maxdist"))
		}
	}
	if z := pd.Int("zdir"); z != 0 {
		note("the field acts on both sides of its plane, where Blender has it act on its %s side alone", map[int64]string{1: "positive", 2: "negative"}[z])
	}
	if flag&(fieldAbsorption|fieldGravityFalloff|fieldSmokeDensity) != 0 {
		note("the field's absorption, gravitation and smoke density settings are left out")
	}
	if err := f.Validate(); err != nil {
		note("%v; the field is left out", err)
		return f, false, notes
	}
	return f, true, notes
}

// Weigh weighs fields by effector weights ew (EffectorWeights), as Blender weighs the force fields acting on a simulation: each by the weight of all fields times that of its type, and only those of the objects in ew's collection when it names one, a field weighing nothing left out. It returns the weight of gravity too, 1 when ew is not valid.
func Weigh(fields []Field, ew blend.Value) ([]Field, float64) {
	if !ew.Valid() {
		return fields, 1
	}
	ws := ew.Floats("weight")
	g := ew.Get("group")
	var out []Field
	for _, f := range fields {
		if g.Valid() && !collectionHas(g, f.Object.Value.Block(), 0) {
			continue
		}
		w := 1.0
		if len(ws) > int(f.Kind) {
			w = ws[0] * ws[f.Kind]
		}
		if w == 0 {
			continue
		}
		f.Field.Strength *= w
		f.Field.Linear *= w
		f.Field.Quadratic *= w
		out = append(out, f)
	}
	return out, ew.Float("global_gravity")
}

// collectionHas reports whether collection c, or a collection in it, holds the object whose block is ob.
func collectionHas(c blend.Value, ob *blend.Block, depth int) bool {
	if depth > 64 {
		return false
	}
	for _, co := range c.List("gobject") {
		if co.Deref("ob") == ob {
			return true
		}
	}
	for _, ch := range c.List("children") {
		if sub := ch.Get("collection"); sub.Valid() && collectionHas(sub, ob, depth+1) {
			return true
		}
	}
	return false
}

// ReadFile reads the .blend file at path, with the files it names beside it, such as disk caches, where they are regular files.
func ReadFile(path string) (*blend.Scene, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)
	open := func(p string) ([]byte, error) {
		name := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(p, "//")))
		// The path comes from the .blend file, and reading a device or a pipe may never end.
		fi, err := os.Stat(name)
		if err != nil {
			return nil, err
		}
		if !fi.Mode().IsRegular() {
			return nil, &fs.PathError{Op: "open", Path: name, Err: errors.New("not a regular file")}
		}
		return os.ReadFile(name)
	}
	return blend.ReadOptions(data, blend.Options{Open: open, FileName: filepath.Base(path)})
}
