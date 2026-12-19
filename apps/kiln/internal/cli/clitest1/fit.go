package clitest1

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
)

func FitParamByPath(t *testing.T, doc clibakemaps.FitResult, path string) clibakemaps.FitParam {
	t.Helper()
	for _, p := range doc.Params {
		if p.Path == path {
			return p
		}
	}
	t.Fatalf("no param %s in %+v", path, doc.Params)
	return clibakemaps.FitParam{}
}
