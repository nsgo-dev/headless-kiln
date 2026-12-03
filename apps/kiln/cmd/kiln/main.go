// Command kiln renders NSGo Game scene files to images without a window or GPU.
package main

import (
	"fmt"
	"os"

	_ "github.com/nsgo-dev/game/pkg/scenemodel"
	_ "github.com/nsgo-dev/nsgo/gpu"
)

func main() {
	fmt.Fprintln(os.Stderr, "kiln: no commands yet")
	os.Exit(2)
}
