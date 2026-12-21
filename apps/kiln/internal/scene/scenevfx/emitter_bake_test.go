package scenevfx

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func bakePresetDef(t *testing.T, preset string) EmitterDefinition {
	t.Helper()
	res, err := BuildEmitter(EmitterSpec{Preset: preset})
	if err != nil {
		t.Fatal(err)
	}
	return res.Definition
}

// dropDef emits straight down from 2 m with no turbulence, so where every particle lands is predictable.
func dropDef(t *testing.T) EmitterDefinition {
	def := bakePresetDef(t, EmitterPresetSparks)
	def.Shape = EmitterShapeSpec{Type: EmitterShapePoint, Offset: [3]float64{0, 2, 0}, Direction: [3]float64{0, -1, 0}}
	def.SpreadDeg = 20
	def.InitialSpeed = [2]float64{1, 2}
	def.Physics = EmitterPhysicsSpec{Gravity: [3]float64{0, -9.81, 0}, Drag: 0.1}
	def.Emission = EmitterEmissionSpec{Rate: 60, MaxParticles: 300}
	def.Lifetime = [2]float64{1.5, 2}
	def.Duration, def.Looping = 2, true
	return def
}

func mustBake(t *testing.T, def EmitterDefinition, opts ParticleBakeOptions) *ParticleBake {
	t.Helper()
	b, err := BakeEmitter(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestBakeEmitterConservation checks every scheduled spawn is spawned or dropped, every spawned particle ends exactly one way, age deaths come at spawn + lifetime, and each frame holds exactly the particles alive at its time.
func TestBakeEmitterConservation(t *testing.T) {
	def := bakePresetDef(t, EmitterPresetSparks)
	b := mustBake(t, def, ParticleBakeOptions{Duration: 1.5})
	s := b.Stats
	if s.Frames != 46 || len(b.Frames) != 46 || s.FPS != 30 || s.Substeps != 4 {
		t.Fatalf("frames %d/%d fps %d substeps %d, want 46 at 30 fps and 4 substeps", s.Frames, len(b.Frames), s.FPS, s.Substeps)
	}
	if want := def.Emission.Burst + int(math.Floor(1.5*def.Emission.Rate)) + 1; s.Scheduled < want-1 || s.Scheduled > want {
		t.Errorf("scheduled %d, want the burst plus 1.5 s of rate, %d", s.Scheduled, want)
	}
	if s.Spawned+s.Dropped != s.Scheduled || s.DiedOfAge+s.KilledOnHit+s.AliveAtEnd != s.Spawned || len(b.Records) != s.Spawned {
		t.Fatalf("stats do not balance: %+v with %d records", s, len(b.Records))
	}
	if s.KilledOnHit != 0 || s.Contacts != 0 || s.DiedOfAge == 0 || s.AliveAtEnd == 0 {
		t.Errorf("stats %+v, want age deaths and survivors without colliders", s)
	}
	for _, r := range b.Records {
		if r.Lifetime < def.Lifetime[0] || r.Lifetime > def.Lifetime[1] {
			t.Fatalf("particle %d lifetime %g outside %v", r.ID, r.Lifetime, def.Lifetime)
		}
		if r.Cause == ParticleEndAge && math.Abs(r.End-r.Spawn-r.Lifetime) > 1e-12 {
			t.Fatalf("particle %d died at %g, want spawn %g + lifetime %g", r.ID, r.End, r.Spawn, r.Lifetime)
		}
	}
	for fi, f := range b.Frames {
		alive := 0
		for _, r := range b.Records {
			if r.Spawn <= f.Time+1e-9 && (r.Cause == ParticleEndAlive || r.End > f.Time+1e-9) {
				alive++
			}
		}
		if alive != len(f.IDs) {
			t.Fatalf("frame %d at %gs holds %d particles, %d are alive then", fi, f.Time, len(f.IDs), alive)
		}
		for i := range f.IDs {
			if f.Ages[i] < 0 || f.Ages[i] > def.Lifetime[1]+1e-12 {
				t.Fatalf("frame %d particle %d age %g", fi, f.IDs[i], f.Ages[i])
			}
		}
	}

	def.Emission.MaxParticles = 12
	capped := mustBake(t, def, ParticleBakeOptions{Duration: 1.5})
	if capped.Stats.PeakAlive > 12 || capped.Stats.Dropped == 0 || capped.Stats.Spawned+capped.Stats.Dropped != capped.Stats.Scheduled {
		t.Errorf("capped stats %+v, want at most 12 alive and the rest dropped", capped.Stats)
	}
}

// TestBakeEmitterNonLoopingStops checks a one-shot emits only within its duration and, by default, bakes until its last particle dies.
func TestBakeEmitterNonLoopingStops(t *testing.T) {
	def := dropDef(t)
	def.Looping, def.Duration = false, 0.5
	b := mustBake(t, def, ParticleBakeOptions{})
	if b.Stats.Duration < 0.5+def.Lifetime[1]-1e-9 || b.Stats.AliveAtEnd != 0 {
		t.Errorf("one-shot stats %+v, want %gs baked and no survivors", b.Stats, 0.5+def.Lifetime[1])
	}
	for _, r := range b.Records {
		if r.Spawn > 0.5 {
			t.Fatalf("particle %d spawned at %g after the 0.5 s duration", r.ID, r.Spawn)
		}
	}
}

// TestBakeEmitterGroundPlane checks rain never ends a frame below the ground plane once it collides, while without it the same rain falls through.
func TestBakeEmitterGroundPlane(t *testing.T) {
	def := bakePresetDef(t, EmitterPresetRain)
	free := mustBake(t, def, ParticleBakeOptions{Duration: 1.5})
	if free.Stats.Bounds.Min[1] >= 0 {
		t.Fatalf("rain without a ground reaches only y = %g, want it to fall below 0", free.Stats.Bounds.Min[1])
	}
	for _, kill := range []bool{false, true} {
		g := 0.0
		b := mustBake(t, def, ParticleBakeOptions{Duration: 1.5, Ground: &g, Bounce: 0.3, Friction: 0.2, KillOnHit: kill})
		if b.Stats.Contacts == 0 {
			t.Fatalf("kill %v: no ground contacts", kill)
		}
		if kill != (b.Stats.KilledOnHit > 0) {
			t.Errorf("kill %v: killed %d", kill, b.Stats.KilledOnHit)
		}
		for fi, f := range b.Frames {
			for i, p := range f.Positions {
				if p[1] < 0 {
					t.Fatalf("kill %v: frame %d particle %d at y = %g below the ground", kill, fi, f.IDs[i], p[1])
				}
			}
		}
	}
}

// TestBakeEmitterSphereAndMesh checks particles stay outside a sphere and above a triangle mesh floor they fall onto.
func TestBakeEmitterSphereAndMesh(t *testing.T) {
	def := dropDef(t)
	sphere := ParticleBakeSphere{Center: [3]float64{0, 0.8, 0}, Radius: 0.5}
	b := mustBake(t, def, ParticleBakeOptions{Spheres: []ParticleBakeSphere{sphere}, Bounce: 0.4, Friction: 0.1})
	if b.Stats.Contacts == 0 {
		t.Fatal("no sphere contacts")
	}
	for fi, f := range b.Frames {
		for i, p := range f.Positions {
			if d := lenVec3F64(subVec3F64(p, sphere.Center)); d < sphere.Radius-1e-9 {
				t.Fatalf("frame %d particle %d is %g inside the sphere", fi, f.IDs[i], sphere.Radius-d)
			}
		}
	}

	const y, e = 0.5, 50.0
	floor := [][3][3]float64{
		{{-e, y, -e}, {e, y, e}, {e, y, -e}},
		{{-e, y, -e}, {-e, y, e}, {e, y, e}},
	}
	m := mustBake(t, def, ParticleBakeOptions{Triangles: floor, Bounce: 0.2, Friction: 0.3})
	if m.Stats.Contacts == 0 || m.Stats.ColliderTris != 2 {
		t.Fatalf("mesh stats %+v, want contacts with 2 triangles", m.Stats)
	}
	for fi, f := range m.Frames {
		for i, p := range f.Positions {
			if p[1] < y {
				t.Fatalf("frame %d particle %d at y = %g fell through the floor", fi, f.IDs[i], p[1])
			}
		}
	}
}

// TestBakeEmitterFastSphere checks a particle moving several radii in one step stops on a small sphere instead of passing through it.
func TestBakeEmitterFastSphere(t *testing.T) {
	def := dropDef(t)
	def.SpreadDeg = 0
	def.InitialSpeed = [2]float64{40, 40}
	def.Physics.Drag = 0
	sphere := ParticleBakeSphere{Center: [3]float64{0, 1, 0}, Radius: 0.05}
	b := mustBake(t, def, ParticleBakeOptions{Duration: 1, Substeps: 1, Spheres: []ParticleBakeSphere{sphere}})
	if b.Stats.Contacts == 0 {
		t.Fatal("no contacts: particles moving 1.3 m a step passed through the 5 cm sphere")
	}
	top := sphere.Center[1] + sphere.Radius
	for fi, f := range b.Frames {
		for i, p := range f.Positions {
			if p[1] < top-1e-9 {
				t.Fatalf("frame %d particle %d at y = %g got past the sphere top %g", fi, f.IDs[i], p[1], top)
			}
		}
	}

	// A step that starts outside and ends beyond the sphere meets it at its near side; one that misses is left alone.
	s := ParticleBakeSphere{Radius: 1}
	if pt, n, ok := sphereHit([3]float64{-3, 0, 0}, [3]float64{3, 0, 0}, s); !ok || pt != [3]float64{-1, 0, 0} || n != [3]float64{-1, 0, 0} {
		t.Errorf("crossing step: %v %v %v, want the near side (-1, 0, 0)", pt, n, ok)
	}
	if _, _, ok := sphereHit([3]float64{-3, 2, 0}, [3]float64{3, 2, 0}, s); ok {
		t.Error("a step passing above the sphere hit it")
	}
	if pt, _, ok := sphereHit([3]float64{0, 0.5, 0}, [3]float64{0, 0.4, 0}, s); !ok || math.Abs(pt[1]-1) > 1e-12 {
		t.Errorf("step inside: %v %v, want pushed out to (0, 1, 0)", pt, ok)
	}
}

// TestBakeEmitterDeterministic checks the same seed bakes the same points cache bytes and another seed does not.
func TestBakeEmitterDeterministic(t *testing.T) {
	def := bakePresetDef(t, EmitterPresetFire)
	g := 0.0
	opts := ParticleBakeOptions{Duration: 1, Ground: &g, Spheres: []ParticleBakeSphere{{Center: [3]float64{0, 1.2, 0}, Radius: 0.3}}, Bounce: 0.5}
	encode := func(def EmitterDefinition) []byte {
		data, err := json.Marshal(mustBake(t, def, opts).PointsCache())
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	a, b := encode(def), encode(def)
	if !bytes.Equal(a, b) {
		t.Fatal("two bakes with the same seed differ")
	}
	def.Seed = 7
	if bytes.Equal(a, encode(def)) {
		t.Fatal("seed 7 bakes the same cache as seed 1")
	}
}

// TestBakeEmitterOutputsReload writes the points cache, VAT and animated GLB and reads each back.
func TestBakeEmitterOutputsReload(t *testing.T) {
	def := bakePresetDef(t, EmitterPresetSparks)
	g := 0.0
	b := mustBake(t, def, ParticleBakeOptions{Duration: 1, Ground: &g, Bounce: 0.3})

	data, err := json.Marshal(b.PointsCache())
	if err != nil {
		t.Fatal(err)
	}
	cache, err := ParseParticleCache(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cache, b.PointsCache()) {
		t.Error("points cache does not round-trip")
	}
	if cache.Frames[10].Count != len(b.Frames[10].IDs) || cache.Stats.Spawned != b.Stats.Spawned {
		t.Errorf("cache frame 10 count %d spawned %d", cache.Frames[10].Count, cache.Stats.Spawned)
	}
	if _, err := ParseParticleCache([]byte(`{"format":"other","version":1}`)); err == nil {
		t.Error("a foreign document parsed as a particle cache")
	}

	ps := b.slots()
	if ps.count < b.Stats.MaxPerFrame {
		t.Fatalf("%d slots for %d particles in one frame", ps.count, b.Stats.MaxPerFrame)
	}
	for s := range ps.count {
		pos, size := b.slotTrack(ps, s)
		for f, i := range ps.at[s] {
			if i >= 0 && (pos[f] != b.Frames[f].Positions[i] || size[f] != b.Frames[f].Sizes[i]) {
				t.Fatalf("slot %d frame %d track differs from its particle", s, f)
			}
			if i < 0 && size[f] != 0 {
				t.Fatalf("empty slot %d frame %d has size %g", s, f, size[f])
			}
			if i >= 0 && f > 0 && ps.at[s][f-1] >= 0 && b.Frames[f-1].IDs[ps.at[s][f-1]] != b.Frames[f].IDs[i] {
				t.Fatalf("slot %d changes particle between frames %d and %d without an empty frame", s, f-1, f)
			}
		}
		lastID, lastFrame := -1, 0
		for f, i := range ps.at[s] {
			if i < 0 {
				continue
			}
			if id := b.Frames[f].IDs[i]; id != lastID {
				if lastID >= 0 && f-lastFrame-1 < ParticleSlotGap {
					t.Fatalf("slot %d takes particle %d at frame %d, %d frames after particle %d left", s, id, f, f-lastFrame-1, lastID)
				}
				lastID = id
			}
			lastFrame = f
		}
	}
	// Every particle a frame shows has a slot, and none shares one with another particle in that frame.
	for f, fr := range b.Frames {
		taken := 0
		for s := range ps.count {
			if ps.at[s][f] >= 0 {
				taken++
			}
		}
		if taken != len(fr.IDs) {
			t.Fatalf("frame %d: %d slots hold its %d particles", f, taken, len(fr.IDs))
		}
	}

	vat, err := b.VAT(16)
	if err != nil {
		t.Fatal(err)
	}
	md := vat.Metadata
	if md.Slots != ps.count || md.TexWidth != min(16, ps.count) || md.RowsPerFrame != (ps.count+15)/16 || md.TexHeight != md.Frames*md.RowsPerFrame || md.Frames != len(b.Frames) {
		t.Errorf("vat metadata %+v", md)
	}
	if r := vat.Position.Bounds(); r.Dx() != md.TexWidth || r.Dy() != md.TexHeight || vat.Color.Bounds() != r {
		t.Errorf("vat textures %v and %v, want %dx%d", r, vat.Color.Bounds(), md.TexWidth, md.TexHeight)
	}
	// The first frame's first slot decodes back to its particle within the 16-bit step.
	i0 := ps.at[0][0]
	px := vat.Position.NRGBA64At(0, 0)
	p0 := b.Frames[0].Positions[i0]
	got := md.BoundsMin[1] + float64(px.G)/65535*(md.BoundsMax[1]-md.BoundsMin[1])
	if math.Abs(got-p0[1]) > (md.BoundsMax[1]-md.BoundsMin[1])/65535+1e-9 {
		t.Errorf("vat decodes slot 0 y = %g, particle is at %g", got, p0[1])
	}
	mesh, err := gltf.Load(vat.MeshGLB, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(mesh.Meshes) != 1 || len(mesh.Meshes[0].Primitives) != 1 {
		t.Fatalf("vat mesh has %d meshes", len(mesh.Meshes))
	}

	glb, st, err := b.AnimatedGLB()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Meshes) != 1 || len(doc.Animations) != 1 || doc.Animations[0].Name != ParticleBakeClipName || len(doc.Animations[0].Channels) != 2*ps.count || st.Slots != ps.count {
		t.Fatalf("animated glb: %d meshes, %d animations, stats %+v", len(doc.Meshes), len(doc.Animations), st)
	}
	if d := doc.Animations[0].Duration; math.Abs(float64(d)-b.Stats.Duration) > 1e-6 {
		t.Errorf("clip lasts %g, bake %g", d, b.Stats.Duration)
	}

	sheet := b.TrailSheet()
	if r := sheet.Bounds(); r.Dx() != TrailSheetCols*TrailSheetTile || r.Dy() != TrailSheetRows*TrailSheetTile {
		t.Errorf("trail sheet %v", r)
	}
}

// TestBakeEmitterRejects checks options and definitions a bake cannot run.
func TestBakeEmitterRejects(t *testing.T) {
	def := dropDef(t)
	for name, opts := range map[string]ParticleBakeOptions{
		"bounce":   {Bounce: 1.5},
		"friction": {Friction: -0.1},
		"fps":      {FPS: 1000},
		"frames":   {Duration: 100},
		"sphere":   {Spheres: []ParticleBakeSphere{{Radius: 0}}},
		"duration": {Duration: -1},
	} {
		if _, err := BakeEmitter(def, opts); err == nil {
			t.Errorf("%s: bake ran", name)
		}
	}
	bad := def
	bad.Emission.MaxParticles = 0
	if _, err := BakeEmitter(bad, ParticleBakeOptions{}); err == nil {
		t.Error("maxParticles 0 baked")
	}
}
