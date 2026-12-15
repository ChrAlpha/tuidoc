// Ported from Ghostty src/terminal/osc/parsers/semantic_prompt.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"testing"
)

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output
func TestOSC133EndInputStartOutput(t *testing.T) {
	p := NewParser()
	input := "133;C"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	wantNone(t, opt(cmd.Aid()))
	wantNone(t, opt(cmd.Cl()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output extra contents
func TestOSC133EndInputStartOutputExtraContents(t *testing.T) {
	p := NewParser()
	input := "133;Cextra"
	feed(p, input)
	wantNil(t, p.End(0))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with options
func TestOSC133EndInputStartOutputWithOptions(t *testing.T) {
	p := NewParser()
	input := "133;C;aid=foo"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	wantSome(t, opt(cmd.Aid()), "foo")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline
func TestOSC133EndInputStartOutputWithCmdline(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline=echo bobr kurwa"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	written, err := cmd.CommandLine()
	if err != nil {
		t.Fatal(err)
	}
	eq(t, written, "echo bobr kurwa")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline 3
func TestOSC133EndInputStartOutputWithCmdline3(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline=echo bobr\\nkurwa"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	written, err := cmd.CommandLine()
	if err != nil {
		t.Fatal(err)
	}
	eq(t, written, "echo bobr\nkurwa")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline 4
func TestOSC133EndInputStartOutputWithCmdline4(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline=$'echo bobr kurwa'"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	written, err := cmd.CommandLine()
	if err != nil {
		t.Fatal(err)
	}
	eq(t, written, "echo bobr kurwa")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline 5
func TestOSC133EndInputStartOutputWithCmdline5(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline='echo bobr kurwa'"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	written, err := cmd.CommandLine()
	if err != nil {
		t.Fatal(err)
	}
	eq(t, written, "echo bobr kurwa")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline 6
func TestOSC133EndInputStartOutputWithCmdline6(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline='echo bobr kurwa"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	if _, err := cmd.CommandLine(); err == nil {
		t.Fatal("expected an error")
	}
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline 7
func TestOSC133EndInputStartOutputWithCmdline7(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline=$'echo bobr kurwa"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	if _, err := cmd.CommandLine(); err == nil {
		t.Fatal("expected an error")
	}
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline 8
func TestOSC133EndInputStartOutputWithCmdline8(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline=$'"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	if _, err := cmd.CommandLine(); err == nil {
		t.Fatal("expected an error")
	}
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline 9
func TestOSC133EndInputStartOutputWithCmdline9(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline="
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	written, err := cmd.CommandLine()
	if err != nil {
		t.Fatal(err)
	}
	eq(t, written, "")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline_url 1
func TestOSC133EndInputStartOutputWithCmdlineUrl1(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline_url=echo bobr kurwa"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	written, err := cmd.CommandLine()
	if err != nil {
		t.Fatal(err)
	}
	eq(t, written, "echo bobr kurwa")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline_url 2
func TestOSC133EndInputStartOutputWithCmdlineUrl2(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline_url=echo bobr%20kurwa"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	written, err := cmd.CommandLine()
	if err != nil {
		t.Fatal(err)
	}
	eq(t, written, "echo bobr kurwa")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline_url 3
func TestOSC133EndInputStartOutputWithCmdlineUrl3(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline_url=echo bobr%3bkurwa"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	written, err := cmd.CommandLine()
	if err != nil {
		t.Fatal(err)
	}
	eq(t, written, "echo bobr;kurwa")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline_url 4
func TestOSC133EndInputStartOutputWithCmdlineUrl4(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline_url=echo bobr%3kurwa"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	if _, err := cmd.CommandLine(); err == nil {
		t.Fatal("expected an error")
	}
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline_url 5
func TestOSC133EndInputStartOutputWithCmdlineUrl5(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline_url=echo bobr%kurwa"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	if _, err := cmd.CommandLine(); err == nil {
		t.Fatal("expected an error")
	}
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline_url 6
func TestOSC133EndInputStartOutputWithCmdlineUrl6(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline_url=echo bobr kurwa%20"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	written, err := cmd.CommandLine()
	if err != nil {
		t.Fatal(err)
	}
	eq(t, written, "echo bobr kurwa ")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline_url 7
func TestOSC133EndInputStartOutputWithCmdlineUrl7(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline_url=echo bobr kurwa%2"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	if _, err := cmd.CommandLine(); err == nil {
		t.Fatal("expected an error")
	}
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_input_start_output with cmdline_url 8
func TestOSC133EndInputStartOutputWithCmdlineUrl8(t *testing.T) {
	p := NewParser()
	input := "133;C;cmdline_url=echo bobr kurwa%"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndInputStartOutput)
	if _, err := cmd.CommandLine(); err == nil {
		t.Fatal("expected an error")
	}
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line
func TestOSC133FreshLine(t *testing.T) {
	p := NewParser()
	input := "133;L"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, FreshLine)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line extra contents
func TestOSC133FreshLineExtraContents(t *testing.T) {
	// Random
	{
		p := NewParser()
		input := "133;Lol"
		feed(p, input)
		wantNil(t, p.End(0))
	}
	// Options
	{
		p := NewParser()
		input := "133;L;aid=foo"
		feed(p, input)
		wantNil(t, p.End(0))
	}
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line_new_prompt
func TestOSC133FreshLineNewPrompt(t *testing.T) {
	p := NewParser()
	input := "133;A"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, FreshLineNewPrompt)
	wantNone(t, opt(cmd.Aid()))
	wantNone(t, opt(cmd.Cl()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line_new_prompt with aid
func TestOSC133FreshLineNewPromptWithAid(t *testing.T) {
	p := NewParser()
	input := "133;A;aid=14"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, FreshLineNewPrompt)
	wantSome(t, opt(cmd.Aid()), "14")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line_new_prompt with '=' in aid
func TestOSC133FreshLineNewPromptWithInAid(t *testing.T) {
	p := NewParser()
	input := "133;A;aid=a=b"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, FreshLineNewPrompt)
	wantSome(t, opt(cmd.Aid()), "a=b")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line_new_prompt with cl=line
func TestOSC133FreshLineNewPromptWithClLine(t *testing.T) {
	p := NewParser()
	input := "133;A;cl=line"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, FreshLineNewPrompt)
	wantSome(t, opt(cmd.Cl()), ClickLine)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line_new_prompt with cl=m
func TestOSC133FreshLineNewPromptWithClM(t *testing.T) {
	p := NewParser()
	input := "133;A;cl=m"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, FreshLineNewPrompt)
	wantSome(t, opt(cmd.Cl()), ClickMultiple)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line_new_prompt with invalid cl
func TestOSC133FreshLineNewPromptWithInvalidCl(t *testing.T) {
	p := NewParser()
	input := "133;A;cl=invalid"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, FreshLineNewPrompt)
	wantNone(t, opt(cmd.Cl()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line_new_prompt with trailing ;
func TestOSC133FreshLineNewPromptWithTrailing(t *testing.T) {
	p := NewParser()
	input := "133;A;"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, FreshLineNewPrompt)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line_new_prompt with bare key
func TestOSC133FreshLineNewPromptWithBareKey(t *testing.T) {
	p := NewParser()
	input := "133;A;barekey"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, FreshLineNewPrompt)
	wantNone(t, opt(cmd.Aid()))
	wantNone(t, opt(cmd.Cl()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line_new_prompt with multiple options
func TestOSC133FreshLineNewPromptWithMultipleOptions(t *testing.T) {
	p := NewParser()
	input := "133;A;aid=foo;cl=line"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, FreshLineNewPrompt)
	wantSome(t, opt(cmd.Aid()), "foo")
	wantSome(t, opt(cmd.Cl()), ClickLine)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line_new_prompt default redraw
func TestOSC133FreshLineNewPromptDefaultRedraw(t *testing.T) {
	p := NewParser()
	input := "133;A"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, FreshLineNewPrompt)
	wantNone(t, opt(cmd.Redraw()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line_new_prompt with redraw=0
func TestOSC133FreshLineNewPromptWithRedraw0(t *testing.T) {
	p := NewParser()
	input := "133;A;redraw=0"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, FreshLineNewPrompt)
	wantSome(t, opt(cmd.Redraw()), RedrawFalse)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line_new_prompt with redraw=1
func TestOSC133FreshLineNewPromptWithRedraw1(t *testing.T) {
	p := NewParser()
	input := "133;A;redraw=1"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, FreshLineNewPrompt)
	wantSome(t, opt(cmd.Redraw()), RedrawTrue)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: fresh_line_new_prompt with invalid redraw
func TestOSC133FreshLineNewPromptWithInvalidRedraw(t *testing.T) {
	p := NewParser()
	input := "133;A;redraw=x"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, FreshLineNewPrompt)
	wantNone(t, opt(cmd.Redraw()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: prompt_start
func TestOSC133PromptStart(t *testing.T) {
	p := NewParser()
	input := "133;P"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, PromptStart)
	wantNone(t, opt(cmd.PromptKind()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: prompt_start with k=i
func TestOSC133PromptStartWithKI(t *testing.T) {
	p := NewParser()
	input := "133;P;k=i"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, PromptStart)
	wantSome(t, opt(cmd.PromptKind()), PromptInitial)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: prompt_start with k=r
func TestOSC133PromptStartWithKR(t *testing.T) {
	p := NewParser()
	input := "133;P;k=r"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, PromptStart)
	wantSome(t, opt(cmd.PromptKind()), PromptRight)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: prompt_start with k=c
func TestOSC133PromptStartWithKC(t *testing.T) {
	p := NewParser()
	input := "133;P;k=c"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, PromptStart)
	wantSome(t, opt(cmd.PromptKind()), PromptContinuation)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: prompt_start with k=s
func TestOSC133PromptStartWithKS(t *testing.T) {
	p := NewParser()
	input := "133;P;k=s"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, PromptStart)
	wantSome(t, opt(cmd.PromptKind()), PromptSecondary)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: prompt_start with invalid k
func TestOSC133PromptStartWithInvalidK(t *testing.T) {
	p := NewParser()
	input := "133;P;k=x"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, PromptStart)
	wantNone(t, opt(cmd.PromptKind()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: prompt_start extra contents
func TestOSC133PromptStartExtraContents(t *testing.T) {
	p := NewParser()
	input := "133;Pextra"
	feed(p, input)
	wantNil(t, p.End(0))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: new_command
func TestOSC133NewCommand(t *testing.T) {
	p := NewParser()
	input := "133;N"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, NewCommand)
	wantNone(t, opt(cmd.Aid()))
	wantNone(t, opt(cmd.Cl()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: new_command with aid
func TestOSC133NewCommandWithAid(t *testing.T) {
	p := NewParser()
	input := "133;N;aid=foo"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, NewCommand)
	wantSome(t, opt(cmd.Aid()), "foo")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: new_command with cl=line
func TestOSC133NewCommandWithClLine(t *testing.T) {
	p := NewParser()
	input := "133;N;cl=line"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, NewCommand)
	wantSome(t, opt(cmd.Cl()), ClickLine)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: new_command with multiple options
func TestOSC133NewCommandWithMultipleOptions(t *testing.T) {
	p := NewParser()
	input := "133;N;aid=foo;cl=line"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, NewCommand)
	wantSome(t, opt(cmd.Aid()), "foo")
	wantSome(t, opt(cmd.Cl()), ClickLine)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: new_command extra contents
func TestOSC133NewCommandExtraContents(t *testing.T) {
	p := NewParser()
	input := "133;Nextra"
	feed(p, input)
	wantNil(t, p.End(0))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_prompt_start_input
func TestOSC133EndPromptStartInput(t *testing.T) {
	p := NewParser()
	input := "133;B"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndPromptStartInput)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_prompt_start_input extra contents
func TestOSC133EndPromptStartInputExtraContents(t *testing.T) {
	p := NewParser()
	input := "133;Bextra"
	feed(p, input)
	wantNil(t, p.End(0))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_prompt_start_input with options
func TestOSC133EndPromptStartInputWithOptions(t *testing.T) {
	p := NewParser()
	input := "133;B;aid=foo"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndPromptStartInput)
	wantSome(t, opt(cmd.Aid()), "foo")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_prompt_start_input_terminate_eol
func TestOSC133EndPromptStartInputTerminateEol(t *testing.T) {
	p := NewParser()
	input := "133;I"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndPromptStartInputTerminateEOL)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_prompt_start_input_terminate_eol extra contents
func TestOSC133EndPromptStartInputTerminateEolExtraContents(t *testing.T) {
	p := NewParser()
	input := "133;Iextra"
	feed(p, input)
	wantNil(t, p.End(0))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_prompt_start_input_terminate_eol with options
func TestOSC133EndPromptStartInputTerminateEolWithOptions(t *testing.T) {
	p := NewParser()
	input := "133;I;aid=foo"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndPromptStartInputTerminateEOL)
	wantSome(t, opt(cmd.Aid()), "foo")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_command
func TestOSC133EndCommand(t *testing.T) {
	p := NewParser()
	input := "133;D"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndCommand)
	wantNone(t, opt(cmd.ExitCode()))
	wantNone(t, opt(cmd.Aid()))
	wantNone(t, opt(cmd.Err()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_command extra contents
func TestOSC133EndCommandExtraContents(t *testing.T) {
	p := NewParser()
	input := "133;Dextra"
	feed(p, input)
	wantNil(t, p.End(0))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_command with exit code 0
func TestOSC133EndCommandWithExitCode0(t *testing.T) {
	p := NewParser()
	input := "133;D;0"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndCommand)
	wantSome(t, opt(cmd.ExitCode()), 0)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: end_command with exit code and aid
func TestOSC133EndCommandWithExitCodeAndAid(t *testing.T) {
	p := NewParser()
	input := "133;D;12;aid=foo"
	feed(p, input)
	cmd := as[SemanticPrompt](t, p.End(0))
	eq(t, cmd.Action, EndCommand)
	wantSome(t, opt(cmd.Aid()), "foo")
	wantSome(t, opt(cmd.ExitCode()), 12)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: Option.read aid
func TestOptionReadAid(t *testing.T) {
	wantSome(t, opt(SemanticPrompt{Options: "aid=test123"}.Aid()), "test123")
	wantSome(t, opt(SemanticPrompt{Options: "cl=line;aid=myaid;k=i"}.Aid()), "myaid")
	wantNone(t, opt(SemanticPrompt{Options: "cl=line;k=i"}.Aid()))
	wantSome(t, opt(SemanticPrompt{Options: "aid="}.Aid()), "")
	wantSome(t, opt(SemanticPrompt{Options: "k=i;aid=last"}.Aid()), "last")
	wantSome(t, opt(SemanticPrompt{Options: "aid=first;k=i"}.Aid()), "first")
	wantNone(t, opt(SemanticPrompt{Options: ""}.Aid()))
	wantNone(t, opt(SemanticPrompt{Options: "aid"}.Aid()))
	wantSome(t, opt(SemanticPrompt{Options: ";;aid=value;;"}.Aid()), "value")
}

// zig: terminal/osc/parsers/semantic_prompt.zig: Option.read cl
func TestOptionReadCl(t *testing.T) {
	wantSome(t, opt(SemanticPrompt{Options: "cl=line"}.Cl()), ClickLine)
	wantSome(t, opt(SemanticPrompt{Options: "cl=m"}.Cl()), ClickMultiple)
	wantSome(t, opt(SemanticPrompt{Options: "cl=v"}.Cl()), ClickConservativeVertical)
	wantSome(t, opt(SemanticPrompt{Options: "cl=w"}.Cl()), ClickSmartVertical)
	wantNone(t, opt(SemanticPrompt{Options: "cl=invalid"}.Cl()))
	wantNone(t, opt(SemanticPrompt{Options: "aid=foo"}.Cl()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: Option.read prompt_kind
func TestOptionReadPromptKind(t *testing.T) {
	wantSome(t, opt(SemanticPrompt{Options: "k=i"}.PromptKind()), PromptInitial)
	wantSome(t, opt(SemanticPrompt{Options: "k=r"}.PromptKind()), PromptRight)
	wantSome(t, opt(SemanticPrompt{Options: "k=c"}.PromptKind()), PromptContinuation)
	wantSome(t, opt(SemanticPrompt{Options: "k=s"}.PromptKind()), PromptSecondary)
	wantNone(t, opt(SemanticPrompt{Options: "k=x"}.PromptKind()))
	wantNone(t, opt(SemanticPrompt{Options: "k=ii"}.PromptKind()))
	wantNone(t, opt(SemanticPrompt{Options: "k="}.PromptKind()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: Option.read err
func TestOptionReadErr(t *testing.T) {
	wantSome(t, opt(SemanticPrompt{Options: "err=some_error"}.Err()), "some_error")
	wantNone(t, opt(SemanticPrompt{Options: "aid=foo"}.Err()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: Option.read redraw
func TestOptionReadRedraw(t *testing.T) {
	wantSome(t, opt(SemanticPrompt{Options: "redraw=1"}.Redraw()), RedrawTrue)
	wantSome(t, opt(SemanticPrompt{Options: "redraw=0"}.Redraw()), RedrawFalse)
	wantSome(t, opt(SemanticPrompt{Options: "redraw=last"}.Redraw()), RedrawLast)
	wantNone(t, opt(SemanticPrompt{Options: "redraw=2"}.Redraw()))
	wantNone(t, opt(SemanticPrompt{Options: "redraw=10"}.Redraw()))
	wantNone(t, opt(SemanticPrompt{Options: "redraw="}.Redraw()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: Option.read special_key
func TestOptionReadSpecialKey(t *testing.T) {
	wantSome(t, opt(SemanticPrompt{Options: "special_key=1"}.SpecialKey()), true)
	wantSome(t, opt(SemanticPrompt{Options: "special_key=0"}.SpecialKey()), false)
	wantNone(t, opt(SemanticPrompt{Options: "special_key=x"}.SpecialKey()))
}

// zig: terminal/osc/parsers/semantic_prompt.zig: Option.read click_events
func TestOptionReadClickEvents(t *testing.T) {
	wantNone(t, opt(SemanticPrompt{Options: "click_events=yes"}.ClickEvents()))
	wantNone(t, opt(SemanticPrompt{Options: "click_events=0"}.ClickEvents()))
	wantSome(t, opt(SemanticPrompt{Options: "click_events=1"}.ClickEvents()), ClickAbsolute)
	wantSome(t, opt(SemanticPrompt{Options: "click_events=2"}.ClickEvents()), ClickRelative)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: Option.read exit_code
func TestOptionReadExitCode(t *testing.T) {
	wantSome(t, opt(SemanticPrompt{Options: "42"}.ExitCode()), 42)
	wantSome(t, opt(SemanticPrompt{Options: "0"}.ExitCode()), 0)
	wantSome(t, opt(SemanticPrompt{Options: "-1"}.ExitCode()), -1)
	wantNone(t, opt(SemanticPrompt{Options: "abc"}.ExitCode()))
	wantSome(t, opt(SemanticPrompt{Options: "127;aid=foo"}.ExitCode()), 127)
}

// zig: terminal/osc/parsers/semantic_prompt.zig: OSC 133: exit codes reject digit separators
func TestOSC133ExitCodesRejectDigitSeparators(t *testing.T) {
	p := NewParser()
	feed(p, "133;D;-4_2;aid=foo")
	cmd := as[SemanticPrompt](t, p.End(0))
	wantNone(t, opt(cmd.ExitCode()))
}
