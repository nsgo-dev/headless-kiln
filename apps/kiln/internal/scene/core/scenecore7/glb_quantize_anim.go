package scenecore7

// replaceAnim is replace for a sampler output, whose buffer view takes no vertex target.
func (q *Quantizer) ReplaceAnim(ai int, data []byte, componentType int) {
	q.replace(ai, data, componentType, q.elementSize(ai, componentType))
	delete(q.Views[len(q.Views)-1], "target")
}
