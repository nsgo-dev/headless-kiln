package cliassemble2

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
)

// WarnDevice tells the user, on stderr, that a render runs on the cpu that -device gpu or, for the path tracer, a GPU here could have taken; where there is no GPU, auto only records why.
func (a *App) WarnDevice(info rendercore.DeviceInfo) {
	if info.Device == rendercore.DeviceCPU && (info.Requested == rendercore.DeviceGPU || info.LeftGPU) {
		fmt.Fprintf(a.Stderr, "kiln: -device %s renders on the cpu: %s\n", info.Requested, info.Fallback)
	}
}

// HostClock tells the user, on stderr, how long the CPU takes for a path-traced picture.
func (a *App) HostClock() *rendercore.HostClock {
	return &rendercore.HostClock{Say: func(line string) { fmt.Fprintln(a.Stderr, "kiln: "+line) }}
}
