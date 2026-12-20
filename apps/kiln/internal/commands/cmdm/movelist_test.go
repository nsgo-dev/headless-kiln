package cmdm

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/fighting"
)

const movelistSample = `version: 1
name: Sample
moves:
  - name: Fireball
    input: 236P
  - name: Dragon Punch
    input: 623P
    priority: 40
  - name: Sonic Boom
    input: "[4]6K"
  - name: Throw
    input: P+K
combos:
  - name: Cancel
    sequence: [Throw, 236P]
`

const movelistFramedata = `{"fps": 60, "moves": [
  {"clip": "fireball", "duration": 0.6, "frames": 36, "startup": 11, "active": 3, "recovery": 22, "activeWindows": [], "invulnerable": []},
  {"clip": "dragon_punch", "duration": 0.8, "frames": 48, "startup": 3, "active": 12, "recovery": 33, "activeWindows": [], "invulnerable": []},
  {"clip": "taunt", "duration": 1, "frames": 60, "startup": 0, "active": 0, "recovery": 0, "activeWindows": [], "invulnerable": []}
]}
`

func runMovelist(t *testing.T, want int, args ...string) (MovelistResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"movelist"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	if code != want {
		t.Fatalf("movelist %v exited %d, want %d: %s %s", args, code, want, errBuf.String(), out.String())
	}
	var doc MovelistResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	return doc, out.String()
}

func writeMovelistFile(t *testing.T, dir, name, data string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMovelistEndToEnd(t *testing.T) {
	dir := t.TempDir()
	in := writeMovelistFile(t, dir, "sample.movelist.yaml", movelistSample)
	fd := writeMovelistFile(t, dir, "rig.framedata.json", movelistFramedata)
	report := filepath.Join(dir, "out", "movelist.sarif")
	doc, raw := runMovelist(t, ExitOK, in, "-framedata", fd, "-size", "16", "-style", "3d", "-report", "sarif", "-report-out", report)
	if !doc.OK || doc.Command != "movelist" || doc.Output != filepath.Join(dir, "sample.moves.yaml") || doc.Sheet != filepath.Join(dir, "sample.movelist.png") {
		t.Fatalf("report %s", raw)
	}
	if len(doc.Moves) != 4 || len(doc.Combos) != 1 || len(doc.Buttons) != 2 || doc.Buttons[1] != (MovelistButton{Label: "K", Action: "k"}) {
		t.Fatalf("report %s", raw)
	}
	if m := doc.Moves[0]; m.Input != "236P" || m.Window != 12 || m.Buffer != 8 || m.Priority != 31 || m.Frames == nil || m.Frames.Startup != 11 {
		t.Errorf("fireball %+v", m)
	}
	if m := doc.Moves[2]; m.Charge == nil || m.Charge.Dirs != "147" || m.Frames != nil {
		t.Errorf("sonic boom %+v", m)
	}
	codes := map[string][]string{}
	for _, d := range doc.Diagnostics {
		codes[d.Code] = append(codes[d.Code], d.Object)
	}
	if strings.Join(codes[diag.CodeMovelistNoFramedata], ",") != "Sonic Boom,Throw" || strings.Join(codes[diag.CodeMovelistFramedataUnused], ",") != "taunt" {
		t.Errorf("diagnostics %v", doc.Diagnostics)
	}

	data, err := os.ReadFile(doc.Output)
	if err != nil {
		t.Fatal(err)
	}
	set, err := fighting.Parse(data)
	if err != nil {
		t.Fatalf("fighting.Parse: %v\n%s", err, data)
	}
	if len(set.Moves) != 4 || set.Combos[0].Sequence[1] != "Fireball" {
		t.Errorf("move set %+v", set)
	}
	f, err := os.Open(doc.Sheet)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil || img.Bounds().Dx() != doc.Width || img.Bounds().Dy() != doc.Height {
		t.Fatalf("sheet %v %v", img.Bounds(), err)
	}
	sarif, err := os.ReadFile(report)
	if err != nil || !bytes.Contains(sarif, []byte("movelist-no-framedata")) || !bytes.Contains(sarif, []byte("movelist-framedata-unused")) {
		t.Errorf("sarif %v\n%s", err, sarif)
	}

	// The same flags write the same bytes.
	sheet1, _ := os.ReadFile(doc.Sheet)
	runMovelist(t, ExitOK, in, "-framedata", fd, "-size", "16", "-style", "3d")
	sheet2, _ := os.ReadFile(doc.Sheet)
	if !bytes.Equal(sheet1, sheet2) {
		t.Error("two runs draw different sheets")
	}

	var text bytes.Buffer
	if code := Run([]string{"movelist", in, "-o", filepath.Join(dir, "t.moves.yaml"), "-sheet", filepath.Join(dir, "t.png")}, nil, &text, &text); code != ExitOK || !strings.Contains(text.String(), "4 move(s), 1 combo(s)") {
		t.Errorf("text output %d %s", code, text.String())
	}
}

func TestMovelistText(t *testing.T) {
	dir := t.TempDir()
	in := writeMovelistFile(t, dir, "list.txt", "Fireball = 236P\nDash = 66\nChain = 5P > 5K\n5P = 5P\n5K = 5K\n")
	doc, raw := runMovelist(t, ExitOK, in)
	if len(doc.Moves) != 4 || len(doc.Combos) != 1 || doc.Output != filepath.Join(dir, "list.moves.yaml") {
		t.Fatalf("report %s", raw)
	}
}

func TestMovelistFailures(t *testing.T) {
	dir := t.TempDir()
	good := writeMovelistFile(t, dir, "good.movelist.yaml", movelistSample)
	bad := writeMovelistFile(t, dir, "bad.movelist.yaml", "version: 1\nmoves:\n  - name: a\n    input: 2Z6P+\n")
	doc, raw := runMovelist(t, ExitFailed, bad)
	if doc.OK || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeParse || doc.Diagnostics[0].Line != 4 || doc.Diagnostics[0].File != bad || doc.Output != "" {
		t.Fatalf("report %s", raw)
	}
	if _, err := os.Stat(filepath.Join(dir, "bad.moves.yaml")); err == nil {
		t.Error("a failed list writes its move set")
	}
	usage := [][]string{
		{},
		{good, good},
		{filepath.Join(dir, "x.json")},
		{good, "-size", "4"},
		{good, "-style", "neon"},
		{good, "-o", "x.json"},
		{good, "-sheet", "x.gif"},
		{good, "-o", good},
		{good, "-framedata", "x.yaml"},
		{good, "-report", "html"},
		{good, "-report", "junit"},
	}
	for _, args := range usage {
		var out, errBuf bytes.Buffer
		if code := Run(append([]string{"movelist"}, append(args, "-json")...), nil, &out, &errBuf); code != ExitUsage {
			t.Errorf("movelist %v exited %d, want %d", args, code, ExitUsage)
		}
	}
	notReport := writeMovelistFile(t, dir, "list.json", "[]")
	var out, errBuf bytes.Buffer
	if code := Run([]string{"movelist", good, "-framedata", notReport}, nil, &out, &errBuf); code != ExitUsage {
		t.Errorf("-framedata of a list exited %d", code)
	}
}
