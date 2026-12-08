package entities

import (
	"strings"
	"testing"
)

func TestLibEntries(t *testing.T) {
	l := NewLib([]LockEntry{
		{Name: "zeta", Version: "1.0.0", Integrity: "sha512-z"},
		{Name: "@kurkle/color", Version: "0.3.4", Integrity: "sha512-b", Indirect: true},
		{Name: "chart.js", Version: "4.5.0", Integrity: "sha512-aaa=="},
	})
	want := Lib{"chart.js@4.5.0[sha512-aaa==]", "zeta@1.0.0[sha512-z]", "@kurkle/color@0.3.4[sha512-b] indirect"}
	if strings.Join(l, "|") != strings.Join(want, "|") {
		t.Errorf("order: %v", l)
	}
	es, err := l.Entries()
	if err != nil || len(es) != 3 || es[2].Name != "@kurkle/color" || !es[2].Indirect || es[0].Version != "4.5.0" || es[0].Integrity != "sha512-aaa==" {
		t.Errorf("entries: %+v %v", es, err)
	}
	for _, bad := range []string{"", "chart.js", "chart.js@4.5.0", "chart.js@4.5.0[md5-x]", "chart.js[sha512-a]", "@4.5.0[sha512-a]", "a@1.0.0[sha512-a] extra", "a@[sha512-a]"} {
		if _, err := (Lib{bad}).Entries(); err == nil {
			t.Errorf("%q should be invalid", bad)
		}
	}
	if _, err := (Lib{"a@1.0.0[sha512-a]", "a@2.0.0[sha512-b]"}).Entries(); err == nil {
		t.Error("repeated name")
	}
}
