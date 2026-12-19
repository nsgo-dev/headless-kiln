package clitest2

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"testing"
)

// glbParts splits a binary glTF into its JSON document and binary chunk.
func GlbParts(t *testing.T, path string) (map[string]json.RawMessage, []byte) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	jLen := int(binary.LittleEndian.Uint32(b[12:16]))
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(b[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	rest := b[20+jLen:]
	bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
	return doc, rest[8 : 8+bLen]
}

// packTestGLB writes a binary glTF of a JSON document and a binary chunk.
func PackTestGLB(js, bin []byte) []byte {
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	var b bytes.Buffer
	for _, v := range []uint32{0x46546C67, 2, uint32(12 + 8 + len(js) + 8 + len(bin)), uint32(len(js)), 0x4E4F534A} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.Write(js)
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(bin)))
	_ = binary.Write(&b, binary.LittleEndian, uint32(0x004E4942))
	b.Write(bin)
	return b.Bytes()
}
