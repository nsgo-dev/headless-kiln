package authorglb

import (
	"strings"
	"testing"
)

// TestVersion links in no release, as go test does, and then one, as the Release workflow does: the version names it, and so does the build that caches and pipeline manifests record.
func TestVersion(t *testing.T) {
	if v := Version(); v == "" || !strings.HasPrefix(BuildVersion(), v+"|") {
		t.Errorf("version %q of build %q", v, BuildVersion())
	}
	t.Cleanup(func() { releaseVersion = "" })
	releaseVersion = "v9.8.7"
	if v := Version(); v != "v9.8.7" || !strings.HasPrefix(BuildVersion(), "v9.8.7|") || strings.Contains(BuildVersion(), "(devel)") {
		t.Errorf("version %q of build %q, want the release's", v, BuildVersion())
	}
}
