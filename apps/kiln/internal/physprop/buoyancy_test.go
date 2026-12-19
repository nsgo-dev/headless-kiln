package physprop

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// floatBox analyses one box from lo to hi at t, of density rho, floating in fluid fluid with n pontoons.
func floatBox(t *testing.T, lo, hi [3]float32, at [3]float64, rho, fluid float64, n int) Body {
	t.Helper()
	in := filepath.Join(t.TempDir(), "box.glb")
	writeTestGLB(t, in, []tnode{{name: "Box", mesh: 0, t: at}}, [][]tprim{{boxPrim(lo, hi, -1)}}, nil)
	an := analyze(t, in, Options{Density: rho, Buoyancy: &BuoyancyOptions{FluidDensity: fluid, Pontoons: n}})
	if len(an.Bodies) != 1 || an.Bodies[0].Buoyancy == nil {
		t.Fatalf("bodies = %+v", an.Bodies)
	}
	return an.Bodies[0]
}

func TestBuoyancyBoxDraft(t *testing.T) {
	// A 1 m wide (X), 0.5 m tall, 2 m long (Z) box of 600 kg/m³ floats 0.3 m deep in fresh water.
	b := floatBox(t, [3]float32{-0.5, -0.25, -1}, [3]float32{0.5, 0.25, 1}, [3]float64{1, 2, 3}, 600, 0, 0)
	bu := b.Buoyancy
	w, h, l := 1.0, 0.5, 2.0
	d := h * 600 / 1000
	if !bu.Floats || bu.FluidDensity != 1000 || math.Abs(bu.Draft-d) > 1e-6 || math.Abs(bu.Freeboard-(h-d)) > 1e-6 || math.Abs(bu.Waterline-(2-h/2+d)) > 1e-6 {
		t.Errorf("floats %v draft %v freeboard %v waterline %v, want draft %v", bu.Floats, bu.Draft, bu.Freeboard, bu.Waterline, d)
	}
	if relErr(bu.SubmergedVolume, w*l*d) > 1e-6 || relErr(bu.WaterplaneArea, w*l) > 1e-6 || relErr(bu.ReserveBuoyancy, (1000-600)*w*h*l) > 1e-6 {
		t.Errorf("submerged %v waterplane %v reserve %v", bu.SubmergedVolume, bu.WaterplaneArea, bu.ReserveBuoyancy)
	}
	if cb := bu.CenterOfBuoyancy; math.Abs(cb[0]-1) > 1e-9 || math.Abs(cb[1]-(2-h/2+d/2)) > 1e-6 || math.Abs(cb[2]-3) > 1e-9 {
		t.Errorf("centre of buoyancy %v", cb)
	}
	// Rolling about the long Z axis: GM = BM - BG with BM = I/V.
	bg := h/2 - d/2
	roll := l*w*w*w/12/(w*l*d) - bg
	pitch := w*l*l*l/12/(w*l*d) - bg
	if bu.RollAxis != [3]float64{0, 0, 1} || bu.PitchAxis != [3]float64{1, 0, 0} || math.Abs(bu.GMRoll-roll) > 1e-5 || math.Abs(bu.GMPitch-pitch) > 1e-5 || !bu.Stable {
		t.Errorf("roll %v GM %v, pitch %v GM %v, want GM %v and %v", bu.RollAxis, bu.GMRoll, bu.PitchAxis, bu.GMPitch, roll, pitch)
	}

	// Seawater carries it higher.
	sea := floatBox(t, [3]float32{-0.5, -0.25, -1}, [3]float32{0.5, 0.25, 1}, [3]float64{}, 600, 1025, 0).Buoyancy
	if math.Abs(sea.Draft-h*600/1025) > 1e-6 {
		t.Errorf("seawater draft %v, want %v", sea.Draft, h*600/1025)
	}
}

func TestBuoyancyDenseSolidSinks(t *testing.T) {
	bu := floatBox(t, [3]float32{-0.5, -0.5, -0.5}, [3]float32{0.5, 0.5, 0.5}, [3]float64{}, 2400, 0, 0).Buoyancy
	if bu.Floats || bu.Draft != 1 || bu.Freeboard != 0 || relErr(bu.ReserveBuoyancy, -1400) > 1e-6 || relErr(bu.SubmergedVolume, 1) > 1e-6 {
		t.Errorf("sinker %+v", bu)
	}
	var force float64
	for _, p := range bu.Pontoons {
		force += p.Force
	}
	// Under water it still feels its own volume's buoyancy.
	if relErr(force, 1000*Gravity) > 1e-6 {
		t.Errorf("pontoon force %v, want %v", force, 1000*Gravity)
	}
}

func TestBuoyancyStability(t *testing.T) {
	// A tall thin post capsizes; a wide flat raft of the same density rights itself.
	post := floatBox(t, [3]float32{-0.1, -1, -0.1}, [3]float32{0.1, 1, 0.1}, [3]float64{}, 500, 0, 0).Buoyancy
	if !post.Floats || post.Stable || post.GMRoll >= 0 || post.GMPitch >= 0 {
		t.Errorf("post: stable %v GM %v %v", post.Stable, post.GMRoll, post.GMPitch)
	}
	raft := floatBox(t, [3]float32{-1, -0.1, -1}, [3]float32{1, 0.1, 1}, [3]float64{}, 500, 0, 0).Buoyancy
	if !raft.Floats || !raft.Stable || raft.GMRoll <= 0 || math.Abs(raft.GMRoll-(4.0/12/0.1-0.05)) > 1e-5 {
		t.Errorf("raft: stable %v GM %v %v", raft.Stable, raft.GMRoll, raft.GMPitch)
	}
}

func TestBuoyancyPontoonsSymmetric(t *testing.T) {
	// 2:1 long: the automatic layout is two columns of four.
	b := floatBox(t, [3]float32{-0.5, -0.25, -1}, [3]float32{0.5, 0.25, 1}, [3]float64{1, 2, 3}, 600, 0, 0)
	ps := b.Buoyancy.Pontoons
	if len(ps) != 8 {
		t.Fatalf("pontoons %+v", ps)
	}
	var share, force float64
	for _, p := range ps {
		share += p.ForceShare
		force += p.Force
		mx, mz := 2-p.Position[0], 6-p.Position[2]
		var mirrorX, mirrorZ bool
		for _, q := range ps {
			near := math.Abs(q.Position[1]-p.Position[1]) < 1e-9 && math.Abs(q.Radius-p.Radius) < 1e-9 && math.Abs(q.ForceShare-p.ForceShare) < 1e-9
			mirrorX = mirrorX || near && math.Abs(q.Position[0]-mx) < 1e-9 && math.Abs(q.Position[2]-p.Position[2]) < 1e-9
			mirrorZ = mirrorZ || near && math.Abs(q.Position[2]-mz) < 1e-9 && math.Abs(q.Position[0]-p.Position[0]) < 1e-9
		}
		if !mirrorX || !mirrorZ {
			t.Errorf("pontoon %+v has no mirror image", p)
		}
		if math.Abs(p.LocalPosition[0]-(p.Position[0]-1))+math.Abs(p.LocalPosition[1]-(p.Position[1]-2))+math.Abs(p.LocalPosition[2]-(p.Position[2]-3)) > 1e-8 {
			t.Errorf("pontoon %s local %v", p.Name, p.LocalPosition)
		}
		if math.Abs(p.Position[1]-(2-0.25+0.15)) > 1e-6 || p.Radius <= 0 || p.Radius > 0.25 {
			t.Errorf("pontoon %+v: want it at the centre of buoyancy's height, within its cell", p)
		}
	}
	if math.Abs(share-1) > 1e-9 || relErr(force, b.Mass*Gravity) > 1e-6 {
		t.Errorf("shares %v, force %v, want 1 and %v", share, force, b.Mass*Gravity)
	}

	// A square raft gets four; a chosen count stays symmetric.
	if n := len(floatBox(t, [3]float32{-1, -0.1, -1}, [3]float32{1, 0.1, 1}, [3]float64{}, 500, 0, 0).Buoyancy.Pontoons); n != 4 {
		t.Errorf("square raft: %d pontoons, want 4", n)
	}
	for _, n := range []int{1, 3, 6} {
		ps := floatBox(t, [3]float32{-0.5, -0.25, -1}, [3]float32{0.5, 0.25, 1}, [3]float64{}, 600, 0, n).Buoyancy.Pontoons
		var sx, sz float64
		for _, p := range ps {
			sx += p.Position[0] * p.ForceShare
			sz += p.Position[2] * p.ForceShare
		}
		if len(ps) != n || math.Abs(sx) > 1e-9 || math.Abs(sz) > 1e-9 {
			t.Errorf("%d pontoons: %+v", n, ps)
		}
	}
}

func TestBuoyancyOpenMeshUsesHull(t *testing.T) {
	in := filepath.Join(t.TempDir(), "open.glb")
	p := boxPrim([3]float32{-0.5, -0.25, -1}, [3]float32{0.5, 0.25, 1}, -1)
	p.idx = p.idx[:len(p.idx)-6]
	writeTestGLB(t, in, []tnode{{name: "Crate", mesh: 0}}, [][]tprim{{p}}, nil)
	b := analyze(t, in, Options{Density: 600, Buoyancy: &BuoyancyOptions{}}).Bodies[0]
	if b.Source != "hull" || math.Abs(b.Buoyancy.Draft-0.3) > 1e-6 {
		t.Errorf("source %s draft %v", b.Source, b.Buoyancy.Draft)
	}
}

func TestWriteBuoyancy(t *testing.T) {
	write := func(dir string) Report {
		in := filepath.Join(dir, "raft.glb")
		writeTestGLB(t, in, []tnode{{name: "Raft", mesh: 0, t: [3]float64{0, 1, 0}}}, [][]tprim{{boxPrim([3]float32{-1, -0.1, -2}, [3]float32{1, 0.1, 2}, -1)}}, nil)
		rep, err := Write(in, filepath.Join(dir, "out", "raft.glb"), Options{Density: 500, Engines: Engines, Buoyancy: &BuoyancyOptions{FluidDensity: 1025}})
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	dir := t.TempDir()
	rep := write(dir)
	glb, err := os.ReadFile(rep.Output)
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := splitGLB(glb)
	if err != nil {
		t.Fatal(err)
	}
	var nodes []struct {
		Name        string          `json:"name"`
		Children    []int           `json:"children"`
		Translation [3]float64      `json:"translation"`
		Extras      json.RawMessage `json:"extras"`
	}
	if err := json.Unmarshal(doc["nodes"], &nodes); err != nil {
		t.Fatal(err)
	}
	ps := rep.Bodies[0].Buoyancy.Pontoons
	if len(nodes) != 1+len(ps) || len(nodes[0].Children) != len(ps) {
		t.Fatalf("nodes %+v", nodes)
	}
	for k, p := range ps {
		n := nodes[nodes[0].Children[k]]
		var ex map[string]any
		if err := json.Unmarshal(n.Extras, &ex); err != nil {
			t.Fatal(err)
		}
		if n.Name != p.Name || math.Abs(n.Translation[0]-p.LocalPosition[0])+math.Abs(n.Translation[1]-p.LocalPosition[1])+math.Abs(n.Translation[2]-p.LocalPosition[2]) > 1e-8 || ex[JointExtrasKey] != "pontoon" || ex["radius"] != p.Radius {
			t.Errorf("pontoon node %+v %s, want %+v", n, n.Extras, p)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "out", "raft.physprop.unreal.json"))
	if err != nil {
		t.Fatal(err)
	}
	var sc Sidecar
	if err := json.Unmarshal(data, &sc); err != nil {
		t.Fatal(err)
	}
	sb, bu := sc.Bodies[0].Buoyancy, rep.Bodies[0].Buoyancy
	if sb == nil || len(sb.Pontoons) != len(ps) || math.Abs(sb.Waterline-100*bu.Waterline) > 1e-6 || math.Abs(sb.Pontoons[0].Position[2]-100*ps[0].Position[1]) > 1e-6 || !strings.Contains(strings.Join(sc.Manual, " "), "BuoyancyComponent") {
		t.Errorf("unreal sidecar buoyancy %+v, manual %v", sb, sc.Manual)
	}
	other := write(t.TempDir())
	for i := range rep.Written {
		a, _ := os.ReadFile(rep.Written[i])
		b, _ := os.ReadFile(other.Written[i])
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs", filepath.Base(rep.Written[i]))
		}
	}
}
