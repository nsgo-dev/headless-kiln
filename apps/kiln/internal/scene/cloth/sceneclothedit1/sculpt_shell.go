package sceneclothedit1

// shellTag is the surface tag of vertex v of part pi of sc, 0 without shells.
func (sc *Scene) ShellTag(pi, v int) int32 {
	if sc.SculptShellTags == nil {
		return 0
	}
	return sc.SculptShellTags[pi][v]
}
