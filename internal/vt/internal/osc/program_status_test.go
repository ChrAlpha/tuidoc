// Ported from Ghostty src/terminal/osc/parsers/program_status.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"strings"
	"testing"
)

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: query
func TestOSC7501Query(t *testing.T) {
	p := NewParser()
	p.NextSlice([]byte("7501;?"))
	eq(t, as[ProgramStatusQuery](t, p.End(0x1B)).Terminator, ST)
	p.Reset()
	p.NextSlice([]byte("7501;?"))
	eq(t, as[ProgramStatusQuery](t, p.End(0x07)).Terminator, BEL)
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: query reply lists every state and kind
func TestOSC7501QueryReplyListsEveryStateAndKind(t *testing.T) {
	eq(t, StatusQueryReply, "?:states=idle,working,done,blocked,error:kinds=permission,question,auth")
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: minimal report
func TestOSC7501MinimalReport(t *testing.T) {
	p := NewParser()
	p.NextSlice([]byte("7501;state=idle"))
	report := as[ProgramStatusReport](t, p.End(0x1B))
	eq(t, report.State, ProgramIdle)
	wantNone(t, opt(report.Kind()))
	wantNone(t, opt(report.Progress()))
	wantNone(t, opt(report.ID()))
	wantNone(t, opt(report.App()))
	wantNone(t, opt(report.Title()))
	wantNone(t, opt(report.Msg()))
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: all keys
func TestOSC7501AllKeys(t *testing.T) {
	p := NewParser()
	// "Plan" and "Apply 3 to add, 1 to change, 0 to destroy?"
	p.NextSlice([]byte("7501;state=blocked:kind=permission:progress=42:id=tf/plan:app=terraform" +
		":title=UGxhbg==:msg=QXBwbHkgMyB0byBhZGQsIDEgdG8gY2hhbmdlLCAwIHRvIGRlc3Ryb3k/"))
	report := as[ProgramStatusReport](t, p.End(0x1B))
	eq(t, report.State, ProgramBlocked)
	wantSome(t, opt(report.Kind()), BlockedPermission)
	wantSome(t, opt(report.Progress()), 42)
	wantSome(t, opt(report.ID()), "tf/plan")
	wantSome(t, opt(report.App()), "terraform")
	wantSome(t, opt(report.Title()), "Plan")
	wantSome(t, opt(report.Msg()), "Apply 3 to add, 1 to change, 0 to destroy?")
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: base64 padding is optional
func TestOSC7501Base64PaddingIsOptional(t *testing.T) {
	p := NewParser()
	p.NextSlice([]byte("7501;state=done:msg=UGxhbg"))
	report := as[ProgramStatusReport](t, p.End(0x1B))
	msgText, _ := report.Msg()
	eq(t, msgText, "Plan")
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: whitespace around keys and values
func TestOSC7501WhitespaceAroundKeysAndValues(t *testing.T) {
	p := NewParser()
	p.NextSlice([]byte("7501; state = working :\tapp=cargo\t"))
	report := as[ProgramStatusReport](t, p.End(0x1B))
	eq(t, report.State, ProgramWorking)
	wantSome(t, opt(report.App()), "cargo")
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: last value wins
func TestOSC7501LastValueWins(t *testing.T) {
	p := NewParser()
	p.NextSlice([]byte("7501;state=idle:app=a:state=done:app=b"))
	report := as[ProgramStatusReport](t, p.End(0x1B))
	eq(t, report.State, ProgramDone)
	wantSome(t, opt(report.App()), "b")
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: malformed pairs and unknown keys are skipped
func TestOSC7501MalformedPairsAndUnknownKeysAreSkipped(t *testing.T) {
	p := NewParser()
	p.NextSlice([]byte("7501;garbage:=x:Bad=1:app=b@d:future=yes:state=working:app=ok:::"))
	report := as[ProgramStatusReport](t, p.End(0x1B))
	eq(t, report.State, ProgramWorking)
	wantSome(t, opt(report.App()), "ok")
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: kind and progress only apply to some states
func TestOSC7501KindAndProgressOnlyApplyToSomeStates(t *testing.T) {
	p := NewParser()
	p.NextSlice([]byte("7501;state=working:kind=auth:progress=10"))
	report := as[ProgramStatusReport](t, p.End(0x1B))
	wantNone(t, opt(report.Kind()))
	wantSome(t, opt(report.Progress()), 10)
	p.Reset()
	p.NextSlice([]byte("7501;state=done:kind=auth:progress=10"))
	report = as[ProgramStatusReport](t, p.End(0x1B))
	wantNone(t, opt(report.Kind()))
	wantNone(t, opt(report.Progress()))
	p.Reset()
	p.NextSlice([]byte("7501;state=blocked:kind=dance"))
	report = as[ProgramStatusReport](t, p.End(0x1B))
	wantNone(t, opt(report.Kind()))
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: out of range progress is absent
func TestOSC7501OutOfRangeProgressIsAbsent(t *testing.T) {
	p := NewParser()
	none := opt(uint8(0), false)
	for _, c := range []struct {
		value string
		want  option[uint8]
	}{
		{"0", opt(uint8(0), true)},
		{"100", opt(uint8(100), true)},
		{"101", none},
		{"256", none},
		{"99999999999999999999", none},
		{"-1", none},
		{"+1", none},
		{"4.5", none},
		{"1_0", none},
		{"007", opt(uint8(7), true)},
		{"", none},
	} {
		p.Reset()
		p.NextSlice([]byte("7501;state=working:progress="))
		p.NextSlice([]byte(c.value))
		report := as[ProgramStatusReport](t, p.End(0x1B))
		got := opt(report.Progress())
		eq(t, got.ok, c.want.ok)
		if got.ok {
			eq(t, got.v, c.want.v)
		}
	}
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: invalid app is ignored
func TestOSC7501InvalidAppIsIgnored(t *testing.T) {
	p := NewParser()
	p.NextSlice([]byte("7501;state=idle:app=a/b"))
	report := as[ProgramStatusReport](t, p.End(0x1B))
	wantNone(t, opt(report.App()))
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: ids
func TestOSC7501Ids(t *testing.T) {
	p := NewParser()
	maxSegment := strings.Repeat("a", maxStatusIDSegment)
	for _, id := range []string{
		"a",
		"build/test",
		"A-Z_0.9+",
		maxSegment,
		"a/b/c/d/e/f/g/h",
	} {
		p.Reset()
		p.NextSlice([]byte("7501;state=clear:id="))
		p.NextSlice([]byte(id))
		report := as[ProgramStatusReport](t, p.End(0x1B))
		wantSome(t, opt(report.ID()), id)
	}

	long := strings.Repeat("a", 31)
	longs := strings.Repeat(long+"/", 4)

	// An invalid id discards the report so that it can never fall back to the
	// root record.
	for _, id := range []string{
		"",
		"/",
		"a/",
		"/a",
		"a//b",
		"a,b",
		"a=b",
		"a@b",
		"a b",
		"a%20b",
		maxSegment + "a",
		"a/b/c/d/e/f/g/h/i",
		longs + "a",
	} {
		for _, terminator := range []byte{0x1B, 0x07} {
			p.Reset()
			p.NextSlice([]byte("7501;state=clear:id="))
			p.NextSlice([]byte(id))
			wantNil(t, p.End(terminator))
		}

		// An invalid id is never replaced by a later valid one.
		p.Reset()
		p.NextSlice([]byte("7501;state=clear:id="))
		p.NextSlice([]byte(id))
		p.NextSlice([]byte(":id=a"))
		wantNil(t, p.End(0x1B))
	}
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: limits apply to values with disallowed bytes
func TestOSC7501LimitsApplyToValuesWithDisallowedBytes(t *testing.T) {
	p := NewParser()
	p.NextSlice([]byte("7501;state=idle:app=@"))
	p.NextSlice([]byte(strings.Repeat("a", maxStatusApp)))
	wantNil(t, p.End(0x1B))
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: text must decode to safe UTF-8
func TestOSC7501TextMustDecodeToSafeUTF8(t *testing.T) {
	p := NewParser()
	for _, input := range []string{
		// Not base64.
		"7501;state=done:msg=a",
		"7501;state=done:msg=QQ=",
		"7501;state=done:title=a",
		// "a\nb", a control character.
		"7501;state=done:msg=YQpi",
		// A C1 control character as UTF-8.
		"7501;state=done:msg=wps=",
		// Invalid UTF-8.
		"7501;state=done:msg=/w==",
	} {
		p.Reset()
		p.NextSlice([]byte(input))
		wantNil(t, p.End(0x1B))
	}

	p.Reset()
	p.NextSlice([]byte("7501;state=done:msg=5a6J5YWo"))
	report := as[ProgramStatusReport](t, p.End(0x1B))
	wantSome(t, opt(report.Msg()), "安全")
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: empty text is absent
func TestOSC7501EmptyTextIsAbsent(t *testing.T) {
	p := NewParser()
	p.NextSlice([]byte("7501;state=done:msg=:title="))
	report := as[ProgramStatusReport](t, p.End(0x1B))
	wantNone(t, opt(report.Msg()))
	wantNone(t, opt(report.Title()))
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: discarded reports
func TestOSC7501DiscardedReports(t *testing.T) {
	p := NewParser()

	// 192 bytes of title and 2048 bytes of message are the most allowed. "QUFB"
	// decodes to "AAA" and "QUE" to "AA".
	title := strings.Repeat("QUFB", maxStatusTitleEncoded/4)
	main := strings.Repeat("QUFB", maxStatusMsg/3)
	msg := main + "QUE"
	fill := MaxStatusSequence - len("\x1b]7501;state=idle:") - len("\x1b\\")
	a := func(n int) string { return strings.Repeat("a", n) }

	for _, c := range []struct {
		input string
		valid bool
	}{
		// A missing or unknown state.
		{"7501;", false},
		{"7501;app=cargo", false},
		{"7501;state=sleeping", false},
		{"7501;state=", false},
		{"7501;state=IDLE", false},

		// A key that is too long, even one we don't know.
		{"7501;state=idle:" + a(maxStatusKey) + "=1", true},
		{"7501;state=idle:" + a(maxStatusKey+1) + "=1", false},

		// An app that is too long, even if a later pair replaces it.
		{"7501;state=idle:app=" + a(maxStatusApp+1), false},
		{"7501;state=idle:app=" + a(maxStatusApp+1) + ":app=ok", false},

		// Text at its limits and one step over.
		{"7501;state=idle:title=" + title, true},
		{"7501;state=idle:title=" + title + "QUFB", false},
		{"7501;state=idle:msg=" + msg, true},
		{"7501;state=idle:msg=" + main + "QUFB", false},

		// The whole sequence, including the terminator.
		{"7501;state=idle:" + strings.Repeat("x", fill), true},
		{"7501;state=idle:" + strings.Repeat("x", fill+1), false},

		// Numbers that only start like 7501.
		{"75;state=idle", false},
		{"750;state=idle", false},
		{"75010;state=idle", false},
		{"7501", false},
	} {
		p.Reset()
		p.NextSlice([]byte(c.input))
		if got := p.End(0x1B) != nil; got != c.valid {
			t.Fatalf("%.40q: got %v, want %v", c.input, got, c.valid)
		}
	}
}

// zig: terminal/osc/parsers/program_status.zig: OSC 7501: no allocator
func TestOSC7501NoAllocator(t *testing.T) {
	p := NewParser()
	p.NextSlice([]byte("7501;state=working:app=cargo"))
	report := as[ProgramStatusReport](t, p.End(0x1B))
	eq(t, report.State, ProgramWorking)
	wantSome(t, opt(report.App()), "cargo")
}
