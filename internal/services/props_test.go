package services

import (
	"github.com/ViitoJooj/pierrot/internal/entities"
	"strings"
	"testing"
)

func TestExpandPropShorthand(t *testing.T) {
	res, diags := projectWith(t, siteWith(`.x{margin:1px}`,
		"<script>\n import { Box } from \"../../components/box.pierrot\";\n</script><Box a=\"um\" b=\"dois\" />",
		map[string]string{
			"src/components/box.pierrot": "<script>\n let a: string;\n let b: string;\n function f() {}\n</script><p>{a}{b} ${a} {nao}</p><button @click={f}>x</button>",
		}), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	out := allOutput(res)
	if !strings.Contains(out, "umdois um {nao}") {
		t.Errorf("{prop} não foi expandido como ${prop} (ou {nao} foi mexido):\n%s", out)
	}
}

func TestPropShorthandKeepsEventsAndInterpolation(t *testing.T) {
	got := expandPropShorthand("<b>{a}</b>${a}<i @click={a}>{b}</i>{a}{a}", []entities.Prop{{Name: "a"}})
	if want := "<b>${a}</b>${a}<i @click={a}>{b}</i>${a}${a}"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
