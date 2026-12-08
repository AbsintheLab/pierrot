package output

import (
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func TestSiteLookup(t *testing.T) {
	s := NewSite([]entities.CodeOutput{
		out("", "index.html", "h"), out("", "404.html", "n"), out("about", "index.html", "a"),
		out("blog/[id]", "index.html", "b"), out("_pierrot", "x.css", "c"),
		out("en", "index.html", "e"), out("en", "404.html", "en404"),
	})
	cases := []struct {
		url, key string
		status   int
	}{
		{"/", "index.html", 200},
		{"/about", "about/index.html", 200},
		{"/about/", "about/index.html", 200},
		{"/blog/42", "blog/[id]/index.html", 200},
		{"/blog", "404.html", 404},
		{"/blog/1/2", "404.html", 404},
		{"/missing", "404.html", 404},
		{"/en/missing", "en/404.html", 404},
		{"/_pierrot/x.css", "_pierrot/x.css", 200},
		{"/../../etc/passwd", "404.html", 404},
	}
	for _, c := range cases {
		k, st := s.Lookup(c.url)
		if k != c.key || st != c.status {
			t.Errorf("%s: %q %d, expected %q %d", c.url, k, st, c.key, c.status)
		}
	}
	if k, st := NewSite([]entities.CodeOutput{out("", "index.html", "h")}).Lookup("/x"); k != "" || st != 404 {
		t.Errorf("without 404.html: %q %d", k, st)
	}
}
