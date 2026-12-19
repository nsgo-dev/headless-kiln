package clitest4

import (
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

func ParseGLBJSONChunk(t *testing.T, data []byte) clitest3.GlbDocInspect {
	t.Helper()
	if len(data) < 20 {
		t.Fatalf("GLB too short: %d bytes", len(data))
	}
	if string(data[0:4]) != "glTF" {
		t.Fatalf("bad GLB magic: %q", string(data[0:4]))
	}
	chunkLen := binary.LittleEndian.Uint32(data[12:16])
	if int(20+chunkLen) > len(data) {
		t.Fatalf("GLB JSON chunk length %d exceeds file size %d", chunkLen, len(data))
	}
	var doc clitest3.GlbDocInspect
	if err := json.Unmarshal(data[20:20+chunkLen], &doc); err != nil {
		t.Fatalf("unmarshal GLB JSON chunk: %v", err)
	}
	return doc
}
