// Package vt is a terminal core: it interprets the bytes a program writes
// to a terminal, answers the queries the program sends, and keeps the screen
// that a terminal attached later is painted from.
//
// It is vtcore (https://github.com/akazwz/vtcore at commit
// c1bfba64c4dd4c5b25de0d8404fc74b3a0957ab8, a Go port of Ghostty's
// libghostty-vt) trimmed to what a session runtime without a display needs:
// control sequences, screens without scrollback, replies to queries, program
// status (OSC 7501), the modes that decide how input is encoded, and the
// paint. Kitty graphics, custom glyphs, clipboards, drag and drop, selection,
// search, and the queries of settings and terminfo (DECRQSS, XTGETTCAP) are
// left out; their control sequences are consumed without effect or answer.
// The licenses are in third_party.
//
// It does not open terminals, draw, or communicate over a network. [Terminal]
// gets the output of a program, and [Events] what it answers and reports. The
// answers are best written to the program after [Terminal.Write] returns:
//
//	var replies []byte
//	t, err := vt.New(vt.Options{
//		Size: vt.Size{Cols: 80, Rows: 24},
//		Events: vt.Events{
//			Reply:         func(b []byte) { replies = append(replies, b...) },
//			ProgramStatus: report,
//		},
//	})
//	if err != nil {
//		return err
//	}
//	t.Write(output)
//	pty.Write(replies)
//
// A display that attaches later starts from [Terminal.PaintANSI], not from
// the output so far. [Terminal.Lines] reads the screen as styled text, and
// [Events.Sealed] gets the rows that scroll off its top, which a terminal
// with scrollback would keep. Pasted text goes to the program through
// [Terminal.EncodePaste], and Esc is CSI 27 u while [Terminal.KittyKeyboardFlags]
// has flag 1.
//
// A terminal is not safe for concurrent use, see [Terminal].
package vt
