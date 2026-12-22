package scenemesh

import "math"

const (
	// MinTunedCacheSize and MaxTunedCacheSize bound the post-transform cache OptimizeVertexCacheTuned orders triangles for.
	MinTunedCacheSize = 8
	MaxTunedCacheSize = 64
)

// tunedCacheScores is Forsyth's cache-position score table for a cache of cacheSize entries.
func tunedCacheScores(cacheSize int) []float32 {
	scores := make([]float32, cacheSize)
	for pos := range cacheSize {
		if pos < 3 {
			scores[pos] = forsythLastTriScore
		} else {
			s := 1.0 - float64(pos-3)/float64(cacheSize-3)
			scores[pos] = float32(math.Pow(s, forsythCacheDecayPower))
		}
	}
	return scores
}

// tunedVertexScore is Forsyth's score of a vertex at cachePos (-1 outside the cache) with activeTris triangles left to emit.
func tunedVertexScore(cachePos int, activeTris int32, cacheScores []float32) float32 {
	if activeTris <= 0 {
		return -1.0
	}
	var score float32
	if cachePos >= 0 && cachePos < len(cacheScores) {
		score = cacheScores[cachePos]
	}
	if int(activeTris) < forsythValenceTableSize {
		score += forsythValenceScores[activeTris]
	} else {
		score += float32(forsythValenceBoostScale * math.Pow(float64(activeTris), -forsythValenceBoostPower))
	}
	return score
}

// OptimizeVertexCacheTuned reorders triangle indices with Tom Forsyth's linear-speed vertex-cache optimization for an LRU cache of cacheSize entries (MinTunedCacheSize to MaxTunedCacheSize), where OptimizeVertexCache assumes Forsyth's standard 32. Ties go to the lowest triangle index.
func OptimizeVertexCacheTuned(indices []uint32, vertexCount, cacheSize int) []uint32 {
	cacheSize = min(max(cacheSize, MinTunedCacheSize), MaxTunedCacheSize)
	triCount := len(indices) / 3
	if triCount <= 1 || vertexCount == 0 {
		out := make([]uint32, len(indices))
		copy(out, indices)
		return out
	}

	cacheScores := tunedCacheScores(cacheSize)

	// Pass 1: Count active incident triangles per vertex (deduplicating repeated vertices within a triangle).
	vActiveTris := make([]int32, vertexCount)
	for t := range triCount {
		base := t * 3
		a, b, c := indices[base], indices[base+1], indices[base+2]
		if int(a) < vertexCount {
			vActiveTris[a]++
		}
		if int(b) < vertexCount && b != a {
			vActiveTris[b]++
		}
		if int(c) < vertexCount && c != a && c != b {
			vActiveTris[c]++
		}
	}

	// Build CSR adjacency table from vertex -> incident triangles.
	vAdjStart := make([]int32, vertexCount+1)
	for v := range vertexCount {
		vAdjStart[v+1] = vAdjStart[v] + vActiveTris[v]
	}
	vAdjTris := make([]int32, vAdjStart[vertexCount])
	vAdjFill := make([]int32, vertexCount)
	copy(vAdjFill, vAdjStart[:vertexCount])

	for t := range triCount {
		base := t * 3
		a, b, c := indices[base], indices[base+1], indices[base+2]
		if int(a) < vertexCount {
			vAdjTris[vAdjFill[a]] = int32(t)
			vAdjFill[a]++
		}
		if int(b) < vertexCount && b != a {
			vAdjTris[vAdjFill[b]] = int32(t)
			vAdjFill[b]++
		}
		if int(c) < vertexCount && c != a && c != b {
			vAdjTris[vAdjFill[c]] = int32(t)
			vAdjFill[c]++
		}
	}

	// Initialize vertex scores and cache positions.
	vCachePos := make([]int8, vertexCount)
	vScore := make([]float32, vertexCount)
	for v := range vertexCount {
		vCachePos[v] = -1
		vScore[v] = tunedVertexScore(-1, vActiveTris[v], cacheScores)
	}

	// Compute initial triangle scores and pick initial best triangle.
	triScore := make([]float32, triCount)
	bestTri := -1
	bestScore := float32(-math.MaxFloat32)
	for t := range triCount {
		base := t * 3
		a, b, c := indices[base], indices[base+1], indices[base+2]
		var s float32
		if int(a) < vertexCount {
			s += vScore[a]
		}
		if int(b) < vertexCount {
			s += vScore[b]
		}
		if int(c) < vertexCount {
			s += vScore[c]
		}
		triScore[t] = s
		if s > bestScore {
			bestScore = s
			bestTri = t
		}
	}

	triAdded := make([]bool, triCount)
	out := make([]uint32, 0, len(indices))

	var cache [MaxTunedCacheSize + 3]uint32
	cacheLen := 0
	scanCursor := 0

	removeTriFromVertex := func(v uint32, t int32) {
		if int(v) >= vertexCount {
			return
		}
		start := vAdjStart[v]
		active := vActiveTris[v]
		for k := range active {
			if vAdjTris[start+k] == t {
				last := active - 1
				vAdjTris[start+k] = vAdjTris[start+last]
				vActiveTris[v] = last
				return
			}
		}
	}

	for range triCount {
		if bestTri < 0 {
			// Fallback: scan deterministically for the highest-scoring remaining triangle
			// starting from the first unemitted triangle.
			for scanCursor < triCount && triAdded[scanCursor] {
				scanCursor++
			}
			if scanCursor >= triCount {
				break
			}
			bestTri = scanCursor
			bestScore = triScore[scanCursor]
			for t := scanCursor + 1; t < triCount; t++ {
				if triAdded[t] {
					continue
				}
				if triScore[t] > bestScore {
					bestScore = triScore[t]
					bestTri = t
				}
			}
		}

		triAdded[bestTri] = true
		base := bestTri * 3
		i0, i1, i2 := indices[base], indices[base+1], indices[base+2]
		out = append(out, i0, i1, i2)

		// Collect distinct valid vertices of bestTri.
		var triVerts [3]uint32
		triVertCount := 0
		if int(i0) < vertexCount {
			triVerts[triVertCount] = i0
			triVertCount++
		}
		if int(i1) < vertexCount && i1 != i0 {
			triVerts[triVertCount] = i1
			triVertCount++
		}
		if int(i2) < vertexCount && i2 != i0 && i2 != i1 {
			triVerts[triVertCount] = i2
			triVertCount++
		}

		// Update adjacency and build new LRU cache with triVerts at front.
		var newCache [MaxTunedCacheSize + 3]uint32
		newLen := 0
		for k := range triVertCount {
			v := triVerts[k]
			removeTriFromVertex(v, int32(bestTri))
			newCache[newLen] = v
			newLen++
		}
		for k := range cacheLen {
			v := cache[k]
			dup := false
			for j := range triVertCount {
				if triVerts[j] == v {
					dup = true
					break
				}
			}
			if !dup {
				newCache[newLen] = v
				newLen++
			}
		}

		// Update cache positions and vertex scores for all entries in newCache[:newLen].
		for pos := range newLen {
			v := newCache[pos]
			if pos < cacheSize {
				vCachePos[v] = int8(pos)
				vScore[v] = tunedVertexScore(pos, vActiveTris[v], cacheScores)
			} else {
				vCachePos[v] = -1
				vScore[v] = tunedVertexScore(-1, vActiveTris[v], cacheScores)
			}
		}

		// Update scores of all active triangles adjacent to any vertex in newCache[:newLen]
		// and select the next best triangle deterministically (lowest triangle index breaks ties).
		nextBestTri := -1
		nextBestScore := float32(-math.MaxFloat32)
		for pos := range newLen {
			v := newCache[pos]
			start := vAdjStart[v]
			active := vActiveTris[v]
			for k := range active {
				t := int(vAdjTris[start+k])
				tb := t * 3
				a, b, c := indices[tb], indices[tb+1], indices[tb+2]
				var s float32
				if int(a) < vertexCount {
					s += vScore[a]
				}
				if int(b) < vertexCount {
					s += vScore[b]
				}
				if int(c) < vertexCount {
					s += vScore[c]
				}
				triScore[t] = s
				if s > nextBestScore || (s == nextBestScore && (nextBestTri < 0 || t < nextBestTri)) {
					nextBestScore = s
					nextBestTri = t
				}
			}
		}

		if newLen > cacheSize {
			newLen = cacheSize
		}
		copy(cache[:newLen], newCache[:newLen])
		cacheLen = newLen
		bestTri = nextBestTri
	}

	// Preserve any trailing non-triangle indices if present.
	if rem := len(indices) - triCount*3; rem > 0 {
		out = append(out, indices[triCount*3:]...)
	}
	return out
}
