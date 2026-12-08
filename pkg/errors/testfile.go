package errors

import (
	stderrors "errors"
	"fmt"
)

func Unreadable(err error) error {
	return fmt.Errorf("could not read the file: %w", err)
}

func TestFileNoScript() error {
	return stderrors.New("a test file needs a <script> block with the tests")
}

func TestFileTemplate() error {
	return stderrors.New("nothing can go outside the <script>: a test file has no template")
}

func TestGetUnknown(name string) error {
	return fmt.Errorf("get.%s does not exist in test files (only get.Env does)", name)
}

func SleepNeedsUnit() error {
	return stderrors.New("time.Sleep needs a unit: time.Sleep(1).sec() (msec, sec, min, hr, day, week, month or year)")
}

func TestTooManyParams(name string) error {
	return fmt.Errorf("%s takes more than one parameter, but the target is the only one a test receives", name)
}

func NoTestFunctions() error {
	return stderrors.New("no test functions (each top-level function is a test; start a name with _ to make it a helper)")
}

func TestTargetUnavailable(err error) error {
	return fmt.Errorf("some tests take the target, but %w", err)
}

func EnvUndefined(name string) error {
	return fmt.Errorf("get.Env(%q): the variable is not set, neither in the environment nor in the dev.dotenv file", name)
}

func EnvNotLiteral() error {
	return stderrors.New(`get.Env only takes a string literal in double quotes: get.Env("NAME")`)
}

func IndexType() error {
	return stderrors.New("the index type does not exist: the target of a test is the file next to it with the same name minus _test, and the test function receives it as a parameter")
}

func RegexNeedsLiteral(name, keyword string) error {
	return fmt.Errorf(`%s:regex only takes a quoted string literal: %s %s:regex = "..."`, name, keyword, name)
}

func RegexInterp(name string) error {
	return fmt.Errorf("%s:regex only takes a string literal, without ${}", name)
}

func RegexRedeclared(name string) error {
	return fmt.Errorf("%s is already declared as a :regex", name)
}
