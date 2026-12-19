package climesh

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

type ReflectionRun struct {
	Mode, RoomsFrom string `json:"-" yaml:"-" xml:"-"`
	Cell            float64
	BoxProjection   bool `json:"-" yaml:"-" xml:"-"`
	Size            int
	Format, Dir     string `json:"-" yaml:"-" xml:"-"`
	WriteScene      bool   `json:"-" yaml:"-" xml:"-"`
}

// verifyBakedProbes loads the rewritten scene with NSGo Game and checks that every probe object it added came back baked.
func VerifyBakedProbes(inPath, assetRoot string, ids []string) error {
	sc, ds, err := LoadProjectScene(inPath, "", assetRoot)
	if err != nil {
		return fmt.Errorf("probes: reload %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return fmt.Errorf("probes: %s does not load after writing probes: %v", inPath, ds)
	}
	var loaded []string
	for _, rp := range sc.Built.ReflectionProbes {
		if rp != nil && rp.Prefiltered != nil {
			loaded = append(loaded, rp.Object)
		}
	}
	for _, g := range sc.Built.LightProbeGrids {
		if g != nil && g.Grid != nil {
			loaded = append(loaded, g.Object)
		}
	}
	for _, id := range ids {
		if !slices.Contains(loaded, id) {
			return fmt.Errorf("probes: %s loads without the baked data of %s", inPath, id)
		}
	}
	return nil
}
