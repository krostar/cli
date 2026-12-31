// Package sourceenv provides a configuration source that reads a config from environment variables.
package sourceenv

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"

	clicfg "github.com/krostar/cli/cfg"
)

// Source returns a SourceFunc that updates a config from environment variables.
// It uses reflection to traverse the config struct and sets fields based on environment variables.
//
// The environment variable names are derived from the struct field names, converted to uppercase,
// with nested fields separated by underscores, and prefixed with envPrefix: with the prefix "APP",
// the field Server.Port is set from APP_SERVER_PORT. Names are sanitized with SanitizeName.
//
// The `env` struct tag customizes this behavior:
//   - `env:"A,B"` adds environment variable names to look up, comma separated. They are used
//     without prefix (but are sanitized with SanitizeName too), and have priority over the derived name.
//   - `env:"-"` ignores the field.
//   - `env:"^"` on an embedded struct (or pointer to struct) uses the names of the parent for its
//     fields, instead of nesting them under the name of the embedded type.
//
// Booleans, strings, integers, floats, complex numbers, and pointers to them are handled;
// finding a variable for a field of another type is an error. Types are handled through their
// kind: a time.Duration is an integer, which expects nanoseconds and not "5s".
// Unexported fields are ignored.
// An empty environment variable is handled as if it was not set, and a nil pointer is only
// allocated when a variable is found for it.
func Source[T any](envPrefix string) clicfg.SourceFunc[T] {
	return func(_ context.Context, cfg *T) error {
		_, err := recursivelyWalkThroughReflectValue(os.LookupEnv, reflect.ValueOf(cfg).Elem(), envPrefix, nil)

		return err
	}
}

// recursivelyWalkThroughReflectValue recursively traverses a reflect.Value and sets fields from environment variables.
//
//	lookupEnv is a function to lookup environment variables.
//	v is the current reflect.Value being processed.
//	envPrefix is the prefix for the environment variable names.
//	additionalEnvsToLookup are additional environment variable names specified in the `env` tag.
//
// It returns a boolean indicating if at least one environment variable was found and an error if any occurred.
func recursivelyWalkThroughReflectValue(lookupEnv func(string) (string, bool), v reflect.Value, envPrefix string, additionalEnvsToLookup []string) (bool, error) {
	t := v.Type()

	switch t.Kind() {
	case reflect.Pointer: // if it's a pointer, dereference it and continue recursively
		if !v.IsNil() {
			return recursivelyWalkThroughReflectValue(lookupEnv, v.Elem(), envPrefix, additionalEnvsToLookup)
		}

		// if the pointer is nil, create a new value of the underlying type
		newV := reflect.New(v.Type().Elem())
		// recursively process the new value
		atLeastOneEnvFound, err := recursivelyWalkThroughReflectValue(lookupEnv, newV.Elem(), envPrefix, additionalEnvsToLookup)
		// if at least one environment variable was found for the nested struct, set the pointer
		if atLeastOneEnvFound {
			v.Set(newV)
		}

		return atLeastOneEnvFound, err

	case reflect.Struct: // if it's a struct, iterate over its fields
		var (
			errs            []error
			atLeastOneFound bool
		)

		for i := range v.NumField() {
			tfield := t.Field(i)
			tag := tfield.Tag.Get("env")

			embeddedStruct := tfield.Anonymous && tfield.Type.Kind() == reflect.Struct
			unexported := tfield.PkgPath != ""
			skipped := tag == "-"

			// skip unexported fields that are not embedded structs, and fields with `env:"-"`
			if skipped || (unexported && !embeddedStruct) {
				continue
			}

			newEnvPrefix := envPrefix + "_" + strings.ToUpper(tfield.Name)

			// unlike for unexported fields above, pointers to struct are handled here: they can
			// be set as long as they are exported
			embeddedStructPointer := tfield.Anonymous && tfield.Type.Kind() == reflect.Pointer && tfield.Type.Elem().Kind() == reflect.Struct
			if (embeddedStruct || embeddedStructPointer) && tag == "^" {
				newEnvPrefix = envPrefix
			}

			// recursively process each field, constructing the environment variable name
			envFound, err := recursivelyWalkThroughReflectValue(lookupEnv, v.Field(i), newEnvPrefix, strings.Split(tag, ","))
			if envFound {
				atLeastOneFound = true
			}

			errs = append(errs, err)
		}

		return atLeastOneFound, errors.Join(errs...)

	default: // for primitive types, try to find the corresponding environment variable
		var envName, rawEnv string

		for _, envToLookup := range slices.Concat(additionalEnvsToLookup, []string{envPrefix}) {
			envToLookup = strings.TrimSpace(envToLookup)
			if envToLookup == "" {
				continue
			}

			name := SanitizeName(envToLookup)
			// an empty environment variable is handled as if it was not set
			if env, _ := lookupEnv(name); env != "" {
				envName, rawEnv = name, env
				break
			}
		}

		// no environment variable is found (or it is empty), return
		if rawEnv == "" {
			return false, nil
		}

		if err := setReflectValueFromString(v, rawEnv); err != nil {
			return true, fmt.Errorf("unable to use environment variable %s: %w", envName, err)
		}

		return true, nil
	}
}

// setReflectValueFromString converts raw to the type of v, and sets it.
func setReflectValueFromString(v reflect.Value, raw string) error {
	t := v.Type()

	switch k := t.Kind(); k {
	case reflect.Bool:
		vv, err := strconv.ParseBool(raw)
		if err != nil {
			return err
		}

		v.SetBool(vv)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		vv, err := strconv.ParseInt(raw, 10, t.Bits())
		if err != nil {
			return err
		}

		v.SetInt(vv)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		vv, err := strconv.ParseUint(raw, 10, t.Bits())
		if err != nil {
			return err
		}

		v.SetUint(vv)
	case reflect.Float32, reflect.Float64:
		vv, err := strconv.ParseFloat(raw, t.Bits())
		if err != nil {
			return err
		}

		v.SetFloat(vv)
	case reflect.Complex64, reflect.Complex128:
		vv, err := strconv.ParseComplex(raw, t.Bits())
		if err != nil {
			return err
		}

		v.SetComplex(vv)
	case reflect.String:
		v.SetString(raw)
	default:
		return fmt.Errorf("unhandled type %s", k)
	}

	return nil
}
