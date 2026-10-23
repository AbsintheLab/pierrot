package entities

import "fmt"

type Diag struct {
	Pos Pos
	Msg string
}

func (d Diag) Error() string { return fmt.Sprintf("%s: %s", d.Pos, d.Msg) }
