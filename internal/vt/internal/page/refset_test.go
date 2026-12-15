// Ported from Ghostty src/terminal/ref_counted_set.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import "testing"

// testContext hashes values to themselves, or with mix.
type testContext struct{ mix bool }

func (c testContext) hash(v uint32) uint64 {
	if c.mix {
		return hashMix(uint64(v), 0)
	}
	return uint64(v)
}
func (testContext) eql(a, b uint32) bool { return a == b }
func (testContext) deleted(uint32)       {}

type testSet[ID uint8 | uint16] struct {
	*testing.T
	Set[uint32, ID, testContext]
	ctx testContext
}

func newTestSet[ID uint8 | uint16](t *testing.T, capacity int, mix bool) *testSet[ID] {
	size := 2
	if ^ID(0) == 255 {
		size = 1
	}
	l := setTypes{idSize: size, itemSize: 12, itemAlign: 4}.layout(capacity)
	return &testSet[ID]{t, newSet[uint32, ID, testContext](l), testContext{mix}}
}

func (s *testSet[ID]) mustAdd(v uint32) ID {
	s.Helper()
	id, err := s.add(v, s.ctx)
	noErr(s.T, err)
	return id
}

func (s *testSet[ID]) mustAddWithID(v uint32, id ID) ID {
	s.Helper()
	id, err := s.addWithID(v, id, s.ctx)
	noErr(s.T, err)
	return id
}

func (s *testSet[ID]) full(v uint32) {
	s.Helper()
	_, err := s.add(v, s.ctx)
	isErr(s.T, err, ErrOutOfMemory)
}

func (s *testSet[ID]) find(v uint32) ID { return s.lookup(v, s.ctx) }

// zig: terminal/ref_counted_set.zig: addWithId dead id resolving to an existing value
func TestSetAddWithIDExisting(t *testing.T) {
	s := newTestSet[uint16](t, 8, true)

	// A dead item between two live ones, so that add does not trim it.
	live := s.mustAdd(11)
	released := s.mustAdd(22)
	s.mustAdd(33)
	s.Release(released)
	eq(t, s.Count(), 2)

	// Request the dead ID for a value that is alive with a different ID.
	eq(t, s.mustAddWithID(11, released), live)
	eq(t, s.RefCount(live), 2)
	eq(t, s.Count(), 2)

	n := 0
	for range s.All {
		n++
	}
	eq(t, n, s.Count())

	// The dead ID can be used for a value that is not in the set.
	eq(t, s.mustAddWithID(44, released), released)
	eq(t, s.RefCount(released), 1)
	eq(t, s.Count(), 3)
}

// zig: terminal/ref_counted_set.zig: iterator visits live entries in ID order
func TestSetAll(t *testing.T) {
	s := newTestSet[uint16](t, 8, true)
	first := s.mustAdd(11)
	released := s.mustAdd(22)
	last := s.mustAdd(33)
	s.mustAdd(11)
	s.Release(released)

	var ids []uint16
	var values []uint32
	for id, v := range s.All {
		ids = append(ids, id)
		values = append(values, *v)
	}
	slicesEq(t, ids, first, last)
	slicesEq(t, values, 11, 33)
}

// zig: terminal/ref_counted_set.zig: add reclaims dead IDs in place instead of NeedsRehash
func TestSetReclaim(t *testing.T) {
	// 3 is the smallest set that can reuse an ID. 5 has an odd number of IDs,
	// so releasing every other one also releases the last, which is trimmed.
	for _, requested := range []int{3, 5, 16} {
		s := newTestSet[uint16](t, requested, true)

		// Hand out every ID.
		n := s.layout.cap - 1
		var ids [64]uint16
		for i := range n {
			ids[i] = s.mustAdd(uint32(i + 1000))
		}
		eq(t, int(s.nextID), s.layout.cap)
		s.full(5000)

		for i := 0; i < n; i += 2 {
			s.Release(ids[i])
		}

		// New values reuse dead IDs until 90% are alive.
		threshold := int(float64(s.layout.cap) * 0.9)
		addable := threshold - n/2
		var newIDs [64]uint16
		for j := range addable {
			newIDs[j] = s.mustAdd(uint32(j + 7000))
		}
		eq(t, s.Count(), threshold)
		for j := range addable {
			eq(t, s.find(uint32(j+7000)), newIDs[j])
		}
		s.full(9000)

		// Release and add many times so that the search wraps around.
		const rounds = 200
		for round := range rounds {
			for j := range addable {
				s.Release(newIDs[j])
			}
			for j := range addable {
				newIDs[j] = s.mustAdd(uint32(100_000 + round*1000 + j))
			}
		}
		eq(t, s.Count(), threshold)
		eq(t, int(s.nextID), s.layout.cap)

		for j := range addable {
			eq(t, s.find(uint32(100_000+(rounds-1)*1000+j)), newIDs[j])
			eq(t, s.RefCount(newIDs[j]), 1)
			for k := range j {
				ok(t, newIDs[j] != newIDs[k])
			}
		}

		// Items that were never released are the same.
		for i := 1; i < n; i += 2 {
			eq(t, s.find(uint32(i+1000)), ids[i])
			eq(t, s.RefCount(ids[i]), 1)
		}
	}
}

// zig: terminal/ref_counted_set.zig: add does not hide live items behind a reaped dead item
func TestSetReapDoesNotHide(t *testing.T) {
	s := newTestSet[uint16](t, 8, false)

	// Three values with home bucket 0 fill buckets 0, 1 and 2.
	a := s.mustAdd(8)
	b := s.mustAdd(16)
	c := s.mustAdd(24)

	// The dead item in bucket 1 is in the middle of the sequence of c.
	s.Release(b)

	// A value with home bucket 1 must not take that bucket.
	d := s.mustAdd(1)
	eq(t, s.Count(), 3)
	eq(t, s.find(8), a)
	eq(t, s.find(24), c)
	eq(t, s.find(1), d)

	eq(t, s.mustAdd(24), c)
	eq(t, s.RefCount(c), 2)
	eq(t, s.Count(), 3)
}

// zig: terminal/ref_counted_set.zig: deleting a reaped item when the default bucket is a real bucket
func TestSetDeleteReaped(t *testing.T) {
	s := newTestSet[uint8](t, 255, false)
	eq(t, s.layout.tableCap, 256)

	// A live item in the last bucket.
	last := s.mustAdd(255)
	a := s.mustAdd(10)
	b := s.mustAdd(20)
	s.Release(a)
	s.Release(b)

	// insert reaps b on the way but keeps the ID of a.
	eq(t, s.mustAddWithID(20+256, a), a)

	// This trims b, which must not touch the last bucket.
	c := s.mustAdd(30)
	eq(t, c, b)
	eq(t, s.find(255), last)
	eq(t, s.find(20+256), a)
	eq(t, s.find(30), c)
	eq(t, s.Count(), 3)
}

// zig: terminal/ref_counted_set.zig: add reclaims a reaped item when the default bucket is a real bucket
func TestSetReclaimReaped(t *testing.T) {
	s := newTestSet[uint8](t, 255, false)

	// ID n gets value n + 48, so they fill buckets 49 to 255.
	n := s.layout.cap - 1
	for id := 1; id <= n; id++ {
		eq(t, s.mustAdd(uint32(id+48)), uint8(id))
	}
	for id := range uint8(22) {
		s.Release(id + 1)
	}

	// Reclaims ID 1 and reaps ID 2 on the way.
	eq(t, s.mustAdd(50+256), 1)

	// Reclaims ID 2, which must not touch the last bucket.
	eq(t, s.mustAdd(5), 2)
	eq(t, s.find(uint32(n+48)), uint8(n))
	eq(t, s.find(50+256), 1)
	eq(t, s.find(5), 2)
	eq(t, s.Count(), n-20)
}

// zig: terminal/ref_counted_set.zig: add reclaims the dead ID that insert passed over
func TestSetReclaimPassedOver(t *testing.T) {
	s := newTestSet[uint16](t, 16, false)

	// ID n gets value n, so it is in bucket n.
	n := s.layout.cap - 1
	for id := 1; id <= n; id++ {
		eq(t, s.mustAdd(uint32(id)), uint16(id))
	}

	// Reclaim ID 9, which moves the search past it.
	s.Release(9)
	s.Release(10)
	eq(t, s.mustAdd(13), 9)

	// The search reclaims ID 10, but insert reaps ID 3 and uses it.
	s.Release(3)
	eq(t, s.mustAdd(3+16), 3)

	// ID 10 is still dead, so it is next rather than ID 5.
	s.Release(5)
	eq(t, s.mustAdd(14), 10)

	eq(t, s.find(13), 9)
	eq(t, s.find(3+16), 3)
	eq(t, s.find(14), 10)
	eq(t, s.find(5), 0)
	eq(t, s.Count(), n-1)
}
