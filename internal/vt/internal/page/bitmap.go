// Ported from Ghostty src/terminal/bitmap_allocator.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import "math/bits"

const bitmapBits = 64

// bitmapAlloc hands out chunks of a fixed buffer. It is not aware of the
// buffer itself, see chunkAlloc.
//
// It is susceptible to fragmentation, so the chunks should be large enough to
// cover most allocations.
type bitmapAlloc struct {
	// Each bit is a chunk. 0 means that it is free and 1 that it is used, so
	// the zero value is free.
	bitmap []uint64

	// searchStart is the lowest word that may contain a free bit. The words
	// below are full.
	searchStart int
}

// alloc returns the index of the first of n sequential chunks.
func (a *bitmapAlloc) alloc(n int) (idx int, ok bool) {
	// No free span can start in or cross the words below searchStart.
	start := min(a.searchStart, len(a.bitmap))
	rel, ok := findFreeChunks(a.bitmap[start:], n)
	if !ok {
		return 0, false
	}

	// Skip the words that this filled.
	a.searchStart = start
	for a.searchStart < len(a.bitmap) && a.bitmap[a.searchStart] == ^uint64(0) {
		a.searchStart++
	}
	return start*bitmapBits + rel, true
}

func (a *bitmapAlloc) free(idx, n int) {
	// The freed word gains free bits, so searches must not skip it.
	a.searchStart = min(a.searchStart, idx/bitmapBits)

	i := idx / bitmapBits
	rem := n

	// The bits in the first word.
	bit := idx % bitmapBits
	first := min(rem, bitmapBits-bit)
	a.bitmap[i] &^= ^uint64(0) >> (bitmapBits - first) << bit
	rem -= first

	// Full words.
	for i++; rem > bitmapBits; i++ {
		a.bitmap[i] = 0
		rem -= bitmapBits
	}

	// The bits in the last word.
	if rem > 0 {
		a.bitmap[i] &^= ^uint64(0) >> (bitmapBits - rem)
	}
}

func (a *bitmapAlloc) usedChunks() int {
	n := 0
	for _, w := range a.bitmap {
		n += bits.OnesCount64(w)
	}
	return n
}

// span is a part of the buffer of a chunkAlloc, in elements.
type span struct{ off, n uint32 }

// chunkAlloc allocates from a fixed buffer. chunkLen is the number of elements
// in a chunk, the smallest unit that is allocated.
type chunkAlloc[T any] struct {
	bitmapAlloc
	buf      []T
	chunkLen int
}

func newChunkAlloc[T any](l bitmapLayout, chunkLen int) chunkAlloc[T] {
	return recycleChunkAlloc(chunkAlloc[T]{}, l, chunkLen)
}

// recycleChunkAlloc is like newChunkAlloc and reuses the memory of another
// allocator.
func recycleChunkAlloc[T any](a chunkAlloc[T], l bitmapLayout, chunkLen int) chunkAlloc[T] {
	return chunkAlloc[T]{
		bitmapAlloc: bitmapAlloc{bitmap: zeroed(a.bitmap, l.bitmapCount)},
		buf:         zeroed(a.buf, l.bitmapCount*bitmapBits*chunkLen),
		chunkLen:    chunkLen,
	}
}

// alloc allocates n elements, n must not be 0. The elements are not cleared.
func (a *chunkAlloc[T]) alloc(n int) (span, bool) {
	assert(n > 0)
	idx, ok := a.bitmapAlloc.alloc((n + a.chunkLen - 1) / a.chunkLen)
	if !ok {
		return span{}, false
	}
	return span{uint32(idx * a.chunkLen), uint32(n)}, true
}

func (a *chunkAlloc[T]) free(s span) {
	a.bitmapAlloc.free(a.chunks(s))
}

// chunks returns the first chunk and the number of chunks of s.
func (a *chunkAlloc[T]) chunks(s span) (idx, n int) {
	assert(int(s.off)%a.chunkLen == 0)
	return int(s.off) / a.chunkLen, (int(s.n) + a.chunkLen - 1) / a.chunkLen
}

// slice returns the elements of s. It is only valid until the span is freed.
func (a *chunkAlloc[T]) slice(s span) []T {
	return a.buf[s.off : s.off+s.n : s.off+s.n]
}

// capacity returns the number of elements.
func (a *chunkAlloc[T]) capacity() int { return len(a.bitmap) * bitmapBits * a.chunkLen }

// used returns the number of elements in chunks that are in use.
func (a *chunkAlloc[T]) used() int { return a.usedChunks() * a.chunkLen }

func (a *chunkAlloc[T]) isAllocated(s span) bool {
	idx, n := a.chunks(s)
	for i := idx; i < idx+n; i++ {
		if a.bitmap[i/bitmapBits]&(1<<(i%bitmapBits)) == 0 {
			return false
		}
	}
	return true
}

func (a *chunkAlloc[T]) clone() chunkAlloc[T] {
	c := *a
	c.bitmap = append([]uint64(nil), a.bitmap...)
	c.buf = append([]T(nil), a.buf...)
	return c
}

// bytesRequired returns the bytes used to allocate n elements of elemSize
// bytes in chunks of chunkBytes.
func bytesRequired(n, elemSize, chunkBytes int) int {
	return alignForward(n*elemSize, chunkBytes)
}

// bitmapLayout is the layout of an allocator in the memory of a page of the
// source.
type bitmapLayout struct {
	totalSize   int
	bitmapCount int
	chunksStart int
}

// layoutBitmap returns the layout for at least capacity bytes in chunks of
// chunkBytes, which must be a power of two.
func layoutBitmap(capacity, chunkBytes int) bitmapLayout {
	// The chunks are rounded up to full words, so that there is no word that
	// is used in part.
	chunks := alignForward(alignForward(capacity, chunkBytes)/chunkBytes, bitmapBits)
	count := chunks / bitmapBits
	start := count * 8
	return bitmapLayout{
		totalSize:   start + chunks*chunkBytes,
		bitmapCount: count,
		chunksStart: start,
	}
}

// findFreeChunks finds n sequential free chunks, marks them as used, and
// returns the index of the first.
func findFreeChunks(bitmaps []uint64, n int) (idx int, ok bool) {
	if n > bitmapBits {
		return findFreeWords(bitmaps, n)
	}
	for i, w := range bitmaps {
		// Shift the inverted word over itself, so that the bits left are the
		// starts of n sequential free chunks.
		free := ^w
		shifted := free
		for s := 1; s < n; s++ {
			shifted &= free >> s
		}
		if shifted == 0 {
			continue
		}
		bit := bits.TrailingZeros64(shifted)
		bitmaps[i] |= ^uint64(0) >> (bitmapBits - n) << bit
		return i*bitmapBits + bit, true
	}
	return 0, false
}

func findFreeWords(bitmaps []uint64, n int) (idx int, ok bool) {
search:
	for i := 0; i < len(bitmaps); {
		// The chunks available at the end of this word.
		prefix := bits.LeadingZeros64(bitmaps[i])
		if prefix == 0 {
			i++
			continue
		}
		start := i
		startBit := bitmapBits - prefix

		rem := n - prefix
		for i++; rem > bitmapBits; i++ {
			if i >= len(bitmaps) {
				return 0, false
			}
			// More than a word is needed and this one is not empty, try again
			// from here.
			if bitmaps[i] != 0 {
				continue search
			}
			rem -= bitmapBits
		}

		// The source reads past the bitmap here.
		if i >= len(bitmaps) {
			return 0, false
		}

		// Not enough free chunks at the start of the last word.
		if bits.TrailingZeros64(bitmaps[i]) < rem {
			continue
		}

		suffix := (n - prefix) % bitmapBits
		bitmaps[start] |= ^uint64(0) >> startBit << startBit
		full := (n - prefix - suffix) / bitmapBits
		for j := range full {
			bitmaps[start+1+j] = ^uint64(0)
		}
		if suffix > 0 {
			bitmaps[i] |= ^uint64(0) >> (bitmapBits - suffix)
		}
		return start*bitmapBits + startBit, true
	}
	return 0, false
}
