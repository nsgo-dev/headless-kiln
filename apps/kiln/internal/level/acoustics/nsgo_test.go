package acoustics

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediabuses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// carpetAndConcrete is twoRooms with the shell split at the partition: the west room carpeted all round, a booth that rings for a tenth of a second, and the east room bare concrete, which rings for most of one.
func carpetAndConcrete() []surface {
	const x = 4.25
	half := func(x0, x1 float64) [][3][3]float64 {
		var t [][3][3]float64
		t = append(t, quad([3]float64{x0, 0, 0}, [3]float64{x0, 0, 4}, [3]float64{x1, 0, 4}, [3]float64{x1, 0, 0})...)
		t = append(t, quad([3]float64{x0, 3, 0}, [3]float64{x1, 3, 0}, [3]float64{x1, 3, 4}, [3]float64{x0, 3, 4})...)
		t = append(t, quad([3]float64{x0, 0, 0}, [3]float64{x1, 0, 0}, [3]float64{x1, 3, 0}, [3]float64{x0, 3, 0})...)
		t = append(t, quad([3]float64{x0, 0, 4}, [3]float64{x0, 3, 4}, [3]float64{x1, 3, 4}, [3]float64{x1, 0, 4})...)
		end := x0
		if x0 == x {
			end = x1
		}
		return append(t, quad([3]float64{end, 0, 0}, [3]float64{end, 3, 0}, [3]float64{end, 3, 4}, [3]float64{end, 0, 4})...)
	}
	parts := twoRooms()
	return []surface{
		{"west", "Carpet", half(0, x)},
		{"east", "Concrete", half(x, 8)},
		parts[2],
	}
}

func planZones(t *testing.T, lv *Level, o ZoneOptions) *SoundZones {
	t.Helper()
	zs, err := PlanZones(lv, o)
	if err != nil {
		t.Fatal(err)
	}
	return zs
}

func zoneOf(t *testing.T, zs *SoundZones, room string) *SoundZone {
	t.Helper()
	for i := range zs.Zones {
		if zs.Zones[i].Room == room {
			return &zs.Zones[i]
		}
	}
	t.Fatalf("no zone for room %q in %+v", room, zs.Zones)
	return nil
}

func contains(b scenecore4.Box, p [3]float64) bool {
	for k := range 3 {
		if p[k] < b.Min[k] || p[k] > b.Max[k] {
			return false
		}
	}
	return true
}

func TestSoundZonesPlan(t *testing.T) {
	lv := analyze(t, carpetAndConcrete())
	if len(lv.Rooms) != 2 || len(lv.Portals) != 1 {
		t.Fatalf("%d rooms and %d portals, want 2 and 1", len(lv.Rooms), len(lv.Portals))
	}
	zs := planZones(t, lv, DefaultZoneOptions())
	if len(zs.Zones) != 2 {
		t.Fatalf("zones %+v, want one per room", zs.Zones)
	}
	west, east := zoneOf(t, zs, lv.Rooms[0].Name), zoneOf(t, zs, lv.Rooms[1].Name)
	if lv.Rooms[0].Bounds.Min[0] > 1 {
		west, east = east, west
	}
	// The carpeted booth and the concrete room are in different room classes, so each sends to a reverb bus of its own.
	if len(zs.Reverbs) != 2 || west.SendBus != "reverb_small" || east.SendBus != "reverb_medium" {
		t.Fatalf("reverbs %+v, sends %q and %q; want reverb_small and reverb_medium", zs.Reverbs, west.SendBus, east.SendBus)
	}
	for _, z := range zs.Zones {
		if z.Bus != mediabuses.Effects {
			t.Errorf("zone %s plays on %q, want %q", z.ID, z.Bus, mediabuses.Effects)
		}
	}
	// Each send makes its bus's reverb return the room's diffuse field at the send distance, and the default distance gives the most reverberant room a send of 1.
	for _, z := range []*SoundZone{west, east} {
		r := &lv.Rooms[slices.IndexFunc(lv.Rooms, func(r Room) bool { return r.Name == z.Room })]
		near(t, z.ID+" diffuse", z.Diffuse, diffuseAt1m(r)*zs.SendDistance*zs.SendDistance, 1e-4)
		fit := zs.Reverbs[slices.IndexFunc(zs.Reverbs, func(b mediabuses.ReverbBus) bool { return b.Name == z.SendBus })].Fit
		e := mediabuses.ReverbEnergy(fit.RoomSize, fit.Damping, fit.Wet, mediabuses.MixRate)
		if got := z.ReverbSend * z.ReverbSend * e; math.Abs(got-z.Diffuse) > 0.01*z.Diffuse {
			t.Errorf("%s returns %v of the dry energy, want its diffuse field %v", z.ID, got, z.Diffuse)
		}
	}
	if max(west.ReverbSend, east.ReverbSend) != 1 || !(min(west.ReverbSend, east.ReverbSend) > 0.05) || west.SendClamped || east.SendClamped {
		t.Errorf("sends %v and %v at %v m, want the larger 1", west.ReverbSend, east.ReverbSend, zs.SendDistance)
	}
	// The doorway is a margin both rooms' zones cover, crossed in its depth over the listener's walk.
	p := lv.Portals[0]
	for _, z := range []*SoundZone{west, east} {
		if !contains(z.Box(), p.Center) || z.Margin != p.Depth {
			t.Errorf("zone %s box %+v margin %v, want it over the doorway at %v and the doorway's depth %v", z.ID, z.Box(), z.Margin, p.Center, p.Depth)
		}
		near(t, z.ID+" fade", z.Fade, p.Depth/DefaultListenerSpeed, 0.002)
	}
	if len(zs.Margins) != 1 || !contains(zs.Margins[0], p.Center) {
		t.Errorf("margins %+v", zs.Margins)
	}
	// The smaller room wins where zones overlap.
	small, large := west, east
	if lv.Rooms[1].Volume < lv.Rooms[0].Volume {
		small, large = east, west
	}
	if !(small.Priority > large.Priority && large.Priority > 0) {
		t.Errorf("priorities %d (smaller room) and %d, want the smaller room higher", small.Priority, large.Priority)
	}
	// The booth rings for less than NSGo Game's reverb can.
	if got := codesOf(zs.Diagnostics); !slices.Equal(got, []string{diag.CodeAcousticsRT60Range + ":" + west.ID}) {
		t.Errorf("diagnostics %q", got)
	}
}

func codesOf(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Code+":"+d.Object)
	}
	slices.Sort(out)
	return out
}

// levelLayout is the audio section kiln audiopack -buses -acoustics writes for lv, loaded through NSGo Game's game.yaml parser.
func levelLayout(t *testing.T, lv *Level) *project.File {
	t.Helper()
	l, err := mediabuses.Build(nil, mediabuses.Options{Acoustics: &mediabuses.Acoustics{File: "level.acoustics.json", Enclosed: true, Rooms: BusRooms(lv)}})
	if err != nil {
		t.Fatal(err)
	}
	data, err := mediabuses.Encode(&l.Audio)
	if err != nil {
		t.Fatal(err)
	}
	f, err := mediabuses.Check(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	return f
}

// zoneScene writes zs into an empty level scene, encodes it, and builds it back with NSGo Game's scene loader into its sound scene and zone router.
func zoneScene(t *testing.T, zs *SoundZones) ([]byte, *sceneformat.SoundScene3D) {
	t.Helper()
	doc, err := sceneformat.Parse([]byte("version: 4\nname: level\nlayers:\n  - name: main\n    objects:\n      - {id: floor, x: 4}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if id, err := ApplyZones(doc, zs); err != nil || id != ZoneHolderID {
		t.Fatalf("ApplyZones: %q, %v", id, err)
	}
	// A second run replaces the zones it wrote; a scene whose default bus is another refuses them.
	if _, err := ApplyZones(doc, zs); err != nil || doc.SoundZoneDefaultBus != zs.Bus {
		t.Fatalf("ApplyZones again: %v, default bus %q", err, doc.SoundZoneDefaultBus)
	}
	other := *doc
	other.SoundZoneDefaultBus = "music"
	if _, err := ApplyZones(&other, zs); err == nil {
		t.Error("ApplyZones replaced another default bus")
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	back, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	nodes, err := sceneformat.BuildNodes3D(back, scene3d.NewNode("root"))
	if err != nil {
		t.Fatal(err)
	}
	ss, err := sceneformat.BuildSoundEmitters3D(back, nodes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ss.Zones == nil {
		t.Fatalf("no zone router from\n%s", data)
	}
	return data, ss
}

// TestSoundZonesRouter loads the zones as NSGo Game loads a level scene and walks a listener from room to room through the doorway, with the reverb buses of kiln audiopack -buses on a headless SoftwareMixer: the effects bus never fades, and its send moves from one room's reverb bus to the other's over the entered zone's fade.
func TestSoundZonesRouter(t *testing.T) {
	lv := analyze(t, carpetAndConcrete())
	zs := planZones(t, lv, DefaultZoneOptions())
	data, ss := zoneScene(t, zs)
	if n := bytes.Count(data, []byte("soundZone:")); n != len(zs.Zones) {
		t.Fatalf("%d soundZone objects, want %d:\n%s", n, len(zs.Zones), data)
	}
	got := ss.Zones.Zones()
	if len(got) != len(zs.Zones) {
		t.Fatalf("router has %d zones, want %d", len(got), len(zs.Zones))
	}
	for i, z := range got {
		w := zs.Zones[i]
		box, ok := z.Shape.(sound.BoxZone)
		if !ok || z.Name != w.ID || z.Bus != w.Bus || z.SendBus != w.SendBus || z.ReverbSend != float32(w.ReverbSend) || z.Priority != w.Priority || z.Fade != time.Duration(float64(float32(w.Fade))*float64(time.Second)) {
			t.Errorf("router zone %+v, want %+v", z, w)
			continue
		}
		wb := w.Box()
		for k, v := range [3][2]float32{{box.Min.X, box.Max.X}, {box.Min.Y, box.Max.Y}, {box.Min.Z, box.Max.Z}} {
			if math.Abs(float64(v[0])-wb.Min[k]) > 1e-4 || math.Abs(float64(v[1])-wb.Max[k]) > 1e-4 {
				t.Errorf("zone %s box %+v, want %+v", w.ID, box, wb)
			}
		}
	}

	sw := sound.NewSoftwareMixer(sound.SoftwareOptions{})
	layout := levelLayout(t, lv)
	layout.ConfigureSoftwareMixer(sw)
	ss.Software = sw
	listener := func(p [3]float64) sound.Listener3D {
		return sound.Listener3D{Position: sound.V3(float32(p[0]), float32(p[1]), float32(p[2]))}
	}
	west, east := zoneOf(t, zs, lv.Rooms[0].Name), zoneOf(t, zs, lv.Rooms[1].Name)
	if lv.Rooms[0].Bounds.Min[0] > 1 {
		west, east = east, west
	}
	centre := func(z *SoundZone) [3]float64 {
		return lv.Rooms[slices.IndexFunc(lv.Rooms, func(r Room) bool { return r.Name == z.Room })].Center
	}
	sends := func() (float32, float32) {
		return sw.BusSend(mediabuses.Effects, west.SendBus), sw.BusSend(mediabuses.Effects, east.SendBus)
	}
	approx := func(what string, got float32, want float64) {
		t.Helper()
		if math.Abs(float64(got)-want) > 2e-3 {
			t.Errorf("%s = %v, want %v", what, got, want)
		}
	}

	// Settled in the west room: its send only.
	for range 100 {
		ss.Update(listener(centre(west)), 50*time.Millisecond)
	}
	if z, ok := ss.Zones.ActiveZone(); !ok || z.Name != west.ID {
		t.Fatalf("active zone %+v in the west room", z)
	}
	w, e := sends()
	approx("west send in the west room", w, west.ReverbSend)
	approx("east send in the west room", e, 0)

	// Walking at the listener speed through the doorway: one switch, never outside both zones, and the effects bus stays at full level.
	a, b := centre(west), centre(east)
	dist := math.Hypot(b[0]-a[0], b[2]-a[2])
	frame := 20 * time.Millisecond
	steps := int(math.Ceil(dist / DefaultListenerSpeed / frame.Seconds()))
	var visited []string
	for i := 1; i <= steps; i++ {
		f := float64(i) / float64(steps)
		p := [3]float64{a[0] + (b[0]-a[0])*f, lv.Portals[0].Center[1], a[2] + (b[2]-a[2])*f}
		ss.Update(listener(p), frame)
		z, ok := ss.Zones.ActiveZone()
		if !ok {
			t.Fatalf("at %v the listener is in no zone", p)
		}
		if len(visited) == 0 || visited[len(visited)-1] != z.Name {
			visited = append(visited, z.Name)
		}
		if wt := ss.Zones.BusWeight(mediabuses.Effects); wt != 1 {
			t.Fatalf("at %v the effects bus is at %v", p, wt)
		}
	}
	if !slices.Equal(visited, []string{west.ID, east.ID}) {
		t.Errorf("zones visited %q, want the west then the east room", visited)
	}

	// Stepping into the east room from settled west: halfway through its fade each send is halfway, and at its end the east send alone is left.
	for range 100 {
		ss.Update(listener(centre(west)), 50*time.Millisecond)
	}
	fade := time.Duration(float64(float32(east.Fade)) * float64(time.Second))
	for range 5 {
		ss.Update(listener(centre(east)), fade/10)
	}
	w, e = sends()
	approx("west send halfway", w, west.ReverbSend/2)
	approx("east send halfway", e, east.ReverbSend/2)
	for range 5 {
		ss.Update(listener(centre(east)), fade/10)
	}
	w, e = sends()
	approx("west send in the east room", w, 0)
	approx("east send in the east room", e, east.ReverbSend)
	if wt := ss.Zones.BusWeight(mediabuses.Effects); wt != 1 {
		t.Errorf("effects bus at %v in the east room", wt)
	}

	// Outside every zone the scene's default bus keeps the effects bus at full level, dry.
	for range 100 {
		ss.Update(listener([3]float64{100, 0, 100}), 50*time.Millisecond)
	}
	if z, ok := ss.Zones.ActiveZone(); ok || ss.Zones.DefaultBus() != mediabuses.Effects {
		t.Fatalf("outside the level: zone %+v, default bus %q", z, ss.Zones.DefaultBus())
	}
	if wt := ss.Zones.BusWeight(mediabuses.Effects); wt != 1 {
		t.Errorf("effects bus at %v outside the level", wt)
	}
	w, e = sends()
	approx("west send outside", w, 0)
	approx("east send outside", e, 0)
	for range 100 {
		ss.Update(listener(centre(east)), 50*time.Millisecond)
	}

	// The send reaches the east room's reverb bus: an impulse on the effects bus comes back with the east bus's reverb tail.
	in := make([]float32, 2*4800)
	in[0], in[1] = 1, 1
	out := make([]float32, len(in))
	sw.Mix(out, in, mediabuses.Effects)
	var tail float64
	for _, v := range out[2:] {
		tail += float64(v) * float64(v)
	}
	if !(tail > 1e-4) {
		t.Errorf("no reverb tail through the east send: energy %v", tail)
	}
}

func TestSoundZonesDeterministic(t *testing.T) {
	run := func() []byte {
		lv := analyze(t, carpetAndConcrete())
		zs := planZones(t, lv, DefaultZoneOptions())
		js, err := json.Marshal(zs)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := zoneScene(t, zs)
		img, err := ZonesPNG(lv, zs, 256)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Concat(js, data, img)
	}
	if a, b := run(), run(); !bytes.Equal(a, b) {
		t.Fatal("two runs over the same level differ")
	}
}

func TestSoundZonesDiagnostics(t *testing.T) {
	// The golden level's rooms with the hall's box reaching 2 m into the booth's: a room that is not a box.
	lv := goldenLevel()
	lv.CellSize = 0.5
	lv.Rooms[1].Bounds.Min = scenecore2.Vec{2, 0, 0}
	lv.Rooms[1].Volume = 72
	zs := planZones(t, lv, DefaultZoneOptions())
	// The booth's 0.42 s is shorter than NSGo Game's reverb rings, and the overlap of 2 x 3 x 4 m with different sends is far thicker than a 1 m doorway margin.
	want := []string{diag.CodeAcousticsRT60Range + ":acoustics_room_0", diag.CodeAcousticsZoneOverlap + ":acoustics_room_1"}
	if got := codesOf(zs.Diagnostics); !slices.Equal(got, want) {
		t.Fatalf("diagnostics %q, want %q", got, want)
	}
	for _, d := range zs.Diagnostics {
		if d.Code == diag.CodeAcousticsZoneOverlap && (d.Severity != diag.Warning || d.File != "") {
			t.Errorf("overlap %+v", d)
		}
	}
	// Rooms that meet only at their doorway do not overlap.
	if got := codesOf(planZones(t, goldenLevel(), DefaultZoneOptions()).Diagnostics); slices.Contains(got, diag.CodeAcousticsZoneOverlap+":acoustics_room_1") {
		t.Errorf("touching rooms: %q", got)
	}

	// A layout that lacks one room class's bus and has the other without its reverb: both zones would send unprocessed sound.
	lv = goldenLevel()
	layout := &project.Audio{Buses: []project.Bus{{Name: mediabuses.Effects}, {Name: "reverb_small"}}}
	zs = planZones(t, lv, ZoneOptions{ListenerSpeed: DefaultListenerSpeed, Layout: layout, LayoutFile: "audio.yaml"})
	var undefined []string
	for _, d := range zs.Diagnostics {
		if d.Code == diag.CodeAcousticsSendBusUndefined {
			undefined = append(undefined, d.Object+" "+d.Severity)
		}
	}
	slices.Sort(undefined)
	if want := []string{"acoustics_room_0 error", "acoustics_room_1 error"}; !slices.Equal(undefined, want) {
		t.Errorf("undefined send buses %q, want %q", undefined, want)
	}
	// The layout kiln audiopack writes for the level defines both, and its reverbs level the sends as the planned ones do.
	f := levelLayout(t, lv)
	zs = planZones(t, lv, ZoneOptions{ListenerSpeed: DefaultListenerSpeed, Layout: f.Audio, LayoutFile: "audio.yaml"})
	plain := planZones(t, lv, DefaultZoneOptions())
	if slices.ContainsFunc(zs.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeAcousticsSendBusUndefined }) {
		t.Errorf("the level's own layout: %q", codesOf(zs.Diagnostics))
	}
	for i := range zs.Zones {
		if zs.Zones[i].SendBus != plain.Zones[i].SendBus || zs.Zones[i].ReverbSend != plain.Zones[i].ReverbSend {
			t.Errorf("zone %s sends %s %v with the layout, %s %v without", zs.Zones[i].ID, zs.Zones[i].SendBus, zs.Zones[i].ReverbSend, plain.Zones[i].SendBus, plain.Zones[i].ReverbSend)
		}
	}

	// A fixed send distance far from the rooms clamps the sends at 1.
	zs = planZones(t, lv, ZoneOptions{ListenerSpeed: DefaultListenerSpeed, SendDistance: 50})
	for _, z := range zs.Zones {
		if z.ReverbSend != 1 || !z.SendClamped || zs.SendDistance != 50 {
			t.Errorf("zone %s at 50 m: send %v clamped %v", z.ID, z.ReverbSend, z.SendClamped)
		}
	}
	for _, o := range []ZoneOptions{{}, {ListenerSpeed: math.NaN()}, {ListenerSpeed: 1, SendDistance: -1}} {
		if _, err := PlanZones(lv, o); err == nil {
			t.Errorf("PlanZones accepted %+v", o)
		}
	}
}
