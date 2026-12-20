package clitests5

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/framedata"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	nsfd "github.com/nsgo-dev/nsgo-game/pkg/framedata"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// framedataRig makes the skinned template's rig with a one-second right attack whose hit_start and hit_end bound 0.3 to 0.5 s and iframe_start and iframe_end 0.1 to 0.2 s, and a jab that keeps only the hit event kiln clip attack writes, and returns the directory and the rig.
func framedataRig(t *testing.T) (string, string) {
	t.Helper()
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "attack", "-duration", "1")
	clitest3.ClipRun(t, dir, "attack", "-duration", "1", "-name", "jab")
	rig := filepath.Join(dir, "rig.glb")
	if code, _, stderr := clitest1.RunCapture(t, "clip", "events", rig, "-clip", "attack", "-add", "0.3:hit_start:right,0.5:hit_end,0.1:iframe_start,0.2:iframe_end", "-o", rig); code != clicore.ExitOK {
		t.Fatalf("clip events: exit %d\n%s", code, stderr)
	}
	return dir, rig
}

func runFramedata(t *testing.T, args ...string) cliassemble3.FramedataResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"framedata", "-json"}, args...)...)
	var r cliassemble3.FramedataResult
	clitest1.DecodeOne(t, stdout, &r)
	if code != clicore.ExitOK || r.Report == nil {
		t.Fatalf("framedata %v: exit %d %s\n%s", args, code, r.Error, stderr)
	}
	return r
}

func moveOf(t *testing.T, rep *framedata.Report, clip string) framedata.Move {
	t.Helper()
	for _, m := range rep.Moves {
		if m.Clip == clip {
			return m
		}
	}
	t.Fatalf("no move %q in %+v", clip, rep.Moves)
	return framedata.Move{}
}

func TestFramedataCLI(t *testing.T) {
	dir, rig := framedataRig(t)
	hb := filepath.Join(dir, "hitboxes.json")
	if code, _, stderr := clitest1.RunCapture(t, "hitbox", rig, "-o", hb); code != clicore.ExitOK {
		t.Fatalf("hitbox: exit %d\n%s", code, stderr)
	}
	var manifest authormeshchest.HitboxManifest
	clitest1.ReadJSON(t, hb, &manifest)
	var arm authormeshchest.HitboxVolume
	for _, v := range manifest.Volumes {
		if v.Name == "upper_arm_r" {
			arm = v
		}
	}
	if arm.ParentBone == "" {
		t.Fatalf("no upper_arm_r volume in %+v", manifest.Volumes)
	}

	// The volume's centre is in its bone's rest space: the rest bone carries it to the centre kiln hitbox measured.
	glb, err := os.ReadFile(rig)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	bone := -1
	for i, n := range doc.Nodes {
		if n.Name == arm.ParentBone {
			bone = i
		}
	}
	rest := doc.Nodes[bone].WorldMatrix.TransformPoint(math3d.Vec3{X: float32(arm.LocalCenter[0]), Y: float32(arm.LocalCenter[1]), Z: float32(arm.LocalCenter[2])})
	for j, v := range [3]float32{rest.X, rest.Y, rest.Z} {
		if c := (arm.WorldAABB.Min[j] + arm.WorldAABB.Max[j]) / 2; math.Abs(float64(v)-c) > 1e-4 {
			t.Fatalf("rest centre axis %d = %v, kiln hitbox measured %v", j, v, c)
		}
	}

	for _, fps := range []int{30, 60} {
		out := filepath.Join(dir, "fd", "attack.framedata.json")
		r := runFramedata(t, rig, "-hitboxes", hb, "-fps", strconv.Itoa(fps), "-o", out)
		m := moveOf(t, r.Report, "attack")
		f := float64(fps)
		wantFrames := int(math.Round(m.Duration * f))
		if m.Frames != wantFrames || m.Startup != int(0.3*f) || m.Active != int(0.2*f) || m.Recovery != m.Frames-m.Startup-m.Active {
			t.Fatalf("fps %d: frames %d startup %d active %d recovery %d, want %d %d %d", fps, m.Frames, m.Startup, m.Active, m.Recovery, wantFrames, int(0.3*f), int(0.2*f))
		}
		if len(m.ActiveWindows) != 1 || m.ActiveWindows[0] != (framedata.Window{First: int(0.3 * f), Last: int(0.5*f) - 1}) {
			t.Fatalf("fps %d: active windows %+v", fps, m.ActiveWindows)
		}
		if len(m.Invulnerable) != 1 || m.Invulnerable[0] != (framedata.Window{First: int(math.Round(0.1 * f)), Last: int(math.Round(0.2*f)) - 1}) {
			t.Fatalf("fps %d: invulnerable %+v", fps, m.Invulnerable)
		}
		if len(m.Volumes) != 1 || m.Volumes[0] != "upper_arm_r" || len(m.Boxes) != m.Active {
			t.Fatalf("fps %d: volumes %v, %d boxes for %d active frames", fps, m.Volumes, len(m.Boxes), m.Active)
		}
		// A lone hit event stays active for -hit-active, 0.05 s.
		jab := moveOf(t, r.Report, "jab")
		if want := len(frameRange(0, 0.05, fps)); jab.Active != want || len(jab.Invulnerable) != 0 {
			t.Fatalf("fps %d: jab active %d, want %d; invulnerable %+v", fps, jab.Active, want, jab.Invulnerable)
		}
	}

	// At 60 fps, every active box rides its bone as the scene plays the clip.
	out := filepath.Join(dir, "fd", "attack.framedata.json")
	r := runFramedata(t, rig, "-hitboxes", hb, "-clip", "attack", "-o", out, "-engine", "unity,unreal,godot", "-debug", filepath.Join(dir, "fd", "sweep.glb"))
	if len(r.Report.Moves) != 1 {
		t.Fatalf("-clip attack gave moves %+v", r.Report.Moves)
	}
	m := r.Report.Moves[0]
	_, sc, clip := clitest3.PlayClip(t, dir, "attack", time.Second)
	mdl := sc.Built.Models["hero"]
	first := m.Boxes[0].Center
	moved := 0.0
	for _, b := range m.Boxes {
		clip.Pose(time.Duration(math.Round(float64(b.Frame) * float64(time.Second) / 60)))
		want := mdl.Nodes[bone].WorldMatrix().TransformPoint(math3d.Vec3{X: float32(arm.LocalCenter[0]), Y: float32(arm.LocalCenter[1]), Z: float32(arm.LocalCenter[2])})
		for j, v := range [3]float32{want.X, want.Y, want.Z} {
			if math.Abs(b.Center[j]-float64(v)) > 1e-4 {
				t.Fatalf("frame %d: box centre %v, bone carries it to %v", b.Frame, b.Center, want)
			}
		}
		moved = max(moved, math.Hypot(b.Center[0]-first[0], b.Center[2]-first[2]))
		for j := range 3 {
			if b.Min[j] > b.Center[j] || b.Max[j] < b.Center[j] || b.Min[j] < m.Reach.Min[j]-1e-9 || b.Max[j] > m.Reach.Max[j]+1e-9 {
				t.Fatalf("frame %d: box bounds %v %v outside reach bounds %+v", b.Frame, b.Min, b.Max, m.Reach)
			}
		}
	}
	if moved < 0.1 {
		t.Fatalf("the active boxes moved only %.3f m across the swing", moved)
	}

	// Reach: at least the farthest box centre, at most that plus the box's half diagonal.
	reach := m.Reach
	var centre, pad float64
	for _, b := range m.Boxes {
		centre = max(centre, math.Hypot(b.Center[0]-reach.Origin[0], b.Center[2]-reach.Origin[2]))
		pad = max(pad, math.Sqrt(b.HalfExtents[0]*b.HalfExtents[0]+b.HalfExtents[1]*b.HalfExtents[1]+b.HalfExtents[2]*b.HalfExtents[2]))
	}
	if reach.Distance < centre-1e-6 || reach.Distance > centre+pad+1e-6 || reach.Forward > reach.Distance+1e-6 || reach.MinHeight != reach.Min[1] || reach.MaxHeight != reach.Max[1] || reach.Origin[1] != 0 {
		t.Fatalf("reach %+v against farthest centre %.4f and pad %.4f", reach, centre, pad)
	}

	// Engine tables.
	stem := strings.TrimSuffix(out, ".json")
	var unity struct {
		Fps   int `json:"fps"`
		Moves []struct {
			Clip          string `json:"clip"`
			Startup       int    `json:"startup"`
			Active        int    `json:"active"`
			Recovery      int    `json:"recovery"`
			ActiveWindows []struct {
				First int `json:"first"`
				Last  int `json:"last"`
			} `json:"activeWindows"`
			Bounds struct {
				Center map[string]float64 `json:"m_Center"`
			} `json:"bounds"`
			HitboxFrames []struct {
				Frame  int                `json:"frame"`
				Center map[string]float64 `json:"center"`
			} `json:"hitboxFrames"`
		} `json:"moves"`
	}
	clitest1.ReadJSON(t, stem+".unity.json", &unity)
	if unity.Fps != 60 || len(unity.Moves) != 1 || unity.Moves[0].Startup != 18 || unity.Moves[0].Active != 12 || len(unity.Moves[0].HitboxFrames) != 12 || unity.Moves[0].ActiveWindows[0].First != 18 {
		t.Fatalf("unity table %+v", unity)
	}
	if u := unity.Moves[0].HitboxFrames[0]; u.Frame != 18 || math.Abs(u.Center["x"]+m.Boxes[0].Center[0]) > 1e-9 || u.Center["y"] != m.Boxes[0].Center[1] {
		t.Fatalf("unity box %+v, glTF box %+v: Unity mirrors X", u, m.Boxes[0])
	}

	f, err := os.Open(stem + ".unreal.csv")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(f).ReadAll()
	f.Close()
	if err != nil {
		t.Fatalf("unreal csv: %v", err)
	}
	if len(rows) != 2 || rows[0][0] != "---" || rows[1][0] != "attack" || rows[1][3] != "18" || rows[1][4] != "12" || rows[1][6] != "((First=18,Last=29))" || rows[1][7] != "((First=6,Last=11))" {
		t.Fatalf("unreal csv %q", rows)
	}
	if got := strings.Count(rows[1][13], "(Frame="); got != 12 || !strings.HasPrefix(rows[1][12], "(Min=(X=") {
		t.Fatalf("unreal hitbox frames %d, bounds %q", got, rows[1][12])
	}
	if cm, err := strconv.ParseFloat(rows[1][8], 64); err != nil || math.Abs(cm-100*reach.Distance) > 1e-3 {
		t.Fatalf("unreal reach %v cm, want %v m in cm", cm, reach.Distance)
	}
	header, err := os.ReadFile(filepath.Join(dir, "fd", framedata.UnrealHeader))
	if err != nil || !bytes.Contains(header, []byte("struct FKilnFrameDataRow : public FTableRowBase")) {
		t.Fatalf("unreal row struct: %v", err)
	}
	for _, col := range rows[0][1:] {
		if !bytes.Contains(header, []byte(" "+col+" ")) && !bytes.Contains(header, []byte(" "+col+";")) {
			t.Fatalf("column %s has no field in %s", col, framedata.UnrealHeader)
		}
	}

	tres, err := os.ReadFile(stem + ".tres")
	if err != nil {
		t.Fatal(err)
	}
	checkTres(t, string(tres), 12)

	debug, err := os.ReadFile(filepath.Join(dir, "fd", "sweep.glb"))
	if err != nil {
		t.Fatal(err)
	}
	ddoc, err := gltf.Load(debug, nil)
	if err != nil {
		t.Fatalf("debug glb: %v", err)
	}
	if len(ddoc.Meshes) != len(m.Boxes)+1 {
		t.Fatalf("debug glb has %d meshes, want %d boxes and the reach bounds", len(ddoc.Meshes), len(m.Boxes))
	}

	// Deterministic: a second run writes the same bytes.
	before := map[string][]byte{}
	for _, p := range r.Written {
		before[p], _ = os.ReadFile(p)
	}
	runFramedata(t, rig, "-hitboxes", hb, "-clip", "attack", "-o", out, "-engine", "unity,unreal,godot", "-debug", filepath.Join(dir, "fd", "sweep.glb"))
	for p, b := range before {
		if again, _ := os.ReadFile(p); !bytes.Equal(again, b) {
			t.Fatalf("%s changed between identical runs", p)
		}
	}

	// Without -hitboxes the volumes are made as kiln hitbox makes them.
	gen := runFramedata(t, rig, "-clip", "attack", "-o", filepath.Join(dir, "gen.json"))
	gm := gen.Report.Moves[0]
	for i, b := range gm.Boxes {
		for j := range 3 {
			if math.Abs(b.Center[j]-m.Boxes[i].Center[j]) > 1e-4 {
				t.Fatalf("generated volume box %+v, manifest box %+v", b, m.Boxes[i])
			}
		}
	}

	// -bone sweeps a sphere at the bone's origin.
	br := runFramedata(t, rig, "-clip", "attack", "-bone", arm.ParentBone, "-radius", "0.08", "-o", filepath.Join(dir, "bone.json"))
	for _, b := range br.Report.Moves[0].Boxes {
		clip.Pose(time.Duration(math.Round(float64(b.Frame) * float64(time.Second) / 60)))
		o := mdl.Nodes[bone].WorldMatrix().TransformPoint(math3d.Vec3{})
		if b.Shape != framedata.ShapeSphere || b.Radius != 0.08 || math.Abs(b.Center[0]-float64(o.X)) > 1e-4 || math.Abs(b.Center[1]-float64(o.Y)) > 1e-4 || math.Abs(b.Center[2]-float64(o.Z)) > 1e-4 {
			t.Fatalf("bone sphere %+v, bone at %v", b, o)
		}
	}

	// An unmatched hit_start is an error.
	broken := filepath.Join(dir, "broken.glb")
	if code, _, stderr := clitest1.RunCapture(t, "clip", "events", rig, "-clip", "attack", "-remove", "hit_end", "-o", broken); code != clicore.ExitOK {
		t.Fatalf("clip events: exit %d\n%s", code, stderr)
	}
	if code, stdout, _ := clitest1.RunCapture(t, "framedata", broken, "-clip", "attack", "-json", "-o", filepath.Join(dir, "broken.json")); code != clicore.ExitFailed || !strings.Contains(stdout, "no hit_end after it") {
		t.Fatalf("unmatched hit_start: exit %d\n%s", code, stdout)
	}
}

func TestFramedataSprite(t *testing.T) {
	dir, rig := framedataRig(t)
	// A 30 fps sheet of the attack in two directions, as kiln sprite -atlas-format kiln lists it.
	a := spritesheet.Atlas{Version: 1, Image: "attack.png", FPS: 30, Directions: 2, FramesPerDir: 30, Clips: []spritesheet.ClipInfo{{Name: "attack", Frames: 30}}}
	for _, dirName := range []string{"s", "n"} {
		for n := 1; n <= 30; n++ {
			a.Frames = append(a.Frames, spritesheet.Frame{Name: "attack_" + dirName, Clip: "attack", Direction: dirName, Frame: n, W: 8, H: 8})
		}
	}
	data, err := spritesheet.Encode(&a, spritesheet.FormatKiln)
	if err != nil {
		t.Fatal(err)
	}
	atlasPath := filepath.Join(dir, "attack.json")
	clitest1.WriteTestFile(t, atlasPath, string(data))

	r := runFramedata(t, rig, "-clip", "attack", "-sprite", atlasPath, "-o", filepath.Join(dir, "fd.json"))
	if len(r.Sprite) != 1 || r.Sprite[0] != "attack" {
		t.Fatalf("sprite clips %v", r.Sprite)
	}
	var got spritesheet.Atlas
	clitest1.ReadJSON(t, atlasPath, &got)
	fd := got.Clips[0].FrameData
	if fd == nil || fd.Startup != 9 || fd.Active != 6 || fd.Recovery != 15 || len(fd.Windows) != 1 || fd.Windows[0] != [2]int{10, 15} || len(fd.Invulnerable) != 1 || fd.Invulnerable[0] != [2]int{4, 6} {
		t.Fatalf("sprite frame data %+v", fd)
	}
	for _, f := range got.Frames {
		want := framedata.PhaseRecovery
		switch {
		case f.Frame <= 9:
			want = framedata.PhaseStartup
		case f.Frame <= 15:
			want = framedata.PhaseActive
		}
		if f.Phase != want || f.Invulnerable != (f.Frame >= 4 && f.Frame <= 6) {
			t.Fatalf("frame %s %d: phase %q invulnerable %v, want %q", f.Direction, f.Frame, f.Phase, f.Invulnerable, want)
		}
	}

	// TexturePacker atlases key frames by name and are refused.
	tp, err := spritesheet.Encode(&a, spritesheet.FormatTexturePacker)
	if err != nil {
		t.Fatal(err)
	}
	clitest1.WriteTestFile(t, atlasPath, string(tp))
	if code, stdout, _ := clitest1.RunCapture(t, "framedata", rig, "-clip", "attack", "-sprite", atlasPath, "-json", "-o", filepath.Join(dir, "fd.json")); code != clicore.ExitFailed || !strings.Contains(stdout, "-atlas-format kiln") {
		t.Fatalf("texturepacker atlas: exit %d\n%s", code, stdout)
	}
}

// frameRange lists the frames at fps whose time falls from start to before end.
func frameRange(start, end float64, fps int) []int {
	var out []int
	for k := 0; float64(k)/float64(fps) < end-1e-9; k++ {
		if float64(k)/float64(fps) >= start-1e-9 {
			out = append(out, k)
		}
	}
	return out
}

// checkTres checks the frame data Resource's structure: its header, balanced brackets and boxes hitbox frames.
func checkTres(t *testing.T, s string, boxes int) {
	t.Helper()
	if !strings.HasPrefix(s, "[gd_resource type=\"Resource\" format=3]\n\n[resource]\n") || !strings.Contains(s, "metadata/fps = 60\n") || !strings.Contains(s, "\"startup\": 18,") {
		t.Fatalf("tres:\n%s", s)
	}
	body := s[strings.Index(s, "metadata/moves = "):]
	depth, inString := 0, false
	for i, r := range body {
		switch {
		case r == '"' && (i == 0 || body[i-1] != '\\'):
			inString = !inString
		case inString:
		case r == '[' || r == '{' || r == '(':
			depth++
		case r == ']' || r == '}' || r == ')':
			depth--
			if depth < 0 {
				t.Fatalf("tres closes more than it opens at %d", i)
			}
		}
	}
	if depth != 0 || inString {
		t.Fatalf("tres leaves %d brackets open", depth)
	}
	if got := strings.Count(body, "Quaternion("); got != boxes {
		t.Fatalf("tres has %d hitbox frames, want %d", got, boxes)
	}
}

func TestFramedataNSGo(t *testing.T) {
	dir, rig := framedataRig(t)
	out := filepath.Join(dir, "fd", "attack.framedata.json")
	base := runFramedata(t, rig, "-clip", "attack", "-o", out, "-engine", "unity,unreal,godot")
	before := map[string][]byte{}
	for _, p := range base.Written {
		before[p], _ = os.ReadFile(p)
	}
	r := runFramedata(t, rig, "-clip", "attack", "-o", out, "-engine", "unity,unreal,godot,nsgo", "-damage", "30", "-hitstun", "14", "-blockstun", "9")
	// Adding nsgo leaves the report and the other engines' tables as they were.
	for p, b := range before {
		if again, _ := os.ReadFile(p); !bytes.Equal(again, b) {
			t.Fatalf("%s changed when nsgo was added", p)
		}
	}
	yamlPath := filepath.Join(dir, "fd", "attack.frames.yaml")
	if !slices.Contains(r.Written, yamlPath) {
		t.Fatalf("wrote %v, want %s", r.Written, yamlPath)
	}
	data, err := os.ReadFile(yamlPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := nsfd.Parse(data)
	if err != nil {
		t.Fatalf("NSGo's Parse refuses the document: %v", err)
	}
	m := r.Report.Moves[0]
	mv, ok := doc.Move("attack")
	if !ok || mv.Length != m.Frames || mv.Loop {
		t.Fatalf("moves %+v, want attack of %d frames", doc.Moves, m.Frames)
	}
	fd, ok := mv.FrameData()
	if !ok || fd.Startup != m.Startup+1 || fd.Active != m.Active || fd.Recovery != m.Recovery {
		t.Fatalf("NSGo frame data %+v, Kiln startup %d active %d recovery %d", fd, m.Startup, m.Active, m.Recovery)
	}
	inv := map[int]bool{}
	for _, w := range m.Invulnerable {
		for k := w.First; k <= w.Last; k++ {
			inv[k+1] = true
		}
	}
	for f := 1; f <= mv.Length; f++ {
		var hit, hurt int
		for _, b := range mv.Boxes {
			if b.Active(f) && b.Kind == nsfd.KindHit {
				hit++
			} else if b.Active(f) {
				hurt++
			}
		}
		if active := f > m.Startup && f <= m.Startup+m.Active; (hit > 0) != active || (hurt > 0) == inv[f] {
			t.Fatalf("frame %d: %d hitboxes and %d hurtboxes; active %v, invulnerable %v", f, hit, hurt, active, inv[f])
		}
	}
	for _, b := range mv.Boxes {
		if b.Kind == nsfd.KindHit && (b.Damage != 30 || b.Hitstun != 14 || b.Blockstun != 9 || b.Group != 0) {
			t.Fatalf("hitbox %+v", b)
		}
		// The hurtboxes span the body standing on the ground at 100 points per metre: no part is below it or two metres above it.
		if b.Y+b.Height > 10 || b.Y < -200 {
			t.Fatalf("box %+v is not on a standing body", b)
		}
	}

	// In NSGo's runtime the move strikes a fighter standing over the attacker on its first active frame.
	victim := &nsfd.Doc{Version: 1, Moves: []nsfd.Move{{Name: "stand", Length: 1, Loop: true, Boxes: []nsfd.Box{{Kind: nsfd.KindHurt, Start: 1, End: 1, X: -500, Y: -500, Width: 1000, Height: 1000}}}}}
	a := &nsfd.Fighter{Moves: doc}
	w := &nsfd.World{Fighters: []*nsfd.Fighter{a, {Moves: victim, Neutral: "stand"}}}
	if err := a.Force("attack"); err != nil {
		t.Fatal(err)
	}
	var hits []int
	for range mv.Length {
		for _, h := range w.Step() {
			if h.Attacker == a {
				hits = append(hits, h.Frame)
			}
		}
	}
	if len(hits) != 1 || hits[0] != fd.Startup {
		t.Fatalf("hits on frames %v, want one on %d", hits, fd.Startup)
	}

	// A kiln sprite atlas sets the scale and names the animation.
	a2 := spritesheet.Atlas{Version: 1, Image: "attack.png", FPS: 60, Directions: 1, FramesPerDir: 60, Fit: &spritesheet.FitInfo{Margin: 1, PixelsPerMetre: 50}, Clips: []spritesheet.ClipInfo{{Name: "attack", Frames: 60}}}
	for n := 1; n <= 60; n++ {
		a2.Frames = append(a2.Frames, spritesheet.Frame{Name: fmt.Sprintf("attack_front_%04d", n), Clip: "attack", Direction: "front", Frame: n, W: 8, H: 8})
	}
	atlasData, err := spritesheet.Encode(&a2, spritesheet.FormatKiln)
	if err != nil {
		t.Fatal(err)
	}
	atlasPath := clitest1.WriteTestFile(t, filepath.Join(dir, "attack.json"), string(atlasData))
	runFramedata(t, rig, "-clip", "attack", "-o", out, "-engine", "nsgo", "-sprite", atlasPath)
	half, err := os.ReadFile(yamlPath)
	if err != nil {
		t.Fatal(err)
	}
	hdoc, err := nsfd.Parse(half)
	if err != nil {
		t.Fatal(err)
	}
	hm := hdoc.Moves[0]
	if hm.Animation != "attack_front" || len(hm.Boxes) == 0 {
		t.Fatalf("sprite move %q with %d boxes, full scale %d", hm.Animation, len(hm.Boxes), len(mv.Boxes))
	}
	for i, b := range mv.Boxes[:1] {
		if hb := hm.Boxes[i]; math.Abs(float64(hb.X-b.X/2)) > 0.02 || math.Abs(float64(hb.Height-b.Height/2)) > 0.02 {
			t.Fatalf("box at 50 points per metre %+v, at 100 %+v", hb, b)
		}
	}

	// The NSGo flags need -engine nsgo.
	if code, stdout, _ := clitest1.RunCapture(t, "framedata", rig, "-clip", "attack", "-damage", "5", "-json", "-o", out); code != clicore.ExitUsage || !strings.Contains(stdout, "-engine nsgo") {
		t.Fatalf("-damage without nsgo: exit %d\n%s", code, stdout)
	}
}
