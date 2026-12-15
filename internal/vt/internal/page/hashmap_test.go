// Ported from Ghostty src/terminal/hash_map.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import (
	"math/rand/v2"
	"testing"
)

func testMapTypes(maxLoad int) mapTypes {
	return mapTypes{keySize: 4, keyAlign: 4, valSize: 4, valAlign: 4, maxLoad: maxLoad}
}

// testMap returns a map with a number of slots.
func testMap(capacity uint32) *hashMap[uint32] {
	m := newHashMap[uint32](testMapTypes(fullLoad).layoutForCapacity(capacity))
	return &m
}

func mapEq(t *testing.T, m *hashMap[uint32], key, want uint32) {
	t.Helper()
	v := m.get(key)
	if v == nil {
		t.Fatalf("key %d not found", key)
	}
	eq(t, *v, want)
}

func mapMissing(t *testing.T, m *hashMap[uint32], key uint32) {
	t.Helper()
	ok(t, m.get(key) == nil)
}

// canonical checks that every entry can be reached from its home slot without
// crossing a free slot.
func canonical(t *testing.T, m *hashMap[uint32]) {
	t.Helper()
	mask := m.capacity() - 1
	used := uint32(0)
	for i := range m.capacity() {
		if m.metadata[i] == 0 {
			continue
		}
		used++
		for p := uint32(m.hash(m.keys[i])) & mask; p != i; p = (p + 1) & mask {
			ok(t, m.metadata[p] != 0)
		}
	}
	eq(t, used, m.count())
}

// The source iterates, which nothing needs here.
//
// zig: terminal/hash_map.zig: HashMap basic usage
func TestMapBasic(t *testing.T) {
	m := testMap(16)
	for i := range uint32(5) {
		ok(t, m.put(i, i))
	}
	eq(t, m.count(), 5)
	sum := uint32(0)
	for i := range uint32(5) {
		mapEq(t, m, i, i)
		sum += *m.get(i)
	}
	eq(t, sum, 10)
}

// zig: terminal/hash_map.zig: HashMap ensureTotalCapacity
func TestMapCapacityStays(t *testing.T) {
	m := testMap(32)
	initial := m.capacity()
	ok(t, initial >= 20)
	for i := range uint32(20) {
		v, found := m.getOrPut(i)
		ok(t, !found)
		*v = i + 10
	}
	eq(t, m.capacity(), initial)
}

// zig: terminal/hash_map.zig: HashMap ensureUnusedCapacity with removals
func TestMapRemovalsKeepRoom(t *testing.T) {
	m := testMap(32)
	for i := range uint32(100) {
		ok(t, m.hasRoom(1))
		ok(t, m.put(i, i))
		ok(t, m.remove(i))
	}
}

// zig: terminal/hash_map.zig: HashMap clearRetainingCapacity
func TestMapClear(t *testing.T) {
	m := testMap(16)
	m.clear()
	ok(t, m.put(1, 1))
	mapEq(t, m, 1, 1)
	eq(t, m.count(), 1)

	m.clear()
	ok(t, m.put(1, 1))
	mapEq(t, m, 1, 1)
	eq(t, m.count(), 1)

	capacity := m.capacity()
	ok(t, capacity > 0)
	m.clear()
	m.clear()
	eq(t, m.count(), 0)
	eq(t, m.capacity(), capacity)
	mapMissing(t, m, 1)
}

// zig: terminal/hash_map.zig: HashMap ensureTotalCapacity with existing elements
func TestMapRoomWithExisting(t *testing.T) {
	m := testMap(8)
	ok(t, m.put(0, 0))
	eq(t, m.count(), 1)
	eq(t, m.capacity(), 8)
	ok(t, !m.hasRoom(64))
	eq(t, m.count(), 1)
	eq(t, m.capacity(), 8)
}

// zig: terminal/hash_map.zig: HashMap remove
func TestMapRemove(t *testing.T) {
	m := testMap(32)
	for i := range uint32(16) {
		ok(t, m.put(i, i))
	}
	for i := uint32(0); i < 16; i += 3 {
		ok(t, m.remove(i))
	}
	eq(t, m.count(), 10)
	for i := range uint32(16) {
		if i%3 == 0 {
			mapMissing(t, m, i)
		} else {
			mapEq(t, m, i, i)
		}
	}
}

// zig: terminal/hash_map.zig: HashMap reverse removes
func TestMapReverseRemoves(t *testing.T) {
	m := testMap(32)
	for i := range uint32(16) {
		ok(t, m.putNew(i, i))
	}
	for i := uint32(16); i > 0; i-- {
		ok(t, m.remove(i-1))
		mapMissing(t, m, i-1)
		for j := range i - 1 {
			mapEq(t, m, j, j)
		}
	}
	eq(t, m.count(), 0)
}

// zig: terminal/hash_map.zig: HashMap multiple removes on same metadata
func TestMapMultipleRemoves(t *testing.T) {
	m := testMap(32)
	for i := range uint32(16) {
		ok(t, m.put(i, i))
	}
	for _, k := range []uint32{7, 15, 14, 13} {
		ok(t, m.remove(k))
	}
	for _, k := range []uint32{7, 15, 14, 13} {
		mapMissing(t, m, k)
	}
	for i := range uint32(13) {
		if i != 7 {
			mapEq(t, m, i, i)
		}
	}
	for _, k := range []uint32{15, 13, 14, 7} {
		ok(t, m.put(k, k))
	}
	for i := range uint32(16) {
		mapEq(t, m, i, i)
	}
}

// zig: terminal/hash_map.zig: HashMap put and remove loop in random order
func TestMapRandomOrder(t *testing.T) {
	m := testMap(64)
	r := rand.New(rand.NewPCG(0, 0))
	for range 100 {
		for _, k := range r.Perm(32) {
			ok(t, m.put(uint32(k), uint32(k)))
		}
		eq(t, m.count(), 32)
		for _, k := range r.Perm(32) {
			ok(t, m.remove(uint32(k)))
		}
		eq(t, m.count(), 0)
	}
}

// zig: terminal/hash_map.zig: HashMap put
func TestMapPut(t *testing.T) {
	m := testMap(32)
	for i := range uint32(16) {
		ok(t, m.put(i, i))
	}
	for i := range uint32(16) {
		mapEq(t, m, i, i)
	}
	for i := range uint32(16) {
		ok(t, m.put(i, i*16+1))
	}
	for i := range uint32(16) {
		mapEq(t, m, i, i*16+1)
	}
}

// zig: terminal/hash_map.zig: HashMap put full load
func TestMapPutFull(t *testing.T) {
	m := testMap(16)
	for i := range uint32(16) {
		ok(t, m.put(i, i))
	}
	for i := range uint32(16) {
		mapEq(t, m, i, i)
	}
	ok(t, !m.put(16, 16))
}

// zig: terminal/hash_map.zig: HashMap putAssumeCapacity
func TestMapPutAssumeCapacity(t *testing.T) {
	m := testMap(32)
	for i := range uint32(20) {
		m.putNewAssumeCapacity(i, i)
	}
	sum := uint32(0)
	for i := range uint32(20) {
		sum += *m.get(i)
	}
	eq(t, sum, 190)
	for i := range uint32(20) {
		ok(t, m.put(i, 1))
	}
	sum = 0
	for i := range uint32(20) {
		sum += *m.get(i)
	}
	eq(t, sum, 20)
}

// zig: terminal/hash_map.zig: HashMap repeat putAssumeCapacity/remove
func TestMapRepeatPutRemove(t *testing.T) {
	const limit = 32
	m := testMap(limit)
	for i := range uint32(limit) {
		m.putNewAssumeCapacity(i, i)
	}
	for i := range uint32(10 * limit) {
		ok(t, m.remove(i))
		if i%2 == 0 {
			m.putNewAssumeCapacity(limit+i, i)
		} else {
			ok(t, m.put(limit+i, i))
		}
	}
	for i := uint32(9 * limit); i < 10*limit; i++ {
		mapEq(t, m, limit+i, i)
	}
	eq(t, m.count(), limit)
}

// zig: terminal/hash_map.zig: HashMap no-clobber move after remove at max load
func TestMapMoveAtMaxLoad(t *testing.T) {
	m := newHashMap[uint32](testMapTypes(80).layoutForCapacity(16))
	m.hashFunc = func(k uint32) uint64 { return uint64(k) }
	for i := range m.maxLoad {
		m.putNewAssumeCapacity(i, i)
	}
	for i := range uint32(100) {
		dst := i + m.maxLoad
		ok(t, m.remove(i))
		m.putNewAssumeCapacity(dst, dst)
		eq(t, m.count(), m.maxLoad)
		mapEq(t, &m, dst, dst)
		canonical(t, &m)
	}
}

// The source only checks the keys that contains finds, this checks all.
//
// zig: terminal/hash_map.zig: HashMap removal keeps colliding clusters findable
func TestMapRemovalColliding(t *testing.T) {
	m := testMap(16)
	// All keys have the same home slot near the end, so that clusters wrap.
	m.hashFunc = func(uint32) uint64 { return 14 }
	left := map[uint32]bool{}
	for i := range uint32(8) {
		m.putNewAssumeCapacity(i, i)
		left[i] = true
	}
	for _, key := range []uint32{3, 0, 7, 4, 1, 6, 2, 5} {
		ok(t, m.remove(key))
		delete(left, key)
		for i := range uint32(8) {
			if left[i] {
				mapEq(t, m, i, i)
			} else {
				mapMissing(t, m, i)
			}
		}
		eq(t, int(m.count()), len(left))
		canonical(t, m)
	}
}

// zig: terminal/hash_map.zig: HashMap removal from a completely full table
func TestMapRemovalFull(t *testing.T) {
	const n = 64
	m := testMap(n)
	for i := range uint32(n) {
		m.putNewAssumeCapacity(i, i)
	}
	eq(t, m.count(), n)
	expected := uint32(n)
	for i := uint32(0); i < n; i += 2 {
		ok(t, m.remove(i))
		expected--
		eq(t, m.count(), expected)
	}
	for i := range uint32(n) {
		if i%2 == 0 {
			mapMissing(t, m, i)
		} else {
			mapEq(t, m, i, i)
		}
	}
	canonical(t, m)
}

// zig: terminal/hash_map.zig: HashMap random operations against an oracle
func TestMapOracle(t *testing.T) {
	const n = 64
	m := testMap(n)
	oracle := map[uint32]uint32{}
	r := rand.New(rand.NewPCG(0xdeadbeef, 0))

	// A small key space forces frequent hits, misses, and insertions at every
	// load from empty to completely full.
	for range 20_000 {
		key := r.Uint32N(n + n/2)
		switch r.IntN(4) {
		case 0, 1:
			value := r.Uint32()
			if m.put(key, value) {
				oracle[key] = value
			} else {
				_, found := oracle[key]
				ok(t, !found)
				eq(t, m.count(), m.capacity())
			}
		case 2:
			_, found := oracle[key]
			delete(oracle, key)
			eq(t, m.remove(key), found)
		case 3:
			want, found := oracle[key]
			v := m.get(key)
			eq(t, v != nil, found)
			if found {
				eq(t, *v, want)
			}
		}
		eq(t, int(m.count()), len(oracle))
	}
	for k, v := range oracle {
		mapEq(t, m, k, v)
	}
	canonical(t, m)
}

// zig: terminal/hash_map.zig: HashMap getOrPut
func TestMapGetOrPut(t *testing.T) {
	m := testMap(32)
	for i := range uint32(10) {
		ok(t, m.put(i*2, 2))
	}
	for i := range uint32(20) {
		if v, found := m.getOrPut(i); !found {
			*v = 1
		}
	}
	sum := uint32(0)
	for i := range uint32(20) {
		sum += *m.get(i)
	}
	eq(t, sum, 30)
}

// zig: terminal/hash_map.zig: HashMap basic hash map usage
func TestMapBasicUsage(t *testing.T) {
	m := testMap(32)
	for i := range uint32(4) {
		v, found := m.getOrPut(i + 1)
		ok(t, !found)
		*v = (i + 1) * 11
	}
	ok(t, m.putNew(5, 55))
	fetchPut := func(key, value uint32) uint32 {
		v, found := m.getOrPut(key)
		ok(t, found)
		old := *v
		*v = value
		return old
	}
	eq(t, fetchPut(5, 66), 55)
	eq(t, fetchPut(5, 55), 66)

	v, found := m.getOrPut(5)
	ok(t, found)
	eq(t, *v, 55)
	*v = 77
	mapEq(t, m, 5, 77)

	v, found = m.getOrPut(99)
	ok(t, !found)
	*v = 42
	mapEq(t, m, 99, 42)

	v, found = m.getOrPut(5)
	ok(t, found)
	eq(t, *v, 77)

	v, found = m.getOrPut(100)
	ok(t, !found)
	*v = 41
	mapEq(t, m, 100, 41)

	mapEq(t, m, 2, 22)
	got, found := m.take(2)
	ok(t, found)
	eq(t, got, 22)
	_, found = m.take(2)
	ok(t, !found)
	ok(t, !m.remove(2))
	mapMissing(t, m, 2)

	ok(t, m.remove(3))
}

// zig: terminal/hash_map.zig: HashMap ensureUnusedCapacity
func TestMapRoom(t *testing.T) {
	m := testMap(64)
	ok(t, m.hasRoom(32))
	ok(t, !m.hasRoom(65))
}

// The source removes by a pointer to the key.
//
// zig: terminal/hash_map.zig: HashMap removeByPtr
func TestMapRemoveIndex(t *testing.T) {
	m := testMap(64)
	for i := range uint32(10) {
		ok(t, m.put(i, 0))
	}
	eq(t, m.count(), 10)
	for i := range uint32(10) {
		idx, found := m.index(i)
		ok(t, found)
		m.removeIndex(idx)
	}
	eq(t, m.count(), 0)
}

// zig: terminal/hash_map.zig: HashMap removeByPtr 0 sized key
func TestMapRemoveIndexZero(t *testing.T) {
	m := testMap(64)
	ok(t, m.put(0, 0))
	eq(t, m.count(), 1)
	idx, found := m.index(0)
	ok(t, found)
	m.removeIndex(idx)
	eq(t, m.count(), 0)
}

// zig: terminal/hash_map.zig: HashMap repeat fetchRemove
func TestMapRepeatTake(t *testing.T) {
	m := newHashMap[struct{}](mapTypes{keySize: 8, keyAlign: 8, valSize: 0, valAlign: 1, maxLoad: fullLoad}.layoutForCapacity(64))
	for i := range uint32(4) {
		m.putNewAssumeCapacity(i, struct{}{})
	}
	for range 10 {
		_, found := m.take(3)
		ok(t, found)
		ok(t, m.put(3, struct{}{}))
	}
	for i := range uint32(4) {
		ok(t, m.get(i) != nil)
	}
}

// zig: terminal/hash_map.zig: OffsetHashMap maximum load leaves probe headroom
func TestMapHeadroom(t *testing.T) {
	const n = 16
	m := newHashMap[uint32](testMapTypes(80).layoutForSize(n))
	ok(t, m.capacity() > n)
	ok(t, m.maxLoad >= n)
	ok(t, m.maxLoad < m.capacity())
	for i := range uint32(n) {
		ok(t, m.put(i, i))
	}
	for range 100 {
		for i := range uint32(n) {
			ok(t, m.remove(i))
			ok(t, m.put(i, i))
		}
	}
	for i := range uint32(n) {
		mapEq(t, &m, i, i)
	}
}

// zig: terminal/hash_map.zig: layoutForCapacity no overflow for large capacity
func TestMapLayoutLarge(t *testing.T) {
	const large = 1 << 30
	l := mapTypes{keySize: 8, keyAlign: 8, valSize: 8, valAlign: 8, maxLoad: fullLoad}.layoutForCapacity(large)
	ok(t, l.totalSize >= large*16)
	ok(t, l.keysStart > 0)
	ok(t, l.valsStart > l.keysStart)
}
