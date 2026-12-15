// Ported from Ghostty src/terminal/ref_counted_set.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import (
	"errors"
	"math"
	"math/bits"
)

// Errors of adding to a [Set].
var (
	// ErrOutOfMemory means that there is no room and the set has to grow.
	ErrOutOfMemory = errors.New("page: out of memory")

	// ErrNeedsRehash means that no ID is free and no dead one could be
	// reused. The set has to be rebuilt with the same capacity. A set reuses
	// dead IDs itself, so this is only returned if its accounting is wrong.
	ErrNeedsRehash = errors.New("page: set needs rehash")
)

// setLoadFactor is the load until a set is full.
const setLoadFactor = 0.8125

// setContext defines the behavior of the values of a [Set].
type setContext[T any] interface {
	hash(v T) uint64

	// eql compares a value passed to a method with a value in the set.
	eql(passed, resident T) bool

	// deleted is called when a value is finally deleted.
	deleted(v T)
}

// Set is a set of values with reference counts. It has a fixed capacity.
//
// An item whose count reaches zero is dead. It is not found anymore and a
// later add may give its ID to a different value. Dead items are removed when
// their ID or their slot is needed.
//
// It is an open addressed hash table with linear probing and Robin Hood
// hashing that maps values to IDs, which are indexes in an array of items. ID
// 0 is never assigned.
type Set[T any, ID uint8 | uint16, C setContext[T]] struct {
	table []ID
	items []setItem[T, ID]

	// maxPSL is the longest probe sequence, to bail out early in lookups.
	maxPSL ID

	// pslStats is the number of items of each probe sequence length, so that
	// maxPSL can shrink. A uniform hash makes longer ones impossible. For
	// crafted input the set claims to be full when the last slot is used.
	pslStats [32]ID

	living     int
	nextID     ID
	freeCursor ID
	layout     setLayout
}

type setItem[T any, ID uint8 | uint16] struct {
	value T

	// bucket is where the item is in the table. Items that are not in the
	// table have the highest value, which can also be a real bucket.
	bucket ID

	// psl is the length of the probe sequence between the first bucket and
	// the one the item is in.
	psl ID

	ref uint16
}

// setLayout is the layout of a set in the memory of a page of the source.
type setLayout struct {
	// cap is one more than the number of items that can be stored.
	cap       int
	tableCap  int
	totalSize int
}

// setTypes are the sizes of the types of a set in the source, in bytes.
type setTypes struct{ idSize, itemSize, itemAlign int }

// layout returns the layout for a table with at least capacity buckets. The
// number of items that can be stored is smaller because of the load factor.
func (t setTypes) layout(capacity int) setLayout {
	assert(capacity <= 1<<(t.idSize*8))
	if capacity == 0 {
		return setLayout{}
	}
	tableCap := 1 << bits.Len(uint(capacity-1))
	itemsCap := int(setLoadFactor * float64(tableCap))
	itemsStart := alignForward(tableCap*t.idSize, t.itemAlign)
	return setLayout{
		cap:       itemsCap,
		tableCap:  tableCap,
		totalSize: itemsStart + itemsCap*t.itemSize,
	}
}

// setCapacityForCount returns the capacity needed to store n items.
func setCapacityForCount(n int) int {
	if n == 0 {
		return 0
	}
	return int(math.Ceil(float64(n+1) / setLoadFactor))
}

// StyleCapacityForCount returns the smallest Capacity.Styles for a number of
// styles. It can be higher than the field allows.
func StyleCapacityForCount(n int) int { return setCapacityForCount(n) }

func newSet[T any, ID uint8 | uint16, C setContext[T]](l setLayout) Set[T, ID, C] {
	return recycleSet(Set[T, ID, C]{}, l)
}

// recycleSet is like newSet and reuses the memory of another set.
func recycleSet[T any, ID uint8 | uint16, C setContext[T]](s Set[T, ID, C], l setLayout) Set[T, ID, C] {
	return Set[T, ID, C]{
		table:      zeroed(s.table, l.tableCap),
		items:      zeroed(s.items, l.cap),
		nextID:     1,
		freeCursor: 1,
		layout:     l,
	}
}

func (s *Set[T, ID, C]) clone() Set[T, ID, C] {
	c := *s
	c.table = append([]ID(nil), s.table...)
	c.items = append([]setItem[T, ID](nil), s.items...)
	return c
}

func (s *Set[T, ID, C]) emptyItem() setItem[T, ID] {
	return setItem[T, ID]{bucket: ^ID(0)}
}

func (s *Set[T, ID, C]) mask() uint64 { return uint64(s.layout.tableCap - 1) }

// Cap returns the capacity, one more than the number of items that can be
// stored.
func (s *Set[T, ID, C]) Cap() int { return s.layout.cap }

// add adds v and takes one reference to it. If an equal value is present, its
// ID is returned and v is deleted.
//
// It returns [ErrOutOfMemory] if the set is full, which is also the case if
// less than 10% of the IDs are dead, or if a probe sequence is about to get
// too long.
func (s *Set[T, ID, C]) add(v T, ctx C) (ID, error) {
	// Trim dead items from the end.
	for s.nextID > 1 && s.items[s.nextID-1].ref == 0 {
		s.nextID--
		s.deleteItem(s.nextID, ctx)
	}

	if id := s.lookup(v, ctx); id != 0 {
		ctx.deleted(v)
		s.addRef(id, 1)
		return id, nil
	}

	// An insert may end up with a length that is one more than the longest.
	if s.pslStats[len(s.pslStats)-1] > 0 {
		return 0, ErrOutOfMemory
	}

	if int(s.nextID) >= s.layout.cap {
		// Every ID is taken. Reuse a dead one if at least 10% are dead,
		// otherwise it would run out again almost immediately.
		if s.living >= int(float64(s.layout.cap)*0.9) {
			return 0, ErrOutOfMemory
		}

		// The trim above leaves the last ID alive, so there is a dead one
		// below it.
		dead := s.reclaimDeadID(ctx)
		if dead == 0 {
			// Only possible if living is wrong.
			assert(!SlowChecks)
			return 0, ErrNeedsRehash
		}
		id := s.insert(v, dead, ctx)
		s.items[id].ref++
		assert(s.items[id].ref == 1)
		s.living++

		// insert may use a smaller dead ID that it found. Reclaim this one
		// next.
		if id != dead {
			s.freeCursor = dead
		}
		return id, nil
	}

	id := s.insert(v, s.nextID, ctx)
	s.items[id].ref++
	assert(s.items[id].ref == 1)
	s.living++
	if id == s.nextID {
		s.nextID++
	}
	return id, nil
}

// addWithID is like add and uses id if possible.
func (s *Set[T, ID, C]) addWithID(v T, id ID, ctx C) (ID, error) {
	assert(id > 0)
	if id < s.nextID {
		if s.items[id].ref == 0 {
			// The value may exist under another ID.
			if existing := s.lookup(v, ctx); existing != 0 {
				ctx.deleted(v)
				s.addRef(existing, 1)
				return existing, nil
			}
			if s.pslStats[len(s.pslStats)-1] > 0 {
				return 0, ErrOutOfMemory
			}
			s.deleteItem(id, ctx)
			added := s.insert(v, id, ctx)
			s.items[added].ref++
			s.living++
			return added, nil
		} else if ctx.eql(v, s.items[id].value) {
			ctx.deleted(v)
			s.addRef(id, 1)
			return id, nil
		}
	}
	return s.add(v, ctx)
}

func (s *Set[T, ID, C]) addRef(id ID, n uint16) {
	assert(s.items[id].ref <= math.MaxUint16-n)
	s.items[id].ref += n
}

// Use takes a reference. The item must be alive.
func (s *Set[T, ID, C]) Use(id ID) { s.UseMultiple(id, 1) }

// UseMultiple takes n references. The item must be alive.
func (s *Set[T, ID, C]) UseMultiple(id ID, n uint16) {
	assert(id > 0)
	assert(s.items[id].ref > 0)
	s.addRef(id, n)
}

// Get returns a value. The item must be alive.
func (s *Set[T, ID, C]) Get(id ID) *T {
	assert(id > 0)
	assert(s.items[id].ref > 0)
	return &s.items[id].value
}

// Release drops a reference. The item must be alive.
func (s *Set[T, ID, C]) Release(id ID) { s.ReleaseMultiple(id, 1) }

// ReleaseMultiple drops n references. n must not be 0, and the item must have
// that many.
func (s *Set[T, ID, C]) ReleaseMultiple(id ID, n uint16) {
	assert(id > 0)
	assert(n > 0)
	item := &s.items[id]
	assert(item.ref >= n)
	item.ref -= n
	if item.ref == 0 {
		s.living--
	}
}

// RefCount returns the number of references.
func (s *Set[T, ID, C]) RefCount(id ID) uint16 {
	assert(id > 0)
	return s.items[id].ref
}

// Count returns the number of items that are alive.
func (s *Set[T, ID, C]) Count() int { return s.living }

// All yields the items that are alive, in the order of their IDs. The set must
// not be changed meanwhile.
func (s *Set[T, ID, C]) All(yield func(ID, *T) bool) {
	for id := ID(1); id < s.nextID; id++ {
		if s.items[id].ref != 0 && !yield(id, &s.items[id].value) {
			return
		}
	}
}

// reclaimDeadID removes a dead item from the table and returns its ID, or 0
// if all are alive.
func (s *Set[T, ID, C]) reclaimDeadID(ctx C) ID {
	id := s.freeCursor
	for range int(s.nextID) - 1 {
		if id == 0 || id >= s.nextID {
			id = 1
		}
		if s.items[id].ref == 0 {
			s.deleteItem(id, ctx)
			s.freeCursor = id + 1
			return id
		}
		id++
	}
	return 0
}

// deleteItem removes an item from the table. It does nothing if the item
// already left it.
func (s *Set[T, ID, C]) deleteItem(id ID, ctx C) {
	item := s.items[id]

	// An item that left the table has the default bucket, which can also be a
	// real one, so check that the table points back.
	if int(item.bucket) >= s.layout.tableCap || s.table[item.bucket] != id {
		assert(item.bucket == ^ID(0))
		return
	}

	ctx.deleted(item.value)

	s.pslStats[item.psl]--
	s.table[item.bucket] = 0
	s.items[id] = s.emptyItem()

	// Shift the following items back.
	p := item.bucket
	n := ID(uint64(p+1) & s.mask())
	for s.table[n] != 0 && s.items[s.table[n]].psl > 0 {
		next := &s.items[s.table[n]]
		next.bucket = p
		s.pslStats[next.psl]--
		next.psl--
		s.pslStats[next.psl]++
		s.table[p] = s.table[n]
		p = n
		n = ID(uint64(p+1) & s.mask())
	}
	for s.maxPSL > 0 && s.pslStats[s.maxPSL] == 0 {
		s.maxPSL--
	}
	s.table[p] = 0
}

// lookup returns the ID of a value, or 0.
func (s *Set[T, ID, C]) lookup(v T, ctx C) ID {
	// A set without capacity has no table.
	if s.layout.tableCap == 0 {
		return 0
	}
	hash := ctx.hash(v)
	for i := range uint64(s.maxPSL) + 1 {
		id := s.table[(hash+i)&s.mask()]
		if id == 0 {
			return 0
		}
		item := &s.items[id]

		// An item with a shorter sequence would have been swapped out.
		if uint64(item.psl) < i {
			return 0
		}
		if uint64(item.psl) == i && item.ref > 0 && ctx.eql(v, item.value) {
			return id
		}
	}
	return 0
}

// insert inserts a value that is not in the table. It may use a smaller ID
// than the given one if it comes across a dead item.
func (s *Set[T, ID, C]) insert(v T, newID ID, ctx C) ID {
	if SlowChecks {
		assert(s.lookup(v, ctx) == 0)
	}

	newItem := setItem[T, ID]{value: v, bucket: ^ID(0)}
	hash := ctx.hash(v)
	heldID, held := newID, &newItem
	chosen := newID

	place := func(p ID) {
		s.table[p] = heldID
		held.bucket = p
		s.pslStats[held.psl]++
		s.maxPSL = max(s.maxPSL, held.psl)
	}

	for i := range uint64(s.layout.tableCap - 1) {
		p := ID((hash + i) & s.mask())
		id := s.table[p]

		if id == 0 {
			place(p)
			break
		}
		item := &s.items[id]

		// Take the place of a dead item, but only if the held item may
		// displace it anyway. Otherwise it may be in the middle of other
		// sequences, and lookups would stop early.
		if item.ref == 0 && item.psl <= held.psl {
			ctx.deleted(item.value)
			s.pslStats[item.psl]--
			*item = s.emptyItem()

			// Prefer smaller IDs.
			if id < newID {
				chosen = id
			}
			place(p)
			break
		}

		// Swap with an item that has a shorter sequence, or the same length
		// and less references, so that items with many references are found
		// earlier.
		if item.psl < held.psl || item.psl == held.psl && item.ref < held.ref {
			place(p)
			heldID, held = id, item
			s.pslStats[item.psl]--
		}
		held.psl++
	}

	s.table[newItem.bucket] = chosen
	s.items[chosen] = newItem
	return chosen
}
