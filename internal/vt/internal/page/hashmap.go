// Ported from Ghostty src/terminal/hash_map.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import "math/bits"

// fullLoad lets every slot of a hashMap be occupied. Maps with many removals
// should use a lower value to bound the length of probes.
const fullLoad = 100

// hashMap is a map with a fixed capacity: open addressing with linear probing
// and backward-shift deletion.
//
// Pointers to values are invalidated by removals.
type hashMap[V any] struct {
	// Per slot: 0 if it is free, or 0x80 and the highest 7 bits of the hash.
	metadata []uint8
	keys     []uint32
	values   []V
	size     uint32
	maxLoad  uint32

	// hashFunc replaces the hash function in tests.
	hashFunc func(uint32) uint64
}

func newHashMap[V any](l mapLayout) hashMap[V] {
	return recycleHashMap(hashMap[V]{}, l)
}

// recycleHashMap is like newHashMap and reuses the memory of another map.
func recycleHashMap[V any](m hashMap[V], l mapLayout) hashMap[V] {
	return hashMap[V]{
		metadata: zeroed(m.metadata, int(l.capacity)),
		keys:     zeroed(m.keys, int(l.capacity)),
		values:   zeroed(m.values, int(l.capacity)),
		maxLoad:  l.maxLoad,
	}
}

func (m *hashMap[V]) hash(key uint32) uint64 {
	if m.hashFunc != nil {
		return m.hashFunc(key)
	}
	// The hash of the source for WebAssembly. The order of entries is not
	// observable, so there is no need for the one of other targets.
	x := uint64(key)
	x ^= x >> 33
	x *= 0xff51afd7ed558ccd
	x ^= x >> 33
	x *= 0xc4ceb9fe1a85ec53
	x ^= x >> 33
	return x
}

func fingerprint(hash uint64) uint8 { return 0x80 | uint8(hash>>57) }

func (m *hashMap[V]) capacity() uint32 { return uint32(len(m.metadata)) }

func (m *hashMap[V]) count() uint32 { return m.size }

func (m *hashMap[V]) clear() {
	clear(m.metadata)
	m.size = 0
}

func (m *hashMap[V]) clone() hashMap[V] {
	c := *m
	c.metadata = append([]uint8(nil), m.metadata...)
	c.keys = append([]uint32(nil), m.keys...)
	c.values = append([]V(nil), m.values...)
	return c
}

// hasRoom reports whether n more entries fit.
func (m *hashMap[V]) hasRoom(n uint32) bool { return n <= m.maxLoad-m.size }

// index returns the slot of key.
func (m *hashMap[V]) index(key uint32) (uint32, bool) {
	if m.size == 0 {
		return 0, false
	}
	idx, found := m.probe(key)
	return idx, found
}

// probe returns the slot of key, or the slot where it would be inserted if
// there is a free one. The map must have slots.
func (m *hashMap[V]) probe(key uint32) (idx uint32, found bool) {
	hash := m.hash(key)
	mask := m.capacity() - 1
	fp := fingerprint(hash)
	idx = uint32(hash) & mask
	// Do not loop forever when there are no free slots.
	for limit := m.capacity(); m.metadata[idx] != 0 && limit != 0; limit-- {
		if m.metadata[idx] == fp && m.keys[idx] == key {
			return idx, true
		}
		idx = (idx + 1) & mask
	}
	return idx, false
}

// get returns the value of key, or nil.
func (m *hashMap[V]) get(key uint32) *V {
	idx, ok := m.index(key)
	if !ok {
		return nil
	}
	return &m.values[idx]
}

// getOrPut returns the value of key. If it was not found, it is added and the
// caller must set its value. It returns nil if the map is full.
func (m *hashMap[V]) getOrPut(key uint32) (v *V, found bool) {
	if !m.hasRoom(1) {
		v = m.get(key)
		return v, v != nil
	}
	idx, found := m.probe(key)
	if !found {
		// The probe must have ended at a free slot, otherwise this would
		// overwrite an entry.
		assert(m.metadata[idx] == 0)
		m.metadata[idx] = fingerprint(m.hash(key))
		m.keys[idx] = key
		m.size++
	}
	return &m.values[idx], found
}

// put sets the value of key. It reports false if the map is full.
func (m *hashMap[V]) put(key uint32, value V) bool {
	v, _ := m.getOrPut(key)
	if v == nil {
		return false
	}
	*v = value
	return true
}

// putNew adds a key that must not be in the map. It reports false if the map
// is full.
func (m *hashMap[V]) putNew(key uint32, value V) bool {
	if !m.hasRoom(1) {
		_, found := m.index(key)
		assert(!found)
		return false
	}
	m.putNewAssumeCapacity(key, value)
	return true
}

// putNewAssumeCapacity adds a key that must not be in the map, which must have
// a free slot. The load is not checked.
func (m *hashMap[V]) putNewAssumeCapacity(key uint32, value V) {
	// A free slot must exist for the probe to terminate.
	assert(m.size < m.capacity())
	idx, found := m.probe(key)
	assert(!found)
	m.metadata[idx] = fingerprint(m.hash(key))
	m.keys[idx] = key
	m.values[idx] = value
	m.size++
}

// remove removes key and reports whether it was in the map.
func (m *hashMap[V]) remove(key uint32) bool {
	idx, ok := m.index(key)
	if ok {
		m.removeIndex(idx)
	}
	return ok
}

// take removes key and returns its value.
func (m *hashMap[V]) take(key uint32) (v V, ok bool) {
	idx, ok := m.index(key)
	if ok {
		v = m.values[idx]
		m.removeIndex(idx)
	}
	return v, ok
}

// removeIndex restores the map to the state it would be in if the key had
// never been inserted: entries whose probe passes over the hole are moved into
// it, until a free slot is found. Knuth vol. 3, section 6.4, algorithm R.
func (m *hashMap[V]) removeIndex(idx uint32) {
	mask := m.capacity() - 1
	hole, j := idx, idx
	// A full map has no free slot, so go at most around once. The hole only
	// moves to slots that were visited.
	for range mask {
		j = (j + 1) & mask
		if m.metadata[j] == 0 {
			break
		}
		// The entry can move only if the hole is on its probe path,
		// cyclically in [home, j).
		home := uint32(m.hash(m.keys[j])) & mask
		if (hole-home)&mask < (j-home)&mask {
			m.metadata[hole] = m.metadata[j]
			m.keys[hole] = m.keys[j]
			m.values[hole] = m.values[j]
			hole = j
		}
	}
	m.metadata[hole] = 0
	m.size--
}

// mapLayout is the layout of a map in the memory of a page of the source.
type mapLayout struct {
	totalSize int
	keysStart int
	valsStart int
	capacity  uint32
	maxLoad   uint32
}

// mapTypes are the sizes of the types of a map in the source, in bytes.
type mapTypes struct {
	keySize, keyAlign int
	valSize, valAlign int
	maxLoad           int // in percent
}

// baseAlign is the alignment of the start. The header is an uint32.
func (t mapTypes) baseAlign() int { return max(4, t.keyAlign, t.valAlign) }

// layoutForCapacity returns the layout for a number of slots, which must be 0
// or a power of two.
func (t mapTypes) layoutForCapacity(capacity uint32) mapLayout {
	assert(capacity&(capacity-1) == 0)
	n := int(capacity)
	metaEnd := 4 + n
	keysStart := alignForward(metaEnd, t.keyAlign)
	valsStart := alignForward(keysStart+n*t.keySize, t.valAlign)
	return mapLayout{
		totalSize: alignForward(valsStart+n*t.valSize, t.baseAlign()),
		keysStart: keysStart,
		valsStart: valsStart,
		capacity:  capacity,
		maxLoad:   uint32(uint64(capacity) * uint64(t.maxLoad) / 100),
	}
}

// layoutForSize returns the layout for at least size entries.
func (t mapTypes) layoutForSize(size uint32) mapLayout {
	if size == 0 {
		return t.layoutForCapacity(0)
	}
	minimum := (uint64(size)*100 + uint64(t.maxLoad) - 1) / uint64(t.maxLoad)
	if minimum > 1<<31 {
		return t.layoutForCapacity(1 << 31)
	}
	return t.layoutForCapacity(uint32(1) << bits.Len64(minimum-1))
}
