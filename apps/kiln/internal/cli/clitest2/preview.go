package clitest2

// The test binary doubles as a fake kiln-preview: started with fakePreviewRecord set, it records its arguments there instead of running the tests, and exits with fakePreviewExit after writing fakePreviewStderr to stderr.
const (
	FakePreviewRecord = "KILN_TEST_FAKE_PREVIEW_RECORD"
	FakePreviewExit   = "KILN_TEST_FAKE_PREVIEW_EXIT"
	FakePreviewStderr = "KILN_TEST_FAKE_PREVIEW_STDERR"
)

// runAsKiln, set in the environment, makes the test binary run as kiln itself, which is how kiln mcp's tests run each tool call as a process of its own.
const RunAsKiln = "KILN_TEST_RUN_AS_KILN"

// testBuildCacheEnv carries the tests' build cache directory to the kiln processes they start.
const InternalTestBuildCacheEnv = "KILN_TEST_BUILD_CACHE"

// fakeLaunch is what a fake kiln-preview recorded.
type FakeLaunch struct {
	Args []string `json:"args"`
	Dir  string   `json:"dir"`
}
