// Package clidi provides dependency injection to commands, through a go.uber.org/dig
// container stored in the metadata of the context.
//
// The container is typically initialized and filled with providers in persistent hooks
// (cli.PersistentHook), and used by commands with Invoke.
package clidi

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/dig"

	"github.com/krostar/cli"
)

type contextKey int8

const (
	contextKeyDIContainer contextKey = iota + 1
	contextKeyDIProvideErrors
)

type (
	// In alias dig.In to have only one import for DI in most case.
	In = dig.In
	// Out alias dig.Out to have only one import for DI in most case.
	Out = dig.Out
)

// InitializeContainer creates the DI container and sets it in the context.
// The context must have a metadata store (see cli.NewContextWithMetadata),
// otherwise the container is not stored and Invoke fails.
func InitializeContainer(ctx context.Context, opts ...dig.Option) {
	cli.SetMetadataInContext(ctx, contextKeyDIContainer, dig.New(opts...))
}

// AddProvider adds a constructor function (f) to the dig.Container stored in
// the context. Any errors encountered during provider registration are
// collected and can be retrieved later using Invoke.
// It does nothing if the container is not initialized (see InitializeContainer).
func AddProvider(ctx context.Context, f any, opts ...dig.ProvideOption) {
	container, exists := cli.GetMetadataFromContext(ctx, contextKeyDIContainer).(*dig.Container)
	if !exists {
		return
	}

	if err := container.Provide(f, opts...); err != nil {
		var errs []error
		if previous, ok := cli.GetMetadataFromContext(ctx, contextKeyDIProvideErrors).([]error); ok {
			errs = previous
		}

		cli.SetMetadataInContext(ctx, contextKeyDIProvideErrors, append(errs, err))
	}
}

// Invoke executes a function (f) using the dig.Container stored in the
// context. It first checks for any errors that occurred during provider
// registration and returns them if found. If the container is not found
// in the context, it returns an error. Otherwise, it invokes the function
// using the container, handling dependency injection.
func Invoke(ctx context.Context, f any, opts ...dig.InvokeOption) error {
	container, exists := cli.GetMetadataFromContext(ctx, contextKeyDIContainer).(*dig.Container)
	if !exists {
		return errors.New("container is unset in the context")
	}

	if errs, ok := cli.GetMetadataFromContext(ctx, contextKeyDIProvideErrors).([]error); ok && len(errs) > 0 {
		return fmt.Errorf("provider error: %w", errors.Join(errs...))
	}

	if err := container.Invoke(f, opts...); err != nil {
		return dig.RootCause(err)
	}

	return nil
}
