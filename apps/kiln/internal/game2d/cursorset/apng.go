package cursorset

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// pngSignature starts every PNG.
const pngSignature = "\x89PNG\r\n\x1a\n"

// APNG encodes frames of one size as an animated PNG that plays for ever, each frame showing for rate jiffies (1/60 s). It is the PNG of its first frame to a reader that knows no animation.
func APNG(frames []*image.NRGBA, rate int) ([]byte, error) {
	if len(frames) == 0 {
		return nil, fmt.Errorf("an animated PNG needs a frame")
	}
	var out bytes.Buffer
	chunk := func(name string, data []byte) {
		sum := crc32.NewIEEE()
		sum.Write([]byte(name))
		sum.Write(data)
		_ = binary.Write(&out, binary.BigEndian, uint32(len(data)))
		out.WriteString(name)
		out.Write(data)
		_ = binary.Write(&out, binary.BigEndian, sum.Sum32())
	}
	out.WriteString(pngSignature)
	var header []byte
	seq := uint32(0)
	for i, f := range frames {
		var still bytes.Buffer
		if err := mediaexr.EncodePNG(&still, f); err != nil {
			return nil, err
		}
		head, pixels, err := pngParts(still.Bytes())
		if err != nil {
			return nil, err
		}
		if i == 0 {
			header = head
			chunk("IHDR", header)
			chunk("acTL", binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, uint32(len(frames))), 0))
		} else if !bytes.Equal(head, header) {
			return nil, fmt.Errorf("frame %d of an animated PNG differs from the first in size or in having transparent pixels", i+1)
		}
		// A whole frame in place of the one before: no offset, and dispose and blend operations 0.
		ctl := binary.BigEndian.AppendUint32(nil, seq)
		ctl = binary.BigEndian.AppendUint32(ctl, uint32(f.Rect.Dx()))
		ctl = binary.BigEndian.AppendUint32(ctl, uint32(f.Rect.Dy()))
		ctl = append(ctl, make([]byte, 8)...)
		ctl = binary.BigEndian.AppendUint16(ctl, uint16(rate))
		ctl = binary.BigEndian.AppendUint16(ctl, 60)
		chunk("fcTL", append(ctl, 0, 0))
		seq++
		if i == 0 {
			chunk("IDAT", pixels)
			continue
		}
		chunk("fdAT", append(binary.BigEndian.AppendUint32(nil, seq), pixels...))
		seq++
	}
	chunk("IEND", nil)
	return out.Bytes(), nil
}

// pngParts returns the header and the compressed pixels of a PNG Go's encoder wrote, the pixels of all its IDAT chunks as one.
func pngParts(data []byte) (header, pixels []byte, err error) {
	for at := len(pngSignature); at+12 <= len(data); {
		n := int(binary.BigEndian.Uint32(data[at:]))
		if n > len(data)-at-12 {
			break
		}
		body := data[at+8 : at+8+n]
		switch string(data[at+4 : at+8]) {
		case "IHDR":
			header = body
		case "IDAT":
			pixels = append(pixels, body...)
		}
		at += 12 + n
	}
	if header == nil || pixels == nil {
		return nil, nil, fmt.Errorf("a PNG without a header or pixels")
	}
	return header, pixels, nil
}
