package npm

import "testing"

var versions = []string{"0.0.3", "0.1.0", "0.1.5", "0.2.0", "1.0.0", "1.2.3", "1.2.9", "1.3.0", "1.10.0", "2.0.0", "2.1.0-beta.1", "2.1.0", "3.0.0-rc.1"}

func TestRanges(t *testing.T) {
	cases := []struct{ rng, want string }{
		{"*", "2.1.0"},
		{"", "2.1.0"},
		{"x", "2.1.0"},
		{"1", "1.10.0"},
		{"1.x", "1.10.0"},
		{"1.2", "1.2.9"},
		{"1.2.3", "1.2.3"},
		{"=1.2.3", "1.2.3"},
		{"^1.2.3", "1.10.0"},
		{"^1.3.0", "1.10.0"},
		{"^0.1.0", "0.1.5"},
		{"^0.0.3", "0.0.3"},
		{"~1.2.3", "1.2.9"},
		{"~1.2", "1.2.9"},
		{"~1", "1.10.0"},
		{">=1.2.3 <1.3.0", "1.2.9"},
		{">1.2.9", "2.1.0"},
		{">=2", "2.1.0"},
		{"<1", "0.2.0"},
		{"<=1.2", "1.2.9"},
		{"1.0.0 - 1.2.3", "1.2.3"},
		{"1 - 2", "2.1.0"},
		{"^0.1.0 || ^1.2.3", "1.10.0"},
		{"2.1.0-beta.1", "2.1.0-beta.1"},
		{">=2.0.0", "2.1.0"},
	}
	for _, c := range cases {
		r, err := ParseRange(c.rng)
		if err != nil {
			t.Errorf("%q: %v", c.rng, err)
			continue
		}
		got, ok := Highest(versions, r)
		if !ok || got != c.want {
			t.Errorf("%q: %q, expected %q", c.rng, got, c.want)
		}
	}
}

func TestRangeNone(t *testing.T) {
	r, _ := ParseRange("^5.0.0")
	if _, ok := Highest(versions, r); ok {
		t.Error("should not find one")
	}
	a, _ := ParseRange("^1.0.0")
	b, _ := ParseRange("^2.0.0")
	if _, ok := Highest(versions, a, b); ok {
		t.Error("incompatible ranges")
	}
	a, _ = ParseRange("^1.2.0")
	b, _ = ParseRange("~1.2.3")
	if got, ok := Highest(versions, a, b); !ok || got != "1.2.9" {
		t.Errorf("intersection: %q", got)
	}
	if _, err := ParseRange("foo.bar"); err == nil {
		t.Error("an invalid range should fail")
	}
}

func TestVersionOrder(t *testing.T) {
	order := []string{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.1", "1.10.0"}
	for i := 1; i < len(order); i++ {
		a, _ := ParseVersion(order[i-1])
		b, _ := ParseVersion(order[i])
		if a.cmp(b) >= 0 || b.cmp(a) <= 0 {
			t.Errorf("%s should be less than %s", order[i-1], order[i])
		}
	}
}
