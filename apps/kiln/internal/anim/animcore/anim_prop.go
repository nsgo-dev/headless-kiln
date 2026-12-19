package animcore

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func AprpNodeDisplayName(doc *gltf.Document, idx int) string {
	if idx >= 0 && idx < len(doc.Nodes) && strings.TrimSpace(doc.Nodes[idx].Name) != "" {
		return doc.Nodes[idx].Name
	}
	return fmt.Sprintf("node_%d", idx)
}
