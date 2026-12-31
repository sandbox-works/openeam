package model

import (
	"errors"
	"testing"
)

func TestCheckDates(t *testing.T) {
	prio := map[string]int{"excel": 50, "monitoring": 60}
	el := func(vals ...string) *Element {
		e := &Element{Key: "V-1", Type: TypeInitiative, Attrs: map[string][]Value{}}
		for i := 0; i+2 < len(vals); i += 3 {
			e.Attrs[vals[i]] = append(e.Attrs[vals[i]], Value{Source: vals[i+1], V: vals[i+2]})
		}
		return e
	}
	bad := el(AttrStartDate, "excel", "2027-06-01", AttrEndDate, "excel", "2027-01-31")
	cases := []struct {
		name    string
		old, e  *Element
		wantErr bool
	}{
		{"new, start after end", nil, bad, true},
		{"new, start equals end", nil, el(AttrStartDate, "excel", "2027-01-31", AttrEndDate, "excel", "2027-01-31"), false},
		{"new, only start", nil, el(AttrStartDate, "excel", "2027-06-01"), false},
		{"old data unchanged", bad, bad, false},
		{"old data, end moved but still before start", bad, el(AttrStartDate, "excel", "2027-06-01", AttrEndDate, "excel", "2027-02-28"), true},
		{"old data fixed", bad, el(AttrStartDate, "excel", "2027-06-01", AttrEndDate, "excel", "2027-12-31"), false},
		// the resolved value counts: the stronger source sets a later end
		{"stronger source wins", nil, el(AttrStartDate, "excel", "2027-06-01", AttrEndDate, "excel", "2027-01-31", AttrEndDate, "monitoring", "2027-12-31"), false},
	}
	for _, c := range cases {
		err := CheckDates(prio, c.old, c.e)
		var de *DatesError
		if got := errors.As(err, &de); got != c.wantErr {
			t.Errorf("%s: error %v, expected error: %v", c.name, err, c.wantErr)
		}
		if de != nil && (de.Start != "2027-06-01" || de.Key != "V-1" || de.Message().Key != "err.dates.start_after_end") {
			t.Errorf("%s: %+v", c.name, de)
		}
	}
}
