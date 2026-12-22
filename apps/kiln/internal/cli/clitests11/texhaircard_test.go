package clitests11

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
)

// TestTexHairCardCLIFeedsHairCard renders an atlas and builds hair cards that sample it, the workflow the two commands share.
func TestTexHairCardCLIFeedsHairCard(t *testing.T) {
	dir := t.TempDir()
	atlas := filepath.Join(dir, "atlas.png")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"gen", "tex", "haircard", "-width", "64", "-height", "64", "-tiles", "4", "-strands", "12", "-seed", "5", "-o", atlas, "-out-root-tip", filepath.Join(dir, "root.png"), "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("texhaircard exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc cliuv.ThcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.OK || len(doc.Tiles) != 4 || doc.StrandsDrawn != 48 || doc.OutRootTip == "" {
		t.Fatalf("report %+v", doc)
	}

	stdout.Reset()
	stderr.Reset()
	glb := filepath.Join(dir, "hair.glb")
	if code := cliassetgraph.Run([]string{"haircard", "-strands", "16", "-atlas", atlas, "-atlas-tiles", "4", "-o", glb, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("haircard exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var hc climatops.HaircardResult
	if err := json.Unmarshal(stdout.Bytes(), &hc); err != nil {
		t.Fatal(err)
	}
	if hc.CardStats == nil || hc.CardStats.AtlasTiles != 4 || hc.CardStats.Atlas != atlas {
		t.Fatalf("haircard stats %+v", hc.CardStats)
	}
}

func TestTexHairCardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	for name, args := range map[string][]string{
		"no output":      {"gen", "tex", "haircard"},
		"bad tiles":      {"gen", "tex", "haircard", "-tiles", "0", "-o", filepath.Join(dir, "a.png")},
		"bad color":      {"gen", "tex", "haircard", "-root-color", "nope", "-o", filepath.Join(dir, "a.png")},
		"atlas on fur":   {"haircard", "-mode", "fur-shells", "-atlas-tiles", "2", "-o", filepath.Join(dir, "a.glb"), "in.glb"},
		"too many tiles": {"haircard", "-atlas-tiles", "17", "-o", filepath.Join(dir, "b.glb")},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code == clicore.ExitOK {
			t.Errorf("%s: exit OK", name)
		}
	}
}
