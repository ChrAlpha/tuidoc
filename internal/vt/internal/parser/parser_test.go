// Ported from Ghostty src/terminal/Parser.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package parser

import (
	"slices"
	"testing"

	"github.com/ChrAlpha/tuidoc/internal/vt/internal/color"
	"github.com/ChrAlpha/tuidoc/internal/vt/internal/osc"
)

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func slicesEq[T comparable](t *testing.T, got []T, want ...T) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// zig: terminal/Parser.zig: (anonymous 1)
func TestAnonymous1(t *testing.T) {
	p := New()
	p.Next(0x9E)
	eq(t, p.State(), StateSosPmApcString)
	p.Next(0x9C)
	eq(t, p.State(), StateGround)
	{
		a := p.Next('a')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionPrint)
		eq(t, a[2], ActionNone)
	}
	{
		a := p.Next(0x19)
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionExecute)
		eq(t, a[2], ActionNone)
	}
}

// zig: terminal/Parser.zig: esc: ESC ( B
func TestEscESCB(t *testing.T) {
	p := New()
	p.Next(0x1B)
	p.Next('(')
	{
		a := p.Next('B')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionEscDispatch)
		eq(t, a[2], ActionNone)
		d := p.ESC()
		eq(t, d.Final, 'B')
		eq(t, len(d.Intermediates), 1)
		eq(t, d.Intermediates[0], '(')
	}
}

// zig: terminal/Parser.zig: csi: ESC [ H
func TestCsiESCH(t *testing.T) {
	p := New()
	p.Next(0x1B)
	p.Next(0x5B)
	{
		a := p.Next(0x48)
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionCsiDispatch)
		eq(t, a[2], ActionNone)
		d := p.CSI()
		eq(t, d.Final, 0x48)
		eq(t, len(d.Params), 0)
	}
}

// zig: terminal/Parser.zig: csi: ESC [ 1 ; 4 H
func TestCsiESC14H(t *testing.T) {
	p := New()
	p.Next(0x1B)
	p.Next(0x5B)
	p.Next(0x31) // 1
	p.Next(0x3B) // ;
	p.Next(0x34) // 4
	{
		a := p.Next(0x48)
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionCsiDispatch)
		eq(t, a[2], ActionNone)
		d := p.CSI()
		eq(t, d.Final, 'H')
		eq(t, len(d.Params), 2)
		eq(t, d.Params[0], 1)
		eq(t, d.Params[1], 4)
	}
}

// zig: terminal/Parser.zig: csi: SGR ESC [ 38 : 2 m
func TestCsiSGRESC382M(t *testing.T) {
	p := New()
	p.Next(0x1B)
	p.Next('[')
	p.Next('3')
	p.Next('8')
	p.Next(':')
	p.Next('2')
	{
		a := p.Next('m')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionCsiDispatch)
		eq(t, a[2], ActionNone)
		d := p.CSI()
		eq(t, d.Final, 'm')
		eq(t, len(d.Params), 2)
		eq(t, d.Params[0], 38)
		eq(t, d.ParamsSep.IsSet(0), true)
		eq(t, d.Params[1], 2)
		eq(t, d.ParamsSep.IsSet(1), false)
	}
}

// zig: terminal/Parser.zig: csi: SGR colon followed by semicolon
func TestCsiSGRColonFollowedBySemicolon(t *testing.T) {
	p := New()
	p.Next(0x1B)
	for _, c := range []byte("[48:2") {
		a := p.Next(c)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
	}
	{
		a := p.Next('m')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionCsiDispatch)
		eq(t, a[2], ActionNone)
	}
	p.Next(0x1B)
	p.Next('[')
	{
		a := p.Next('H')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionCsiDispatch)
		eq(t, a[2], ActionNone)
	}
}

// zig: terminal/Parser.zig: csi: SGR mixed colon and semicolon
func TestCsiSGRMixedColonAndSemicolon(t *testing.T) {
	p := New()
	p.Next(0x1B)
	for _, c := range []byte("[38:5:1;48:5:0") {
		a := p.Next(c)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
	}
	{
		a := p.Next('m')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionCsiDispatch)
		eq(t, a[2], ActionNone)
	}
}

// zig: terminal/Parser.zig: csi: SGR ESC [ 48 : 2 m
func TestCsiSGRESC482M(t *testing.T) {
	p := New()
	p.Next(0x1B)
	for _, c := range []byte("[48:2:240:143:104") {
		a := p.Next(c)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
	}
	{
		a := p.Next('m')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionCsiDispatch)
		eq(t, a[2], ActionNone)
		d := p.CSI()
		eq(t, d.Final, 'm')
		eq(t, len(d.Params), 5)
		eq(t, d.Params[0], 48)
		eq(t, d.ParamsSep.IsSet(0), true)
		eq(t, d.Params[1], 2)
		eq(t, d.ParamsSep.IsSet(1), true)
		eq(t, d.Params[2], 240)
		eq(t, d.ParamsSep.IsSet(2), true)
		eq(t, d.Params[3], 143)
		eq(t, d.ParamsSep.IsSet(3), true)
		eq(t, d.Params[4], 104)
		eq(t, d.ParamsSep.IsSet(4), false)
	}
}

// zig: terminal/Parser.zig: csi: SGR ESC [4:3m colon
func TestCsiSGRESC43mColon(t *testing.T) {
	p := New()
	p.Next(0x1B)
	p.Next('[')
	p.Next('4')
	p.Next(':')
	p.Next('3')
	{
		a := p.Next('m')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionCsiDispatch)
		eq(t, a[2], ActionNone)
		d := p.CSI()
		eq(t, d.Final, 'm')
		eq(t, len(d.Params), 2)
		eq(t, d.Params[0], 4)
		eq(t, d.ParamsSep.IsSet(0), true)
		eq(t, d.Params[1], 3)
		eq(t, d.ParamsSep.IsSet(1), false)
	}
}

// zig: terminal/Parser.zig: csi: SGR with many blank and colon
func TestCsiSGRWithManyBlankAndColon(t *testing.T) {
	p := New()
	p.Next(0x1B)
	for _, c := range []byte("[58:2::240:143:104") {
		a := p.Next(c)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
	}
	{
		a := p.Next('m')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionCsiDispatch)
		eq(t, a[2], ActionNone)
		d := p.CSI()
		eq(t, d.Final, 'm')
		eq(t, len(d.Params), 6)
		eq(t, d.Params[0], 58)
		eq(t, d.ParamsSep.IsSet(0), true)
		eq(t, d.Params[1], 2)
		eq(t, d.ParamsSep.IsSet(1), true)
		eq(t, d.Params[2], 0)
		eq(t, d.ParamsSep.IsSet(2), true)
		eq(t, d.Params[3], 240)
		eq(t, d.ParamsSep.IsSet(3), true)
		eq(t, d.Params[4], 143)
		eq(t, d.ParamsSep.IsSet(4), true)
		eq(t, d.Params[5], 104)
		eq(t, d.ParamsSep.IsSet(5), false)
	}
}

// zig: terminal/Parser.zig: csi: SGR mixed colon and semicolon with blank
func TestCsiSGRMixedColonAndSemicolonWithBlank(t *testing.T) {
	p := New()
	p.Next(0x1B)
	for _, c := range []byte("[;4:3;38;2;175;175;215;58:2::190:80:70") {
		a := p.Next(c)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
	}
	{
		a := p.Next('m')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionCsiDispatch)
		eq(t, a[2], ActionNone)
		d := p.CSI()
		eq(t, d.Final, 'm')
		eq(t, len(d.Params), 14)
		eq(t, d.Params[0], 0)
		eq(t, d.ParamsSep.IsSet(0), false)
		eq(t, d.Params[1], 4)
		eq(t, d.ParamsSep.IsSet(1), true)
		eq(t, d.Params[2], 3)
		eq(t, d.ParamsSep.IsSet(2), false)
		eq(t, d.Params[3], 38)
		eq(t, d.ParamsSep.IsSet(3), false)
		eq(t, d.Params[4], 2)
		eq(t, d.ParamsSep.IsSet(4), false)
		eq(t, d.Params[5], 175)
		eq(t, d.ParamsSep.IsSet(5), false)
		eq(t, d.Params[6], 175)
		eq(t, d.ParamsSep.IsSet(6), false)
		eq(t, d.Params[7], 215)
		eq(t, d.ParamsSep.IsSet(7), false)
		eq(t, d.Params[8], 58)
		eq(t, d.ParamsSep.IsSet(8), true)
		eq(t, d.Params[9], 2)
		eq(t, d.ParamsSep.IsSet(9), true)
		eq(t, d.Params[10], 0)
		eq(t, d.ParamsSep.IsSet(10), true)
		eq(t, d.Params[11], 190)
		eq(t, d.ParamsSep.IsSet(11), true)
		eq(t, d.Params[12], 80)
		eq(t, d.ParamsSep.IsSet(12), true)
		eq(t, d.Params[13], 70)
		eq(t, d.ParamsSep.IsSet(13), false)
	}
}

// zig: terminal/Parser.zig: csi: SGR mixed colon and semicolon setting underline, bg, fg
func TestCsiSGRMixedColonAndSemicolonSettingUnderlineBgFg(t *testing.T) {
	p := New()
	p.Next(0x1B)
	for _, c := range []byte("[4:3;38;2;51;51;51;48;2;170;170;170;58;2;255;97;136") {
		a := p.Next(c)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
	}
	{
		a := p.Next('m')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionCsiDispatch)
		eq(t, a[2], ActionNone)
		d := p.CSI()
		eq(t, d.Final, 'm')
		eq(t, len(d.Params), 17)
		eq(t, d.Params[0], 4)
		eq(t, d.ParamsSep.IsSet(0), true)
		eq(t, d.Params[1], 3)
		eq(t, d.ParamsSep.IsSet(1), false)
		eq(t, d.Params[2], 38)
		eq(t, d.ParamsSep.IsSet(2), false)
		eq(t, d.Params[3], 2)
		eq(t, d.ParamsSep.IsSet(3), false)
		eq(t, d.Params[4], 51)
		eq(t, d.ParamsSep.IsSet(4), false)
		eq(t, d.Params[5], 51)
		eq(t, d.ParamsSep.IsSet(5), false)
		eq(t, d.Params[6], 51)
		eq(t, d.ParamsSep.IsSet(6), false)
		eq(t, d.Params[7], 48)
		eq(t, d.ParamsSep.IsSet(7), false)
		eq(t, d.Params[8], 2)
		eq(t, d.ParamsSep.IsSet(8), false)
		eq(t, d.Params[9], 170)
		eq(t, d.ParamsSep.IsSet(9), false)
		eq(t, d.Params[10], 170)
		eq(t, d.ParamsSep.IsSet(10), false)
		eq(t, d.Params[11], 170)
		eq(t, d.ParamsSep.IsSet(11), false)
		eq(t, d.Params[12], 58)
		eq(t, d.ParamsSep.IsSet(12), false)
		eq(t, d.Params[13], 2)
		eq(t, d.ParamsSep.IsSet(13), false)
		eq(t, d.Params[14], 255)
		eq(t, d.ParamsSep.IsSet(14), false)
		eq(t, d.Params[15], 97)
		eq(t, d.ParamsSep.IsSet(15), false)
		eq(t, d.Params[16], 136)
		eq(t, d.ParamsSep.IsSet(16), false)
	}
}

// zig: terminal/Parser.zig: csi: colon for non-m final
func TestCsiColonForNonMFinal(t *testing.T) {
	p := New()
	p.Next(0x1B)
	for _, c := range []byte("[38:2h") {
		a := p.Next(c)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
	}
	eq(t, p.State(), StateGround)
}

// zig: terminal/Parser.zig: csi: request mode decrqm
func TestCsiRequestModeDecrqm(t *testing.T) {
	p := New()
	p.Next(0x1B)
	for _, c := range []byte("[?2026$") {
		a := p.Next(c)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
	}
	{
		a := p.Next('p')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionCsiDispatch)
		eq(t, a[2], ActionNone)
		d := p.CSI()
		eq(t, d.Final, 'p')
		eq(t, len(d.Intermediates), 2)
		eq(t, len(d.Params), 1)
		eq(t, d.Intermediates[0], '?')
		eq(t, d.Intermediates[1], '$')
		eq(t, d.Params[0], 2026)
	}
}

// zig: terminal/Parser.zig: csi: change cursor
func TestCsiChangeCursor(t *testing.T) {
	p := New()
	p.Next(0x1B)
	for _, c := range []byte("[3 ") {
		a := p.Next(c)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
	}
	{
		a := p.Next('q')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionCsiDispatch)
		eq(t, a[2], ActionNone)
		d := p.CSI()
		eq(t, d.Final, 'q')
		eq(t, len(d.Intermediates), 1)
		eq(t, len(d.Params), 1)
		eq(t, d.Intermediates[0], ' ')
		eq(t, d.Params[0], 3)
	}
}

// zig: terminal/Parser.zig: osc: change window title
func TestOscChangeWindowTitle(t *testing.T) {
	p := New()
	p.Next(0x1B)
	p.Next(']')
	p.Next('0')
	p.Next(';')
	p.Next('a')
	p.Next('b')
	p.Next('c')
	{
		a := p.Next(0x07)
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionOscDispatch)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
		cmd := p.OSC()
		eq(t, cmd, osc.Command(osc.ChangeWindowTitle("abc")))
	}
}

// zig: terminal/Parser.zig: osc: change window title (end in esc)
func TestOscChangeWindowTitleEndInEsc(t *testing.T) {
	p := New()
	p.Next(0x1B)
	p.Next(']')
	p.Next('0')
	p.Next(';')
	p.Next('a')
	p.Next('b')
	p.Next('c')
	{
		a := p.Next(0x1B)
		p.Next('\\')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionOscDispatch)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
		cmd := p.OSC()
		eq(t, cmd, osc.Command(osc.ChangeWindowTitle("abc")))
	}
}

// zig: terminal/Parser.zig: osc: 112 incomplete sequence
func TestOsc112IncompleteSequence(t *testing.T) {
	p := New()
	p.Next(0x1B)
	p.Next(']')
	p.Next('1')
	p.Next('1')
	p.Next('2')
	{
		a := p.Next(0x07)
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionOscDispatch)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
		cmd := p.OSC()
		op := cmd.(osc.ColorOperation)
		eq(t, op.Terminator, osc.BEL)
		eq(t, op.Op, osc.OSC112)
		eq(t, len(op.Requests), 1)
		eq(t, op.Requests[0], osc.ColorRequest{
			Kind:   osc.ColorReset,
			Target: osc.ColorTarget{Kind: osc.TargetDynamic, Index: uint8(color.DynamicCursor)},
		})
	}
}

// zig: terminal/Parser.zig: osc: 104 empty
func TestOsc104Empty(t *testing.T) {
	p := New()
	p.Next(0x1B)
	p.Next(']')
	p.Next('1')
	p.Next('0')
	p.Next('4')
	{
		a := p.Next(0x07)
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionOscDispatch)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
		cmd := p.OSC()
		op := cmd.(osc.ColorOperation)
		eq(t, op.Terminator, osc.BEL)
		eq(t, op.Op, osc.OSC104)
		eq(t, len(op.Requests), 1)
		eq(t, op.Requests[0].Kind, osc.ColorResetPalette)
	}
}

// zig: terminal/Parser.zig: osc: 105 empty
func TestOsc105Empty(t *testing.T) {
	p := New()
	for _, c := range []byte("\x1b]105") {
		p.Next(c)
	}
	eq(t, p.Next(0x07)[0], ActionOscDispatch)
	cmd := p.OSC()
	op := cmd.(osc.ColorOperation)
	eq(t, op.Op, osc.OSC105)
}

// zig: terminal/Parser.zig: csi: too many params
func TestCsiTooManyParams(t *testing.T) {
	p := New()
	p.Next(0x1B)
	p.Next('[')
	for range 100 {
		p.Next('1')
		p.Next(';')
	}
	p.Next('1')
	{
		a := p.Next('C')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
	}
}

// zig: terminal/Parser.zig: csi: sgr with up to our max parameters
func TestCsiSgrWithUpToOurMaxParameters(t *testing.T) {
	for max := 1; max < MaxParams+1; max++ {
		p := New()
		p.Next(0x1B)
		p.Next('[')
		for range max - 1 {
			p.Next('1')
			p.Next(';')
		}
		p.Next('2')
		{
			a := p.Next('H')
			eq(t, p.State(), StateGround)
			eq(t, a[0], ActionNone)
			eq(t, a[1], ActionCsiDispatch)
			eq(t, a[2], ActionNone)
			csi := p.CSI()
			eq(t, len(csi.Params), max)
			eq(t, csi.Params[max-1], 2)
		}
	}
}

// zig: terminal/Parser.zig: csi: sgr beyond our max drops it
func TestCsiSgrBeyondOurMaxDropsIt(t *testing.T) {
	// Has to be +2 for the loops below
	const max = MaxParams + 2
	p := New()
	p.Next(0x1B)
	p.Next('[')
	for range max - 1 {
		p.Next('1')
		p.Next(';')
	}
	p.Next('2')
	{
		a := p.Next('H')
		eq(t, p.State(), StateGround)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
	}
}

// zig: terminal/Parser.zig: dcs: XTGETTCAP
func TestDcsXTGETTCAP(t *testing.T) {
	p := New()
	p.Next(0x1B)
	for _, c := range []byte("P+") {
		a := p.Next(c)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
	}
	{
		a := p.Next('q')
		eq(t, p.State(), StateDcsPassthrough)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionDcsHook)
		hook := p.DCS()
		slicesEq(t, hook.Intermediates, '+')
		slicesEq(t, hook.Params)
		eq(t, hook.Final, 'q')
	}
}

// zig: terminal/Parser.zig: dcs: params
func TestDcsParams(t *testing.T) {
	p := New()
	p.Next(0x1B)
	for _, c := range []byte("P1000") {
		a := p.Next(c)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionNone)
	}
	{
		a := p.Next('p')
		eq(t, p.State(), StateDcsPassthrough)
		eq(t, a[0], ActionNone)
		eq(t, a[1], ActionNone)
		eq(t, a[2], ActionDcsHook)
		hook := p.DCS()
		slicesEq(t, hook.Params, 1000)
		eq(t, hook.Final, 'p')
	}
}

// zig: terminal/Parser.zig: dcs: too many params
func TestDcsTooManyParams(t *testing.T) {
	// Regression test for a crash found by fuzzing (afl). When a DCS
	// sequence has more than MAX_PARAMS parameters and param_acc_idx > 0,
	// entering dcs_passthrough wrote to params[params_idx] without a
	// bounds check, causing an out-of-bounds access.
	p := New()
	p.Next(0x1B) // ESC
	p.Next('P')  // DCS entry
	// Feed a digit then MAX_PARAMS semicolons to fill all param slots.
	p.Next('6')
	for range MaxParams {
		p.Next(';')
	}
	// Feed another digit so param_acc_idx > 0 while params_idx == MAX_PARAMS.
	p.Next('7')
	// A final byte triggers entry to dcs_passthrough. The DCS should
	// be dropped entirely, consistent with how CSI handles overflow.
	a := p.Next('p')
	eq(t, a[0], ActionNone)
	eq(t, a[1], ActionNone)
	eq(t, a[2], ActionNone)
}
