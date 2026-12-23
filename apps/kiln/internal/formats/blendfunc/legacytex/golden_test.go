package legacytex

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// floats decodes a base64 little-endian float32 array written by testdata/gen/lharness.py.
type floats []float32

func (f *floats) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	*f = make(floats, len(raw)/4)
	for i := range *f {
		(*f)[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:]))
	}
	return nil
}

func (f floats) vec3(i int) [3]float32 { return [3]float32{f[3*i], f[3*i+1], f[3*i+2]} }

type params map[string]any

func (p params) f(k string) float32 {
	v, ok := p[k].(float64)
	if !ok {
		panic(fmt.Sprintf("param %q is %T", k, p[k]))
	}
	return float32(v)
}

func (p params) i(k string) int { return int(p.f(k)) }

func (p params) b(k string) bool {
	v, ok := p[k].(bool)
	if !ok {
		panic(fmt.Sprintf("param %q is %T", k, p[k]))
	}
	return v
}

func (p params) s(k string) string {
	v, ok := p[k].(string)
	if !ok {
		panic(fmt.Sprintf("param %q is %T", k, p[k]))
	}
	return v
}

type goldenCase struct {
	Name   string            `json:"name"`
	Params params            `json:"params"`
	Out    map[string]floats `json:"out"`
}

type golden struct {
	Blender string            `json:"blender"`
	N       int               `json:"n"`
	Inputs  map[string]floats `json:"inputs"`
	Cases   []goldenCase      `json:"cases"`
}

func loadGolden(t *testing.T, suite string) *golden {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", suite+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var g golden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Cases) == 0 {
		t.Fatalf("%s: no cases", suite)
	}
	return &g
}

func (g *golden) in(name string) floats { return g.Inputs[name] }

// goldenTol is the allowed difference from Blender, relative to max(1, |want|).
const goldenTol = 1e-5

// checker counts mismatches of one case's outputs against Blender and reports the first few.
type checker struct {
	t      *testing.T
	name   string
	bad    int
	worst  float64
	report int
}

func newChecker(t *testing.T, name string) *checker { return &checker{t: t, name: name} }

func (c *checker) near(out string, i int, got, want float32) {
	d := math.Abs(float64(got) - float64(want))
	scale := math.Max(1, math.Abs(float64(want)))
	if got == want || (math.IsNaN(float64(got)) && math.IsNaN(float64(want))) || d <= goldenTol*scale {
		return
	}
	c.bad++
	c.worst = math.Max(c.worst, d/scale)
	if c.report < 5 {
		c.report++
		c.t.Errorf("%s %s[%d]: got %.9g, want %.9g (diff %.3g)", c.name, out, i, got, want, d)
	}
}

func (c *checker) done() {
	if c.bad > 0 {
		c.t.Errorf("%s: %d values off, worst relative difference %.3g", c.name, c.bad, c.worst)
	}
}
