package heatmap

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sessionstats"
)

// groundMinimap bakes kiln minimap's projection for a flat 10 m square from x, z = 0 to 10, with no padding, so pixel (i, j) covers world [i, i+1) x [j, j+1) times 10/size.
func groundMinimap(t *testing.T, size int) *mediatexdelight.MinimapResult {
	t.Helper()
	tris := []mediatexdelight.MinimapTriangle{
		{A: [3]float64{0, 0, 0}, B: [3]float64{0, 0, 10}, C: [3]float64{10, 0, 10}},
		{A: [3]float64{0, 0, 0}, B: [3]float64{10, 0, 10}, C: [3]float64{10, 0, 0}},
	}
	res, err := mediatexdelight.BakeMinimap(tris, mediatexdelight.MinimapOptions{Size: size, Style: mediatexdelight.MinimapStyleTactical, MaxSlopeDeg: 45})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// lcg is a fixed pseudo-random sequence in [0, 1).
type lcg uint64

func (l *lcg) next() float64 {
	*l = *l*6364136223846793005 + 1442695040888963407
	return float64(uint64(*l)>>11) / (1 << 53)
}

func cluster(typ string, n int, x, z, spread float64, seed lcg) []Event {
	out := make([]Event, n)
	for i := range out {
		out[i] = Event{Type: typ, Pos: [3]float64{x + (seed.next()-0.5)*spread, 1, z + (seed.next()-0.5)*spread}, Line: i + 2}
	}
	return out
}

func sum(v []float64) float64 {
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s
}

// TestEventLandsOnMinimapPixel puts one event at the centre of minimap pixel (16, 48) by kiln minimap's own metadata: the kernel peaks there, the hotspot reports the pixel and the event's world position, and only the area around it is drawn over.
func TestEventLandsOnMinimapPixel(t *testing.T) {
	res := groundMinimap(t, 64)
	mpp := res.Meta.MetersPerPixel
	if math.Abs(mpp-10.0/64) > 1e-12 {
		t.Fatalf("metres per pixel %v, want %v", mpp, 10.0/64)
	}
	x, z := 16.5*mpp, 48.5*mpp
	if px, py := res.Meta.ProjectWorldToPixel(x, z); math.Abs(px-16.5) > 1e-9 || math.Abs(py-48.5) > 1e-9 {
		t.Fatalf("minimap projects (%v, %v) to (%v, %v), want (16.5, 48.5)", x, z, px, py)
	}
	m, err := Build([]Event{{Type: "death", Pos: [3]float64{x, 2, z}}}, []string{"death"}, Options{Meta: res.Meta, Radius: 2 * mpp, Top: 3})
	if err != nil {
		t.Fatal(err)
	}
	l := m.Layers[0]
	best := 0
	for i, v := range l.Pix {
		if v > l.Pix[best] {
			best = i
		}
	}
	if bx, by := best%64, best/64; bx != 16 || by != 48 {
		t.Fatalf("kernel peaks at pixel (%d, %d), want (16, 48)", bx, by)
	}
	if len(l.Hotspots) != 1 {
		t.Fatalf("hotspots %+v, want one", l.Hotspots)
	}
	h := l.Hotspots[0]
	if h.PX != 16.5 || h.PY != 48.5 || math.Abs(h.X-x) > 1e-9 || math.Abs(h.Z-z) > 1e-9 || h.Y != 2 || h.Count != 1 {
		t.Fatalf("hotspot %+v, want pixel (16.5, 48.5) at (%v, 2, %v) with 1 event", h, x, z)
	}
	img, err := Render(res.Image, m, []int{0}, RenderOptions{Ramps: SingleRamp, Scales: m.Scales(NormalizePerType)})
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != res.Image.Bounds() {
		t.Fatalf("without a legend the heatmap is %v, want the minimap's %v", img.Bounds(), res.Image.Bounds())
	}
	if img.NRGBAAt(16, 48) == color.NRGBAModel.Convert(res.Image.At(16, 48)) {
		t.Error("the event's pixel is not drawn over")
	}
	if img.NRGBAAt(40, 10) != color.NRGBAModel.Convert(res.Image.At(40, 10)) {
		t.Error("a pixel far from the event changed")
	}
}

// TestKernelConservesMass sums the kernel density of events inside the map, in events per square metre over each pixel's area, back to their count; cells count every event once.
func TestKernelConservesMass(t *testing.T) {
	res := groundMinimap(t, 64)
	area := res.Meta.MetersPerPixel * res.Meta.MetersPerPixel
	var events []Event
	seed := lcg(7)
	for range 250 {
		events = append(events, Event{Type: "idle", Pos: [3]float64{2 + 6*seed.next(), 0, 2 + 6*seed.next()}})
	}
	for _, r := range []float64{0.05, 0.3, 0.6} {
		m, err := Build(events, []string{"idle"}, Options{Meta: res.Meta, Radius: r})
		if err != nil {
			t.Fatal(err)
		}
		integral := 0.0
		for _, v := range m.Layers[0].Pix {
			integral += v / area * area
		}
		if math.Abs(integral-250) > 1e-9 {
			t.Errorf("radius %g: density integrates to %v, want 250", r, integral)
		}
	}
	m, err := Build(events, []string{"idle"}, Options{Meta: res.Meta, Cell: 0.7})
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, c := range m.Layers[0].Cells {
		total += c
	}
	if total != 250 || m.Layers[0].OffMap != 0 {
		t.Errorf("cells hold %d events with %d off the map, want 250 and 0", total, m.Layers[0].OffMap)
	}
}

// TestTypeFilter builds layers only for the types asked for, each from its own events.
func TestTypeFilter(t *testing.T) {
	res := groundMinimap(t, 32)
	events := append(append(cluster("death", 12, 3, 3, 1, 1), cluster("idle", 7, 7, 7, 1, 2)...), cluster("pickup", 5, 5, 5, 1, 3)...)
	m, err := Build(events, []string{"idle", "death"}, Options{Meta: res.Meta, Radius: 0.4, Top: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Layers) != 2 || m.Layers[0].Type != "idle" || m.Layers[1].Type != "death" {
		t.Fatalf("layers %v, want idle then death", []string{m.Layers[0].Type, m.Layers[1].Type})
	}
	for i, want := range []int{7, 12} {
		l := m.Layers[i]
		if len(l.Events) != want || math.Abs(sum(l.Pix)-float64(want)) > 1e-9 {
			t.Errorf("%s: %d events with mass %v, want %d", l.Type, len(l.Events), sum(l.Pix), want)
		}
		for _, e := range l.Events {
			if e.Type != l.Type {
				t.Errorf("%s layer holds a %s event", l.Type, e.Type)
			}
		}
	}
	if h := m.Layers[0].Hotspots[0]; math.Hypot(h.X-7, h.Z-7) > 0.5 {
		t.Errorf("idle hotspot at (%v, %v), want near (7, 7)", h.X, h.Z)
	}
}

// TestHotspotRanking ranks three separated clusters by their peak, which follows their size, in both modes.
func TestHotspotRanking(t *testing.T) {
	res := groundMinimap(t, 64)
	var events []Event
	// cluster centres sit in the middle of 1 m cells, so cell mode counts each whole
	events = append(events, cluster("death", 10, 2.5, 8.5, 0.4, 11)...)
	events = append(events, cluster("death", 40, 8.5, 2.5, 0.4, 12)...)
	events = append(events, cluster("death", 20, 5.5, 5.5, 0.4, 13)...)
	want := [][3]float64{{40, 8.5, 2.5}, {20, 5.5, 5.5}, {10, 2.5, 8.5}}
	for _, o := range []Options{{Radius: 0.3, Top: 10}, {Cell: 1, Top: 3}} {
		o.Meta = res.Meta
		m, err := Build(events, []string{"death"}, o)
		if err != nil {
			t.Fatal(err)
		}
		hs := m.Layers[0].Hotspots
		if len(hs) != 3 {
			t.Fatalf("%s: %d hotspots %+v, want 3", m.Mode, len(hs), hs)
		}
		for i, h := range hs {
			if h.Rank != i+1 || h.Count != int(want[i][0]) || math.Hypot(h.X-want[i][1], h.Z-want[i][2]) > 0.75 {
				t.Errorf("%s hotspot %d: %+v, want %v events near (%v, %v)", m.Mode, i+1, h, want[i][0], want[i][1], want[i][2])
			}
			if i > 0 && h.Density > hs[i-1].Density {
				t.Errorf("%s hotspot %d is denser than hotspot %d", m.Mode, i+1, i)
			}
		}
	}
}

// TestMalformedRows reports each bad row with its line and keeps the good ones.
func TestMalformedRows(t *testing.T) {
	csvIn := "x,y,z,type,session,t\n1,0,2,death,a,0\n# a comment\nfoo,0,2,death,a,1\n3,0,,idle,b,2\n4,0,5,idle,b,bad\n5,0,NaN,idle,b,3\n6,0,7\n"
	events, bad, err := ReadEvents(strings.NewReader(csvIn), FormatCSV, IdentityAxes)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Line != 2 || events[1].Line != 8 || events[1].Type != DefaultType {
		t.Errorf("events %+v, want lines 2 and 8, the second of type %s", events, DefaultType)
	}
	wantLines := []int{4, 5, 6, 7}
	if len(bad) != len(wantLines) {
		t.Fatalf("malformed %v, want lines %v", bad, wantLines)
	}
	for i, b := range bad {
		if b.Line != wantLines[i] {
			t.Errorf("malformed row %d at line %d, want %d (%s)", i, b.Line, wantLines[i], b.Msg)
		}
	}
	if !strings.Contains(bad[0].Msg, "x:") || !strings.Contains(bad[1].Msg, "missing z") || !strings.Contains(bad[2].Msg, "t:") {
		t.Errorf("messages %v do not name the field", bad)
	}

	if _, _, err := ReadEvents(strings.NewReader("x,y,type\n1,2,death\n"), FormatCSV, IdentityAxes); err == nil || !strings.Contains(err.Error(), "line 1") || !strings.Contains(err.Error(), "no z column") {
		t.Errorf("a header without z: %v", err)
	}

	jsonIn := "{\"x\":1,\"y\":0,\"z\":2,\"type\":\"death\",\"session\":7,\"t\":0.5}\n\n[1,2,3]\n{\"x\":1,\"y\":0}\n{\"x\":\"a\",\"y\":0,\"z\":1}\n{\"x\":1,\"y\":0,\"z\":1,\"type\":3}\n{\"x\":2,\"y\":0,\"z\":3}\n"
	events, bad, err = ReadEvents(strings.NewReader(jsonIn), FormatJSONL, IdentityAxes)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Session != "7" || !events[0].HasT || events[0].T != 0.5 || events[1].Line != 7 || events[1].HasT {
		t.Errorf("events %+v", events)
	}
	wantLines = []int{3, 4, 5, 6}
	if len(bad) != len(wantLines) {
		t.Fatalf("malformed %v, want lines %v", bad, wantLines)
	}
	for i, b := range bad {
		if b.Line != wantLines[i] {
			t.Errorf("malformed row %d at line %d, want %d (%s)", i, b.Line, wantLines[i], b.Msg)
		}
	}
}

// TestAxisRemap reads a Z-up export through x,z,-y and a centimetre scale.
func TestAxisRemap(t *testing.T) {
	a, err := ParseAxes("x, z, -y")
	if err != nil {
		t.Fatal(err)
	}
	if a.String() != "x,z,-y" {
		t.Errorf("String %q", a.String())
	}
	a.Scale = 0.01
	events, bad, err := ReadEvents(strings.NewReader("x,y,z\n100,-300,200\n"), FormatCSV, a)
	if err != nil || len(bad) != 0 {
		t.Fatal(err, bad)
	}
	if got := events[0].Pos; got != [3]float64{1, 2, 3} {
		t.Errorf("remapped to %v, want [1 2 3]", got)
	}
	for _, bad := range []string{"x,y", "x,x,z", "x,y,w", "x,y,--z"} {
		if _, err := ParseAxes(bad); err == nil {
			t.Errorf("ParseAxes(%q) accepted", bad)
		}
	}
	if got := IdentityAxes.Apply([3]float64{1, 2, 3}); got != [3]float64{1, 2, 3} {
		t.Errorf("identity gives %v", got)
	}
}

// TestFormatOf picks the format from the extension, then from the first byte.
func TestFormatOf(t *testing.T) {
	for _, c := range []struct{ path, head, want string }{
		{"a.csv", "{", FormatCSV}, {"a.jsonl", "x", FormatJSONL}, {"a.NDJSON", "", FormatJSONL},
		{"a.log", "  {\"x\":1}", FormatJSONL}, {"a.log", "x,y,z", FormatCSV},
	} {
		if got := FormatOf(c.path, []byte(c.head)); got != c.want {
			t.Errorf("FormatOf(%q, %q) = %s, want %s", c.path, c.head, got, c.want)
		}
	}
}

// goldenScene is a 36x36 map of 0.5 m pixels with deaths in one corner, idles in the middle and a session walking between them.
func goldenScene(t *testing.T) (*image.NRGBA, *Map, []Path) {
	t.Helper()
	base := image.NewNRGBA(image.Rect(0, 0, 36, 36))
	for y := range 36 {
		for x := range 36 {
			v := uint8(40)
			if x > 4 && x < 31 && y > 4 && y < 31 {
				v = 90
			}
			base.SetNRGBA(x, y, color.NRGBA{v, v, v + 10, 255})
		}
	}
	meta := mediatexdelight.MinimapMeta{ImageSize: 36, MetersPerPixel: 0.5, WorldToPixel: [6]float64{2, 0, 0, 0, 2, 0}, PixelToWorld: [6]float64{0.5, 0, 0, 0, 0.5, 0}}
	events := append(cluster("death", 30, 4.5, 4.5, 2, 21), cluster("idle", 20, 12, 11, 3, 22)...)
	for i := range 5 {
		events = append(events, Event{Type: "move", Session: "s1", HasT: true, T: float64(i), Pos: [3]float64{3 + 3*float64(i), 0, 14 - 2*float64(i)}, Line: 100 + i})
	}
	m, err := Build(events, []string{"death", "idle"}, Options{Meta: meta, Radius: 1.2, Top: 3})
	if err != nil {
		t.Fatal(err)
	}
	return base, m, Paths(events)
}

// TestRenderDeterministicGolden renders the combined heatmap twice to the same bytes and holds it to a 36x36 golden; the legend grows the image downwards only.
func TestRenderDeterministicGolden(t *testing.T) {
	base, m, paths := goldenScene(t)
	o := RenderOptions{Ramps: LayerRamps, Scales: m.Scales(NormalizeGlobal), Paths: paths}
	a, err := Render(base, m, []int{0, 1}, o)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Render(base, m, []int{0, 1}, o)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("two renders differ")
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "combined.png"), a, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})

	o.Legend = true
	withLegend, err := Render(base, m, []int{0, 1}, o)
	if err != nil {
		t.Fatal(err)
	}
	if withLegend.Rect.Dx() != 36 || withLegend.Rect.Dy() != 36+legendHeight(2, true) {
		t.Fatalf("legend image %v", withLegend.Rect)
	}
	for y := range 36 {
		if !bytes.Equal(withLegend.Pix[withLegend.PixOffset(0, y):withLegend.PixOffset(36, y)], a.Pix[a.PixOffset(0, y):a.PixOffset(36, y)]) {
			t.Fatalf("the legend changed map row %d", y)
		}
	}
}

// TestNormalize scales per type by each layer's own peak and globally by the highest.
func TestNormalize(t *testing.T) {
	_, m, _ := goldenScene(t)
	per, global := m.Scales(NormalizePerType), m.Scales(NormalizeGlobal)
	if per[0] == per[1] || global[0] != global[1] || global[0] != max(per[0], per[1]) {
		t.Errorf("per-type %v, global %v", per, global)
	}
}

// TestBuildRejects refuses a projection that cannot map and a kernel or cell grid too large to compute.
func TestBuildRejects(t *testing.T) {
	res := groundMinimap(t, 16)
	if _, err := Build(nil, nil, Options{}); err == nil {
		t.Error("empty meta accepted")
	}
	if _, err := Build(nil, []string{"a"}, Options{Meta: res.Meta, Radius: 1e6}); err == nil {
		t.Error("a huge radius accepted")
	}
	if _, err := Build(nil, []string{"a"}, Options{Meta: res.Meta, Cell: 1e-6}); err == nil {
		t.Error("a tiny cell accepted")
	}
	if _, err := ParseRamps("thermal,plaid"); err == nil {
		t.Error("an unknown ramp accepted")
	}
}

// TestReadsNSGoEventLog checks that an NSGo Game sessionstats.EventLog, the playtest log a game records, reads as it is: positions, types, sessions and times, its version and fields left aside.
func TestReadsNSGoEventLog(t *testing.T) {
	var out bytes.Buffer
	player := math3d.Vec3{X: 1.5, Y: 0.25, Z: -2}
	log, err := sessionstats.NewEventLog(&out, sessionstats.EventLogOptions{
		Session:     "playtest-1",
		SampleEvery: 500 * time.Millisecond,
		Sample:      func() (math3d.Vec3, bool) { return player, true },
	})
	if err != nil {
		t.Fatal(err)
	}
	for range 25 {
		log.Step(20 * time.Millisecond)
	}
	if err := log.Record("death", math3d.Vec3{X: 4, Z: 3}, map[string]any{"cause": "spikes"}); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	want, err := sessionstats.ReadEvents(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	got, bad, err := ReadEvents(bytes.NewReader(out.Bytes()), FormatOf("playtest-1.jsonl", out.Bytes()), IdentityAxes)
	if err != nil || len(bad) != 0 || len(got) != len(want) || len(got) < 2 {
		t.Fatalf("read %d events (want %d), bad rows %v: %v\n%s", len(got), len(want), bad, err, out.String())
	}
	for i, w := range want {
		g := got[i]
		if g.Type != w.Type || g.Session != w.Session || !g.HasT || g.T != w.Time.Seconds() || g.Pos != [3]float64{float64(w.Pos.X), float64(w.Pos.Y), float64(w.Pos.Z)} {
			t.Errorf("event %d read as %+v, logged %+v", i, g, w)
		}
	}
}
