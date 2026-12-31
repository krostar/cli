// Package spf13cobra maps a cli.CLI to github.com/spf13/cobra, which
// handles the parsing of arguments and flags, and the help messages.
package spf13cobra

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/krostar/cli"
	mapper "github.com/krostar/cli/mapper/internal"
)

// Execute executes the CLI with the spf13/cobra backend.
// It builds a Cobra command tree from the provided cli.CLI instance,
// sets the command arguments, applies any provided options, and executes the command.
//
// Note: Unless the CLI already has a name, the first argument in args (if present)
// is used as the CLI name and removed from the argument list passed to the actual
// command. This is what is expected when os.Args is provided.
// As the name is set on the provided CLI, executing it a second time requires
// arguments without the name.
func Execute(ctx context.Context, args []string, c *cli.CLI, opts ...Option) error {
	// set CLI name from the first argument (typically the binary name)
	// and remove it from the arguments passed to the command
	if c.Name == "" && len(args) > 0 {
		c.Name = args[0]
		args = args[1:]
	}

	command, err := buildCobraCommandFromCLIRecursively(ctx, c)
	if err != nil {
		return fmt.Errorf("unable to build cobra command from cli: %w", err)
	}

	command.SetArgs(args)

	for _, opt := range opts {
		opt(command)
	}

	return command.Execute()
}

// Option is a function type for configuring a cobra.Command before execution.
// This allows for customizing various aspects of the command behavior.
type Option func(p *cobra.Command)

// ForTest returns an Option that configures a cobra.Command for testing purposes.
// It redirects both standard output and error streams to the test's logging system
// with a "[CLI]: " prefix, making CLI output clearly identifiable in test logs.
//
// The testing type is only described by the methods it requires (which *testing.T
// provides), to keep testing libraries out of the dependencies of the programs
// built with this package.
func ForTest(t mapper.TestingT) Option {
	writer := mapper.TestWriter(t)

	return func(p *cobra.Command) {
		p.SetOut(writer)
		p.SetErr(writer)
	}
}
