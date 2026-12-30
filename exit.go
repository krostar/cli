package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
)

// Exit terminates the CLI application, handling errors and setting the
// appropriate exit status code.
//
// Without error, the exit status is 0. Otherwise the message of the error is
// written to the exit logger, and the exit status is the one provided by the
// error if it is an ExitStatusError (see NewErrorWithExitStatus), 255 otherwise.
//
// The exit logger is closed before exiting, which makes sure the message is flushed.
// This includes the default one, os.Stderr: provide another logger if this is an issue.
func Exit(ctx context.Context, err error, options ...ExitOption) {
	o := exitOptions{
		exitFunc:      os.Exit,
		getLoggerFunc: getExitLoggerFromMetadata,
	}

	for _, option := range options {
		option(&o)
	}

	var (
		msg    string
		status uint8
	)

	if err != nil {
		if errWithStatus, ok := errors.AsType[ExitStatusError](err); ok {
			status = errWithStatus.ExitStatus()
		} else {
			status = 255
		}

		msg = err.Error()
	}

	writer := o.getLoggerFunc(ctx)

	if msg != "" {
		if _, err := io.WriteString(writer, msg+"\n"); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "unable to write program exit message: %v\n", err)
		}
	}

	if err := writer.Close(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "unable to close writer: %v\n", err)
	}

	o.exitFunc(int(status))
}

type exitOptions struct {
	exitFunc      func(int)
	getLoggerFunc func(context.Context) io.WriteCloser
}

// ExitOption defines the function signature for options that can be passed to the Exit function.
type ExitOption func(*exitOptions)

// WithExitFunc allows overriding the default exit function (os.Exit) with a
// custom function. This is primarily useful for testing.
func WithExitFunc(exitFunc func(status int)) ExitOption {
	return func(o *exitOptions) {
		o.exitFunc = exitFunc
	}
}

// WithExitLoggerFunc allows overriding the way to get the writer the exit
// message is written to. By default, it is the one set with
// SetExitLoggerInMetadata, or os.Stderr if there is none.
func WithExitLoggerFunc(getLoggerFunc func(context.Context) io.WriteCloser) ExitOption {
	return func(o *exitOptions) {
		o.getLoggerFunc = getLoggerFunc
	}
}

// SetExitLoggerInMetadata sets the logger used by the CLI to write the exit message if any, inside the metadata.
// By default, the Exit func tries to find the logger in the metadata.
// It requires the context to have a metadata store (see NewContextWithMetadata).
func SetExitLoggerInMetadata(ctx context.Context, writer io.WriteCloser) {
	SetMetadataInContext(ctx, metadataKeyExitLogger, writer)
}

func getExitLoggerFromMetadata(ctx context.Context) io.WriteCloser {
	rawWriter := GetMetadataFromContext(ctx, metadataKeyExitLogger)
	if writer, ok := rawWriter.(io.WriteCloser); ok {
		return writer
	}

	return os.Stderr
}
