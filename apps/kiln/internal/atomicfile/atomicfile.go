// Package atomicfile makes the temporary files that kiln's writers fill beside an output and rename into place.
package atomicfile

import (
	"errors"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// CreateTemp is os.CreateTemp for a file that a rename turns into an output: the last "*" of pattern becomes a random string and the file is new, but it has the mode os.WriteFile(name, data, 0o644) gives, 0644 less the umask, where os.CreateTemp makes it 0600 and the rename would keep the output from every other user. An empty dir is the current directory, since a rename cannot leave the volume. Files that must stay private use os.CreateTemp.
func CreateTemp(dir, pattern string) (*os.File, error) {
	prefix, suffix := pattern, ""
	if i := strings.LastIndexByte(pattern, '*'); i >= 0 {
		prefix, suffix = pattern[:i], pattern[i+1:]
	}
	for try := 0; ; try++ {
		f, err := os.OpenFile(filepath.Join(dir, prefix+strconv.FormatUint(uint64(rand.Uint32()), 10)+suffix), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) && try < 10000 {
			continue
		}
		return f, err
	}
}
