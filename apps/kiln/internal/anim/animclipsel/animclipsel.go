// Package animclipsel picks the clip a command that acts on one clip works on, the same way in every command: the clip -clip names, by name or 0-based index, or the file's only clip, and an error that lists the clips when there are several and -clip names none. The errors are usage errors, on which a command exits 2. It imports only the standard library and diag, so every package that reads clips can use it.
package animclipsel

import (
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// One returns the index among clips, the clips' names in file order, of the clip selector names: the clip of that name, else the clip at that 0-based index. An empty selector takes the only clip. It fails, listing the clips, when the selector names none of them, or when it is empty and there are several. With no clips it returns -1 and no error, for the caller to fall back on the rest pose or fail as it does.
func One(clips []string, selector string) (int, error) {
	selector = strings.TrimSpace(selector)
	if len(clips) == 0 {
		if selector != "" {
			return -1, diag.Usagef("clip %q not found: the model has no clips", selector)
		}
		return -1, nil
	}
	if selector == "" {
		if len(clips) == 1 {
			return 0, nil
		}
		return -1, diag.Usagef("the model has %d clips (%s); name the one to use with -clip", len(clips), List(clips))
	}
	if i := Find(clips, selector); i >= 0 {
		return i, nil
	}
	return -1, diag.Usagef("clip %q not found; the model's clips are %s", selector, List(clips))
}

// Find returns the index among clips of the clip selector names, by name or else 0-based index, or -1 when it names none.
func Find(clips []string, selector string) int {
	for i, name := range clips {
		if name == selector {
			return i
		}
	}
	if i, err := strconv.Atoi(selector); err == nil && i >= 0 && i < len(clips) {
		return i
	}
	return -1
}

// List names clips for a message, each by its name or, unnamed, by its index as #i.
func List(clips []string) string {
	names := make([]string, len(clips))
	for i, name := range clips {
		if name == "" {
			name = "#" + strconv.Itoa(i)
		}
		names[i] = name
	}
	return strings.Join(names, ", ")
}
