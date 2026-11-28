package main

import (
	"github.com/ViitoJooj/pierrot/internal/commands"
	_ "github.com/ViitoJooj/pierrot/internal/commands/build"
	_ "github.com/ViitoJooj/pierrot/internal/commands/check"
	_ "github.com/ViitoJooj/pierrot/internal/commands/dev"
	_ "github.com/ViitoJooj/pierrot/internal/commands/download"
	_ "github.com/ViitoJooj/pierrot/internal/commands/get"
	_ "github.com/ViitoJooj/pierrot/internal/commands/init"
	_ "github.com/ViitoJooj/pierrot/internal/commands/tauri"
	_ "github.com/ViitoJooj/pierrot/internal/commands/test"
)

func main() {
	commands.Execute()
}
