package clitest4

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
)

func RunReference(t *testing.T, args ...string) (int, clitexpack.RefSheetResult, string) {
	t.Helper()
	code, stdout, stderr := clitest1.RunApp(t, nil, append(append([]string{"reference"}, args...), "-json")...)
	var doc clitexpack.RefSheetResult
	clitest1.DecodeOne(t, stdout, &doc)
	return code, doc, stderr
}
