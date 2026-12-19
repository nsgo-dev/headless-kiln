package clitests11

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
)

func TestUikitWritesAtlasesAndEngineFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game.yaml"), []byte("name: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "ui", "skin")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"uikit", "-style", "fantasy", "-palette", "#2f6f4f,#efe3c2", "-widgets", "button,panel,checkbox", "-states", "normal,hover,focused", "-scale", "1,2", "-out-dir", out, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln uikit exited %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc clirestored.UikitResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode %s: %v", stdout.String(), err)
	}
	if doc.Name != "fantasy" || doc.Colors.Accent != "#2f6f4f" || doc.Colors.Surface != "#efe3c2" || len(doc.Atlases) != 2 || len(doc.Notes) != 0 {
		t.Errorf("result %+v", doc)
	}
	var names []string
	for _, s := range doc.Sprites {
		names = append(names, s.Name)
	}
	if got := strings.Join(names, " "); got != "button_normal button_hover button_focused button_focusring panel_normal checkbox_off_normal checkbox_off_hover checkbox_off_focused checkbox_on_normal checkbox_on_hover checkbox_on_focused" {
		t.Errorf("sprites %s", got)
	}
	for _, f := range []string{"fantasy.png", "fantasy.json", "fantasy@2x.png", "fantasy@2x.json", "fantasy-preview.png", "fantasy.png.meta", "fantasy@2x.theme.tres", "fantasy.slate.json", "fantasy_slate.py", "unreal/button_normal.png", "nsgo/panel_normal.png", "nsgo/panel_normal.png.import.yaml", "fantasy.theme.yaml"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(f))); err != nil {
			t.Error(err)
		}
	}
	theme, err := os.ReadFile(filepath.Join(out, "fantasy.theme.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(theme), "image: ui/skin/nsgo/button_normal.png") {
		t.Errorf("theme images are not project-relative:\n%s", theme)
	}

	// A second run keeps the .meta's guid, which references go by.
	meta := filepath.Join(out, "fantasy.png.meta")
	old, _ := os.ReadFile(meta)
	edited := strings.Replace(string(old), "guid: ", "guid: ffffffffffffffffffffffffffffffff\nx: ", 1)
	if err := os.WriteFile(meta, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if code := cliassetgraph.Run([]string{"uikit", "-style", "fantasy", "-widgets", "button", "-out-dir", out, "-engine", "unity"}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("second run exited %d: %s", code, stderr.String())
	}
	again, _ := os.ReadFile(meta)
	if !strings.Contains(string(again), "guid: ffffffffffffffffffffffffffffffff\n") {
		t.Errorf("guid not kept:\n%.200s", again)
	}
}

func TestUikitUsage(t *testing.T) {
	for _, args := range [][]string{
		{"uikit", "-style", "steampunk"},
		{"uikit", "-widgets", "button,dial"},
		{"uikit", "-states", "active"},
		{"uikit", "-scale", "0"},
		{"uikit", "-palette", "#12"},
		{"uikit", "-engine", "cocos"},
		{"uikit", "-name", "a/b"},
		{"uikit", "extra"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v exited %d, want %d: %s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
