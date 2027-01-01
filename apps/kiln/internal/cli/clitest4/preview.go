package clitest4

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/landscape"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/previewipc"
	"github.com/zalando/go-keyring"
)

func Main(m *testing.M) {
	// Command tests look at a level's shapes, places and files, not at how finely its pictures are painted.
	landscape.Coarse = 4
	// Tests, and the kiln processes kiln mcp's tests start, never touch the real keychain.
	keyring.MockInit()
	// Tests, and the kiln processes they start, keep built models in a cache of their own, removed when the tests end.
	cacheDir, ownCache := os.Getenv(clitest2.InternalTestBuildCacheEnv), false
	if cacheDir == "" {
		dir, err := os.MkdirTemp("", "kiln-test-builds-*")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		cacheDir, ownCache = dir, true
		os.Setenv(clitest2.InternalTestBuildCacheEnv, dir)
	}
	clicore.BuildCacheDir = func() string { return cacheDir }
	if os.Getenv(clitest2.RunAsKiln) != "" {
		os.Exit(cliassetgraph.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	if rec := os.Getenv(clitest2.FakePreviewRecord); rec != "" {
		os.Exit(runFakePreview(rec))
	}
	clitest1.RequireNoGPUBackend()
	code := m.Run()
	if ownCache {
		os.RemoveAll(cacheDir)
	}
	os.Exit(code)
}

func runFakePreview(rec string) int {
	data, _ := json.Marshal(clitest2.FakeLaunch{Args: os.Args[1:], Dir: os.Getenv(previewipc.DirEnv)})
	if err := os.WriteFile(rec, data, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 3
	}
	if msg := os.Getenv(clitest2.FakePreviewStderr); msg != "" {
		fmt.Fprintln(os.Stderr, msg)
	}
	code := 0
	fmt.Sscan(os.Getenv(clitest2.FakePreviewExit), &code)
	return code
}
