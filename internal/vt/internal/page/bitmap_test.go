// Ported from Ghostty src/terminal/bitmap_allocator.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import "testing"

func findEq(t *testing.T, bitmaps []uint64, n int, wantIdx int, want ...uint64) {
	t.Helper()
	idx, found := findFreeChunks(bitmaps, n)
	eq(t, found, true)
	eq(t, idx, wantIdx)
	slicesEq(t, bitmaps, want...)
}

// zig: terminal/bitmap_allocator.zig: findFreeChunks single found
func TestFindFreeChunksSingleFound(t *testing.T) {
	findEq(t, []uint64{
		0b01111111_11111111_11111111_11111111_11111111_11111111_11110001_11111111,
	}, 2, 9,
		0b01111111_11111111_11111111_11111111_11111111_11111111_11110111_11111111)
}

// zig: terminal/bitmap_allocator.zig: findFreeChunks single not found
func TestFindFreeChunksSingleNotFound(t *testing.T) {
	_, found := findFreeChunks([]uint64{0b01111000_11111111_11111111_11111111_11111111_11111111_11111111_11111111}, 4)
	eq(t, found, false)
}

// zig: terminal/bitmap_allocator.zig: findFreeChunks multiple found
func TestFindFreeChunksMultipleFound(t *testing.T) {
	findEq(t, []uint64{
		0b01111000_11111111_11111111_11111111_11111111_11111111_11111111_10001111,
		0b01111111_11000001_11111111_11111111_11111111_11111111_11000001_11111111,
	}, 4, 73,
		0b01111000_11111111_11111111_11111111_11111111_11111111_11111111_10001111,
		0b01111111_11000001_11111111_11111111_11111111_11111111_11011111_11111111)
}

// zig: terminal/bitmap_allocator.zig: findFreeChunks exactly 64 chunks
func TestFindFreeChunksExactly64(t *testing.T) {
	findEq(t, []uint64{0}, 64, 0, ^uint64(0))
}

// zig: terminal/bitmap_allocator.zig: findFreeChunks larger than 64 chunks
func TestFindFreeChunksLarger(t *testing.T) {
	findEq(t, []uint64{0, 0}, 65, 0, ^uint64(0), 1)
}

// zig: terminal/bitmap_allocator.zig: findFreeChunks larger than 64 chunks not at beginning
func TestFindFreeChunksLargerNotAtBeginning(t *testing.T) {
	findEq(t, []uint64{
		0b00000000_11111111_11111111_11111111_11111111_11111111_11111111_11111111,
		0,
		0,
	}, 65, 56,
		^uint64(0),
		0b00000001_11111111_11111111_11111111_11111111_11111111_11111111_11111111,
		0)
}

// zig: terminal/bitmap_allocator.zig: findFreeChunks larger than 64 chunks exact
func TestFindFreeChunksLargerExact(t *testing.T) {
	findEq(t, []uint64{0, 0}, 128, 0, ^uint64(0), ^uint64(0))
}

// zig: terminal/bitmap_allocator.zig: BitmapAllocator layout
func TestBitmapLayout(t *testing.T) {
	// One bitmap, since the capacity is in bytes.
	eq(t, layoutBitmap(64*4, 4).bitmapCount, 1)
}

// zig: terminal/bitmap_allocator.zig: BitmapAllocator layout chunks region matches bitmap addressable bytes
func TestBitmapLayoutChunks(t *testing.T) {
	for _, chunk := range []int{1, 2, 4, 16, 32} {
		for _, capacity := range []int{1, chunk, chunk + 1, 48, 64, 512, 1024, 2048, 8192, 8193} {
			l := layoutBitmap(capacity, chunk)
			size := l.totalSize - l.chunksStart
			eq(t, size, l.bitmapCount*bitmapBits*chunk)
			a := newChunkAlloc[byte](l, chunk)
			eq(t, a.capacity(), size)
			ok(t, size >= capacity)
		}
	}
}

// The source checks the addresses, here slice would panic.
//
// zig: terminal/bitmap_allocator.zig: BitmapAllocator layout small capacity cannot alloc out of bounds
func TestBitmapSmallCapacity(t *testing.T) {
	a := newChunkAlloc[byte](layoutBitmap(48, 16), 16) // 3 chunks, the bitmap addresses 64
	count := 0
	for {
		s, found := a.alloc(16)
		if !found {
			break
		}
		b := a.slice(s)
		for i := range b {
			b[i] = 0xAA
		}
		count++
	}
	eq(t, count, bitmapBits)
}

// testBitmap makes an allocator with a capacity in bytes and chunks of n
// elements of size bytes.
func testBitmap[T any](capacity, n, size int) *chunkAlloc[T] {
	a := newChunkAlloc[T](layoutBitmap(capacity, n*size), n)
	return &a
}

func mustAlloc[T any](t *testing.T, a *chunkAlloc[T], n int) span {
	t.Helper()
	s, found := a.alloc(n)
	if !found {
		t.Fatal("no free chunks")
	}
	eq(t, int(s.n), n)
	eq(t, len(a.slice(s)), n)
	return s
}

// zig: terminal/bitmap_allocator.zig: BitmapAllocator alloc sequentially
func TestBitmapAllocSequentially(t *testing.T) {
	a := testBitmap[byte](64, 4, 1)
	s := mustAlloc(t, a, 1)
	a.slice(s)[0] = 'A'
	s2 := mustAlloc(t, a, 1)
	eq(t, s2.off, s.off+4) // the next chunk

	// The next allocation after a free gets the same chunk.
	a.free(s)
	eq(t, mustAlloc(t, a, 1), s)
}

// zig: terminal/bitmap_allocator.zig: BitmapAllocator alloc non-byte
func TestBitmapAllocNonByte(t *testing.T) {
	a := testBitmap[uint32](128, 1, 4)
	s := mustAlloc(t, a, 1)
	a.slice(s)[0] = 'A'
	s2 := mustAlloc(t, a, 1)
	eq(t, s2.off, s.off+1)
	a.free(s)
	eq(t, mustAlloc(t, a, 1), s)
}

// zig: terminal/bitmap_allocator.zig: BitmapAllocator alloc non-byte multi-chunk
func TestBitmapAllocNonByteMultiChunk(t *testing.T) {
	a := testBitmap[uint32](128, 4, 4)
	s := mustAlloc(t, a, 6)
	for i := range a.slice(s) {
		a.slice(s)[i] = 'A'
	}
	s2 := mustAlloc(t, a, 1)
	eq(t, s2.off, s.off+4*2)
	a.free(s)
	eq(t, mustAlloc(t, a, 1).off, s.off)
}

// zig: terminal/bitmap_allocator.zig: BitmapAllocator alloc large
func TestBitmapAllocLarge(t *testing.T) {
	a := testBitmap[byte](256, 2, 1)
	s := mustAlloc(t, a, 129)
	a.slice(s)[0] = 'A'
	a.free(s)
}

// zig: terminal/bitmap_allocator.zig: BitmapAllocator search hint skips full words
func TestBitmapSearchHint(t *testing.T) {
	a := testBitmap[byte](bitmapBits*3, 1, 1)
	eq(t, a.searchStart, 0)

	first := mustAlloc(t, a, 1)
	for range bitmapBits - 1 {
		mustAlloc(t, a, 1)
	}
	eq(t, a.searchStart, 1)

	// The first chunk of the second word.
	eq(t, mustAlloc(t, a, 1).off, first.off+bitmapBits)

	// A free lowers the hint.
	a.free(first)
	eq(t, a.searchStart, 0)
	eq(t, mustAlloc(t, a, 1), first)
}

// zig: terminal/bitmap_allocator.zig: BitmapAllocator search hint does not skip partial words
func TestBitmapSearchHintPartial(t *testing.T) {
	a := testBitmap[byte](bitmapBits*2, 1, 1)
	first := mustAlloc(t, a, 1)
	for range bitmapBits - 4 - 1 {
		mustAlloc(t, a, 1)
	}

	// 8 chunks do not fit in the rest of the first word, but the hint stays.
	eq(t, mustAlloc(t, a, 8).off, first.off+bitmapBits)
	eq(t, a.searchStart, 0)

	// 4 chunks fit exactly.
	eq(t, mustAlloc(t, a, 4).off, first.off+bitmapBits-4)
	eq(t, a.searchStart, 1)
}

// allocAndFree allocates the sizes, checks that no allocation changes the
// others, and frees them in the order given.
func allocAndFree(t *testing.T, words int, sizes []int, order []int) {
	t.Helper()
	a := testBitmap[byte](bitmapBits*words, 1, 1)
	var spans []span
	check := func() {
		t.Helper()
		for i, s := range spans {
			for _, b := range a.slice(s) {
				eq(t, b, byte(0x11*(i+1)))
			}
		}
	}
	for i, n := range sizes {
		s := mustAlloc(t, a, n)
		spans = append(spans, s)
		for j := range a.slice(s) {
			a.slice(s)[j] = byte(0x11 * (i + 1))
		}
		check()
	}
	for _, i := range order {
		ok(t, a.isAllocated(spans[i]))
		a.free(spans[i])
		ok(t, !a.isAllocated(spans[i]))
	}
	slicesEq(t, a.bitmap, make([]uint64, words)...)
}

// zig: terminal/bitmap_allocator.zig: BitmapAllocator alloc and free one bitmap
func TestBitmapAllocFreeOne(t *testing.T) { allocAndFree(t, 3, []int{64}, []int{0}) }

// zig: terminal/bitmap_allocator.zig: BitmapAllocator alloc and free half bitmap
func TestBitmapAllocFreeHalf(t *testing.T) { allocAndFree(t, 3, []int{32}, []int{0}) }

// zig: terminal/bitmap_allocator.zig: BitmapAllocator alloc and free two half bitmaps
func TestBitmapAllocFreeTwoHalf(t *testing.T) { allocAndFree(t, 3, []int{32, 32}, []int{1, 0}) }

// zig: terminal/bitmap_allocator.zig: BitmapAllocator alloc and free 1.5 bitmaps
func TestBitmapAllocFree15(t *testing.T) { allocAndFree(t, 3, []int{96}, []int{0}) }

// zig: terminal/bitmap_allocator.zig: BitmapAllocator alloc and free two 1.5 bitmaps
func TestBitmapAllocFreeTwo15(t *testing.T) { allocAndFree(t, 3, []int{96, 96}, []int{1, 0}) }

// zig: terminal/bitmap_allocator.zig: BitmapAllocator alloc and free 1.5 bitmaps offset by 0.75
func TestBitmapAllocFree15Offset(t *testing.T) { allocAndFree(t, 3, []int{48, 96}, []int{1, 0}) }

// zig: terminal/bitmap_allocator.zig: BitmapAllocator alloc and free three 0.75 bitmaps
func TestBitmapAllocFreeThree075(t *testing.T) {
	allocAndFree(t, 3, []int{48, 48, 48}, []int{1, 0, 2})
}

// zig: terminal/bitmap_allocator.zig: BitmapAllocator alloc and free two 1.5 bitmaps offset 0.75
func TestBitmapAllocFreeTwo15Offset(t *testing.T) {
	allocAndFree(t, 4, []int{48, 96, 96}, []int{1, 0, 2})
}

// zig: terminal/bitmap_allocator.zig: BitmapAllocator bytesRequired
func TestBitmapBytesRequired(t *testing.T) {
	// 16 byte chunks, as for graphemes.
	eq(t, bytesRequired(1, 1, 16), 16)
	eq(t, bytesRequired(16, 1, 16), 16)
	eq(t, bytesRequired(17, 1, 16), 32)
	eq(t, bytesRequired(1, 4, 16), 16)
	eq(t, bytesRequired(4, 4, 16), 16)
	eq(t, bytesRequired(5, 4, 16), 32)
	eq(t, bytesRequired(6, 4, 16), 32)

	// 4 byte chunks.
	eq(t, bytesRequired(1, 1, 4), 4)
	eq(t, bytesRequired(4, 1, 4), 4)
	eq(t, bytesRequired(5, 1, 4), 8)
	eq(t, bytesRequired(1, 4, 4), 4)
	eq(t, bytesRequired(2, 4, 4), 8)

	// 32 byte chunks, as for strings.
	eq(t, bytesRequired(1, 1, 32), 32)
	eq(t, bytesRequired(32, 1, 32), 32)
	eq(t, bytesRequired(33, 1, 32), 64)
}
