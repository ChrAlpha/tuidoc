// Ported from Ghostty src/terminal/hyperlink.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package page

import (
	"encoding/binary"
	"math/bits"
)

// HyperlinkID identifies a hyperlink in a page. 0 is no hyperlink.
type HyperlinkID = uint16

// Hyperlink is a decoded hyperlink.
type Hyperlink struct {
	// Explicit says that the ID was given by the program. Otherwise Implicit
	// is the ID, from a counter of the screen.
	Explicit bool
	ID       string
	Implicit uint32

	URI string
}

// HyperlinkEntry is a hyperlink in the memory of a page. Its strings are
// returned by [Page.Hyperlink].
type HyperlinkEntry struct {
	explicit bool
	id       span
	implicit uint32
	uri      span
}

// dupe copies the strings from one page to another.
func (e HyperlinkEntry) dupe(src, dst *Page) (HyperlinkEntry, bool) {
	if src == dst {
		return e, true
	}
	uri, ok := dst.addString(src.strings.slice(e.uri))
	if !ok {
		return HyperlinkEntry{}, false
	}
	if e.explicit {
		id, ok := dst.addString(src.strings.slice(e.id))
		if !ok {
			dst.strings.free(uri)
			return HyperlinkEntry{}, false
		}
		e.id = id
	}
	e.uri = uri
	return e, true
}

func (e HyperlinkEntry) free(p *Page) {
	if e.explicit && e.id.n > 0 {
		p.strings.free(e.id)
	}
	if e.uri.n > 0 {
		p.strings.free(e.uri)
	}
}

func (e HyperlinkEntry) hash(p *Page) uint64 {
	var h uint64
	if e.explicit {
		h = hashBytes(1, p.strings.slice(e.id))
	} else {
		h = hashMix(uint64(e.implicit), 2)
	}
	return hashBytes(h, p.strings.slice(e.uri))
}

// hashBytes hashes b with a seed. The source uses Wyhash. The order in the set
// is not observable, so any good hash works.
func hashBytes(h uint64, b []byte) uint64 {
	n := uint64(len(b))
	for len(b) >= 8 {
		h = hashMix(h, binary.LittleEndian.Uint64(b))
		b = b[8:]
	}
	var last [8]byte
	copy(last[:], b)
	h = hashMix(h, binary.LittleEndian.Uint64(last[:]))
	return hashMix(h, n)
}

func hashMix(h, v uint64) uint64 {
	hi, lo := bits.Mul64(h^0xa0761d6478bd642f, v^0xe7037ed1a0b428db)
	return hi ^ lo ^ bits.RotateLeft64(h, 23)
}

// hyperlinkContext has the page of the strings in the set, and the page of the
// strings of values that are passed, which can be a different one.
type hyperlinkContext struct{ page, src *Page }

func (c hyperlinkContext) hash(e HyperlinkEntry) uint64 { return e.hash(c.src) }

func (c hyperlinkContext) eql(a, b HyperlinkEntry) bool {
	if a.explicit != b.explicit {
		return false
	}
	if a.explicit {
		if string(c.src.strings.slice(a.id)) != string(c.page.strings.slice(b.id)) {
			return false
		}
	} else if a.implicit != b.implicit {
		return false
	}
	return string(c.src.strings.slice(a.uri)) == string(c.page.strings.slice(b.uri))
}

func (c hyperlinkContext) deleted(e HyperlinkEntry) { e.free(c.page) }

// HyperlinkSet are the hyperlinks of a page.
type HyperlinkSet = Set[HyperlinkEntry, HyperlinkID, hyperlinkContext]

const hyperlinkItemSize = 48

var hyperlinkSetTypes = setTypes{idSize: 2, itemSize: hyperlinkItemSize, itemAlign: 8}

// The keys of the source are offsets of cells, and the values IDs.
var hyperlinkMapTypes = mapTypes{keySize: 4, keyAlign: 4, valSize: 2, valAlign: 2, maxLoad: 80}
