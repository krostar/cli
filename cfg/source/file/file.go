// Package sourcefile provides a configuration source that reads a config from a file.
package sourcefile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	clicfg "github.com/krostar/cli/cfg"
)

// Source returns a SourceFunc that reads a config from a file.
//
// getFilename returns the path of the file to read. It receives the config as built by the
// sources applied before this one: if the path comes from a command-line flag, read it
// from the flag destination instead, as the flag source is usually applied last.
//
// unmarshaler decodes the content of the file into the config; any decoder can be adapted,
// for example yaml.NewDecoder(reader).Decode(cfg).
//
// allowNonExisting makes a file that does not exist a no-op instead of an error.
func Source[T any](getFilename func(cfg T) string, unmarshaler func(reader io.Reader, cfg *T) error, allowNonExisting bool) clicfg.SourceFunc[T] {
	return func(_ context.Context, cfg *T) error {
		file, err := os.Open(getFilename(*cfg))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) && allowNonExisting {
				return nil
			}

			return fmt.Errorf("unable to open config file: %w", err)
		}
		defer file.Close()

		if err := unmarshaler(file, cfg); err != nil {
			return fmt.Errorf("unable to decode config: %w", err)
		}

		return nil
	}
}
