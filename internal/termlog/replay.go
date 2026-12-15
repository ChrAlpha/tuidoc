package termlog

import "slices"

// alignment walks the history that a replay window may see reprinted: the
// rows sealed when the window opened, in the order they were sealed. Each row
// is matched with the history at the cursor, the history row the reprint
// should show next, which starts at the first:
//
//   - A row that is not blank is reprinted when its text is at or after the
//     cursor. The cursor passes the first such row, skipping the history rows
//     before it, which the reprint left out: the composer that a run's end
//     sealed, or the history before a reprint that starts later, as Codex's
//     does after its notice that earlier messages are in its transcript.
//   - A skip is a guess that the next row that is not blank checks: if its
//     text is not at or after the cursor but is between where the skip
//     started and the cursor, the skip went wrong and the cursor goes back to
//     it. A skip goes wrong when the reprint opens with a row that an earlier
//     reprint kept, which the history holds after the rows the reprint goes on
//     with: Codex's notice, or Claude Code's banner line with the effort of an
//     earlier resume.
//   - A blank row is reprinted when the cursor is at a blank row, which it
//     passes. Right after rows that were kept as new, it may pass as many
//     history rows that are not blank to reach one: the new rows took their
//     place, as a banner line with another model, effort or tip does.
//   - Any other row is new and kept, and leaves the cursor where it is.
//
// Once the reprint has caught up with the history, the cursor is at its end,
// or at the composer that a run's end sealed, and the rows that follow are
// kept: the rest of what the agent shows, its blank rows and repeated lines
// included.
type alignment struct {
	blank []bool           // whether each history row is blank
	at    map[string][]int // the history rows of each text that is not blank, in order
	next  int              // the cursor
	back  int              // where the last skip started, until the next row that is not blank; or -1
	added int              // how many rows that are not blank were kept as new since the last reprinted row
}

func newAlignment(history []Row) *alignment {
	a := &alignment{blank: make([]bool, len(history)), at: map[string][]int{}, back: -1}
	for i, r := range history {
		if k := r.key(); k == "" {
			a.blank[i] = true
		} else {
			a.at[k] = append(a.at[k], i)
		}
	}
	return a
}

// reprinted reports whether a row with the given key repeats the history, and
// moves the cursor past what it matched.
func (a *alignment) reprinted(key string) bool {
	added := a.added
	a.added = 0
	if key == "" {
		for i := a.next; i <= a.next+added && i < len(a.blank); i++ {
			if a.blank[i] {
				a.next = i + 1
				return true
			}
		}
		return false
	}
	at, back := a.at[key], a.back
	a.back = -1
	if i := firstFrom(at, a.next); i >= 0 {
		if i > a.next {
			a.back = a.next
		}
		a.next = i + 1
		return true
	}
	if back >= 0 {
		if i := firstFrom(at, back); i >= 0 {
			a.next = i + 1
			return true
		}
	}
	a.added = added + 1
	return false
}

// firstFrom returns the first of the ascending indexes at that is at least i,
// or -1.
func firstFrom(at []int, i int) int {
	if j, _ := slices.BinarySearch(at, i); j < len(at) {
		return at[j]
	}
	return -1
}
