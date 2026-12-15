package vt_test

import (
	"fmt"

	"github.com/ChrAlpha/tuidoc/internal/vt"
)

func ExampleTerminal() {
	tm, err := vt.New(vt.Options{
		Size: vt.Size{Cols: 80, Rows: 24},
		Events: vt.Events{
			// The answers go to the input of the program.
			Reply: func(b []byte) { fmt.Printf("reply %q\n", b) },
			ProgramStatus: func(s vt.ProgramStatus) {
				fmt.Println("status", s.State == vt.ProgramWorking, s.Msg)
			},
		},
	})
	if err != nil {
		panic(err)
	}
	// "UnVubmluZw==" is "Running".
	_, _ = tm.Write([]byte("\x1b[c\x1b]7501;state=working:msg=UnVubmluZw==\x07"))
	// Output:
	// reply "\x1b[?62;22c"
	// status true Running
}

func ExampleTerminal_EncodePaste() {
	tm, err := vt.New(vt.Options{Size: vt.Size{Cols: 80, Rows: 24}})
	if err != nil {
		panic(err)
	}
	_, err = tm.EncodePaste("one\ntwo")
	fmt.Println(err)
	_, _ = tm.Write([]byte("\x1b[?2004h"))
	b, _ := tm.EncodePaste("one\ntwo")
	fmt.Printf("%q\n", b)
	// Output:
	// vt: unsafe paste
	// "\x1b[200~one\ntwo\x1b[201~"
}
