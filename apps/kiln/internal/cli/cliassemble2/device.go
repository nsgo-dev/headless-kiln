package cliassemble2

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
)

// warnDevice tells the user, on stderr, that a -device gpu render runs on the cpu; auto falls back silently and only records why.
func (a *App) WarnDevice(info rendercore.DeviceInfo) {
	if info.Requested == rendercore.DeviceGPU && info.Device == rendercore.DeviceCPU {
		fmt.Fprintf(a.Stderr, "kiln: -device gpu renders on the cpu: %s\n", info.Fallback)
	}
}
