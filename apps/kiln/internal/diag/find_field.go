package diag

import (
	"bytes"
	"sync/atomic"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

type parsedFile struct {
	data []byte
	doc  *loaderr.Document
}

var lastFile atomic.Pointer[parsedFile]

// FindField is loaderr.FindField, the 1-based line and column of the value at field in data or of its nearest enclosing value, keeping the document parsed last: a check asks for the line of every primitive of a sculpt.
func FindField(data []byte, field string) (line, column int) {
	f := lastFile.Load()
	if f == nil || !bytes.Equal(f.data, data) {
		f = &parsedFile{bytes.Clone(data), loaderr.Parse(data)}
		lastFile.Store(f)
	}
	return f.doc.FindField(field)
}
