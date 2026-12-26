package scenelod

import (
	"image"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func equalTex(grey uint8) *scenemodel.Texture {
	img := image.NewGray(image.Rect(0, 0, 2, 2))
	for i := range img.Pix {
		img.Pix[i] = grey
	}
	return &scenemodel.Texture{Image: img, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
}

// everyMap returns a material with every map, its textures its own, and with the extensions on whose settings count only then.
func everyMap() scenemodel.Material {
	m := scenemodel.Material{
		Specular:    scenemodel.MaterialSpecular{Enabled: true, Factor: 0.2, Color: math3d.Vec3{X: 0.3, Y: 0.3, Z: 0.3}},
		Iridescence: scenemodel.MaterialIridescence{Factor: 0.2, IOR: 1.4, ThicknessMinimum: 100, ThicknessMaximum: 300},
		ClipPlanes:  &render3d.ClipPlanes{Planes: []render3d.ClipPlane{{Normal: math3d.Vec3{Y: 1}}}},
	}
	v := reflect.ValueOf(&m).Elem()
	for i := range v.NumField() {
		if v.Field(i).Type() == reflect.TypeFor[*scenemodel.Texture]() {
			v.Field(i).Set(reflect.ValueOf(equalTex(10)))
		}
	}
	return m
}

// eachChange calls try with v changed in one place after another, and puts v back.
func eachChange(t *testing.T, path string, v reflect.Value, try func(path string)) {
	t.Helper()
	old := reflect.New(v.Type()).Elem()
	old.Set(v)
	defer v.Set(old)
	switch v.Type() {
	case reflect.TypeFor[*scenemodel.Texture]():
		v.Set(reflect.ValueOf(equalTex(200)))
		try(path)
		if !old.IsNil() {
			v.SetZero()
			try(path + " removed")
		}
		return
	case reflect.TypeFor[image.Image]():
		v.Set(reflect.ValueOf(equalTex(200).Image))
		try(path)
		return
	case reflect.TypeFor[*render3d.GPUTexture](), reflect.TypeFor[*render3d.GPUCubemap](), reflect.TypeFor[*render3d.GPUSampler]():
		v.Set(reflect.New(v.Type().Elem()))
		try(path)
		return
	}
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(!v.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(v.Int() + 1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(v.Uint() + 1)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(v.Float() + 0.5)
	case reflect.String:
		v.SetString(v.String() + "x")
	case reflect.Struct:
		for i := range v.NumField() {
			eachChange(t, path+"."+v.Type().Field(i).Name, v.Field(i), try)
		}
		return
	case reflect.Array:
		for i := range v.Len() {
			eachChange(t, path+"[]", v.Index(i), try)
		}
		return
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		reflect.Copy(v, old)
		eachChange(t, path+"[]", v.Index(0), try)
		return
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(reflect.ValueOf("x"), reflect.Zero(v.Type().Elem()))
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		if !old.IsNil() {
			v.Elem().Set(old.Elem())
		}
		eachChange(t, path, v.Elem(), try)
		return
	default:
		t.Fatalf("%s: this test cannot change a %s", path, v.Type())
	}
	try(path)
}

// A material that differs from another in one field is another material, whatever field it is: this walks the fields there are, so one that NSGo Game adds is not forgotten.
func TestMaterialsDifferInEveryField(t *testing.T) {
	ignored := map[string]string{
		"Name":   "what a material is called does not show",
		"Extras": "data for other tools does not show",
	}
	was, now := everyMap(), everyMap()
	cache := map[*scenemodel.Texture][32]byte{}
	v := reflect.ValueOf(&now).Elem()
	tried := 0
	for i := range v.NumField() {
		field := v.Type().Field(i).Name
		eachChange(t, field, v.Field(i), func(path string) {
			if strings.Contains(path, "Transform.Center") {
				return // what a map turns about, and these do not turn
			}
			tried++
			_, skip := ignored[field]
			for _, tol := range []float64{0, 1e-6, DefaultMaterialMergeTolerance} {
				if got := MaterialsApproxEqual(was, now, tol, cache); got != skip {
					t.Errorf("changing %s, tolerance %g: equal is %v", path, tol, got)
				}
			}
		})
	}
	if !MaterialsApproxEqual(was, now, 0, cache) {
		t.Error("two materials with equal maps of their own differ")
	}
	t.Logf("%d changes to %d fields", tried, v.NumField())
}

// Materials that draw the same are one, however they are written.
func TestMaterialsThatDrawTheSameAreEqual(t *testing.T) {
	type edit = func(m *scenemodel.Material)
	rim := resource.DefaultToonRimThreshold
	specular := func(on bool, factor, color float32) edit {
		return func(m *scenemodel.Material) {
			m.Specular = scenemodel.MaterialSpecular{Enabled: on, Factor: factor, Color: math3d.Vec3{X: color, Y: color, Z: color}}
		}
	}
	shader := func(m *scenemodel.Material) {
		m.Shader = &scenemodel.CustomShader{Path: "a.wgsl", Source: "x", Params: []scenemodel.ShaderParam{{Name: "map", Texture: equalTex(7)}}}
	}
	for _, c := range []struct {
		name string
		tol  float64
		a, b edit
	}{
		{"index of refraction", 0, nil, func(m *scenemodel.Material) { m.IOR = render3d.DefaultMaterialIOR }},
		{"specular at its defaults", 0, nil, specular(true, 1, 1)},
		{"specular off", 0, nil, specular(false, 0.3, 1)},
		{"iridescence of no strength", 0, nil, func(m *scenemodel.Material) {
			m.Iridescence = scenemodel.MaterialIridescence{IOR: 1.3, ThicknessMinimum: 100, ThicknessMaximum: 400}
		}},
		{"no clipping planes", 0, nil, func(m *scenemodel.Material) { m.ClipPlanes = &render3d.ClipPlanes{} }},
		{"default rim threshold", 0, nil, func(m *scenemodel.Material) { m.Toon.RimThreshold = &rim }},
		{"shaders of their own", 0, shader, shader},
		{"sampler written out", 0, func(m *scenemodel.Material) { m.BaseColorTexture = equalTex(7) }, func(m *scenemodel.Material) {
			m.BaseColorTexture = equalTex(7)
			s := &m.BaseColorTexture.Sampler
			s.Label, s.MaxLOD, s.MaxAnisotropy = "wood", 32, 1
		}},
		{"a colour within the tolerance", 0.01, nil, func(m *scenemodel.Material) { m.BaseColor.X = 0.995 }},
		{"a specular factor within the tolerance", 0.01, specular(true, 0.5, 1), specular(true, 0.505, 1)},
		{"a setting within rounding", 1e-6, nil, func(m *scenemodel.Material) { m.Sheen.Roughness = 5e-7 }},
		{"a coordinate within rounding", 1e-6, nil, func(m *scenemodel.Material) { m.UVTransform.Offset[0] = 5e-7 }},
	} {
		a := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 0.5, W: 1}, Roughness: 0.5}
		b := a
		if c.a != nil {
			c.a(&a)
		}
		c.b(&b)
		cache := map[*scenemodel.Texture][32]byte{}
		if !MaterialsApproxEqual(a, b, c.tol, cache) || !MaterialsApproxEqual(b, a, c.tol, cache) {
			t.Errorf("%s: the materials differ", c.name)
		}
	}
}

// The tolerance is for factors: a length, such as how far light goes under a surface, stays apart when it is a few millimetres off.
func TestMaterialToleranceIsForFactors(t *testing.T) {
	a := scenemodel.Material{Subsurface: render3d.SubsurfaceFeature{Amount: 1, Radius: 0.001}}
	b := a
	b.Subsurface.Radius = 0.006
	if MaterialsApproxEqual(a, b, DefaultMaterialMergeTolerance, map[*scenemodel.Texture][32]byte{}) {
		t.Error("1 mm and 6 mm of scattering are taken for one")
	}
	a, b = scenemodel.Material{Metallic: 0.5}, scenemodel.Material{Metallic: 0.5000001}
	if MaterialsApproxEqual(a, b, 0, map[*scenemodel.Texture][32]byte{}) {
		t.Error("without a tolerance two factors are taken for one")
	}
}
