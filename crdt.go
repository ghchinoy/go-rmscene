package rmscene

import (
	"container/heap"
	"errors"
	"fmt"
)

// ErrCyclicDependency is returned when a CRDT sequence contains a cycle.
var ErrCyclicDependency = errors.New("rmscene: cyclic dependency in CRDT sequence")

// CrdtSequenceItem is a single node in a CRDT sequence.
type CrdtSequenceItem[T any] struct {
	ItemID        CrdtID
	LeftID        CrdtID
	RightID       CrdtID
	DeletedLength uint32
	Value         T
	HasValue      bool
}

// CrdtSequence is an ordered CRDT sequence container.
type CrdtSequence[T any] struct {
	items map[CrdtID]CrdtSequenceItem[T]
}

// NewCrdtSequence constructs a CrdtSequence from an optional initial slice.
func NewCrdtSequence[T any](items []CrdtSequenceItem[T]) *CrdtSequence[T] {
	m := make(map[CrdtID]CrdtSequenceItem[T], len(items))
	for _, it := range items {
		m[it.ItemID] = it
	}
	return &CrdtSequence[T]{items: m}
}

// Add inserts an item into the sequence.
func (s *CrdtSequence[T]) Add(item CrdtSequenceItem[T]) error {
	if _, exists := s.items[item.ItemID]; exists {
		return fmt.Errorf("rmscene: duplicate CRDT item %s", item.ItemID)
	}
	s.items[item.ItemID] = item
	return nil
}

// Get retrieves an item by its CrdtID.
func (s *CrdtSequence[T]) Get(id CrdtID) (CrdtSequenceItem[T], bool) {
	it, ok := s.items[id]
	return it, ok
}

// Len returns the number of items in the sequence.
func (s *CrdtSequence[T]) Len() int {
	return len(s.items)
}

// SequenceItems returns the unsorted underlying sequence items.
func (s *CrdtSequence[T]) SequenceItems() []CrdtSequenceItem[T] {
	out := make([]CrdtSequenceItem[T], 0, len(s.items))
	for _, it := range s.items {
		out = append(out, it)
	}
	return out
}

// Keys returns the CrdtIDs in topological CRDT order.
func (s *CrdtSequence[T]) Keys() ([]CrdtID, error) {
	return toposortItems(s.items)
}

// Values returns the item values in topological CRDT order (skipping tombstones without values).
func (s *CrdtSequence[T]) Values() ([]T, error) {
	keys, err := s.Keys()
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, nil
	}
	out := make([]T, 0, len(keys))
	for _, k := range keys {
		if it := s.items[k]; it.HasValue {
			out = append(out, it.Value)
		}
	}
	return out, nil
}

// topoNode represents __start, an item CrdtID, or __end in Kahn's algorithm.
type topoNode struct {
	kind uint8 // 0 = start, 1 = item, 2 = end
	id   CrdtID
}

var (
	topoStart = topoNode{kind: 0}
	topoEnd   = topoNode{kind: 2}
)

type topoHeap []topoNode

func (h topoHeap) Len() int { return len(h) }
func (h topoHeap) Less(i, j int) bool {
	a, b := h[i], h[j]
	if a.kind != b.kind {
		return a.kind < b.kind
	}
	// Match rmscene: for concurrent inserts, higher Part1 (author ID) comes first,
	// then lower Part2.
	if a.id.Part1 != b.id.Part1 {
		return a.id.Part1 > b.id.Part1
	}
	return a.id.Part2 < b.id.Part2
}
func (h topoHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *topoHeap) Push(x any)   { *h = append(*h, x.(topoNode)) }
func (h *topoHeap) Pop() any {
	old := *h
	n := len(old)
	v := old[n-1]
	*h = old[:n-1]
	return v
}

func toposortItems[T any](items map[CrdtID]CrdtSequenceItem[T]) ([]CrdtID, error) {
	if len(items) == 0 {
		return nil, nil
	}

	sideNode := func(id CrdtID, isLeft bool) topoNode {
		if id == EndMarker {
			if isLeft {
				return topoStart
			}
			return topoEnd
		}
		if _, ok := items[id]; !ok {
			if isLeft {
				return topoStart
			}
			return topoEnd
		}
		return topoNode{kind: 1, id: id}
	}

	inDegree := make(map[topoNode]int, len(items)+2)
	dependents := make(map[topoNode][]topoNode, len(items)+2)
	inDegree[topoStart] = 0
	inDegree[topoEnd] = 0

	for id, item := range items {
		cur := topoNode{kind: 1, id: id}
		if _, ok := inDegree[cur]; !ok {
			inDegree[cur] = 0
		}
		left := sideNode(item.LeftID, true)
		right := sideNode(item.RightID, false)

		inDegree[cur]++
		dependents[left] = append(dependents[left], cur)

		inDegree[right]++
		dependents[cur] = append(dependents[cur], right)
	}

	ready := &topoHeap{}
	heap.Init(ready)
	for node, deg := range inDegree {
		if deg == 0 {
			heap.Push(ready, node)
		}
	}

	result := make([]CrdtID, 0, len(items))
	for ready.Len() > 0 {
		node := heap.Pop(ready).(topoNode)
		if node.kind == 1 {
			result = append(result, node.id)
		}
		if node == topoEnd {
			break
		}
		for _, dep := range dependents[node] {
			inDegree[dep]--
			if inDegree[dep] == 0 {
				heap.Push(ready, dep)
			}
		}
	}

	for node, deg := range inDegree {
		if deg > 0 && node != topoEnd {
			return nil, ErrCyclicDependency
		}
	}
	return result, nil
}
