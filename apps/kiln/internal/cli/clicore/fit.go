package clicore

import (
	"strings"
)

func IsSculptPath(p string) bool {
	l := strings.ToLower(p)
	return strings.HasSuffix(l, ".sculpt.yaml") || strings.HasSuffix(l, ".sculpt.yml")
}
