// Package clicfgvalidator provides a way to validate a config once it is loaded.
package clicfgvalidator

import (
	"errors"
	"fmt"
	"reflect"
)

// Validate walks cfg and calls Validate() on the config and on any exported field
// (whatever its type) that implements it.
// When a type implements Validate(), its sub-fields are not visited, the type
// is responsible for validating them. It includes a struct that gets the method from
// a type it embeds: its other fields are not visited.
// Nil pointers are skipped; elements of slices, arrays and maps, and values of
// interfaces, are not visited.
// Errors are annotated with the dot-separated field path, e.g. "Sub.Field: invalid".
func Validate[T any](cfg *T) error {
	return recursivelyValidate(reflect.ValueOf(cfg), "")
}

// recursivelyValidate validates v, which is found at the provided path of the config
// (empty for the config itself). It stops at the first value that implements
// Validate(), and otherwise goes deeper through pointers and struct fields.
func recursivelyValidate(v reflect.Value, path string) error {
	type validator interface {
		Validate() error
	}

	// prefixes the error with the path of the value that failed to validate
	wrapErr := func(err error) error {
		if err == nil || path == "" {
			return err
		}
		return fmt.Errorf("%s: %w", path, err)
	}

	// v is a pointer: validate what it points to
	if v.Kind() == reflect.Pointer {
		// there is nothing to validate behind a nil pointer
		if v.IsNil() {
			return nil
		}

		// the pointer implements Validate(): call it, the type is responsible for what it contains
		if vv, ok := reflect.TypeAssert[validator](v); ok {
			return wrapErr(vv.Validate())
		}

		// otherwise, look at the pointed value
		return recursivelyValidate(v.Elem(), path)
	}

	// v is not a pointer, but Validate() is usually defined with a pointer receiver:
	// look for the method on the address of v (which only values reached through a
	// pointer, like the fields of the config, have)
	if v.CanAddr() {
		if vv, ok := reflect.TypeAssert[validator](v.Addr()); ok {
			return wrapErr(vv.Validate())
		}
	}

	// v does not implement Validate(): only structs can contain values that do
	if v.Kind() != reflect.Struct {
		return nil
	}

	// validate each field, and report all the errors at once
	var errs []error

	for i := range v.NumField() {
		// unexported fields cannot be accessed through reflection
		field := v.Type().Field(i)
		if !field.IsExported() {
			continue
		}

		fieldPath := field.Name
		if path != "" {
			fieldPath = path + "." + field.Name
		}

		errs = append(errs, recursivelyValidate(v.Field(i), fieldPath))
	}

	return errors.Join(errs...)
}
