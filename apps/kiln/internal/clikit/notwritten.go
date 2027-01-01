package clikit

import (
	"fmt"
	"os"
)

// notWrittenLine is the line a failed build starts with, before its findings: the output later commands would look for is missing, or is the one an earlier run wrote.
func notWrittenLine(command, out string) string {
	line := fmt.Sprintf("kiln %s: %s was not written", command, out)
	if st, err := os.Stat(out); err == nil && st.Mode().IsRegular() {
		line += "; the file of that name is from an earlier run"
	}
	return line
}
