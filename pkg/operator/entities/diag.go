package entities

import "fmt"

// Diag is a problem found in a source file, reported at Pos. Len is the length
// of the offending text when it is known and 0 otherwise; the editor uses it
// to underline the exact span. Diag implements error, which lets
// compiler.JoinDiags turn a list of them into a single error message.
type Diag struct {
	Pos Pos
	Msg string

	Len int
}

func (d Diag) Error() string { return fmt.Sprintf("%s: %s", d.Pos, d.Msg) }
