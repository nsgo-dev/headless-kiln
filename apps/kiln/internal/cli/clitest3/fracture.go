package clitest3

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

type GlbDocInspect struct {
	Nodes     []clitest1.GlbNodeInspect     `json:"nodes"`
	Materials []clitest1.GlbMaterialInspect `json:"materials"`
}
