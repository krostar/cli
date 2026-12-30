package mapper

import (
	"io"
)

// TestingT is the subset of *testing.T required to log.
// The testing type is only described by the methods it requires, to keep testing
// libraries out of the dependencies of the programs built with a mapper.
type TestingT interface {
	Logf(format string, args ...any)
}

// TestWriter creates an io.Writer implementation suitable for testing CLI output.
// It forwards all written data to the log of the provided testing type, with a
// "[CLI]: " prefix that helps to distinguish CLI output from other test output.
func TestWriter(t TestingT) io.Writer {
	return &writerWithPrefix{t: t, prefix: "[CLI]: "}
}

// writerWithPrefix is an io.Writer implementation that adds a consistent prefix
// to all written output before logging it.
type writerWithPrefix struct {
	t      TestingT
	prefix string
}

func (pw *writerWithPrefix) Write(p []byte) (int, error) {
	pw.t.Logf("%s%s", pw.prefix, p)

	return len(p), nil
}
