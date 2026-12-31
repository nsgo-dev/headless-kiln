package usdread

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"math/rand"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func mustParse(t testing.TB, data []byte, name string) *Layer {
	t.Helper()
	l, err := Parse(data, name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// dumpLayer writes what l holds in one order for both formats: numbers at single precision, properties and fields by name, true as 1 and a list of one as its item.
func dumpLayer(l *Layer) string {
	var b strings.Builder
	var value func(v *Value) string
	fields := func(m map[string]Value) string {
		var out []string
		for _, k := range slices.Sorted(maps.Keys(m)) {
			v := m[k]
			out = append(out, k+"="+value(&v)+":"+v.Op)
		}
		return strings.Join(out, " ")
	}
	value = func(v *Value) string {
		if v == nil {
			return "nil"
		}
		switch {
		case v.Kind == KindToken && v.Str == "true":
			return "1"
		case v.Kind == KindToken && v.Str == "false":
			return "0"
		case v.Kind == KindList && len(v.Items) == 1:
			return value(&v.Items[0])
		}
		switch v.Kind {
		case KindNumber:
			return fmt.Sprintf("%.6g", v.Num)
		case KindDict:
			var types []string
			for _, k := range slices.Sorted(maps.Keys(v.Dict)) {
				types = append(types, v.Dict[k].Type)
			}
			return fmt.Sprintf("{%s %v}", fields(v.Dict), types)
		case KindSamples:
			s := fmt.Sprintf("samples%v", v.Times)
			for i := range v.Items {
				s += " " + value(&v.Items[i])
			}
			return s
		case KindTuple, KindList:
			s := ""
			for i := range v.Items {
				s += " " + value(&v.Items[i])
			}
			for _, x := range v.Nums {
				s += fmt.Sprintf(" %.6g", x)
			}
			return fmt.Sprintf("%d/%d[%s]", v.Kind, v.Width, s)
		}
		return fmt.Sprintf("%d(%s|%s|%s)", v.Kind, v.Str, v.Asset, v.Target)
	}
	var prim func(p *Prim, in string)
	prim = func(p *Prim, in string) {
		fmt.Fprintf(&b, "%s%s %s %q (%s) refs %+v arcs %v\n", in, p.Specifier, p.Type, p.Name, fields(p.Meta), p.Refs, p.Arcs)
		for _, n := range slices.Sorted(slices.Values(p.AttrOrder)) {
			a := p.Attrs[n]
			fmt.Fprintf(&b, "%s  %s %s array %v uniform %v custom %v rel %v = %s; %s -> %v %v (%s)\n", in, a.Name, a.Type, a.Array, a.Uniform, a.Custom, a.Rel, value(a.Default), value(a.Samples), a.Connect, a.Targets, fields(a.Meta))
		}
		for _, s := range p.VariantOrder {
			for _, n := range slices.Sorted(maps.Keys(p.Variants[s])) {
				fmt.Fprintf(&b, "%s variant %s\n", in, s)
				prim(p.Variants[s][n], in+"  ")
			}
		}
		for _, c := range p.Children {
			prim(c, in+"  ")
		}
	}
	fmt.Fprintf(&b, "%s (%s) %v\n", l.Path, fields(l.Meta), l.SubLayers)
	for _, p := range l.Prims {
		prim(p, "")
	}
	return b.String()
}

func sameLayer(t *testing.T, what string, got, want *Layer) {
	t.Helper()
	g, w := strings.Split(dumpLayer(got), "\n"), strings.Split(dumpLayer(want), "\n")
	for i := range max(len(g), len(w)) {
		var a, b string
		if i < len(g) {
			a = g[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a != b {
			t.Fatalf("%s: line %d is\n%s\nwant\n%s", what, i, a, b)
		}
	}
}

// TestCrateReadsAsText reads layers OpenUSD wrote, types.usdc by usdcat 25.11 and old-<version>.usdc by OpenUSD 26.03 asked for each version that changed the format, and finds in each what the text it wrote them from holds.
func TestCrateReadsAsText(t *testing.T) {
	for _, c := range []struct {
		text   string
		crates []string
	}{
		{"types.usda", []string{"types.usdc"}},
		{"old.usda", []string{"old-0.0.1.usdc", "old-0.1.0.usdc", "old-0.4.0.usdc", "old-0.5.0.usdc", "old-0.6.0.usdc", "old-0.7.0.usdc"}},
	} {
		want := mustParse(t, fixture(t, c.text), "dir/layer")
		for _, name := range c.crates {
			sameLayer(t, name, mustParse(t, fixture(t, name), "dir/layer"), want)
		}
	}
}

func TestEncodeCrateRoundTrips(t *testing.T) {
	for _, name := range []string{"types.usda", "old.usda", "types.usdc", "blender.usdc"} {
		l := mustParse(t, fixture(t, name), "layer")
		for _, p := range l.Prims {
			// Version 0.8.0 has no time codes.
			delete(p.Attrs, "tc")
			p.AttrOrder = slices.DeleteFunc(p.AttrOrder, func(s string) bool { return s == "tc" })
		}
		data, err := EncodeCrate(l)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		again, err := EncodeCrate(mustParse(t, data, "layer"))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		sameLayer(t, name, mustParse(t, data, "layer"), l)
		if !bytes.Equal(data, again) {
			t.Errorf("%s: a layer read back is written as other bytes", name)
		}
	}
}

func TestEncodeCrateRefusesWhatItCannotWrite(t *testing.T) {
	for body, want := range map[string]string{
		`def "A" (inherits = </B>) {}`:           "inherits",
		`def "A" (unheardOf = 1) {}`:             "unheardOf",
		`def "A" { float3 x = (1, 2) }`:          "float3",
		`def "A" { pathExpression x = "//A" }`:   "pathExpression",
		`def "A" { rel to = </A/B.x[/C].y> }`:    "not the path",
		`def "A" (delete apiSchemas = ["X"]) {}`: "delete",
	} {
		_, err := EncodeCrate(mustParse(t, []byte("#usda 1.0\n"+body), "a"))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want an error naming %s", body, err, want)
		}
	}
}

func TestLZ4(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	noise := make([]byte, 100000)
	rng.Read(noise)
	few := make([]byte, 100000)
	for i := range few {
		few[i] = byte(rng.Intn(3))
	}
	for _, src := range [][]byte{nil, {1}, []byte("abcabcabcabcabcabcabcabc"), bytes.Repeat([]byte{7}, 70000), noise, few, slices.Concat(noise[:300], few, noise[:300])} {
		packed := fastCompress(src)
		if n := len(src) + len(src)/255 + 17; len(packed) > n {
			t.Errorf("%d bytes packed to %d", len(src), len(packed))
		}
		got, err := fastDecompress(packed, len(src))
		if err != nil || !bytes.Equal(got, src) {
			t.Fatalf("%d bytes: %d back, %v", len(src), len(got), err)
		}
		if len(src) > 0 {
			if _, err := fastDecompress(packed, len(src)-1); err == nil {
				t.Errorf("%d bytes unpacked past the limit", len(src))
			}
		}
		// Two chunks, as a buffer past LZ4's largest block has.
		double := []byte{2}
		for range 2 {
			double = append(binary.LittleEndian.AppendUint32(double, uint32(len(packed)-1)), packed[1:]...)
		}
		if got, err := fastDecompress(double, 2*len(src)); err != nil || !bytes.Equal(got, slices.Concat(src, src)) {
			t.Fatalf("two chunks of %d bytes: %d back, %v", len(src), len(got), err)
		}
	}
	for _, bad := range [][]byte{nil, {0}, {0, 0xF0}, {0, 0xF0, 255}, {0, 0x10}, {0, 0x10, 1, 0, 0}, {0, 0x10, 1, 2, 0}, {0, 0x1F, 1, 1, 0, 255}, {1}, {1, 9, 0, 0, 0, 1}, {200, 255, 255, 255, 255}} {
		if got, err := fastDecompress(bad, 1000); err == nil {
			t.Errorf("%v unpacks to %v", bad, got)
		}
	}
	if packed := fastCompress(bytes.Repeat([]byte{7}, 70000)); len(packed) > 400 {
		t.Errorf("70000 equal bytes pack to %d", len(packed))
	}
}

func TestHalfs(t *testing.T) {
	for i := range 1 << 16 {
		h := uint16(i)
		if v := halfToFloat(h); !math.IsNaN(v) && floatToHalf(v) != h {
			t.Fatalf("half %#x is %v, written %#x", h, v, floatToHalf(v))
		}
	}
	for v, want := range map[float64]uint16{0.1: 0x2E66, 1e6: 0x7C00, 65519: 0x7BFF, -1e-9: 0x8000, 0.99999: 0x3C00} {
		if got := floatToHalf(v); got != want {
			t.Errorf("%v is written %#x, want %#x", v, got, want)
		}
	}
}

// TestCrateMalformed reads crates cut short and with bytes changed, which must fail or give some layer, never crash or run away, on their way through Read too.
func TestCrateMalformed(t *testing.T) {
	read := func(data []byte) {
		if st, err := Open(fstest.MapFS{"a.usdc": {Data: data}}, "a.usdc"); err == nil {
			Read(st)
		}
	}
	for _, name := range []string{"blender.usdc", "types.usdc", "old-0.0.1.usdc", "old-0.4.0.usdc"} {
		data := fixture(t, name)
		for n := range len(data) {
			if _, err := Parse(data[:n], "a"); err == nil {
				t.Fatalf("%s cut to %d bytes is read", name, n)
			}
		}
		rng := rand.New(rand.NewSource(2))
		for i := range data {
			for _, v := range []byte{0, 0xFF, byte(rng.Intn(256)), data[i] ^ 1<<rng.Intn(8)} {
				bad := bytes.Clone(data)
				bad[i] = v
				read(bad)
			}
		}
		for range 2000 {
			bad := bytes.Clone(data)
			for range 1 + rng.Intn(8) {
				binary.LittleEndian.PutUint32(bad[rng.Intn(len(bad)-4):], rng.Uint32()>>rng.Intn(32))
			}
			read(bad)
		}
	}
}

// TestCrateBombs reads small files that claim or unpack to far more than they are.
func TestCrateBombs(t *testing.T) {
	le := binary.LittleEndian
	attr := func(w *crateWriter, prim, name, typ string, rep uint64) {
		var fs []uint32
		w.field(&fs, "typeName", w.tokenRep(typ))
		w.field(&fs, "default", rep)
		w.spec(w.node(int(w.path(prim)), name, true), specAttribute, fs)
	}
	const array = repArray | repCompressed
	for name, c := range map[string]struct {
		want string
		make func(w *crateWriter)
	}{
		"an array of 2^40 numbers": {"past its end", func(w *crateWriter) {
			attr(w, "/A", "x", "float[]", w.store(ctFloat, le.AppendUint64(nil, 1<<40), 8, repArray))
		}},
		"an array whose size overflows": {"past its end", func(w *crateWriter) {
			attr(w, "/A", "x", "matrix4d[]", w.store(ctMatrix4d, le.AppendUint64(nil, 1<<57), 8, repArray))
		}},
		"packed integers fewer than claimed": {"corrupt", func(w *crateWriter) {
			b := encodeInts(make([]int32, 100))
			body := append(le.AppendUint64(le.AppendUint64(nil, 1<<30), uint64(len(b))), b...)
			attr(w, "/A", "x", "int[]", w.store(ctInt, body, 1, array))
		}},
		"packed integers that unpack to gigabytes": {"far more", func(w *crateWriter) {
			b := fastCompress(make([]byte, 4+1<<25))
			for i := range 8 {
				body := append(le.AppendUint64(le.AppendUint64(nil, uint64(1<<27-i)), uint64(len(b))), b...)
				attr(w, "/A", fmt.Sprintf("x%d", i), "int[]", w.store(ctInt, body, 1, array))
			}
		}},
		"a dictionary that holds itself": {"holds itself", func(w *crateWriter) {
			at := len(w.buf)
			body := le.AppendUint32(le.AppendUint64(nil, 1), w.str("k"))
			body = le.AppendUint64(body, 8)
			w.buf = append(w.buf, le.AppendUint64(body, uint64(ctDictionary)<<48|uint64(at))...)
			attr(w, "/A", "x", "dictionary", uint64(ctDictionary)<<48|uint64(at))
		}},
		"prims 1000 deep": {"deep", func(w *crateWriter) { w.path(strings.Repeat("/A", 1000)) }},
		"a lookup table too short": {"lookup table", func(w *crateWriter) {
			b := encodeInts([]int32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15})
			body := le.AppendUint32(append(le.AppendUint64(nil, 16), 't'), 2)
			body = append(le.AppendUint64(append(body, make([]byte, 8)...), uint64(len(b))), b...)
			attr(w, "/A", "x", "float[]", w.store(ctFloat, body, 1, array))
		}},
		"a field of no value": {"field", func(w *crateWriter) { w.sets = append(w.sets, 1<<20) }},
		"a spec of no path":   {"no path", func(w *crateWriter) { w.spec(1<<20, specPrim, nil) }},
		"tokens it lacks":     {"token", func(w *crateWriter) { w.strings = append(w.strings, 1<<20) }},
	} {
		w := newCrateWriter(mustParse(t, []byte("#usda 1.0\ndef \"A\" (kind = \"x\") { string s = \"y\" }"), "a"))
		c.make(w)
		if w.err != nil {
			t.Fatalf("%s: %v", name, w.err)
		}
		if name == "tokens it lacks" {
			attr(w, "/A", "x", "string", inlined(ctString, uint32(len(w.strings)-1)))
		}
		w.sections()
		if _, err := Parse(w.buf, "a"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an error with %q", name, err, c.want)
		}
	}

	boot := func(v byte, toc uint64, rest ...byte) []byte {
		b := append([]byte(crateMagic), 0, v, 0, 0, 0, 0, 0, 0)
		return append(append(le.AppendUint64(b, toc), make([]byte, 64)...), rest...)
	}
	for name, data := range map[string][]byte{
		"a table of contents past the end":     boot(8, 1<<60),
		"a table of contents of 2^60 sections": boot(8, 88, 0, 0, 0, 0, 0, 0, 0, 16),
		"no sections":                          boot(8, 88, 0, 0, 0, 0, 0, 0, 0, 0),
		"a later version":                      boot(15, 88, 0, 0, 0, 0, 0, 0, 0, 0),
	} {
		if _, err := Parse(data, "a"); err == nil {
			t.Errorf("%s is read", name)
		} else if name == "a later version" && !strings.Contains(err.Error(), "usdcat") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPackedNumbers(t *testing.T) {
	for src, want := range map[string]string{
		"[1, 2, 3]":               "7/1[ 1 2 3]",
		"[(1, 2), (3, 4),]":       "7/2[ 1 2 3 4]",
		"[ ( (1, 2), (3, 4) ) ]":  "7/4[ 1 2 3 4]",
		"(1, -2.5e1, inf)":        "6/3[ 1 -25 +Inf]",
		"[]":                      "7/0[]",
		"[(1, 2), (3)]":           "7/0[ 6/0[ 1 2] 6/0[ 3]]",
		"[(1, 2), None]":          "7/0[ 6/0[ 1 2] 3(None||)]",
		"[1, # one\n 2]":          "7/0[ 1 2]",
		"[\n(1, 2),\n\n(3, 4)\n]": "7/2[ 1 2 3 4]",
		`["a", (1, 2)]`:           `7/0[ 2(a||) 6/0[ 1 2]]`,
	} {
		l, err := parseText("#usda 1.0\ndef \"A\" {\n int x = "+src+"\n int y = 5\n}", "a")
		if err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		v := l.Prims[0].Attr("x").Default
		one := &Layer{Meta: map[string]Value{"x": *v}}
		if got := dumpLayer(one); got != " (x="+want+":) []\n" {
			t.Errorf("%s is %q, want %s", src, got, want)
		}
	}
	for _, bad := range []string{"[1 2]", "[1,, 2]", "[1, 2", "(1, 2]", "[(1, 2) (3, 4)]", "[1, 2)"} {
		_, err := parseText("#usda 1.0\n\ndef \"A\" {\n int x = "+bad+"\n}", "a")
		if err == nil || !strings.Contains(err.Error(), "a:4") && !strings.Contains(err.Error(), "a:5") && !strings.Contains(err.Error(), "a:6") {
			t.Errorf("%s: %v, want an error with its line", bad, err)
		}
	}
}

// TestWeld gives a grid whose normals and texture coordinates are written per corner one vertex per point, and splits it only where a value differs.
func TestWeld(t *testing.T) {
	const n = 8
	var counts, indices, normals, st, points []string
	corner := func(x, y int) {
		indices = append(indices, fmt.Sprint(y*(n+1)+x))
		normals = append(normals, "(0, 0, 1)")
		st = append(st, fmt.Sprintf("(%v, %v)", float64(x)/n, float64(y)/n))
	}
	for y := range n + 1 {
		for x := range n + 1 {
			points = append(points, fmt.Sprintf("(%d, %d, 0)", x, y))
			if x < n && y < n {
				counts = append(counts, "4")
				corner(x, y)
				corner(x+1, y)
				corner(x+1, y+1)
				corner(x, y+1)
			}
		}
	}
	mesh := func() *Mesh {
		list := func(s []string) string { return "[" + strings.Join(s, ", ") + "]" }
		text := "#usda 1.0\ndef Mesh \"A\" {\nint[] faceVertexCounts = " + list(counts) + "\nint[] faceVertexIndices = " + list(indices) + "\npoint3f[] points = " + list(points) + "\nnormal3f[] normals = " + list(normals) + " (interpolation = \"faceVarying\")\ntexCoord2f[] primvars:st = " + list(st) + " (interpolation = \"faceVarying\")\n}"
		st, err := Open(fstest.MapFS{"a.usda": {Data: []byte(text)}}, "a.usda")
		if err != nil {
			t.Fatal(err)
		}
		return Read(st).Roots[0].Mesh
	}
	if m := mesh(); len(m.Positions) != (n+1)*(n+1) || len(m.Groups[0].Indices) != n*n*6 {
		t.Errorf("%d vertices and %d indices, want %d and %d", len(m.Positions), len(m.Groups[0].Indices), (n+1)*(n+1), n*n*6)
	}
	// The last face's texture coordinates move apart from its neighbours', and one normal is written another way.
	for i := len(st) - 4; i < len(st); i++ {
		st[i] = fmt.Sprintf("(%d, 5)", i)
	}
	normals[0] = "(-0, 0, 1.00000000001)"
	if m := mesh(); len(m.Positions) != (n+1)*(n+1)+3 {
		t.Errorf("%d vertices, want %d", len(m.Positions), (n+1)*(n+1)+3)
	}
}

func FuzzParseCrate(f *testing.F) {
	for _, name := range []string{"blender.usdc", "types.usdc", "old-0.0.1.usdc", "old-0.4.0.usdc", "old-0.7.0.usdc"} {
		f.Add(fixture(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if st, err := Open(fstest.MapFS{"a.usdc": {Data: data}}, "a.usdc"); err == nil {
			Read(st)
		}
	})
}
