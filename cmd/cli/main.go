package main

import (
	"github.com/AbsintheLab/pierrot/internal/tui"
	_ "github.com/AbsintheLab/pierrot/internal/tui/build"
	_ "github.com/AbsintheLab/pierrot/internal/tui/cache"
	_ "github.com/AbsintheLab/pierrot/internal/tui/dev"
	_ "github.com/AbsintheLab/pierrot/internal/tui/download"
	_ "github.com/AbsintheLab/pierrot/internal/tui/init"
	_ "github.com/AbsintheLab/pierrot/internal/tui/test"
)

func main() {
	tui.Execute("0.0.1")
}
