// Package gpu lets kiln.Session render on the hardware GPU. Import it for its side effect, as image decoders are imported:
//
//	import _ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"
//
// It links NSGo's headless hardware GPU backend (Metal on macOS, Direct3D 11 on Windows, OpenGL through EGL on Linux) without starting an app runtime. Without it, a program that is not an NSGo app has no hardware renderer: DeviceAuto sessions render on the CPU and record why in DeviceInfo.Fallback, and DeviceGPU sessions fail with kiln.ErrNoHardwareGPU. NSGo apps link a GPU backend already and do not need it. Leave it out of programs and test binaries that should render only on the CPU.
package gpu

import _ "github.com/nsgo-dev/nsgo/gpu/headless"
