package mode

import "testing"

// The tests in this file are not from Ghostty.

func TestDefaults(t *testing.T) {
	want := map[Mode]bool{
		SendReceive: true, Wraparound: true, CursorVisible: true,
		MouseAlternateScroll: true, IgnoreKeypadWithNumlock: true, AltEscPrefix: true,
	}
	s := NewState()
	for m := range count {
		eq(t, s.Get(m), want[m])
		eq(t, s.GetDefault(m), want[m])
		// The saved values start as the defaults, not as false.
		eq(t, s.Restore(m), want[m])
		tag := m.Tag()
		eq(t, fromInt(tag.Value, tag.ANSI), int(m))
	}
}

func TestResetSaved(t *testing.T) {
	s := NewState()
	s.SetDefault(GraphemeCluster, true)
	s.Set(Origin, true)
	s.Save(Origin)
	s.Save(GraphemeCluster)
	s.Reset()
	eq(t, s.Get(Origin), false)
	eq(t, s.Get(GraphemeCluster), true)
	// The saved values are those of a new state, not the configured defaults.
	eq(t, s.Restore(Origin), false)
	eq(t, s.Restore(GraphemeCluster), false)
}

// TestFixed lists the modes whose default can not be configured.
func TestFixed(t *testing.T) {
	want := map[Mode]bool{
		Columns132: true, Origin: true, MouseEventX10: true, CursorBlinking: true,
		AltScreenLegacy: true, EnableLeftAndRightMargin: true, MouseEventNormal: true,
		MouseEventButton: true, MouseEventAny: true, MouseFormatUTF8: true,
		MouseFormatSGR: true, MouseFormatURXVT: true, MouseFormatSGRPixels: true,
		AltScreen: true, SaveCursor: true, AltScreenSaveCursorClearEnter: true,
		SynchronizedOutput: true, ReportVisibility: true,
	}
	for m := range count {
		eq(t, m.DefaultConfigurable(), !want[m])
	}
}

// TestValues has the table of the source, in its order.
func TestValues(t *testing.T) {
	want := []struct {
		value    uint16
		ansi, on bool
	}{
		{2, true, false},     // disable_keyboard
		{4, true, false},     // insert
		{12, true, true},     // send_receive_mode
		{20, true, false},    // linefeed
		{1, false, false},    // cursor_keys
		{3, false, false},    // 132_column
		{4, false, false},    // slow_scroll
		{5, false, false},    // reverse_colors
		{6, false, false},    // origin
		{7, false, true},     // wraparound
		{8, false, false},    // autorepeat
		{9, false, false},    // mouse_event_x10
		{12, false, false},   // cursor_blinking
		{25, false, true},    // cursor_visible
		{40, false, false},   // enable_mode_3
		{45, false, false},   // reverse_wrap
		{47, false, false},   // alt_screen_legacy
		{66, false, false},   // keypad_keys
		{67, false, false},   // backarrow_key_mode
		{69, false, false},   // enable_left_and_right_margin
		{1000, false, false}, // mouse_event_normal
		{1002, false, false}, // mouse_event_button
		{1003, false, false}, // mouse_event_any
		{1004, false, false}, // focus_event
		{1005, false, false}, // mouse_format_utf8
		{1006, false, false}, // mouse_format_sgr
		{1007, false, true},  // mouse_alternate_scroll
		{1015, false, false}, // mouse_format_urxvt
		{1016, false, false}, // mouse_format_sgr_pixels
		{1035, false, true},  // ignore_keypad_with_numlock
		{1036, false, true},  // alt_esc_prefix
		{1039, false, false}, // alt_sends_escape
		{1045, false, false}, // reverse_wrap_extended
		{1047, false, false}, // alt_screen
		{1048, false, false}, // save_cursor
		{1049, false, false}, // alt_screen_save_cursor_clear_enter
		{2004, false, false}, // bracketed_paste
		{2026, false, false}, // synchronized_output
		{2027, false, false}, // grapheme_cluster
		{2031, false, false}, // report_color_scheme
		{2033, false, false}, // report_visibility
		{2048, false, false}, // in_band_size_reports
	}
	eq(t, len(want), int(count))
	for m, w := range want {
		eq(t, Mode(m).Value(), w.value)
		eq(t, Mode(m).ANSI(), w.ansi)
		eq(t, Defaults.Has(Mode(m)), w.on)
	}
}
