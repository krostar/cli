// Package sourceflag provides a configuration source that reads a config from command-line flags.
package sourceflag

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"unsafe"

	"github.com/krostar/cli"
	clicfg "github.com/krostar/cli/cfg"
)

// Source returns a SourceFunc that applies command-line flag values to a configuration struct.
//
// It uses reflection to find fields in the config struct that match the flag destinations
// and updates them with the flag values. It's designed to work with the context-based flag
// initialization system in the CLI package.
//
// The flagDest parameter is a pointer to the struct instance where flag values are stored.
// This is usually the same instance that contains the fields used as flag destinations in the
// command's Flags() and PersistentFlags() methods.
//
// Only flags that have been set are applied, which leaves the values of other sources
// untouched. The destination of every flag that is set must be reachable from flagDest
// (as a field, possibly nested or behind pointers), otherwise an error is returned.
//
// A command only knows the flags it defines (Flags and PersistentFlags): persistent flags defined
// by a parent command are not applied by the source of its subcommands, the parent is
// responsible for loading them (from its PersistentHook for example).
//
// The returned SourceFunc can be used in a BeforeCommandExecutionHook to load configuration
// from command-line flags. It should typically be the last source in the hook to ensure
// flag values take precedence over other configuration sources.
//
// Example:
//
//	type Config struct {
//		LogLevel string
//		Port     int
//	}
//
//	type MyCommand struct {
//		config Config
//	}
//
//	func (c *MyCommand) Flags() []cli.Flag {
//		return []cli.Flag{
//			cli.NewBuiltinFlag("log-level", "l", &c.config.LogLevel, "Set logging level"),
//			cli.NewBuiltinFlag("port", "p", &c.config.Port, "Set server port"),
//		}
//	}
//
//	func (c *MyCommand) Hook() *cli.Hook {
//		return &cli.Hook{
//			BeforeCommandExecution: clicfg.BeforeCommandExecutionHook(
//				&c.config,
//				// Apply flag values last for highest precedence
//				sourceflag.Source[Config](&c.config),
//			),
//		}
//	}
func Source[T any](flagDest *T) clicfg.SourceFunc[T] {
	return func(ctx context.Context, cfg *T) error {
		// address and type of every value set by a flag
		destinations := make(map[unsafe.Pointer]reflect.Type)
		{
			localFlags, persistentFlags := cli.GetInitializedFlagsFromContext(ctx)
			for _, flag := range slices.Concat(localFlags, persistentFlags) {
				if flag.IsSet() {
					destination := reflect.ValueOf(flag.Destination())
					destinations[destination.UnsafePointer()] = destination.Type().Elem()
				}
			}

			if len(destinations) == 0 {
				return nil
			}
		}

		if err := recursivelyWalkThroughReflectValue(destinations, reflect.ValueOf(flagDest).Elem(), reflect.ValueOf(cfg).Elem()); err != nil {
			return fmt.Errorf("unable to walk through config: %v", err)
		}

		if len(destinations) != 0 {
			return errors.New("some values were not found, make sure the destinations of all flags point to the config")
		}

		return nil
	}
}

// recursivelyWalkThroughReflectValue recursively traverses two reflect.Values (v1 and v2)
// and updates fields in v2 with values from v1 based on the destinations in the map.
//
// This is an internal helper function that handles the complex task of walking through
// struct fields, following pointers, and copying values from flag destinations to the
// corresponding fields in the target configuration.
//
// Parameters:
//   - destinations: The address and type of the values set by flags.
//     When a matching value is found and processed, its address is removed from this map.
//   - v1: The reflect.Value of the flag destination struct containing flag values
//   - v2: The reflect.Value of the config struct where values should be copied to
//   - applyWOs: The writing operations to apply, last one first, once a value is copied.
//     They set the nil pointers of v2 that had to be allocated to reach the value.
//
// A value is copied when both its address and its type match a destination, whatever its
// kind: the address alone is not enough, as a struct and its first field share the same one.
// Otherwise, pointers are followed, and struct fields are processed one by one.
//
// It returns an error if any occurred during processing.
//
// At the end of successful processing, the destinations map should be empty, indicating that
// all flag values were successfully transferred to the config struct.
func recursivelyWalkThroughReflectValue(destinations map[unsafe.Pointer]reflect.Type, v1, v2 reflect.Value, applyWOs ...func() error) error {
	// every value set by a flag has already been copied, there is nothing left to look for
	if len(destinations) == 0 {
		return nil
	}

	// v1 is the destination of a flag that is set: a flag writes to this address, and expects this type.
	// The type is compared too because a struct and its first field have the same address.
	if v1.CanAddr() && destinations[v1.Addr().UnsafePointer()] == v1.Type() {
		// copy the value set by the flag to the config
		if err := reflectSetValue(v2, v1); err != nil {
			return fmt.Errorf("unable to set value: %v", err)
		}

		// the destination is handled, which is how the caller knows none was left out
		delete(destinations, v1.Addr().UnsafePointer())

		// v2 may have been reached through pointers that were nil in the config, and for which
		// a value was allocated: now that there is something to store, attach them to the config
		if err := applyAllWritingOperations(applyWOs); err != nil {
			return fmt.Errorf("unable to apply all writing operations: %v", err)
		}

		return nil
	}

	// v1 is not a destination itself, but it may contain some
	switch v1.Kind() {
	case reflect.Pointer:
		// no flag can write behind a nil pointer
		if v1.IsNil() {
			return nil
		}

		// the matching pointer of the config may be nil: continue with a newly allocated value, that
		// is only set in the config (through applyWO) if a destination is found behind this pointer,
		// to leave the config untouched otherwise
		v2ptr, applyWO := ensurePointerInitialized(v2)

		return recursivelyWalkThroughReflectValue(destinations, v1.Elem(), v2ptr.Elem(), append(applyWOs, applyWO)...)

	case reflect.Struct:
		// v1 and v2 have the same type: look for destinations in each field, exported or not
		var errs []error
		for i := range v1.NumField() {
			errs = append(errs, recursivelyWalkThroughReflectValue(destinations, v1.Field(i), v2.Field(i), applyWOs...))
		}

		return errors.Join(errs...)

	default:
		// other kinds (builtin types, maps, slices, ...) cannot contain the destination of a flag
		return nil
	}
}

// ensurePointerInitialized returns v if it is a non-nil pointer. Otherwise it returns a newly
// allocated pointer of the same type, and the function to call to set v with it.
func ensurePointerInitialized(v reflect.Value) (reflect.Value, func() error) {
	if !v.IsNil() {
		return v, func() error { return nil }
	}

	oldV := v
	newV := reflect.New(v.Type().Elem())

	return newV, func() error {
		return reflectSetValue(oldV, newV)
	}
}

// reflectSetValue sets dst with the value of src, including when one of them
// is (or belongs to) an unexported field, which reflect refuses to read or write.
func reflectSetValue(dst, src reflect.Value) error {
	// a zero reflect.Value holds nothing to read, or to write to
	if !dst.IsValid() || !src.IsValid() {
		return fmt.Errorf("invalid value: dst.IsValid=%v src.IsValid=%v", dst.IsValid(), src.IsValid())
	}

	// reflect panics when types differ
	if dst.Type() != src.Type() {
		return fmt.Errorf("type mismatch: %v != %v", dst.Type(), src.Type())
	}

	// src was obtained through an unexported field: reflect refuses to use it as a source.
	// Get the same value from its address instead, which removes that restriction.
	if !src.CanInterface() && src.CanAddr() {
		src = reflect.NewAt(src.Type(), unsafe.Pointer(src.UnsafeAddr())).Elem()
	}

	// regular case: dst is addressable, and was not obtained through an unexported field
	if dst.CanSet() {
		dst.Set(src)
		return nil
	}

	// dst has no address (it is not reached through a pointer), there is nowhere to write to
	if !dst.CanAddr() {
		return fmt.Errorf("dst is not addressable; type=%v", dst.Type())
	}

	// dst was obtained through an unexported field: same workaround as for src
	dst = reflect.NewAt(dst.Type(), unsafe.Pointer(dst.UnsafeAddr())).Elem()
	dst.Set(src)

	return nil
}

// applyAllWritingOperations calls the provided functions, last one first: pointers are
// attached to the config from the deepest one to the closest of the root.
func applyAllWritingOperations(wo []func() error) error {
	for _, apply := range slices.Backward(wo) {
		if err := apply(); err != nil {
			return err
		}
	}

	return nil
}
