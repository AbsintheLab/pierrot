package compiler

import (
	"regexp"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func TestExpandPropShorthand(t *testing.T) {
	res, diags := projectWith(t, siteWith(`.x{margin:1px}`,
		"<script>\n import { Box } from \"../../components/box.pierrot\";\n</script><Box a=\"one\" b=\"two\" />",
		map[string]string{
			"src/components/box.pierrot": "<script>\n let a: string;\n let b: string;\n function f() {}\n</script><p>{a}{b} ${a} {other}</p><button @click={f}>x</button>",
		}), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	out := allOutput(res)
	if !strings.Contains(out, "onetwo one {other}") {
		t.Errorf("{prop} was not expanded like ${prop} (or {other} was touched):\n%s", out)
	}
}

func TestPropShorthandKeepsEventsAndInterpolation(t *testing.T) {
	got := expandPropShorthand("<b>{a}</b>${a}<i @click={a}>{b}</i>{a}{a}", []entities.Prop{{Name: "a"}})
	if want := "<b>${a}</b>${a}<i @click={a}>{b}</i>${a}${a}"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFunctionPropInEventIsCalled(t *testing.T) {
	res, diags := projectWith(t, siteWith(`.x{margin:1px}`,
		"<script>\n import { Box } from \"../../components/box.pierrot\";\n let n = 0;\n function inc() { n = n + 1; }\n</script><Box acao={inc} />",
		map[string]string{
			"src/components/box.pierrot": "<script>\n let acao: Function;\n</script><button @click={acao}>x</button>",
		}), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	if out := allOutput(res); !regexp.MustCompile(`"click",\w+=>\{let \w+=\w+\(\)`).MatchString(out) {
		t.Errorf("the function passed as a prop is not called on click:\n%s", out)
	}
}
