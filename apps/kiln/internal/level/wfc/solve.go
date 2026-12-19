package wfc

import (
	"container/heap"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
)

// Limits of Solve.
const (
	// MaxCells bounds the grid.
	MaxCells = 1 << 16
	// DefaultBudget is how many choices the search may take back before it gives up.
	DefaultBudget = 1000
	// maxReportedOptions bounds the options a contradiction lists per neighbour.
	maxReportedOptions = 24
	// maxReportedCells bounds the cells a contradiction report lists.
	maxReportedCells = 32
)

// Borders: what lies beyond the grid.
const (
	// BorderAny leaves the faces on the grid's edge free.
	BorderAny = "any"
	// BorderEmpty puts an empty cell past the grid's X and Z edges, so only what may neighbour nothing faces out; below and above the grid stay free, so pieces may stand on the ground and rise past the top.
	BorderEmpty = "empty"
)

// Pin fixes a cell to a piece before the search.
type Pin struct {
	Cell  [3]int
	Piece string
	// Rot is the turn in degrees, or -1 for any turn the rules allow.
	Rot int
}

// String writes the pin as -fixed takes it.
func (p Pin) String() string {
	s := fmt.Sprintf("%d,%d,%d=%s", p.Cell[0], p.Cell[1], p.Cell[2], p.Piece)
	if p.Rot >= 0 && p.Piece != EmptyPiece {
		s += fmt.Sprintf("@%d", p.Rot)
	}
	return s
}

// Options configure Solve.
type Options struct {
	// Size is the grid in cells along X, Y (storeys) and Z.
	Size [3]int
	Seed int64
	Pins []Pin
	// Border is BorderAny (the default) or BorderEmpty.
	Border string
	// Budget is how many choices the search may take back; 0 is DefaultBudget.
	Budget int
	// Neighbour, when set, replaces the grid's faces with another topology, such as a hexagonal grid's: the cell across direction d (0 to 5) of cell c, by index into Result.Cells, or -1 when there is none. Directions d and d^1 must be opposite, as faces are; the rules' face d is then direction d, and BorderEmpty borders every direction with no neighbour.
	Neighbour func(c, d int) int
}

// Failure reasons.
const (
	// ReasonImpossible: the pins, border and rules leave no layout, found before any choice or by exhausting every one.
	ReasonImpossible = "impossible"
	// ReasonBudget: the search took back Budget choices without finding a layout.
	ReasonBudget = "budget"
)

// Contradiction is a cell left with nothing it may hold, and what its neighbours could still hold then.
type Contradiction struct {
	Cell [3]int `json:"cell"`
	// Pinned is the cell's pin, when it has one.
	Pinned     string      `json:"pinned,omitempty"`
	Neighbours []Neighbour `json:"neighbours"`
}

// Neighbour is one face of a contradicting cell.
type Neighbour struct {
	Dir string `json:"dir"`
	// Cell is the neighbouring cell; absent past the grid's edge.
	Cell *[3]int `json:"cell,omitempty"`
	// Border is set past the grid's edge under BorderEmpty, which puts an empty cell there.
	Border bool `json:"border,omitempty"`
	// Options are what the neighbour could still hold, and More counts those past the first few.
	Options []string `json:"options,omitempty"`
	More    int      `json:"more,omitempty"`
	Pinned  string   `json:"pinned,omitempty"`
}

// Result is a solved grid, or why there is none.
type Result struct {
	Size   [3]int
	Solved bool
	// Cells holds each cell's variant, x fastest, then y, then z; nil unless Solved.
	Cells []int
	// Reason is ReasonImpossible or ReasonBudget when not Solved.
	Reason     string
	Decisions  int
	Backtracks int
	// Contradictions are the cells the last contradiction emptied: every one the pins and border empty before the search, or the one that ended it.
	Contradictions []Contradiction
}

// Index is the position of cell c in Cells.
func (r *Result) Index(c [3]int) int { return c[0] + r.Size[0]*(c[1]+r.Size[1]*c[2]) }

// Solve fills the grid by wave function collapse: it repeatedly takes the cell with the least weighted entropy, draws one of its variants by weight, and propagates what that rules out to the neighbours, taking back the latest choice when a cell is left with nothing. The same rules, options and seed always give the same grid. Errors are for options the rules cannot take; a layout that does not exist is a Result that is not Solved.
func Solve(r *Rules, o Options) (*Result, error) {
	s, err := newSolver(r, o)
	if err != nil {
		return nil, err
	}
	res := &Result{Size: o.Size}
	if !s.initial() {
		res.Reason = ReasonImpossible
		res.Contradictions = s.contradictions
		return res, nil
	}
	budget := o.Budget
	if budget == 0 {
		budget = DefaultBudget
	}
	for {
		c := s.pickCell()
		if c < 0 {
			break
		}
		v := s.pickVariant(c)
		s.stack = append(s.stack, frame{trail: len(s.trailCells), cell: c, variant: v})
		res.Decisions++
		dom := s.scratch()
		dom.set(v)
		s.assign(c, dom)
		s.enqueue(c)
		if s.propagate(true) {
			continue
		}
		for {
			if len(s.stack) == 0 {
				res.Reason = ReasonImpossible
				res.Contradictions = s.contradictions
				return res, nil
			}
			f := s.stack[len(s.stack)-1]
			s.stack = s.stack[:len(s.stack)-1]
			s.undo(f.trail)
			res.Backtracks++
			if res.Backtracks > budget {
				res.Backtracks = budget
				res.Reason = ReasonBudget
				res.Contradictions = s.contradictions
				return res, nil
			}
			dom := s.scratch()
			copy(dom, s.domain(f.cell))
			dom.clear(f.variant)
			s.assign(f.cell, dom)
			if s.count[f.cell] == 0 {
				s.contradiction(f.cell)
				continue
			}
			s.enqueue(f.cell)
			if s.propagate(true) {
				break
			}
		}
	}
	res.Solved = true
	res.Cells = make([]int, s.n)
	for c := range s.n {
		res.Cells[c] = s.first(c)
	}
	return res, nil
}

type frame struct {
	trail   int
	cell    int
	variant int
}

type solver struct {
	r       *Rules
	size    [3]int
	n       int
	words   int
	doms    []uint64
	count   []int
	noise   []float64
	pinned  []string
	rng     *rand.Rand
	queue   []int
	head    int
	inQueue []bool
	// trailCells and trailDoms record each domain before a change, so undo can restore it.
	trailCells     []int
	trailDoms      []uint64
	stack          []frame
	heap           entropyHeap
	tmp            bitset
	allowed        bitset
	wlogw          []float64
	contradictions []Contradiction
	border         bool
	topology       func(c, d int) int
}

func newSolver(r *Rules, o Options) (*solver, error) {
	n := 1
	for i, v := range o.Size {
		if v < 1 {
			return nil, fmt.Errorf("wfc: size %s must be at least 1 cell, got %d", "xyz"[i:i+1], v)
		}
		n *= v
		if n > MaxCells {
			return nil, fmt.Errorf("wfc: a %dx%dx%d grid is more than %d cells", o.Size[0], o.Size[1], o.Size[2], MaxCells)
		}
	}
	switch o.Border {
	case "", BorderAny, BorderEmpty:
	default:
		return nil, fmt.Errorf("wfc: border %q: want %s or %s", o.Border, BorderAny, BorderEmpty)
	}
	if o.Budget < 0 {
		return nil, fmt.Errorf("wfc: budget must be 0 or more, got %d", o.Budget)
	}
	s := &solver{
		r: r, size: o.Size, n: n, words: r.words,
		doms:     make([]uint64, n*r.words),
		count:    make([]int, n),
		noise:    make([]float64, n),
		pinned:   make([]string, n),
		inQueue:  make([]bool, n),
		rng:      rand.New(rand.NewPCG(uint64(o.Seed), 0x9e3779b97f4a7c15)),
		tmp:      newBitset(r.words),
		allowed:  newBitset(r.words),
		wlogw:    make([]float64, len(r.Variants)),
		border:   o.Border == BorderEmpty,
		topology: o.Neighbour,
	}
	if s.border && r.empty < 0 {
		return nil, fmt.Errorf("wfc: -border empty needs an empty cell among the variants")
	}
	for i, v := range r.Variants {
		if v.Weight > 0 {
			s.wlogw[i] = v.Weight * math.Log(v.Weight)
		}
	}
	for c := range n {
		s.noise[c] = s.rng.Float64() * 1e-6
	}
	// Every cell starts with the variants that weigh something; a pin narrows its cell to the pinned piece, weightless or not.
	open := newBitset(r.words)
	for i, v := range r.Variants {
		if v.Weight > 0 {
			open.set(i)
		}
	}
	for c := range n {
		copy(s.domain(c), open)
	}
	for _, p := range o.Pins {
		c, err := s.pinCell(p)
		if err != nil {
			return nil, err
		}
		dom := newBitset(r.words)
		for i, v := range r.Variants {
			if v.Piece == p.Piece && (p.Rot < 0 || v.index < 0 || v.Rot == p.Rot) {
				dom.set(i)
			}
		}
		if dom.count() == 0 {
			if p.Rot >= 0 && slices.ContainsFunc(r.Variants, func(v Variant) bool { return v.Piece == p.Piece }) {
				return nil, fmt.Errorf("wfc: pin %s: %s may not turn to %d here", p, p.Piece, p.Rot)
			}
			return nil, fmt.Errorf("wfc: pin %s: no such piece among the variants", p)
		}
		if s.pinned[c] != "" && s.pinned[c] != p.String() {
			return nil, fmt.Errorf("wfc: pins %s and %s fix the same cell", s.pinned[c], p)
		}
		s.pinned[c] = p.String()
		copy(s.domain(c), dom)
	}
	for c := range n {
		s.count[c] = s.domain(c).count()
	}
	return s, nil
}

func (s *solver) pinCell(p Pin) (int, error) {
	for i, v := range p.Cell {
		if v < 0 || v >= s.size[i] {
			return 0, fmt.Errorf("wfc: pin %s lies outside the %dx%dx%d grid", p, s.size[0], s.size[1], s.size[2])
		}
	}
	return p.Cell[0] + s.size[0]*(p.Cell[1]+s.size[1]*p.Cell[2]), nil
}

func (s *solver) domain(c int) bitset { return bitset(s.doms[c*s.words : (c+1)*s.words]) }

func (s *solver) scratch() bitset {
	clear(s.tmp)
	return s.tmp
}

func (s *solver) coords(c int) [3]int {
	return [3]int{c % s.size[0], (c / s.size[0]) % s.size[1], c / (s.size[0] * s.size[1])}
}

// neighbour is the cell across face d of c, or -1 past the edge.
func (s *solver) neighbour(c, d int) int {
	if s.topology != nil {
		return s.topology(c, d)
	}
	p := s.coords(c)
	for i := range 3 {
		p[i] += dirStep[d][i]
		if p[i] < 0 || p[i] >= s.size[i] {
			return -1
		}
	}
	return p[0] + s.size[0]*(p[1]+s.size[1]*p[2])
}

// initial applies the border and the pins' consequences, recording every cell they empty.
func (s *solver) initial() bool {
	if s.border {
		dirs := []int{PosX, NegX, PosZ, NegZ}
		if s.topology != nil {
			dirs = []int{0, 1, 2, 3, 4, 5}
		}
		for c := range s.n {
			for _, d := range dirs {
				if s.neighbour(c, d) >= 0 {
					continue
				}
				dom := s.scratch()
				copy(dom, s.domain(c))
				for i, w := range s.r.compat[s.r.empty][d^1] {
					dom[i] &= w
				}
				s.assign(c, dom)
			}
		}
	}
	ok := true
	for c := range s.n {
		if s.count[c] == 0 {
			s.contradiction(c)
			ok = false
		}
	}
	for c := range s.n {
		if s.count[c] > 0 {
			s.enqueue(c)
		}
	}
	if !s.propagate(false) {
		ok = false
	}
	if !ok {
		return false
	}
	// The search starts from here: nothing before it is taken back.
	s.trailCells, s.trailDoms = s.trailCells[:0], s.trailDoms[:0]
	for c := range s.n {
		s.push(c)
	}
	return true
}

func (s *solver) enqueue(c int) {
	if !s.inQueue[c] {
		s.inQueue[c] = true
		s.queue = append(s.queue, c)
	}
}

// propagate removes from the queued cells' neighbours every variant no variant left in the cell allows across their shared face, until nothing changes. A cell left empty is a contradiction: with stop the first ends it, otherwise every one is recorded.
func (s *solver) propagate(stop bool) bool {
	ok := true
	if stop {
		s.contradictions = s.contradictions[:0]
	}
	for s.head < len(s.queue) {
		c := s.queue[s.head]
		s.head++
		s.inQueue[c] = false
		if s.count[c] == 0 {
			continue
		}
		for d := range 6 {
			nb := s.neighbour(c, d)
			if nb < 0 || s.count[nb] == 0 {
				continue
			}
			clear(s.allowed)
			dom := s.domain(c)
			for v := range s.r.Variants {
				if dom.has(v) {
					for i, w := range s.r.compat[v][d] {
						s.allowed[i] |= w
					}
				}
			}
			nd := s.domain(nb)
			changed := false
			for i := range nd {
				if nd[i]&^s.allowed[i] != 0 {
					changed = true
					break
				}
			}
			if !changed {
				continue
			}
			next := s.scratch()
			for i := range nd {
				next[i] = nd[i] & s.allowed[i]
			}
			s.assign(nb, next)
			if s.count[nb] == 0 {
				s.contradiction(nb)
				ok = false
				if stop {
					s.resetQueue()
					return false
				}
				continue
			}
			s.enqueue(nb)
		}
	}
	s.resetQueue()
	return ok
}

func (s *solver) resetQueue() {
	for _, c := range s.queue[s.head:] {
		s.inQueue[c] = false
	}
	s.queue, s.head = s.queue[:0], 0
}

// assign replaces c's domain with dom, recording the old one.
func (s *solver) assign(c int, dom bitset) {
	cur := s.domain(c)
	s.trailCells = append(s.trailCells, c)
	s.trailDoms = append(s.trailDoms, cur...)
	copy(cur, dom)
	s.count[c] = cur.count()
	s.push(c)
}

func (s *solver) undo(to int) {
	for i := len(s.trailCells) - 1; i >= to; i-- {
		c := s.trailCells[i]
		copy(s.domain(c), s.trailDoms[i*s.words:(i+1)*s.words])
		s.count[c] = s.domain(c).count()
		s.push(c)
	}
	s.trailCells = s.trailCells[:to]
	s.trailDoms = s.trailDoms[:to*s.words]
}

// entropy is the Shannon entropy of the cell's variants weighted by their weights, plus the cell's fixed noise that breaks ties by seed.
func (s *solver) entropy(c int) float64 {
	var sum, sumWLogW float64
	dom := s.domain(c)
	for v, vr := range s.r.Variants {
		if dom.has(v) {
			sum += vr.Weight
			sumWLogW += s.wlogw[v]
		}
	}
	if sum <= 0 {
		return math.Log(float64(s.count[c])) + s.noise[c]
	}
	return math.Log(sum) - sumWLogW/sum + s.noise[c]
}

func (s *solver) push(c int) {
	if s.count[c] > 1 {
		heap.Push(&s.heap, heapEntry{key: s.entropy(c), cell: c})
	}
}

// pickCell is the undecided cell of least entropy, or -1 when every cell holds one variant. Heap entries whose cell has changed since are skipped; every change pushes a fresh one.
func (s *solver) pickCell() int {
	for s.heap.Len() > 0 {
		e := heap.Pop(&s.heap).(heapEntry)
		if s.count[e.cell] > 1 && s.entropy(e.cell) == e.key {
			return e.cell
		}
	}
	return -1
}

func (s *solver) pickVariant(c int) int {
	dom := s.domain(c)
	var sum float64
	for v, vr := range s.r.Variants {
		if dom.has(v) {
			sum += vr.Weight
		}
	}
	if sum <= 0 {
		k := s.rng.IntN(s.count[c])
		for v := range s.r.Variants {
			if dom.has(v) {
				if k == 0 {
					return v
				}
				k--
			}
		}
	}
	x := s.rng.Float64() * sum
	last := -1
	for v, vr := range s.r.Variants {
		if !dom.has(v) || vr.Weight <= 0 {
			continue
		}
		last = v
		if x < vr.Weight {
			return v
		}
		x -= vr.Weight
	}
	return last
}

func (s *solver) first(c int) int {
	dom := s.domain(c)
	for v := range s.r.Variants {
		if dom.has(v) {
			return v
		}
	}
	return -1
}

// contradiction records cell c, just emptied, with what its neighbours could hold.
func (s *solver) contradiction(c int) {
	if len(s.contradictions) >= maxReportedCells {
		return
	}
	ct := Contradiction{Cell: s.coords(c), Pinned: s.pinned[c], Neighbours: []Neighbour{}}
	for d := range 6 {
		nb := s.neighbour(c, d)
		if nb < 0 {
			if s.border && (s.topology != nil || d != PosY && d != NegY) {
				ct.Neighbours = append(ct.Neighbours, Neighbour{Dir: DirNames[d], Border: true, Options: []string{EmptyPiece}})
			}
			continue
		}
		cell := s.coords(nb)
		n := Neighbour{Dir: DirNames[d], Cell: &cell, Pinned: s.pinned[nb], Options: []string{}}
		dom := s.domain(nb)
		for v, vr := range s.r.Variants {
			if dom.has(v) {
				if len(n.Options) < maxReportedOptions {
					n.Options = append(n.Options, vr.Name())
				} else {
					n.More++
				}
			}
		}
		ct.Neighbours = append(ct.Neighbours, n)
	}
	s.contradictions = append(s.contradictions, ct)
}

type heapEntry struct {
	key  float64
	cell int
}

type entropyHeap []heapEntry

func (h entropyHeap) Len() int { return len(h) }
func (h entropyHeap) Less(i, j int) bool {
	if h[i].key != h[j].key {
		return h[i].key < h[j].key
	}
	return h[i].cell < h[j].cell
}
func (h entropyHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *entropyHeap) Push(x any)   { *h = append(*h, x.(heapEntry)) }
func (h *entropyHeap) Pop() any {
	old := *h
	e := old[len(old)-1]
	*h = old[:len(old)-1]
	return e
}
