// Package sourcedefault provides a configuration source that sets the default values of a config.
package sourcedefault

import (
	"context"
	"reflect"

	clicfg "github.com/krostar/cli/cfg"
)

// Source returns a SourceFunc that sets default values for a config.
// It walks the config recursively and calls SetDefault() on the config and on any
// exported field (whatever its type) that implements it with a pointer receiver.
//
// Nested fields are handled before the struct they belong to, which lets a struct
// override the defaults of its fields. A nil pointer is only allocated when it,
// or something it contains, implements SetDefault().
// Elements of slices, arrays and maps, and values of interfaces, are not visited.
func Source[T any]() clicfg.SourceFunc[T] {
	return func(_ context.Context, cfg *T) error {
		recursivelySetDefault(reflect.ValueOf(cfg))
		return nil
	}
}

// recursivelySetDefault walks v bottom-up and calls SetDefault() on every node that implements it.
// It returns true if at least one SetDefault was called within the subtree, which drives nil-pointer
// materialization: a nil pointer is only set when something inside actually needs defaults applied.
func recursivelySetDefault(v reflect.Value) bool {
	type defaultSetter interface {
		SetDefault()
	}

	switch v.Kind() {
	case reflect.Pointer:
		tmpV := v

		if v.IsNil() {
			tmpV = reflect.New(v.Type().Elem())
		}

		anySet := recursivelySetDefault(tmpV.Elem())
		if setter, ok := reflect.TypeAssert[defaultSetter](tmpV); ok {
			setter.SetDefault()

			anySet = true
		}

		if v.IsNil() && anySet {
			v.Set(tmpV)
		}

		return anySet

	case reflect.Struct:
		t := v.Type()

		var anySet bool

		for i := range v.NumField() {
			// unexported fields cannot be set via reflect
			if !t.Field(i).IsExported() {
				continue
			}

			field := v.Field(i)

			// Recurse first so nested defaults are applied before this field's own SetDefault.
			if recursivelySetDefault(field) {
				anySet = true
			}

			// pointers have already been handled by the recursion above
			if field.Kind() != reflect.Pointer && field.CanAddr() {
				if setter, ok := reflect.TypeAssert[defaultSetter](field.Addr()); ok {
					setter.SetDefault()

					anySet = true
				}
			}
		}

		return anySet

	default:
		return false
	}
}
