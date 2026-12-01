package util

import "errors"

var (
	// ErrInvalidK is returned when k is below 0.
	ErrInvalidK = errors.New("k is below 0")

	// ErrNilBetter is returned when the comparison function is nil.
	ErrNilBetter = errors.New("better is nil")
)

// TopK returns up to k items from items, the best first.
//
// better reports whether a should rank ahead of b. It must be a strict weak
// order, as for sort.SliceStable: never true for an item against itself, and
// when neither of two items is better, they tie. Ties keep the earlier item in
// items, so equal items come out in their original order.
//
// k larger than len(items) returns every item, ordered by better. k of 0, or a
// nil or empty items, returns an empty slice. k below 0 returns ErrInvalidK,
// and a nil better returns ErrNilBetter. The result is a new slice, and items
// is left as it was.
//
// It keeps the k best items seen so far in a heap with the worst of them on
// top. An item that doesn't beat that one costs a single call to better, and
// one that does replaces it in O(log k). Time is O(n log k) for n items, and
// extra space is O(k), besides the result.
func TopK[T any](items []T, k int, better func(a, b T) bool) ([]T, error) {
	if k < 0 {
		return nil, ErrInvalidK
	}
	if better == nil {
		return nil, ErrNilBetter
	}
	k = min(k, len(items))
	if k == 0 {
		return []T{}, nil
	}

	t := topK[T]{items: items, better: better, heap: make([]int, 0, k)}
	for i := range items {
		switch {
		case len(t.heap) < k:
			t.heap = append(t.heap, i)
			t.up(len(t.heap) - 1)
		case better(items[i], items[t.heap[0]]):
			// Every kept item comes before i, so i only replaces the worst
			// one when it's strictly better: a tie keeps the earlier item.
			t.heap[0] = i
			t.down(0)
		}
	}

	// Popping the worst item each time fills the result from the back.
	out := make([]T, k)
	for n := k - 1; n >= 0; n-- {
		out[n] = items[t.heap[0]]
		last := len(t.heap) - 1
		t.heap[0] = t.heap[last]
		t.heap = t.heap[:last]
		if last > 0 {
			t.down(0)
		}
	}
	return out, nil
}

// topK is a binary heap of indexes into items, with the item that ranks last
// on top.
type topK[T any] struct {
	items  []T
	better func(a, b T) bool
	heap   []int
}

// ahead reports whether the item at index i ranks ahead of the one at j. A tie
// goes to the earlier index.
func (t *topK[T]) ahead(i, j int) bool {
	switch {
	case t.better(t.items[i], t.items[j]):
		return true
	case t.better(t.items[j], t.items[i]):
		return false
	default:
		return i < j
	}
}

// up moves the entry at position p toward the top while it ranks behind its
// parent.
func (t *topK[T]) up(p int) {
	for p > 0 {
		parent := (p - 1) / 2
		if !t.ahead(t.heap[parent], t.heap[p]) {
			return
		}
		t.heap[p], t.heap[parent] = t.heap[parent], t.heap[p]
		p = parent
	}
}

// down moves the entry at position p away from the top while a child ranks
// behind it.
func (t *topK[T]) down(p int) {
	n := len(t.heap)
	for {
		worst, left := p, 2*p+1
		if left < n && t.ahead(t.heap[worst], t.heap[left]) {
			worst = left
		}
		if right := left + 1; right < n && t.ahead(t.heap[worst], t.heap[right]) {
			worst = right
		}
		if worst == p {
			return
		}
		t.heap[p], t.heap[worst] = t.heap[worst], t.heap[p]
		p = worst
	}
}
