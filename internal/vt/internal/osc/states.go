// Ported from Ghostty src/terminal/osc.zig at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

type parseFunc func(p *Parser, terminator byte) Command

type captureMode uint8

const (
	captureNone captureMode = iota
	captureFixed
	captureAllocating
)

// The special states come first. stateStart is zero, which no transition leads
// to, so it doubles as "no transition" in stateNext.
const (
	stateStart state = iota
	stateInvalid
	stateUnknown
	stateUnknownTruncated
	firstNumberState
)

// numbers are the commands that are implemented, with how their body is
// captured and parsed.
var numbers = []struct {
	number  string
	capture captureMode
	parse   parseFunc
}{
	{"0", captureFixed, (*Parser).parseWindowTitle},
	{"1", captureFixed, (*Parser).parseWindowIcon},
	{"2", captureFixed, (*Parser).parseWindowTitle},
	{"4", captureFixed, colorParser(OSC4)},
	{"5", captureFixed, colorParser(OSC5)},
	{"7", captureFixed, (*Parser).parsePwd},
	{"8", captureFixed, (*Parser).parseHyperlink},
	{"9", captureFixed, (*Parser).parseOSC9},
	{"10", captureFixed, colorParser(OSC10)},
	{"11", captureFixed, colorParser(OSC11)},
	{"12", captureFixed, colorParser(OSC12)},
	{"13", captureFixed, colorParser(OSC13)},
	{"14", captureFixed, colorParser(OSC14)},
	{"15", captureFixed, colorParser(OSC15)},
	{"16", captureFixed, colorParser(OSC16)},
	{"17", captureFixed, colorParser(OSC17)},
	{"18", captureFixed, colorParser(OSC18)},
	{"19", captureFixed, colorParser(OSC19)},
	{"22", captureFixed, (*Parser).parseMouseShape},
	{"104", captureFixed, colorParser(OSC104)},
	{"105", captureFixed, colorParser(OSC105)},
	{"110", captureFixed, colorParser(OSC110)},
	{"111", captureFixed, colorParser(OSC111)},
	{"112", captureFixed, colorParser(OSC112)},
	{"113", captureFixed, colorParser(OSC113)},
	{"114", captureFixed, colorParser(OSC114)},
	{"115", captureFixed, colorParser(OSC115)},
	{"116", captureFixed, colorParser(OSC116)},
	{"117", captureFixed, colorParser(OSC117)},
	{"118", captureFixed, colorParser(OSC118)},
	{"119", captureFixed, colorParser(OSC119)},
	{"133", captureFixed, (*Parser).parseSemanticPrompt},
	{"777", captureFixed, (*Parser).parseRxvt},
	{"1337", captureFixed, (*Parser).parseITerm2},
	{"7501", captureAllocating, (*Parser).parseProgramStatus},
}

// The state machine over numbers, indexed by state. A state exists for every
// prefix of every number.
var (
	stateNames   []string
	stateNext    [][10]state
	stateCapture []captureMode
	stateParse   []parseFunc
)

func init() {
	add := func(name string) state {
		stateNames = append(stateNames, name)
		stateNext = append(stateNext, [10]state{})
		stateCapture = append(stateCapture, captureNone)
		stateParse = append(stateParse, nil)
		return state(len(stateNames) - 1)
	}
	for range firstNumberState {
		add("")
	}
	for _, n := range numbers {
		s := stateStart
		for i := range len(n.number) {
			next := &stateNext[s][n.number[i]-'0']
			if *next == stateStart {
				// add may move the array that next points into.
				ns := add(n.number[:i+1])
				stateNext[s][n.number[i]-'0'] = ns
				s = ns
				continue
			}
			s = *next
		}
		stateCapture[s] = n.capture
		stateParse[s] = n.parse
	}
}
