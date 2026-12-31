[![License](https://img.shields.io/badge/license-MIT-blue)](https://choosealicense.com/licenses/mit/)
![go.mod Go version](https://img.shields.io/github/go-mod/go-version/krostar/cli?label=go)
[![GoDoc](https://img.shields.io/badge/godoc-reference-blue.svg)](https://pkg.go.dev/github.com/krostar/cli)
[![Latest tag](https://img.shields.io/github/v/tag/krostar/cli)](https://github.com/krostar/cli/tags)
[![Go Report](https://goreportcard.com/badge/github.com/krostar/cli)](https://goreportcard.com/report/github.com/krostar/cli)

# cli: Command Line Interface Made Simpler

The `cli` package provides a framework-agnostic way to define command-line interfaces in Go.
Its primary goal is to decouple your application's CLI logic from specific CLI frameworks like `spf13/cobra` or `urfave/cli`.
This allows for easier testing, greater flexibility, and the ability to switch between underlying CLI frameworks without significant code changes.

A mapper is what translates a `cli.CLI` to a framework: the one for `spf13/cobra` is provided (`mapper/spf13/cobra`),
and the `mapper` package contains the test suite any other mapper has to pass.

## Motivation

Existing CLI frameworks, while powerful, often lead to tight coupling.
Changing frameworks can require extensive rewrites.

`cli` aims to solve this by:

- **Abstraction**: Providing a simple, consistent interface for defining commands.
- **Testability**: Making it easy to test command logic in isolation, without framework dependencies.
- **Flexibility**: Allowing you to choose (and change) the underlying CLI framework that best suits your needs.
- **Simplicity**: Focusing on core CLI functionality, avoiding unnecessary complexity.

## API Stability

This project follows [Semantic Versioning](https://semver.org/).

## Usage

### Basic Command

The simplest command implements the `Command` interface:

```go
package main

import (
    "context"
    "os"

    "github.com/krostar/cli"
    spf13cobra "github.com/krostar/cli/mapper/spf13/cobra"
)

type myCommand struct{}

func (myCommand) Execute(ctx context.Context, args []string, dashedArgs []string) error {
    // Your command logic here.
    // args: Positional arguments.
    // dashedArgs: Arguments after a "--".
    return nil
}

func main() {
    cmd := cli.New(myCommand{})
    err := spf13cobra.Execute(context.Background(), os.Args, cmd)
    cli.Exit(context.Background(), err)
}
```

### Adding Subcommands

```go
type subCommand struct{}

func (subCommand) Execute(ctx context.Context, args []string, dashedArgs []string) error {
    // Subcommand logic.
    return nil
}

func main() {
    cmd := cli.New(myCommand{}).AddCommand("sub", subCommand{}) // Add a subcommand named "sub".

    // Or, mount a complete CLI as a subcommand:
    subCLI := cli.New(subCommand{})
    cmd.Mount("another", subCLI)

    err := spf13cobra.Execute(context.Background(), os.Args, cmd)
    cli.Exit(context.Background(), err)
}
```

### Flags

```go
type flagCommand struct {
    name string
    age  int
    tags []string
}

func (c *flagCommand) Flags() []cli.Flag {
    return []cli.Flag{
        cli.NewBuiltinFlag("name", "", &c.name, "Your name"),
        cli.NewBuiltinFlag("age", "", &c.age, "Your age"),
        cli.NewBuiltinSliceFlag("tags", "t", &c.tags, "Comma-separated tags"),
    }
}

func (c *flagCommand) Execute(ctx context.Context, args []string, dashedArgs []string) error {
    // Access flag values: c.name, c.age, c.tags
    return nil
}
```

Flags returned by `PersistentFlags()` are also available to all subcommands.
Flags of any type can be created with `cli.NewFlag` and `cli.NewFlagValuer`:

```go
cli.NewFlag("timeout", "", cli.NewStringerFlagValuer(&c.timeout, time.ParseDuration), "Request timeout")
```

### Hooks

```go
type hookedCommand struct{}

func (hookedCommand) Execute(ctx context.Context, args []string, dashedArgs []string) error {
    // command logic
    return nil
}

func (c hookedCommand) Hook() *cli.Hook {
    return &cli.Hook{
        BeforeCommandExecution: func(ctx context.Context) error {
            // Code to run before Execute.
            return nil
        },
        AfterCommandExecution: func(ctx context.Context) error {
            // Code to run after Execute, whether it failed or not.
            return nil
        },
    }
}
```

Hooks returned by `PersistentHook()` are also executed for all subcommands: before hooks are called from the root
command down to the executed one, after hooks the other way around.

### Errors and exit status

`cli.Exit` writes the error returned by the command (if any) to the standard error stream, and exits with status 255.
Errors can be wrapped to change this behavior:

```go
func (myCommand) Execute(ctx context.Context, args []string, dashedArgs []string) error {
    if len(args) == 0 {
        // also displays the usage of the command
        return cli.NewErrorWithHelp(errors.New("at least one argument is required"))
    }

    if err := doSomething(ctx, args); err != nil {
        // exits with status 3
        return cli.NewErrorWithExitStatus(err, 3)
    }

    return nil
}
```

### Signal Handling

```go
func main() {
    ctx, cancel := cli.NewContextCancelableBySignal(syscall.SIGINT, syscall.SIGTERM)
    defer cancel()

    err := spf13cobra.Execute(ctx, os.Args, /* ... */)
    cli.Exit(ctx, err)
}
```

The returned context also carries the metadata store (see `cli.NewContextWithMetadata`) some features rely on,
like dependency injection or the customization of the exit logger.

## Configuration Management

The `cli` package provides a powerful configuration system through the `cfg` package that allows loading configuration from multiple sources with precedence.

### Configuration Sources

The following sources are supported out of the box:

- **Default Values**: Set default values for your configuration
- **Environment Variables**: Load configuration from environment variables
- **Configuration Files**: Load configuration from YAML/JSON files
- **Command-line Flags**: Load configuration from command-line flags

### Configuration Example

```go
import (
    "io"

    "github.com/goccy/go-yaml"

    "github.com/krostar/cli"
    clicfg "github.com/krostar/cli/cfg"
    sourcedefault "github.com/krostar/cli/cfg/source/default"
    sourceenv "github.com/krostar/cli/cfg/source/env"
    sourcefile "github.com/krostar/cli/cfg/source/file"
    sourceflag "github.com/krostar/cli/cfg/source/flag"
)

// Config structure with environment variable mappings
type Config struct {
    Server struct {
        Host string `env:"SERVER_HOST"`
        Port int    `env:"SERVER_PORT"`
    }
    LogLevel   string `env:"LOG_LEVEL"`
    ConfigFile string `env:"CONFIG_FILE"`
}

// SetDefault implements the default values
func (cfg *Config) SetDefault() {
    cfg.Server.Host = "localhost"
    cfg.Server.Port = 8080
    cfg.LogLevel = "info"
    cfg.ConfigFile = "config.yaml"
}

// Command with configuration
type MyCommand struct {
    config Config
}

// Define flags that map to your configuration
func (cmd *MyCommand) Flags() []cli.Flag {
    return []cli.Flag{
        cli.NewBuiltinFlag("config", "c", &cmd.config.ConfigFile, "Path to config file"),
        cli.NewBuiltinFlag("host", "", &cmd.config.Server.Host, "Server host"),
        cli.NewBuiltinFlag("port", "p", &cmd.config.Server.Port, "Server port"),
        cli.NewBuiltinFlag("log-level", "l", &cmd.config.LogLevel, "Log level"),
    }
}

// The file is the one set by the sources applied before the file source
func getConfigFile(cfg Config) string { return cfg.ConfigFile }

func unmarshalYAML(reader io.Reader, cfg *Config) error { return yaml.NewDecoder(reader).Decode(cfg) }

// Use hooks to load configuration in order of precedence
func (cmd *MyCommand) Hook() *cli.Hook {
    return &cli.Hook{
        BeforeCommandExecution: clicfg.BeforeCommandExecutionHook(
            &cmd.config,
            // Sources are applied in order, with later sources taking precedence
            sourcedefault.Source[Config](),                               // 1. Defaults
            sourcefile.Source(getConfigFile, unmarshalYAML, true),        // 2. Config file (if it exists)
            sourceenv.Source[Config]("APP"),                              // 3. Environment variables
            sourceflag.Source(&cmd.config),                               // 4. Command-line flags
        ),
    }
}
```

Environment variable names are derived from the prefix and the field names (`APP_SERVER_PORT`, `APP_LOGLEVEL`, ...);
the `env` tag adds names to look up first, without the prefix.
See the documentation of each source for details.

## Dependency Injection

The `di` package stores a [dig](https://github.com/uber-go/dig) container in the metadata of the context,
which lets commands declare what they provide, and what they need:

```go
func (rootCommand) PersistentHook() *cli.PersistentHook {
    return &cli.PersistentHook{
        BeforeFlagsDefinition: func(ctx context.Context) error {
            clidi.InitializeContainer(ctx)
            clidi.AddProvider(ctx, func() *slog.Logger { return slog.Default() })
            return nil
        },
    }
}

func (subCommand) Execute(ctx context.Context, args []string, dashedArgs []string) error {
    return clidi.Invoke(ctx, func(logger *slog.Logger) {
        logger.InfoContext(ctx, "hello")
    })
}
```

The context must have a metadata store: use `cli.NewContextCancelableBySignal` or `cli.NewContextWithMetadata`.

## Testing

Commands are regular types: their `Execute` method can be called directly from tests, without any framework.

To test a whole CLI, the `double` package provides fakes of commands (`double.NewFake`), and a spy that records
how commands are used (`double.SpyCLI`); the option `spf13cobra.ForTest(t)` redirects the output of the CLI to the test log:

```go
func Test_CLI(t *testing.T) {
    spy, spied := double.SpyCLI(cli.New(myCommand{}).AddCommand("sub", subCommand{}))

    err := spf13cobra.Execute(t.Context(), []string{"app", "sub", "arg"}, spied, spf13cobra.ForTest(t))
    if err != nil {
        t.Fatal(err)
    }

    spy.AssertCommandMethodCalled(t, []string{"app", "sub"}, "Execute", true)
}
```

## License

This project is licensed under the MIT License - see the LICENSE file for details.
