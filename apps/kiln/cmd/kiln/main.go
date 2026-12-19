// Command kiln renders NSGo Game scene files to images without a window or GPU, and reports what it built so an agent can check its work.
package main

import "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kilncli"

func main() {
	kilncli.Main()
}
