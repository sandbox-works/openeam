package model

// Tests of the model only (types, fields, enum values), without store, import
// and server. In package model.

import (
	"testing"
	"unicode"

	"github.com/sandbox-works/openeam/lang"
)

// TestEnglishEnumValuesConsistent: within a drop-down list the English values
// are written consistently, all lower case or all with a capital first letter.
func TestEnglishEnumValuesConsistent(t *testing.T) {
	for _, td := range Types {
		for _, a := range td.Attrs {
			if a.Kind != "enum" {
				continue
			}
			upper := map[bool][]string{}
			for _, v := range a.Enum {
				l := lang.EnumLabel("en", a.Name, v)
				r := []rune(l)[0]
				upper[unicode.IsUpper(r)] = append(upper[unicode.IsUpper(r)], l)
			}
			if len(upper[true]) > 0 && len(upper[false]) > 0 {
				t.Errorf("%s: upper %v, lower %v", a.Name, upper[true], upper[false])
			}
		}
	}
	if lang.EnumLabel("en", AttrCapabilityKind, CapKindSteering) != "steering" {
		t.Errorf("steering: %s", lang.EnumLabel("en", AttrCapabilityKind, CapKindSteering))
	}
}
