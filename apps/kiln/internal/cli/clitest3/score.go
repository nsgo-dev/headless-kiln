package clitest3

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"testing"
)

// testGLB is a GLB of doc with an empty binary chunk.
func InternalTestGLB(t *testing.T, doc map[string]any) []byte {
	t.Helper()
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	var b bytes.Buffer
	b.WriteString("glTF")
	binary.Write(&b, binary.LittleEndian, uint32(2))
	binary.Write(&b, binary.LittleEndian, uint32(20+len(js)))
	binary.Write(&b, binary.LittleEndian, uint32(len(js)))
	b.WriteString("JSON")
	b.Write(js)
	return b.Bytes()
}
