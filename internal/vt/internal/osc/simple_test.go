// Ported from Ghostty src/terminal/osc/parsers/change_window_icon.zig, src/terminal/osc/parsers/change_window_title.zig, src/terminal/osc/parsers/report_pwd.zig, src/terminal/osc/parsers/mouse_shape.zig, src/terminal/osc/parsers/rxvt_extension.zig, src/terminal/osc/parsers/hyperlink.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"strings"
	"testing"
)

// zig: terminal/osc/parsers/change_window_icon.zig: OSC 1: change_window_icon
func TestOSC1ChangeWindowIcon(t *testing.T) {
	p := NewParser()
	p.Next('1')
	p.Next(';')
	p.Next('a')
	p.Next('b')
	cmd := as[ChangeWindowIcon](t, p.End(0))
	eq(t, string(cmd), "ab")
}

// zig: terminal/osc/parsers/change_window_title.zig: OSC 0: change_window_title
func TestOSC0ChangeWindowTitle(t *testing.T) {
	p := NewParser()
	p.Next('0')
	p.Next(';')
	p.Next('a')
	p.Next('b')
	cmd := as[ChangeWindowTitle](t, p.End(0))
	eq(t, string(cmd), "ab")
}

// zig: terminal/osc/parsers/change_window_title.zig: OSC 0: longer than buffer
func TestOSC0LongerThanBuffer(t *testing.T) {
	p := NewParser()
	feed(p, "0;")
	feed(p, strings.Repeat("a", MaxBuf+2))
	wantNil(t, p.End(0))
}

// zig: terminal/osc/parsers/change_window_title.zig: OSC 0: one shorter than buffer length
func TestOSC0OneShorterThanBufferLength(t *testing.T) {
	p := NewParser()
	title := strings.Repeat("a", MaxBuf-1)
	feed(p, "0;")
	feed(p, title)
	cmd := as[ChangeWindowTitle](t, p.End(0))
	eq(t, string(cmd), title)
}

// zig: terminal/osc/parsers/change_window_title.zig: OSC 0: exactly at buffer length
func TestOSC0ExactlyAtBufferLength(t *testing.T) {
	p := NewParser()
	feed(p, "0;")
	feed(p, strings.Repeat("a", MaxBuf))
	// This should be null because we always reserve space for a null terminator.
	wantNil(t, p.End(0))
}

// zig: terminal/osc/parsers/change_window_title.zig: OSC 2: change_window_title with 2
func TestOSC2ChangeWindowTitleWith2(t *testing.T) {
	p := NewParser()
	p.Next('2')
	p.Next(';')
	p.Next('a')
	p.Next('b')
	cmd := as[ChangeWindowTitle](t, p.End(0))
	eq(t, string(cmd), "ab")
}

// zig: terminal/osc/parsers/change_window_title.zig: OSC 2: change_window_title with utf8
func TestOSC2ChangeWindowTitleWithUtf8(t *testing.T) {
	p := NewParser()
	p.Next('2')
	p.Next(';')
	// '—' EM DASH U+2014 (E2 80 94)
	p.Next(0xE2)
	p.Next(0x80)
	p.Next(0x94)
	p.Next(' ')
	// '‐' HYPHEN U+2010 (E2 80 90)
	// Intententionally chosen to conflict with the 0x90 C1 control
	p.Next(0xE2)
	p.Next(0x80)
	p.Next(0x90)
	cmd := as[ChangeWindowTitle](t, p.End(0))
	eq(t, string(cmd), "— ‐")
}

// zig: terminal/osc/parsers/change_window_title.zig: OSC 2: change_window_title empty
func TestOSC2ChangeWindowTitleEmpty(t *testing.T) {
	p := NewParser()
	p.Next('2')
	p.Next(';')
	cmd := as[ChangeWindowTitle](t, p.End(0))
	eq(t, string(cmd), "")
}

// zig: terminal/osc/parsers/report_pwd.zig: OSC 7: report pwd
func TestOSC7ReportPwd(t *testing.T) {
	p := NewParser()
	input := "7;file:///tmp/example"
	feed(p, input)
	cmd := as[ReportPwd](t, p.End(0))
	eq(t, cmd.Value, "file:///tmp/example")
}

// zig: terminal/osc/parsers/report_pwd.zig: OSC 7: report pwd empty
func TestOSC7ReportPwdEmpty(t *testing.T) {
	p := NewParser()
	input := "7;"
	feed(p, input)
	cmd := as[ReportPwd](t, p.End(0))
	eq(t, cmd.Value, "")
}

// zig: terminal/osc/parsers/mouse_shape.zig: OSC 22: pointer cursor
func TestOSC22PointerCursor(t *testing.T) {
	p := NewParser()
	input := "22;pointer"
	feed(p, input)
	cmd := as[MouseShape](t, p.End(0))
	eq(t, cmd.Value, "pointer")
}

// zig: terminal/osc/parsers/rxvt_extension.zig: OSC: OSC 777 show desktop notification with title
func TestOSCOSC777ShowDesktopNotificationWithTitle(t *testing.T) {
	p := NewParser()
	input := "777;notify;Title;Body"
	feed(p, input)
	cmd := as[ShowDesktopNotification](t, p.End(0x1B))
	eq(t, cmd.Title, "Title")
	eq(t, cmd.Body, "Body")
}

// zig: terminal/osc/parsers/hyperlink.zig: OSC 8: hyperlink
func TestOSC8Hyperlink(t *testing.T) {
	p := NewParser()
	input := "8;;http://example.com"
	feed(p, input)
	cmd := as[HyperlinkStart](t, p.End(0x1B))
	eq(t, cmd.URI, "http://example.com")
}

// zig: terminal/osc/parsers/hyperlink.zig: OSC 8: hyperlink with id set
func TestOSC8HyperlinkWithIdSet(t *testing.T) {
	p := NewParser()
	input := "8;id=foo;http://example.com"
	feed(p, input)
	cmd := as[HyperlinkStart](t, p.End(0x1B))
	wantSome(t, opt(cmd.ID, cmd.ID != ""), "foo")
	eq(t, cmd.URI, "http://example.com")
}

// zig: terminal/osc/parsers/hyperlink.zig: OSC 8: hyperlink with empty id
func TestOSC8HyperlinkWithEmptyId(t *testing.T) {
	p := NewParser()
	input := "8;id=;http://example.com"
	feed(p, input)
	cmd := as[HyperlinkStart](t, p.End(0x1B))
	wantNone(t, opt(cmd.ID, cmd.ID != ""))
	eq(t, cmd.URI, "http://example.com")
}

// zig: terminal/osc/parsers/hyperlink.zig: OSC 8: hyperlink with incomplete key
func TestOSC8HyperlinkWithIncompleteKey(t *testing.T) {
	p := NewParser()
	input := "8;id;http://example.com"
	feed(p, input)
	cmd := as[HyperlinkStart](t, p.End(0x1B))
	wantNone(t, opt(cmd.ID, cmd.ID != ""))
	eq(t, cmd.URI, "http://example.com")
}

// zig: terminal/osc/parsers/hyperlink.zig: OSC 8: hyperlink with empty key
func TestOSC8HyperlinkWithEmptyKey(t *testing.T) {
	p := NewParser()
	input := "8;=value;http://example.com"
	feed(p, input)
	cmd := as[HyperlinkStart](t, p.End(0x1B))
	wantNone(t, opt(cmd.ID, cmd.ID != ""))
	eq(t, cmd.URI, "http://example.com")
}

// zig: terminal/osc/parsers/hyperlink.zig: OSC 8: hyperlink with empty key and id
func TestOSC8HyperlinkWithEmptyKeyAndId(t *testing.T) {
	p := NewParser()
	input := "8;=value:id=foo;http://example.com"
	feed(p, input)
	cmd := as[HyperlinkStart](t, p.End(0x1B))
	wantSome(t, opt(cmd.ID, cmd.ID != ""), "foo")
	eq(t, cmd.URI, "http://example.com")
}

// zig: terminal/osc/parsers/hyperlink.zig: OSC 8: hyperlink with empty uri
func TestOSC8HyperlinkWithEmptyUri(t *testing.T) {
	p := NewParser()
	input := "8;id=foo;"
	feed(p, input)
	wantNil(t, p.End(0x1B))
}

// zig: terminal/osc/parsers/hyperlink.zig: OSC 8: hyperlink end
func TestOSC8HyperlinkEnd(t *testing.T) {
	p := NewParser()
	input := "8;;"
	feed(p, input)
	as[HyperlinkEnd](t, p.End(0x1B))
}
