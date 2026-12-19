package animcore

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

type atrjTestNodeSpec struct {
	Name        string
	Translation [3]float32
	Children    []int
}

type atrjTestChanSpec struct {
	Node          int
	Path          string
	Interpolation string
	Times         []float32
	Values        []float32
}

type atrjTestClipSpec struct {
	Name     string
	Channels []atrjTestChanSpec
}

func atrjWriteTestGLB(t *testing.T, path string, nodeSpecs []atrjTestNodeSpec, skinJoints []int, clips []atrjTestClipSpec) {
	t.Helper()

	var bin []byte
	var bufferViews []map[string]any
	var accessors []map[string]any

	addFloatAcc := func(vals []float32, typ string, comps int, minmax bool) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		bvIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(vals) * 4,
		})
		acc := map[string]any{
			"bufferView":    bvIdx,
			"componentType": 5126,
			"count":         len(vals) / comps,
			"type":          typ,
		}
		if minmax && len(vals) > 0 {
			lo, hi := vals[0], vals[0]
			for _, v := range vals[1:] {
				if v < lo {
					lo = v
				}
				if v > hi {
					hi = v
				}
			}
			acc["min"] = []float32{lo}
			acc["max"] = []float32{hi}
		}
		idx := len(accessors)
		accessors = append(accessors, acc)
		return idx
	}

	posAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3, false)

	nodes := make([]map[string]any, 0, len(nodeSpecs)+1)
	childSet := make(map[int]bool)
	for _, ns := range nodeSpecs {
		nd := map[string]any{"name": ns.Name}
		if ns.Translation != [3]float32{} {
			nd["translation"] = []float32{ns.Translation[0], ns.Translation[1], ns.Translation[2]}
		}
		if len(ns.Children) > 0 {
			nd["children"] = ns.Children
			for _, c := range ns.Children {
				childSet[c] = true
			}
		}
		nodes = append(nodes, nd)
	}
	meshNodeIdx := len(nodes)
	meshNode := map[string]any{"name": "MeshNode", "mesh": 0}
	var skins []map[string]any
	if len(skinJoints) > 0 {
		ibm := make([]float32, len(skinJoints)*16)
		for j := range skinJoints {
			ibm[j*16+0] = 1
			ibm[j*16+5] = 1
			ibm[j*16+10] = 1
			ibm[j*16+15] = 1
		}
		ibmAcc := addFloatAcc(ibm, "MAT4", 16, false)
		skins = append(skins, map[string]any{
			"joints":              skinJoints,
			"inverseBindMatrices": ibmAcc,
		})
		meshNode["skin"] = 0
	}
	nodes = append(nodes, meshNode)

	rootNodes := make([]int, 0, len(nodes))
	for i := range nodeSpecs {
		if !childSet[i] {
			rootNodes = append(rootNodes, i)
		}
	}
	rootNodes = append(rootNodes, meshNodeIdx)

	animations := make([]map[string]any, 0, len(clips))
	for _, cl := range clips {
		samplers := make([]map[string]any, 0, len(cl.Channels))
		channels := make([]map[string]any, 0, len(cl.Channels))
		for ci, ch := range cl.Channels {
			tAcc := addFloatAcc(ch.Times, "SCALAR", 1, true)
			typ := "VEC3"
			comps := 3
			switch ch.Path {
			case "rotation":
				typ = "VEC4"
				comps = 4
			case "weights":
				typ = "SCALAR"
				comps = 1
			}
			vAcc := addFloatAcc(ch.Values, typ, comps, false)
			interp := ch.Interpolation
			if interp == "" {
				interp = "LINEAR"
			}
			samplers = append(samplers, map[string]any{
				"input":         tAcc,
				"output":        vAcc,
				"interpolation": interp,
			})
			channels = append(channels, map[string]any{
				"sampler": ci,
				"target": map[string]any{
					"node": ch.Node,
					"path": ch.Path,
				},
			})
		}
		animations = append(animations, map[string]any{
			"name":     cl.Name,
			"samplers": samplers,
			"channels": channels,
		})
	}

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": rootNodes}},
		"nodes":  nodes,
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}
	if len(skins) > 0 {
		doc["skins"] = skins
	}
	if len(animations) > 0 {
		doc["animations"] = animations
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	jPad := (4 - len(jb)%4) % 4
	bPad := (4 - len(bin)%4) % 4
	total := 12 + 8 + len(jb) + jPad + 8 + len(bin) + bPad
	out := make([]byte, 0, total)
	out = binary.LittleEndian.AppendUint32(out, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jb)+jPad))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jb...)
	for range jPad {
		out = append(out, ' ')
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)+bPad))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)
	for range bPad {
		out = append(out, 0)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAnimTrajConstantVelocity(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "const_vel.glb")

	atrjWriteTestGLB(t, inPath,
		[]atrjTestNodeSpec{
			{Name: "Root", Children: []int{1}},
			{Name: "Child", Translation: [3]float32{0, 1, 0}},
		},
		[]int{0, 1},
		[]atrjTestClipSpec{
			{
				Name: "Walk",
				Channels: []atrjTestChanSpec{
					{
						Node:   0,
						Path:   "translation",
						Times:  []float32{0, 1},
						Values: []float32{0, 0.5, 0, 2, 0.5, 0},
					},
				},
			},
		},
	)

	rep, err := ExtractAnimTrajectoryGLB(inPath, AnimTrajOptions{FPS: 30})
	if err != nil {
		t.Fatalf("ExtractAnimTrajectoryGLB: %v", err)
	}
	if rep.Clip != "Walk" {
		t.Errorf("Clip = %q, want Walk", rep.Clip)
	}
	if math.Abs(rep.Duration-1.0) > 1e-6 {
		t.Errorf("Duration = %v, want 1.0", rep.Duration)
	}
	if rep.FrameCount != 31 {
		t.Errorf("FrameCount = %d, want 31", rep.FrameCount)
	}
	if rep.TrackCount != 2 || len(rep.Tracks) != 2 {
		t.Fatalf("TrackCount = %d (len=%d), want 2", rep.TrackCount, len(rep.Tracks))
	}

	root := rep.Tracks[0]
	if root.NodeName != "Root" {
		t.Errorf("track[0].NodeName = %q, want Root", root.NodeName)
	}
	if math.Abs(root.TotalDistance-2.0) > 1e-5 {
		t.Errorf("Root TotalDistance = %v, want 2.0", root.TotalDistance)
	}
	if math.Abs(root.PeakSpeed-2.0) > 1e-4 {
		t.Errorf("Root PeakSpeed = %v, want 2.0", root.PeakSpeed)
	}
	if math.Abs(root.MinY-0.5) > 1e-5 || math.Abs(root.MaxY-0.5) > 1e-5 {
		t.Errorf("Root MinY/MaxY = %v/%v, want 0.5/0.5", root.MinY, root.MaxY)
	}
	for _, s := range root.Samples {
		if math.Abs(s.Vel[0]-2.0) > 1e-4 || math.Abs(s.Vel[1]) > 1e-4 || math.Abs(s.Vel[2]) > 1e-4 {
			t.Errorf("frame %d vel = %v, want [2, 0, 0]", s.Frame, s.Vel)
			break
		}
		if s.InContact {
			t.Errorf("frame %d should not be in contact at y=0.5, speed=2.0", s.Frame)
			break
		}
	}

	// Child inherits parent's +2 m/s X motion while sitting +1m above Root (y=1.5).
	child := rep.Tracks[1]
	if child.NodeName != "Child" {
		t.Errorf("track[1].NodeName = %q, want Child", child.NodeName)
	}
	if math.Abs(child.TotalDistance-2.0) > 1e-5 {
		t.Errorf("Child TotalDistance = %v, want 2.0", child.TotalDistance)
	}
	if math.Abs(child.PeakSpeed-2.0) > 1e-4 {
		t.Errorf("Child PeakSpeed = %v, want 2.0", child.PeakSpeed)
	}
	if math.Abs(child.MinY-1.5) > 1e-5 {
		t.Errorf("Child MinY = %v, want 1.5", child.MinY)
	}
	if len(rep.ContactEvents) != 0 {
		t.Errorf("expected 0 contact events, got %+v", rep.ContactEvents)
	}
}

func TestAnimTrajFootBounceContactWindow(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "foot_bounce.glb")

	// Foot_L starts at y=0.5, dips to y=0.02 at t=0.2, holds until t=0.6, lifts back to y=0.5 at t=0.8.
	// Sampled at 10 fps -> frames 0..8 at t = 0.0, 0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8.
	// At frames 3, 4, 5 (t=0.3..0.5), y=0.02 <= 0.08 and central-diff speed=0 <= 0.35 -> InContact=true.
	// At frames 2 (t=0.2) and 6 (t=0.6), central-diff speed = 1.2 m/s > 0.35 -> InContact=false.
	atrjWriteTestGLB(t, inPath,
		[]atrjTestNodeSpec{
			{Name: "Foot_L"},
			{Name: "Head"},
		},
		[]int{0, 1},
		[]atrjTestClipSpec{
			{
				Name: "Step",
				Channels: []atrjTestChanSpec{
					{
						Node:  0,
						Path:  "translation",
						Times: []float32{0.0, 0.2, 0.6, 0.8},
						Values: []float32{
							0, 0.50, 0,
							0, 0.02, 0,
							0, 0.02, 0,
							0, 0.50, 0,
						},
					},
					{
						Node:  1,
						Path:  "translation",
						Times: []float32{0.0, 0.8},
						Values: []float32{
							0, 1.70, 0,
							0, 1.70, 0,
						},
					},
				},
			},
		},
	)

	rep, err := ExtractAnimTrajectoryGLB(inPath, AnimTrajOptions{
		FPS:           10,
		ContactHeight: 0.08,
		ContactSpeed:  0.35,
	})
	if err != nil {
		t.Fatalf("ExtractAnimTrajectoryGLB: %v", err)
	}
	if rep.FrameCount != 9 {
		t.Fatalf("FrameCount = %d, want 9", rep.FrameCount)
	}
	if len(rep.ContactEvents) != 1 {
		t.Fatalf("ContactEvents = %+v, want exactly 1 event", rep.ContactEvents)
	}
	ev := rep.ContactEvents[0]
	if ev.Node != "Foot_L" {
		t.Errorf("event Node = %q, want Foot_L", ev.Node)
	}
	if ev.StartFrame != 3 || ev.EndFrame != 5 {
		t.Errorf("event frames = [%d, %d], want [3, 5]", ev.StartFrame, ev.EndFrame)
	}
	if math.Abs(ev.StartTime-0.3) > 1e-5 || math.Abs(ev.EndTime-0.5) > 1e-5 {
		t.Errorf("event times = [%.6f, %.6f], want [0.3, 0.5]", ev.StartTime, ev.EndTime)
	}
	if math.Abs(ev.MinY-0.02) > 1e-5 {
		t.Errorf("event MinY = %v, want 0.02", ev.MinY)
	}
}

func TestAnimTrajNodesFilterAndClipSelection(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "multi.glb")

	atrjWriteTestGLB(t, inPath,
		[]atrjTestNodeSpec{
			{Name: "Hips"},
			{Name: "Foot_L"},
			{Name: "Foot_R"},
		},
		[]int{0, 1, 2},
		[]atrjTestClipSpec{
			{
				Name: "Idle",
				Channels: []atrjTestChanSpec{
					{Node: 0, Path: "translation", Times: []float32{0, 0.5}, Values: []float32{0, 1, 0, 0, 1, 0}},
				},
			},
			{
				Name: "Run",
				Channels: []atrjTestChanSpec{
					{Node: 0, Path: "translation", Times: []float32{0, 1}, Values: []float32{0, 1, 0, 4, 1, 0}},
					{Node: 1, Path: "translation", Times: []float32{0, 1}, Values: []float32{0, 0.05, 0, 4, 0.05, 0}},
					{Node: 2, Path: "translation", Times: []float32{0, 1}, Values: []float32{0, 0.05, 0, 4, 0.05, 0}},
				},
			},
		},
	)

	rep, err := ExtractAnimTrajectoryGLB(inPath, AnimTrajOptions{
		Clip:  "Run",
		FPS:   20,
		Nodes: []string{"Foot_R, Hips"},
	})
	if err != nil {
		t.Fatalf("ExtractAnimTrajectoryGLB: %v", err)
	}
	if rep.Clip != "Run" {
		t.Errorf("Clip = %q, want Run", rep.Clip)
	}
	if rep.TrackCount != 2 || len(rep.Tracks) != 2 {
		t.Fatalf("TrackCount = %d, want 2", rep.TrackCount)
	}
	if rep.Tracks[0].NodeName != "Foot_R" || rep.Tracks[1].NodeName != "Hips" {
		t.Errorf("tracks = [%s, %s], want [Foot_R, Hips]", rep.Tracks[0].NodeName, rep.Tracks[1].NodeName)
	}
	if math.Abs(rep.Tracks[0].TotalDistance-4.0) > 1e-5 {
		t.Errorf("Foot_R TotalDistance = %v, want 4.0", rep.Tracks[0].TotalDistance)
	}

	if _, err := ExtractAnimTrajectoryGLB(inPath, AnimTrajOptions{Nodes: []string{"NoSuchBone"}}); err == nil {
		t.Errorf("expected error for unknown node filter")
	}
	if _, err := ExtractAnimTrajectoryGLB(inPath, AnimTrajOptions{Clip: "NoSuchClip"}); err == nil {
		t.Errorf("expected error for unknown clip")
	}
}

func TestAnimTrajExportRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "export.glb")

	atrjWriteTestGLB(t, inPath,
		[]atrjTestNodeSpec{
			{Name: "Foot_L"},
		},
		[]int{0},
		[]atrjTestClipSpec{
			{
				Name: "Tap",
				Channels: []atrjTestChanSpec{
					{
						Node:  0,
						Path:  "translation",
						Times: []float32{0.0, 0.2, 0.6, 0.8},
						Values: []float32{
							0, 0.40, 0,
							0, 0.01, 0,
							0, 0.01, 0,
							0, 0.40, 0,
						},
					},
				},
			},
		},
	)

	rep1, err := ExtractAnimTrajectoryGLB(inPath, AnimTrajOptions{FPS: 10})
	if err != nil {
		t.Fatalf("first ExtractAnimTrajectoryGLB: %v", err)
	}
	rep2, err := ExtractAnimTrajectoryGLB(inPath, AnimTrajOptions{FPS: 10})
	if err != nil {
		t.Fatalf("second ExtractAnimTrajectoryGLB: %v", err)
	}

	jsonPath1 := filepath.Join(dir, "traj1.json")
	jsonPath2 := filepath.Join(dir, "traj2.json")
	if err := WriteAnimTrajectoryJSON(jsonPath1, rep1); err != nil {
		t.Fatalf("WriteAnimTrajectoryJSON 1: %v", err)
	}
	if err := WriteAnimTrajectoryJSON(jsonPath2, rep2); err != nil {
		t.Fatalf("WriteAnimTrajectoryJSON 2: %v", err)
	}
	j1, err := os.ReadFile(jsonPath1)
	if err != nil {
		t.Fatal(err)
	}
	j2, err := os.ReadFile(jsonPath2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(j1, j2) {
		t.Fatalf("JSON export is not byte-for-byte deterministic")
	}

	var decoded AnimTrajReport
	if err := json.Unmarshal(j1, &decoded); err != nil {
		t.Fatalf("unmarshal exported JSON: %v", err)
	}
	if decoded.Clip != rep1.Clip || decoded.FrameCount != rep1.FrameCount || decoded.TrackCount != rep1.TrackCount {
		t.Errorf("JSON round-trip mismatch: got %+v, want %+v", decoded, rep1)
	}
	if len(decoded.ContactEvents) != len(rep1.ContactEvents) || len(decoded.Tracks) != 1 || len(decoded.Tracks[0].Samples) != rep1.FrameCount {
		t.Errorf("JSON round-trip tracks/events mismatch")
	}

	csvPath1 := filepath.Join(dir, "traj1.csv")
	csvPath2 := filepath.Join(dir, "traj2.csv")
	if err := WriteAnimTrajectoryCSV(csvPath1, rep1); err != nil {
		t.Fatalf("WriteAnimTrajectoryCSV 1: %v", err)
	}
	if err := WriteAnimTrajectoryCSV(csvPath2, rep2); err != nil {
		t.Fatalf("WriteAnimTrajectoryCSV 2: %v", err)
	}
	c1, err := os.ReadFile(csvPath1)
	if err != nil {
		t.Fatal(err)
	}
	c2, err := os.ReadFile(csvPath2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(c1, c2) {
		t.Fatalf("CSV export is not byte-for-byte deterministic")
	}

	rows, err := csv.NewReader(bytes.NewReader(c1)).ReadAll()
	if err != nil {
		t.Fatalf("parse exported CSV: %v", err)
	}
	wantHeader := []string{"frame", "time", "node", "x", "y", "z", "vx", "vy", "vz", "speed", "in_contact"}
	if len(rows) != 1+rep1.FrameCount {
		t.Fatalf("CSV row count = %d, want %d", len(rows), 1+rep1.FrameCount)
	}
	for i, col := range wantHeader {
		if rows[0][i] != col {
			t.Errorf("CSV header[%d] = %q, want %q", i, rows[0][i], col)
		}
	}
	// Verify frame 4 (t=0.4) is in contact with y=0.01.
	row4 := rows[1+4]
	if row4[0] != "4" || row4[2] != "Foot_L" || row4[10] != "true" {
		t.Errorf("unexpected CSV row 4: %v", row4)
	}
	y4, err := strconv.ParseFloat(row4[4], 64)
	if err != nil || math.Abs(y4-0.01) > 1e-5 {
		t.Errorf("CSV row 4 y = %q (err=%v), want 0.01", row4[4], err)
	}
}

func TestAnimTrajValidationErrors(t *testing.T) {
	dir := t.TempDir()
	noAnimPath := filepath.Join(dir, "static.glb")
	atrjWriteTestGLB(t, noAnimPath, []atrjTestNodeSpec{{Name: "Root"}}, nil, nil)

	if _, err := ExtractAnimTrajectoryGLB("", AnimTrajOptions{}); err == nil {
		t.Errorf("expected error for empty input path")
	}
	if _, err := ExtractAnimTrajectoryGLB(noAnimPath, AnimTrajOptions{FPS: 0.5}); err == nil {
		t.Errorf("expected error for fps < 1")
	}
	if _, err := ExtractAnimTrajectoryGLB(noAnimPath, AnimTrajOptions{FPS: 300}); err == nil {
		t.Errorf("expected error for fps > 240")
	}
	if _, err := ExtractAnimTrajectoryGLB(noAnimPath, AnimTrajOptions{ContactHeight: -0.1}); err == nil {
		t.Errorf("expected error for negative contact height")
	}
	if _, err := ExtractAnimTrajectoryGLB(noAnimPath, AnimTrajOptions{ContactSpeed: -0.1}); err == nil {
		t.Errorf("expected error for negative contact speed")
	}
	if _, err := ExtractAnimTrajectoryGLB(noAnimPath, AnimTrajOptions{}); err == nil {
		t.Errorf("expected error for GLB with no animations")
	}
}
