package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/nsgo-game/pkg/gameui/gamewidget"
)

func runUiscreens(t *testing.T, args ...string) clirestored.UiscreensResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"uiscreens", "-json"}, args...), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln uiscreens exited %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc clirestored.UiscreensResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode %s: %v", stdout.String(), err)
	}
	return doc
}

func TestUiscreensWritesScreensWithUikitTheme(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game.yaml"), []byte("name: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "ui", "screens")
	doc := runUiscreens(t, "-out-dir", out)
	if doc.Theme != "ui/screens/flat.theme.yaml" || doc.Design != [2]float32{640, 360} || len(doc.Screens) != 4 || len(doc.Specs) != 4 {
		t.Fatalf("result %+v", doc)
	}
	for _, is := range doc.Issues {
		if is.Severity == "error" {
			t.Errorf("check: %+v", is)
		}
	}
	first := map[string][]byte{}
	for _, s := range doc.Screens {
		data, err := os.ReadFile(s.File)
		if err != nil {
			t.Fatal(err)
		}
		sc, err := gamewidget.ParseScreen(data)
		if err != nil {
			t.Fatalf("%s: %v", s.File, err)
		}
		if sc.Theme != doc.Theme {
			t.Errorf("%s names theme %q", s.File, sc.Theme)
		}
		first[s.File] = data
		if st, err := os.Stat(s.Preview); err != nil || st.Size() == 0 {
			t.Errorf("preview %s: %v", s.Preview, err)
		}
	}
	for _, f := range []string{"flat.theme.yaml", "nsgo/panel_normal.png", "nsgo/panel_normal.png.import.yaml", "uiscreens.en.strings.yaml", "uiscreens.json"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(f))); err != nil {
			t.Error(err)
		}
	}
	// A second run writes the same bytes.
	runUiscreens(t, "-out-dir", out)
	for file, data := range first {
		again, _ := os.ReadFile(file)
		if !bytes.Equal(again, data) {
			t.Errorf("%s changed on a second run", file)
		}
	}

	// A theme kiln uikit wrote elsewhere in the project, in portrait, for two screens.
	var stdout, stderr bytes.Buffer
	kit := filepath.Join(dir, "kit")
	if code := cliassetgraph.Run([]string{"uikit", "-style", "bevel", "-engine", "nsgo", "-out-dir", kit}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln uikit exited %d: %s", code, stderr.String())
	}
	doc = runUiscreens(t, "-theme", filepath.Join(kit, "bevel.theme.yaml"), "-orientation", "portrait", "-design-width", "720", "-screens", "hud,pause", "-out-dir", filepath.Join(dir, "portrait"))
	if doc.Theme != "kit/bevel.theme.yaml" || doc.Design != [2]float32{720, 1280} || len(doc.Screens) != 2 || doc.Screens[0].Screen != "pause" || doc.Look.Panel != "kit/nsgo/panel_normal.png" {
		t.Errorf("portrait result %+v", doc)
	}
}

func TestUiscreensUsage(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"uiscreens", "-screens", "title,credits"},
		{"uiscreens", "-orientation", "square"},
		{"uiscreens", "-design-width", "100"},
		{"uiscreens", "-design-width", "640.5"},
		{"uiscreens", "-theme", filepath.Join(dir, "theme.yaml")},
		{"uiscreens", "-out-dir", " "},
		{"uiscreens", "extra"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v exited %d, want usage: %s", args, code, stderr.String())
		}
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"uiscreens", "-theme", filepath.Join(dir, "missing.theme.yaml")}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitFailed || !strings.Contains(stderr.String(), "-theme: ") {
		t.Errorf("a missing -theme file exited %d, want %d: %s", code, clicore.ExitFailed, stderr.String())
	}
}
