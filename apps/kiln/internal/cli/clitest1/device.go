package clitest1

import (
	"fmt"
	"os"

	"github.com/nsgo-dev/nsgo/gpu"
)

// The cli test binary links no NSGo GPU backend (only cmd/kiln does), so gpu.NewHardwareRenderer fails here as on a machine without a GPU, and every test below sees that machine on every CI runner. Pixel tests rely on it: the default -device auto renders on the cpu here, and requireNoGPUBackend stops the package if a GPU backend gets linked.

// requireNoGPUBackend exits when the test binary can open a hardware renderer, which would move every test that leaves -device at auto onto the GPU.
func RequireNoGPUBackend() {
	if r, err := gpu.NewHardwareRenderer(1, 1, gpu.FormatUndefined); err == nil {
		r.Close()
		fmt.Fprintln(os.Stderr, "the cli test binary links an NSGo GPU backend: tests that leave -device at auto would render on the GPU; pin them to -device cpu or drop the backend")
		os.Exit(1)
	}
}
