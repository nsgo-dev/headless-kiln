package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/jsonschema/sourcedocs"
	"github.com/nsgo-dev/game/pkg/resource"
)

// gameDocRoots are the Go types whose schemas take descriptions from gamedocs.json, by the package directory under the NSGo Game module.
var gameDocRoots = map[string][]reflect.Type{
	"resource": {reflect.TypeFor[resource.Material](), reflect.TypeFor[resource.Animation]()},
	"cutscene": {reflect.TypeFor[cutscene.Cutscene]()},
}

// TestGameDocs holds gamedocs.json to the doc comments of the NSGo Game version go.mod names, keeping only the types the schemas reach; -update rewrites it.
func TestGameDocs(t *testing.T) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/nsgo-dev/game").Output()
	if err != nil {
		t.Fatalf("go list the NSGo Game module: %v", err)
	}
	mod := strings.TrimSpace(string(out))
	all := map[string]map[string]string{}
	for pkg, roots := range gameDocRoots {
		docs, err := sourcedocs.PackageDocs(filepath.Join(mod, "pkg", pkg))
		if err != nil {
			t.Fatal(err)
		}
		reach := map[string]bool{}
		for _, r := range roots {
			reachableStructs(r, r.PkgPath(), reach)
		}
		kept := map[string]string{}
		for k, v := range docs {
			if typ, _, _ := strings.Cut(k, "."); reach[typ] {
				kept[k] = v
			}
		}
		all[pkg] = kept
	}
	want, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if *update {
		if err := os.WriteFile("gamedocs.json", want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if !bytes.Equal(want, gameDocsJSON) {
		t.Error("gamedocs.json is stale for this NSGo Game version; run go test ./internal/cli -run TestGameDocs -update")
	}
}

// reachableStructs adds the names of the named types of package pkg that t is or reaches through struct fields.
func reachableStructs(t reflect.Type, pkg string, seen map[string]bool) {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	if t.PkgPath() != pkg || seen[t.Name()] {
		return
	}
	seen[t.Name()] = true
	if t.Kind() != reflect.Struct {
		return
	}
	for i := range t.NumField() {
		reachableStructs(t.Field(i).Type, pkg, seen)
	}
}
