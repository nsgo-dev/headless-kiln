package clitest3

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func RunFit(t *testing.T, args ...string) (int, clibakemaps.FitResult, string, string) {
	t.Helper()
	code, stdout, stderr := clitest1.RunApp(t, nil, append(append([]string{"fit"}, args...), "-json")...)
	var doc clibakemaps.FitResult
	clitest1.DecodeOne(t, stdout, &doc)
	return code, doc, stdout, stderr
}
