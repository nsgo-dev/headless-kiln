package modelview_test

import (
	"os/exec"
	"strings"
	"testing"
)

// TestHeadlessPackagesDoNotImportModelview enforces the architecture boundary
// that cmd/kiln, internal/cli, pkg/kiln, and pkg/previewipc remain headless
// and never depend on pkg/modelview.
func TestHeadlessPackagesDoNotImportModelview(t *testing.T) {
	const forbidden = "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/modelview"
	targets := []string{
		"github.com/nsgo-dev/headless-kiln/apps/kiln/cmd/kiln",
		"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/...",
		"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln",
		"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/previewipc",
	}
	cmd := exec.Command("go", append([]string{"list", "-f", "{{.ImportPath}} {{join .Deps \" \"}}"}, targets...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list deps failed: %v\n%s", err, out)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		pkg, deps, _ := strings.Cut(line, " ")
		for _, dep := range strings.Fields(deps) {
			if dep == forbidden {
				t.Errorf("%s transitively imports %s; headless CLI and pkg/kiln must not depend on pkg/modelview", pkg, forbidden)
			}
		}
	}
}
