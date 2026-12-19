package unitypackage

import (
	"regexp"
	"slices"
	"strings"
)

// editorAPI matches the UnityEditor namespace and the editor-only attributes and classes Kiln's scripts use.
var editorAPI = regexp.MustCompile(`\bUnityEditor\b|\[\s*MenuItem\b|\bAssetPostprocessor\b|\bInitializeOnLoad`)

// UnguardedEditorLines returns the 1-based numbers of the lines of the C# source src that use the UnityEditor API outside an #if UNITY_EDITOR region, ignoring // comments. Unity compiles a script outside an Editor folder into player builds as well, where UnityEditor does not exist, so any such line fails the player build when the script is not in an Editor folder.
func UnguardedEditorLines(src []byte) []int {
	// editor holds, per open #if, whether its current branch compiles only in the editor.
	var editor []bool
	var out []int
	for i, line := range strings.Split(string(src), "\n") {
		s := strings.TrimSpace(line)
		if d, ok := strings.CutPrefix(s, "#"); ok {
			fields := strings.Fields(d)
			if len(fields) == 0 {
				continue
			}
			cond := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(d), fields[0]))
			switch fields[0] {
			case "if":
				editor = append(editor, editorOnly(cond))
			case "elif":
				if n := len(editor); n > 0 {
					editor[n-1] = editorOnly(cond)
				}
			case "else":
				if n := len(editor); n > 0 {
					editor[n-1] = false
				}
			case "endif":
				if n := len(editor); n > 0 {
					editor = editor[:n-1]
				}
			}
			continue
		}
		code, _, _ := strings.Cut(s, "//")
		if editorAPI.MatchString(code) && !slices.Contains(editor, true) {
			out = append(out, i+1)
		}
	}
	return out
}

// editorOnly reports whether an #if condition holds only in the editor: UNITY_EDITOR alone or and-ed with other symbols.
func editorOnly(cond string) bool {
	cond, _, _ = strings.Cut(cond, "//")
	if strings.Contains(cond, "||") {
		return false
	}
	for term := range strings.SplitSeq(cond, "&&") {
		if strings.Trim(strings.TrimSpace(term), "() ") == "UNITY_EDITOR" {
			return true
		}
	}
	return false
}
