package scenecore4

import (
	"fmt"
	"strconv"
	"strings"
)

// ValidateVertexColorAttribute checks that name can carry a baked color besides COLOR_0: a further glTF COLOR_n set or an application-specific attribute, which glTF requires to start with an underscore.
func ValidateVertexColorAttribute(name string) error {
	if rest, ok := strings.CutPrefix(name, "COLOR_"); ok {
		if n, err := strconv.Atoi(rest); err == nil && n >= 1 && strconv.Itoa(n) == rest {
			return nil
		}
		return fmt.Errorf("attribute %q: COLOR_0 is the default target, name another set as COLOR_1, COLOR_2 and so on", name)
	}
	if !strings.HasPrefix(name, "_") || len(name) < 2 {
		return fmt.Errorf("attribute %q must be COLOR_<n> or start with an underscore, as glTF requires of application-specific attributes", name)
	}
	return nil
}
