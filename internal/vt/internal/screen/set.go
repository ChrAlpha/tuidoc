// Ported from Ghostty src/terminal/ScreenSet.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package screen

// Key is a screen of a [Set].
type Key uint8

// Screens.
const (
	Primary Key = iota
	Alternate
	keyCount
)

// Set is the screens of a terminal. The primary screen always exists, others
// when they are used.
type Set struct {
	activeKey   Key
	active      *Screen
	all         [keyCount]*Screen
	generations [keyCount]uint
}

// NewSet returns a set with a primary screen, which is active.
func NewSet(o Options) *Set {
	s := New(o)
	return &Set{active: s, all: [keyCount]*Screen{Primary: s}}
}

// ActiveKey returns which screen is active.
func (s *Set) ActiveKey() Key { return s.activeKey }

// Active returns the active screen.
func (s *Set) Active() *Screen { return s.active }

// Get returns a screen, or nil if it does not exist.
func (s *Set) Get(k Key) *Screen { return s.all[k] }

// Generation changes when a screen is removed, so that what belongs to it can be
// told apart from what belongs to a new one.
func (s *Set) Generation(k Key) uint { return s.generations[k] }

// GetInit returns a screen. It creates it if it does not exist.
func (s *Set) GetInit(k Key, o Options) *Screen {
	if s.all[k] == nil {
		s.all[k] = New(o)
	}
	return s.all[k]
}

// Remove removes a screen. It must not be the primary one.
func (s *Set) Remove(k Key) {
	assert(k != Primary)
	if s.all[k] != nil {
		s.generations[k]++
		s.all[k] = nil
	}
}

// Switch makes a screen active. It must exist.
func (s *Set) Switch(k Key) {
	assert(s.all[k] != nil)
	s.activeKey = k
	s.active = s.all[k]
}

// Replace installs scr into slot k, updating the active pointer if k is active.
func (s *Set) Replace(k Key, scr *Screen) {
	assert(scr != nil)
	s.all[k] = scr
	if s.activeKey == k {
		s.active = scr
	}
}
