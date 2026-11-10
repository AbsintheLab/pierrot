package entities

import "fmt"

type Diag struct {
	Pos Pos
	Msg string
	// Len é o tamanho do trecho com problema (0 quando não se sabe).
	Len int
}

func (d Diag) Error() string { return fmt.Sprintf("%s: %s", d.Pos, d.Msg) }
