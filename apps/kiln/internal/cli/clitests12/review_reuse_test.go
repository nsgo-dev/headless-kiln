package clitests12

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// TestReviewReusesSteps runs kiln review after changes of every size: what it takes from the cache is byte for byte what a run without one makes, and a run does only the steps whose input is new.
func TestReviewReusesSteps(t *testing.T) {
	cache, old := t.TempDir(), clicore.BuildCacheDir
	clicore.BuildCacheDir = func() string { return cache }
	t.Cleanup(func() { clicore.BuildCacheDir = old })
	dir := t.TempDir()
	plinth, egg := filepath.Join(dir, "plinth.cad.yaml"), filepath.Join(dir, "egg.sculpt.yaml")
	clitest2.WriteFile(t, plinth, reviewPlinth)
	clitest2.WriteFile(t, egg, reviewEgg)
	glb, sheet := filepath.Join(dir, "thing.glb"), filepath.Join(dir, "look.png")
	// run returns the report, the sheet and the model of a run, and how many entries it added to the cache.
	run := func(args ...string) (made [3]string, added int) {
		t.Helper()
		before, _ := filepath.Glob(filepath.Join(cache, "*.json"))
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"review", plinth, egg, "-glb", glb, "-maps", "64", "-o", sheet, "-size", "40", "-device", "cpu", "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("review %q: exit %d\n%s", args, code, stderr)
		}
		after, _ := filepath.Glob(filepath.Join(cache, "*.json"))
		for i, path := range []string{sheet, glb} {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			made[i+1] = string(raw)
			os.Remove(path)
		}
		for _, use := range []string{"miss", "off"} {
			stdout = strings.Replace(stdout, `"buildCache": "`+use+`"`, `"buildCache": "hit"`, 1)
		}
		made[0] = stdout
		return made, len(after) - len(before)
	}
	same := func(what string, got [3]string, args ...string) {
		t.Helper()
		want, added := run(append(args, "-no-cache")...)
		if added != 0 {
			t.Errorf("%s: -no-cache added %d entries", what, added)
		}
		for i, name := range []string{"report", "sheet", "model"} {
			if got[i] != want[i] {
				t.Errorf("%s: the %s is not that of a run with -no-cache", what, name)
			}
		}
	}
	first, steps := run()
	again, added := run()
	if again != first || added != 0 {
		t.Errorf("a run with nothing changed made something else or %d new entries", added)
	}
	same("nothing changed", again)

	// The large picture and the four sides stay, so there is the report and a row of close-ups at most.
	at, added := run("-at", "plate")
	if added < 2 || added > 5 || added >= steps {
		t.Errorf("another -at made %d new entries of %d, want the report and its close-ups", added, steps)
	}
	same("another -at", at, "-at", "plate")

	clitest2.WriteFile(t, plinth, "# a note\n"+reviewPlinth)
	// The file is built again, plain and textured, into the same model.
	if noted, added := run(); noted != first || added > 2 {
		t.Errorf("a comment changed the report or made %d new entries", added)
	}
	clitest2.WriteFile(t, plinth, strings.Replace(reviewPlinth, "0.4, 0.2, 0.4", "0.5, 0.2, 0.4", 1))
	wide, _ := run()
	if wide[1] == first[1] || wide[2] == first[2] {
		t.Error("a wider plinth looks as it did")
	}
	same("a wider plinth", wide)
}

// TestReviewCountsMaterials gives the triangles of each material, the most first.
func TestReviewCountsMaterials(t *testing.T) {
	dir := t.TempDir()
	plinth, sheet := filepath.Join(dir, "plinth.cad.yaml"), filepath.Join(dir, "look.png")
	clitest2.WriteFile(t, plinth, strings.Replace(reviewPlinth, "primitive: box, size: [0.2, 0.05, 0.01]", "primitive: sphere, radius: 0.05", 1))
	_, doc := reviewJSON(t, plinth, "-o", sheet)
	if len(doc.Materials) != 2 || doc.Materials[0].Material != "body" || doc.Materials[1].Material != "oak_wood" || doc.Materials[1].Triangles != 12 || doc.Materials[0].Triangles+12 != doc.Triangles {
		t.Errorf("%d triangles by material: %+v", doc.Triangles, doc.Materials)
	}
	_, stdout, _ := clitest1.RunCapture(t, "review", plinth, "-o", sheet, "-size", "40", "-device", "cpu")
	if !strings.Contains(stdout, "\ntriangles by material: body ") || !strings.Contains(stdout, ", oak_wood 12\n") {
		t.Errorf("review printed\n%s", stdout)
	}
}
