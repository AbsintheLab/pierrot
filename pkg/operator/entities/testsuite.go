package entities

// TestTarget is the file a <name>_test.pierrot exercises: the file with the
// same name next to it. Path is absolute and Kind is pierrot, html, css, script
// or file, which decides how the runner opens it (a page of the site, the html
// file itself, an empty page that links the css, or a page that loads the
// bundled script).
type TestTarget struct {
	Path string
	Kind string
}

// TestCase is one top-level function of a test file, and each one is a test.
// A function with a parameter receives the target page (WithTarget); one
// without parameters only calls TypeScript code. Line is where the function
// starts, for messages.
type TestCase struct {
	Name       string
	WithTarget bool
	Line       int
}

// TestSuite is a compiled _test.pierrot file. Bundle is an ES module that
// exports the tests as `__tests`, ready for the browser runner. Target is nil
// when no test takes the target. Origins lists the origins (http://host:port)
// of get.Env values that are URLs, so the runner can point them at the local
// test server.
type TestSuite struct {
	File  string
	Tests []TestCase

	Target *TestTarget

	Bundle []byte

	Origins []string
}

// TestOptions are the flags of `pierrot test`. Wait is how many milliseconds
// actions and expect() keep retrying before failing, and Timeout the limit for
// one test. Seed fixes the values that Gen() produces. UpdateSnapshots rewrites
// the toMatchScreenshot baselines, and KeepScreenshots keeps the capture and
// the diff of failed comparisons instead of deleting them after the run.
type TestOptions struct {
	Paths   []string
	Wait    int
	Timeout int
	Browser string
	Headed  bool
	Filter  string
	Seed    int64

	UpdateSnapshots bool
	KeepScreenshots bool
}

type TestSummary struct {
	Files   int
	Passed  int
	Failed  int
	Seed    int64
	Aborted string
}

func (s *TestSummary) Ok() bool { return s.Failed == 0 && s.Aborted == "" }
