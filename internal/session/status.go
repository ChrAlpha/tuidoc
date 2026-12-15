package session

import (
	"slices"
	"strings"

	"github.com/ChrAlpha/tuidoc/internal/arbiter"
	"github.com/ChrAlpha/tuidoc/internal/vt"
)

// maxRecords bounds the records of one program, its own included.
const maxRecords = 256

// records holds a program's OSC 7501 records as reported: its own (the root,
// ID "") and child records by ID. Nothing here reads screen text.
type records struct {
	root     *vt.ProgramStatus
	children []vt.ProgramStatus // least recently reported first
}

// apply takes one report. A report replaces the record with its ID; a clear
// without an ID drops every record, and with an ID that record and its
// descendants. Past maxRecords the child reported longest ago goes.
func (rs *records) apply(r vt.ProgramStatus) {
	switch {
	case r.State == vt.ProgramClear && r.ID == "":
		*rs = records{}
	case r.State == vt.ProgramClear:
		rs.children = slices.DeleteFunc(rs.children, func(c vt.ProgramStatus) bool {
			return c.ID == r.ID || strings.HasPrefix(c.ID, r.ID+"/")
		})
	case r.ID == "":
		rs.root = &r
	default:
		rs.children = slices.DeleteFunc(rs.children, func(c vt.ProgramStatus) bool { return c.ID == r.ID })
		if len(rs.children) == maxRecords-1 {
			rs.children = rs.children[1:]
		}
		rs.children = append(rs.children, r)
	}
}

// effective is the state a session acts on and reports.
type effective struct {
	State   arbiter.ProgramState
	Blocked vt.BlockedKind
	Msg     string
}

// effective is blocked, with that record's kind and message, if any record is
// blocked (the root first, then the children, least recently reported first);
// else the root's state; else unknown. A child record alone can thus block a program, as
// Codex's trust screen does.
func (rs *records) effective() effective {
	if rs.root != nil && rs.root.State == vt.ProgramBlocked {
		return effective{arbiter.StateBlocked, rs.root.Kind, rs.root.Msg}
	}
	for _, c := range rs.children {
		if c.State == vt.ProgramBlocked {
			return effective{arbiter.StateBlocked, c.Kind, c.Msg}
		}
	}
	if rs.root == nil {
		return effective{}
	}
	return effective{programState(rs.root.State), rs.root.Kind, rs.root.Msg}
}

// programState maps a reported state other than clear to the arbiter's.
func programState(s vt.ProgramState) arbiter.ProgramState {
	switch s {
	case vt.ProgramIdle:
		return arbiter.StateIdle
	case vt.ProgramWorking:
		return arbiter.StateWorking
	case vt.ProgramDone:
		return arbiter.StateDone
	case vt.ProgramBlocked:
		return arbiter.StateBlocked
	case vt.ProgramError:
		return arbiter.StateError
	}
	return arbiter.StateUnknown
}
