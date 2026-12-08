package errors

import (
	stderrors "errors"
	"fmt"
)

func ScriptNotClosed() error {
	return stderrors.New("<script> is never closed with </script>")
}

func ScriptTwice() error {
	return stderrors.New("a file can only have one <script> block")
}

func StyleNotClosed() error {
	return stderrors.New("<style> is never closed with </style>")
}

func CommentNotClosed() error {
	return stderrors.New("the comment <!-- is never closed with -->")
}

func InterpNotClosed() error {
	return stderrors.New("${ has no matching }")
}

func TagNotClosed(name string) error {
	return fmt.Errorf("the tag <%s has no closing >", name)
}

func StyleWithAttributes() error {
	return stderrors.New(`<style> with attributes is not allowed (the CSP blocks it): use a plain <style>, or import "./file.css" in the <script>`)
}

func ScriptInTemplate() error {
	return stderrors.New(`<script> inside the template is not allowed (the CSP blocks it): import "./file" in the <script> instead`)
}

func EventNeedsValue(name string) error {
	return fmt.Errorf("@%s needs a value: @%s={...}", name, name)
}

func EventNeedsBraces(name string) error {
	return fmt.Errorf("@%s takes braces, not quotes: @%s={...}", name, name)
}

func AttrBraceNotClosed(name string) error {
	return fmt.Errorf("{ has no matching } in the attribute %s", name)
}

func AttrQuoteNotClosed(name string) error {
	return fmt.Errorf("the quote in the attribute %s is never closed", name)
}

func AttrNeedsQuotes(name, value string) error {
	return fmt.Errorf(`%s=%s needs quotes to use ${...}: %s="%s"`, name, value, name, value)
}

func ElementNotClosed(tag string) error {
	return fmt.Errorf("<%s> is never closed", tag)
}

func EmptyInterp() error {
	return stderrors.New("${} is empty")
}

func ComponentNotSelfClosing(name string) error {
	return fmt.Errorf("the component <%s> has to be self-closing: <%s />", name, name)
}

func UnmatchedClosingTag(name string) error {
	return fmt.Errorf("</%s> has no matching opening tag", name)
}

func IfNeedsCondition() error {
	return stderrors.New("@if needs a condition")
}

func BreakOutsideFor() error {
	return stderrors.New("@break only works directly inside a @for")
}

func BreakNeedsCondition() error {
	return stderrors.New("@break needs a condition")
}

func BreakNotFirst() error {
	return stderrors.New("@break has to be the first line of the @for, and a @for can only have one")
}

func ElseWithoutIf() error {
	return stderrors.New("@else has no matching @if")
}

func ElseWithCondition() error {
	return stderrors.New("@else takes no condition (there is no @else if): put an @if inside the @else")
}

func EndWithoutBlock(name string) error {
	return fmt.Errorf("@%s has no matching @if or @for", name)
}

func BlockWithoutEnd(name string) error {
	return fmt.Errorf("@%s has no @end", name)
}

func EndlessFor() error {
	return stderrors.New("a @for without a list would repeat forever: use @break condition, @for item in list or @for 0...10")
}

func InvalidFor() error {
	return stderrors.New("invalid @for: use @for, @for item in list or @for 0...10")
}

func RangeTooLong(from, to string, n, limit int) error {
	return fmt.Errorf("the range %s...%s has %d items (at most %d)", from, to, n, limit)
}
