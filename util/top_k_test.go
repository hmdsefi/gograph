package util

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"testing"
)

func greater(a, b int) bool { return a > b }

func TestTopK_LargestInOrder(t *testing.T) {
	items := []int{5, 1, 9, 3, 7, 2, 8, 6, 4, 0}
	got, err := TopK(items, 3, greater)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{9, 8, 7}; !reflect.DeepEqual(got, want) {
		t.Fatalf("TopK = %v, want %v", got, want)
	}
}

type scored struct {
	name  string
	score int
}

func byScore(a, b scored) bool { return a.score > b.score }

func TestTopK_TiesKeepInputOrder(t *testing.T) {
	items := []scored{{"a", 1}, {"b", 5}, {"c", 3}, {"d", 5}, {"e", 3}, {"f", 5}}
	tests := []struct {
		k    int
		want []string
	}{
		{1, []string{"b"}},
		{2, []string{"b", "d"}},
		{3, []string{"b", "d", "f"}},
		{4, []string{"b", "d", "f", "c"}},
		{6, []string{"b", "d", "f", "c", "e", "a"}},
	}
	for _, tc := range tests {
		got, err := TopK(items, tc.k, byScore)
		if err != nil {
			t.Fatal(err)
		}
		names := make([]string, len(got))
		for i, s := range got {
			names[i] = s.name
		}
		if !reflect.DeepEqual(names, tc.want) {
			t.Errorf("k=%d: TopK = %v, want %v", tc.k, names, tc.want)
		}
	}
}

func TestTopK_Sizes(t *testing.T) {
	items := []int{2, 7, 1}
	tests := []struct {
		name  string
		items []int
		k     int
		want  []int
	}{
		{"k of 0", items, 0, []int{}},
		{"k above the length", items, 10, []int{7, 2, 1}},
		{"k equal to the length", items, 3, []int{7, 2, 1}},
		{"nil items", nil, 3, []int{}},
		{"empty items", []int{}, 3, []int{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := TopK(tc.items, tc.k, greater)
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("TopK = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestTopK_Errors(t *testing.T) {
	if got, err := TopK([]int{1, 2}, -1, greater); !errors.Is(err, ErrInvalidK) || got != nil {
		t.Errorf("k=-1: got %v, %v; want nil, ErrInvalidK", got, err)
	}
	if got, err := TopK([]int{1, 2}, 1, nil); !errors.Is(err, ErrNilBetter) || got != nil {
		t.Errorf("nil better: got %v, %v; want nil, ErrNilBetter", got, err)
	}
}

func TestTopK_InputIsUnchanged(t *testing.T) {
	items := []int{4, 8, 1, 9, 2, 9, 3}
	before := slices.Clone(items)
	got, _ := TopK(items, 4, greater)
	if !reflect.DeepEqual(items, before) {
		t.Fatalf("items changed to %v, was %v", items, before)
	}
	got[0] = -1
	if !reflect.DeepEqual(items, before) {
		t.Fatal("the result shares memory with items")
	}
}

func TestTopK_FloatsWithNaN(t *testing.T) {
	// A comparison that ranks NaN last keeps a strict weak order.
	better := func(a, b float64) bool {
		if math.IsNaN(b) {
			return !math.IsNaN(a)
		}
		return a > b
	}
	got, err := TopK([]float64{1, math.NaN(), 3, math.Inf(1), 2}, 3, better)
	if err != nil {
		t.Fatal(err)
	}
	if want := []float64{math.Inf(1), 3, 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("TopK = %v, want %v", got, want)
	}
}

func TestTopK_MatchesAStableSort(t *testing.T) {
	rng := rand.New(rand.NewPCG(2, 12)) //nolint:gosec // seeded so failures are reproducible
	for trial := range 2000 {
		n := rng.IntN(60)
		items := make([]scored, n)
		for i := range items {
			// Few distinct scores, so most items tie with others.
			items[i] = scored{strconv.Itoa(i), rng.IntN(6)}
		}
		k := rng.IntN(n + 3)

		want := slices.Clone(items)
		slices.SortStableFunc(want, func(a, b scored) int { return b.score - a.score })
		want = want[:min(k, n)]

		got, err := TopK(items, k, byScore)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("trial %d, n=%d, k=%d: TopK = %v, want %v", trial, n, k, got, want)
		}
	}
}

func TestTopK_CallsBetterAboutNLogK(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 1)) //nolint:gosec // seeded so failures are reproducible
	const n, k = 100_000, 16
	items := make([]int, n)
	for i := range items {
		items[i] = rng.IntN(1 << 30)
	}
	calls := 0
	_, _ = TopK(items, k, func(a, b int) bool {
		calls++
		return a > b
	})
	// Each item costs one call to reject, or O(log k) calls to keep.
	if limit := n + 4*k*int(math.Log2(n))*int(math.Log2(k)); calls > limit {
		t.Fatalf("better was called %d times, want at most %d", calls, limit)
	}
}

func ExampleTopK() {
	type tx struct {
		id  string
		fee int
	}
	mempool := []tx{{"a", 30}, {"b", 120}, {"c", 75}, {"d", 120}, {"e", 10}}

	best, err := TopK(mempool, 3, func(x, y tx) bool { return x.fee > y.fee })
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, t := range best {
		fmt.Println(t.id, t.fee)
	}
	// Output:
	// b 120
	// d 120
	// c 75
}

func BenchmarkTopK(b *testing.B) {
	rng := rand.New(rand.NewPCG(3, 3)) //nolint:gosec // seeded so runs are comparable
	items := make([]int, 1_000_000)
	for i := range items {
		items[i] = rng.IntN(1 << 30)
	}
	for _, k := range []int{10, 1_000, 100_000} {
		b.Run("k="+strconv.Itoa(k), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := TopK(items, k, greater); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
