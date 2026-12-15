// Ported from Ghostty src/terminal/modes.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

// Package mode has the modes of a terminal.
package mode

import (
	"slices"
	"strconv"
)

// Mode is a mode that can be set. The order is the one of the source.
type Mode uint8

// ANSI modes.
const (
	DisableKeyboard Mode = iota // KAM
	Insert
	SendReceive // SRM
	Linefeed

	// DEC modes.
	CursorKeys // DECCKM
	Columns132
	SlowScroll
	ReverseColors
	Origin
	Wraparound
	Autorepeat
	MouseEventX10
	CursorBlinking
	CursorVisible
	EnableMode3
	ReverseWrap
	AltScreenLegacy
	KeypadKeys
	BackarrowKey // DECBKM: backspace sends 0x08, and 0x7F if it is not set
	EnableLeftAndRightMargin
	MouseEventNormal
	MouseEventButton
	MouseEventAny
	FocusEvent
	MouseFormatUTF8
	MouseFormatSGR
	MouseAlternateScroll
	MouseFormatURXVT
	MouseFormatSGRPixels
	IgnoreKeypadWithNumlock
	AltEscPrefix
	AltSendsEscape
	ReverseWrapExtended
	AltScreen
	SaveCursor
	AltScreenSaveCursorClearEnter
	BracketedPaste
	SynchronizedOutput
	GraphemeCluster
	ReportColorScheme
	ReportVisibility
	InBandSizeReports

	count
)

// All yields all modes.
func All(yield func(Mode) bool) {
	for m := range count {
		if !yield(m) {
			return
		}
	}
}

type entry struct {
	value uint16
	flags uint8
}

const (
	ansi = 1 << iota
	on   // set by default

	// fixed modes have side effects or mirror other state, so their default
	// can not be configured by just changing the bit.
	fixed
)

var entries = [count]entry{
	DisableKeyboard:               {2, ansi},
	Insert:                        {4, ansi},
	SendReceive:                   {12, ansi | on},
	Linefeed:                      {20, ansi},
	CursorKeys:                    {1, 0},
	Columns132:                    {3, fixed},
	SlowScroll:                    {4, 0},
	ReverseColors:                 {5, 0},
	Origin:                        {6, fixed},
	Wraparound:                    {7, on},
	Autorepeat:                    {8, 0},
	MouseEventX10:                 {9, fixed},
	CursorBlinking:                {12, fixed},
	CursorVisible:                 {25, on},
	EnableMode3:                   {40, 0},
	ReverseWrap:                   {45, 0},
	AltScreenLegacy:               {47, fixed},
	KeypadKeys:                    {66, 0},
	BackarrowKey:                  {67, 0},
	EnableLeftAndRightMargin:      {69, fixed},
	MouseEventNormal:              {1000, fixed},
	MouseEventButton:              {1002, fixed},
	MouseEventAny:                 {1003, fixed},
	FocusEvent:                    {1004, 0},
	MouseFormatUTF8:               {1005, fixed},
	MouseFormatSGR:                {1006, fixed},
	MouseAlternateScroll:          {1007, on},
	MouseFormatURXVT:              {1015, fixed},
	MouseFormatSGRPixels:          {1016, fixed},
	IgnoreKeypadWithNumlock:       {1035, on},
	AltEscPrefix:                  {1036, on},
	AltSendsEscape:                {1039, 0},
	ReverseWrapExtended:           {1045, 0},
	AltScreen:                     {1047, fixed},
	SaveCursor:                    {1048, fixed},
	AltScreenSaveCursorClearEnter: {1049, fixed},
	BracketedPaste:                {2004, 0},
	SynchronizedOutput:            {2026, fixed},
	GraphemeCluster:               {2027, 0},
	ReportColorScheme:             {2031, 0},
	ReportVisibility:              {2033, fixed},
	InBandSizeReports:             {2048, 0},
}

// Value returns the number of the mode.
func (m Mode) Value() uint16 { return entries[m].value }

// ANSI reports whether it is an ANSI mode, and not a DEC mode. They are
// numbered separately.
func (m Mode) ANSI() bool { return entries[m].flags&ansi != 0 }

// DefaultConfigurable reports whether [State.SetDefault] is enough to change
// the default of the mode.
func (m Mode) DefaultConfigurable() bool { return entries[m].flags&fixed == 0 }

// byValue has the modes sorted by value, for DEC and ANSI. The entries are
// already sorted.
var byValue = func() (t [2][]Mode) {
	for m := range count {
		i := 0
		if m.ANSI() {
			i = 1
		}
		t[i] = append(t[i], m)
	}
	return t
}()

// FromInt returns the mode with a number.
func FromInt(v uint16, ansi bool) (_ Mode, ok bool) {
	s := byValue[0]
	if ansi {
		s = byValue[1]
	}
	i, ok := slices.BinarySearchFunc(s, v, func(m Mode, v uint16) int {
		return int(m.Value()) - int(v)
	})
	if !ok {
		return 0, false
	}
	return s[i], true
}

// Set is a set of modes.
type Set uint64

// Has reports whether a mode is in the set.
func (s Set) Has(m Mode) bool { return s&(1<<m) != 0 }

func (s *Set) put(m Mode, v bool) {
	*s &^= 1 << m
	if v {
		*s |= 1 << m
	}
}

// Defaults are the modes that are set by default.
var Defaults = func() (s Set) {
	for m := range count {
		s.put(m, entries[m].flags&on != 0)
	}
	return s
}()

// State is the value of every mode. Use [NewState].
type State struct {
	// Values are the modes that are set.
	Values Set

	// Saved are the saved values. Each mode is saved only once, like in other
	// terminals, so that programs can not make it large.
	Saved Set

	// Default are the values after a reset.
	Default Set
}

// NewState returns the default state.
func NewState() State { return State{Defaults, Defaults, Defaults} }

// Reset sets the modes to their defaults and forgets the saved values.
func (s *State) Reset() {
	s.Values = s.Default
	s.Saved = Defaults
}

// Set changes a mode.
func (s *State) Set(m Mode, v bool) { s.Values.put(m, v) }

// SetDefault changes a mode, also after a reset.
func (s *State) SetDefault(m Mode, v bool) {
	s.Values.put(m, v)
	s.Default.put(m, v)
}

// Get returns a mode.
func (s *State) Get(m Mode) bool { return s.Values.Has(m) }

// GetDefault returns the value of a mode after a reset.
func (s *State) GetDefault(m Mode) bool { return s.Default.Has(m) }

// Save saves a mode for [State.Restore].
func (s *State) Save(m Mode) { s.Saved.put(m, s.Values.Has(m)) }

// Restore changes a mode to the value that was saved last, and returns it.
func (s *State) Restore(m Mode) bool {
	v := s.Saved.Has(m)
	s.Values.put(m, v)
	return v
}

// Tag identifies a mode in a request. It may not exist.
type Tag struct {
	Value uint16
	ANSI  bool
}

// Tag returns the tag of a mode.
func (m Mode) Tag() Tag { return Tag{m.Value(), m.ANSI()} }

// ReportState is the state in a report.
type ReportState uint8

// States.
const (
	NotRecognized ReportState = iota
	IsSet
	IsReset
	PermanentlySet
	PermanentlyReset
)

// Report is a DECRPM report.
type Report struct {
	Tag   Tag
	State ReportState
}

// Report returns the report for a tag.
func (s *State) Report(t Tag) Report {
	if t.ANSI {
		// GATM, SRTM, VEM, HEM, PUM, FEAM, FETM, MATM, TTM, SATM, TSM and EBM.
		// Like in xterm they can not be set, which is different from unknown.
		switch t.Value {
		case 1, 5, 7, 10, 11, 13, 14, 15, 16, 17, 18, 19:
			return Report{t, PermanentlyReset}
		}
	} else if t.Value == 117 {
		// DECECM: erasing uses the background of the cursor, and this can not
		// be changed.
		return Report{t, PermanentlyReset}
	}
	m, ok := FromInt(t.Value, t.ANSI)
	switch {
	case !ok:
		return Report{t, NotRecognized}
	case s.Get(m):
		return Report{t, IsSet}
	}
	return Report{t, IsReset}
}

// Append appends the control sequence of the report.
func (r Report) Append(b []byte) []byte {
	b = append(b, "\x1b["...)
	if !r.Tag.ANSI {
		b = append(b, '?')
	}
	b = strconv.AppendUint(b, uint64(r.Tag.Value), 10)
	b = append(b, ';', '0'+byte(r.State), '$', 'y')
	return b
}
