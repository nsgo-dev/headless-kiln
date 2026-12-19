package scenecore1

import (
	"encoding/binary"
)

func PackGLB(jsonBytes, binBytes []byte) []byte {
	jPad := (4 - len(jsonBytes)%4) % 4
	bPad := (4 - len(binBytes)%4) % 4
	jLen := len(jsonBytes) + jPad
	bLen := len(binBytes) + bPad
	total := 12 + 8 + jLen
	if len(binBytes) > 0 {
		total += 8 + bLen
	}
	out := make([]byte, 0, total)
	var hdr [12]byte
	binary.LittleEndian.PutUint32(hdr[0:4], 0x46546C67) // "glTF"
	binary.LittleEndian.PutUint32(hdr[4:8], 2)
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(total))
	out = append(out, hdr[:]...)

	var ch [8]byte
	binary.LittleEndian.PutUint32(ch[0:4], uint32(jLen))
	binary.LittleEndian.PutUint32(ch[4:8], 0x4E4F534A) // "JSON"
	out = append(out, ch[:]...)
	out = append(out, jsonBytes...)
	for range jPad {
		out = append(out, 0x20)
	}
	if len(binBytes) > 0 {
		binary.LittleEndian.PutUint32(ch[0:4], uint32(bLen))
		binary.LittleEndian.PutUint32(ch[4:8], 0x004E4942) // "BIN\0"
		out = append(out, ch[:]...)
		out = append(out, binBytes...)
		for range bPad {
			out = append(out, 0x00)
		}
	}
	return out
}
