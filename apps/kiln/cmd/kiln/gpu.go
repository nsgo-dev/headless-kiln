package main

// Links the hardware GPU backend that -device gpu and auto render on. The cli test binary must not link it; see requireNoGPUBackend.
import _ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"
