package cli

import (
	"context"
	"os"
	"os/signal"
	"slices"
)

type (
	ctxKey     uint8
	ctxCommand struct {
		localFlags      []Flag
		persistentFlags []Flag
	}
	ctxMetadata map[any]any
)

const (
	ctxKeyCommand ctxKey = iota + 1
	ctxKeyMetadata
	metadataKeyExitLogger
)

// NewCommandContext is called for each command to create a dedicated context.
// Warning: This does not make sense to use outside of a cli mapper.
func NewCommandContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, ctxKeyCommand, new(ctxCommand))
}

func getCommandFromContext(ctx context.Context) *ctxCommand {
	if cmd, ok := ctx.Value(ctxKeyCommand).(*ctxCommand); ok {
		return cmd
	}

	return nil
}

// SetInitializedFlagsInContext stores the initialized local and persistent
// flags for a command in the context. This allows the flags to be accessed
// later, for example, by configuration sources.
// Warning: This function is exposed for cli mappers, you should not use it directly.
func SetInitializedFlagsInContext(ctx context.Context, localFlags, persistentFlags []Flag) {
	if cmd := getCommandFromContext(ctx); cmd != nil {
		cmd.localFlags = localFlags
		cmd.persistentFlags = persistentFlags
	}
}

// GetInitializedFlagsFromContext retrieves the initialized local and
// persistent flags for a command from the context. Returns nil slices if
// no flags are found.
// Warning: This function is exposed for sourcing flag values in configuration loader, you should not use it directly.
func GetInitializedFlagsFromContext(ctx context.Context) ([]Flag, []Flag) {
	if cmd := getCommandFromContext(ctx); cmd != nil {
		return cmd.localFlags, cmd.persistentFlags
	}

	return nil, nil
}

// NewContextWithMetadata creates a new context that includes a metadata
// store. This store can be used to pass arbitrary data between different
// parts of the CLI application. This function should be called at the
// beginning of the CLI application's execution: without it, setting metadata
// does nothing, and getting metadata returns nil.
//
// The store is not safe for concurrent use.
func NewContextWithMetadata(ctx context.Context) context.Context {
	return context.WithValue(ctx, ctxKeyMetadata, make(ctxMetadata))
}

// SetMetadataInContext associates a key-value pair in the global CLI
// metadata store. This allows for storing and retrieving data that needs
// to be accessible across the entire CLI application.
// It does nothing if the context has no metadata store (see NewContextWithMetadata).
func SetMetadataInContext(ctx context.Context, key, value any) {
	if meta, ok := ctx.Value(ctxKeyMetadata).(ctxMetadata); ok {
		meta[key] = value
	}
}

// GetMetadataFromContext retrieves a value from the global CLI metadata
// store based on the provided key. Returns nil if the key is not found,
// or if the context has no metadata store (see NewContextWithMetadata).
func GetMetadataFromContext(ctx context.Context, key any) any {
	if meta, ok := ctx.Value(ctxKeyMetadata).(ctxMetadata); ok {
		return meta[key]
	}

	return nil
}

// NewContextCancelableBySignal creates a new context, with a metadata store
// (see NewContextWithMetadata), that is automatically canceled when any of
// the provided signals is received. This is useful for gracefully shutting
// down the CLI application on interrupt signals (e.g., Ctrl+C).
//
// The returned function cancels the context and stops catching the signals,
// which restores their default behavior: receiving one of them afterward is
// handled as if this function had never been called. It can be called
// multiple times.
func NewContextCancelableBySignal(sig os.Signal, sigs ...os.Signal) (context.Context, func()) {
	return signal.NotifyContext(
		NewContextWithMetadata(context.Background()),
		slices.Concat([]os.Signal{sig}, sigs)...,
	)
}
