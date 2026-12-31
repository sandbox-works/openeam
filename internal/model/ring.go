package model

import (
	"sort"
	"strings"

	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// No rings in 'is part of'
//
// A new relation 'A is part of B' is rejected if B is already (directly or
// via further levels) part of A, or if A = B. The check is in PutRelation of
// both stores and so applies on every way: manual maintenance, import,
// multi-sheet import and /api/v1. It applies only on creation; rings from
// old data remain (recreated in tests with AllowRing).
// ---------------------------------------------------------------------------

const partOf = RelPartOf

// RingError means the relation would create a ring. Path is the existing
// path from To back to From.
type RingError struct {
	From, To string
	Path     []string
}

// Error returns the message in German.
func (e *RingError) Error() string { return e.Message().In(lang.Default) }

// Message returns the message for display in any language.
func (e *RingError) Message() lang.Msg {
	switch {
	case e.From == e.To:
		return lang.NewMsg("err.ring.self", "from", e.From, "to", e.To)
	case len(e.Path) > 2:
		return lang.NewMsg("err.ring.exists_via", "from", e.From, "to", e.To, "via", strings.Join(e.Path[1:len(e.Path)-1], ", "))
	}
	return lang.NewMsg("err.ring.exists", "from", e.From, "to", e.To)
}

// CheckRing checks a new relation; edges returns all existing 'is part of'
// relations as key → parent keys.
func CheckRing(r *Relation, edges func() (map[string][]string, error)) error {
	if r.Type != partOf || r.AllowRing {
		return nil
	}
	if r.From == r.To {
		return &RingError{From: r.From, To: r.To, Path: []string{r.From}}
	}
	up, err := edges()
	if err != nil {
		return err
	}
	if p := RingPath(up, r.To, r.From); p != nil {
		return &RingError{From: r.From, To: r.To, Path: p}
	}
	return nil
}

// RingPath returns the shortest path from start via 'is part of' to goal,
// nil if there is none. Each element only once (safe against cycles, also with old rings).
func RingPath(up map[string][]string, start, goal string) []string {
	prev := map[string]string{start: ""}
	queue := []string{start}
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		if k == goal {
			var path []string
			for x := k; x != ""; x = prev[x] {
				path = append([]string{x}, path...)
			}
			return path
		}
		next := append([]string(nil), up[k]...)
		sort.Strings(next) // same path in both stores
		for _, p := range next {
			if _, seen := prev[p]; !seen {
				prev[p] = k
				queue = append(queue, p)
			}
		}
	}
	return nil
}
