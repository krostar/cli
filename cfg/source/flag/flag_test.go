package sourceflag

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/krostar/test"
	"github.com/krostar/test/check"

	"github.com/krostar/cli"
)

type configWithFlag struct {
	A string
	B *int
	C map[string]string
	D struct {
		A *string
		B int
	}
	E *struct {
		A string
		B int
	}
}

func Test_Source(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		var cfgForFlags configWithFlag

		src := Source[configWithFlag](&cfgForFlags)
		ctx := cli.NewCommandContext(t.Context())

		cli.SetInitializedFlagsInContext(
			ctx,
			[]cli.Flag{
				cli.NewFlag("a", "", cli.NewFlagValuer(
					&cfgForFlags.C,
					func(s string) (map[string]string, error) {
						m := make(map[string]string)

						for line := range strings.SplitSeq(s, ",") {
							split := strings.SplitN(line, ":", 2)
							switch len(split) {
							case 0:
								continue
							case 1:
								m[split[0]] = ""
							case 2:
								m[split[0]] = split[1]
							default:
								panic("boom")
							}
						}

						return m, nil
					},
					func(m map[string]string) string {
						var out []string
						for key, value := range m {
							out = append(out, key+":"+value)
						}

						return strings.Join(out, ",")
					},
				), ""),
			},
			[]cli.Flag{
				cli.NewBuiltinFlag("a", "", &cfgForFlags.A, ""),
				cli.NewBuiltinPointerFlag("E", "", &cfgForFlags.D.A, ""),
			},
		)
		flagsLocal, flagsPersistent := cli.GetInitializedFlagsFromContext(ctx)

		test.Require(t, len(flagsLocal) == 1 && len(flagsPersistent) == 2)
		test.Assert(t, flagsLocal[0].FromString("a:1,b:2") == nil)
		test.Assert(t, flagsPersistent[0].FromString("str") == nil)
		test.Assert(t, flagsPersistent[1].FromString("str") == nil)

		cfg := new(configWithFlag)
		test.Require(t, src(ctx, cfg) == nil)

		test.Assert(check.Compare(t, cfg, &configWithFlag{
			A: "str",
			C: map[string]string{"a": "1", "b": "2"},
			D: struct {
				A *string
				B int
			}{
				A: new("str"),
			},
		}))
	})

	t.Run("simple structs", func(t *testing.T) {
		type simpleNestedConfig struct {
			Server struct {
				Host string
				Port int
			}
			Database struct {
				DSN string
			}
		}

		var cfgForFlags simpleNestedConfig

		ctx := cli.NewCommandContext(t.Context())
		cli.SetInitializedFlagsInContext(
			ctx,
			[]cli.Flag{
				cli.NewBuiltinFlag("host", "", &cfgForFlags.Server.Host, ""),
				cli.NewBuiltinFlag("port", "", &cfgForFlags.Server.Port, ""),
			},
			[]cli.Flag{
				cli.NewBuiltinFlag("dsn", "", &cfgForFlags.Database.DSN, ""),
			},
		)

		flagsLocal, flagsPersistent := cli.GetInitializedFlagsFromContext(ctx)
		test.Require(t, len(flagsLocal) == 2 && len(flagsPersistent) == 1)

		test.Assert(t, flagsLocal[0].FromString("localhost") == nil)
		test.Assert(t, flagsLocal[1].FromString("8080") == nil)

		test.Assert(t, flagsPersistent[0].FromString("postgres://localhost:5432/db") == nil)

		cfg := new(simpleNestedConfig)
		test.Require(t, Source[simpleNestedConfig](&cfgForFlags)(ctx, cfg) == nil)

		test.Assert(t, cfg.Server.Host == "localhost", "Expected Server.Host to be localhost")
		test.Assert(t, cfg.Server.Port == 8080, "Expected Server.Port to be 8080")
		test.Assert(t, cfg.Database.DSN == "postgres://localhost:5432/db", "Expected Database.DSN to be postgres://localhost:5432/db")
	})

	t.Run("no flags in command", func(t *testing.T) {
		var cfgForFlags configWithFlag

		src := Source[configWithFlag](&cfgForFlags)

		test.Assert(t, src(t.Context(), new(configWithFlag)) == nil)
	})

	t.Run("no flags set", func(t *testing.T) {
		var cfgForFlags configWithFlag

		src := Source[configWithFlag](&cfgForFlags)

		ctx := cli.NewCommandContext(t.Context())
		cli.SetInitializedFlagsInContext(
			ctx,
			[]cli.Flag{cli.NewBuiltinFlag("a", "", &cfgForFlags.A, "")},
			[]cli.Flag{cli.NewBuiltinFlag("b", "", &cfgForFlags.D.B, "")},
		)

		test.Assert(t, src(ctx, new(configWithFlag)) == nil)
	})

	t.Run("dest is not part of config", func(t *testing.T) {
		var (
			cfgForFlags configWithFlag
			flagDest    string
		)

		src := Source[configWithFlag](&cfgForFlags)
		ctx := cli.NewCommandContext(t.Context())
		cli.SetInitializedFlagsInContext(
			ctx,
			[]cli.Flag{cli.NewBuiltinFlag("a", "", &flagDest, "")},
			[]cli.Flag{cli.NewBuiltinFlag("b", "", &cfgForFlags.D.B, "")},
		)
		flagsLocal, flagsPersistent := cli.GetInitializedFlagsFromContext(ctx)
		test.Require(t, len(flagsLocal) == 1 && len(flagsPersistent) == 1)
		test.Assert(t, flagsLocal[0].FromString("str") == nil)
		test.Assert(t, flagsPersistent[0].FromString("42") == nil)

		err := src(ctx, new(configWithFlag))
		test.Assert(t, err != nil && strings.Contains(err.Error(), "some values were not found, make sure the destinations of all flags point to the config"))
	})

	t.Run("dest is a struct", func(t *testing.T) {
		type config struct {
			// time.Time only has unexported fields, and shares its address with the first of them
			At    time.Time
			Other string
		}

		var cfgForFlags config

		ctx := cli.NewCommandContext(t.Context())
		cli.SetInitializedFlagsInContext(ctx, []cli.Flag{
			cli.NewFlag("at", "", cli.NewStringerFlagValuer(&cfgForFlags.At, func(s string) (time.Time, error) {
				return time.Parse(time.RFC3339, s)
			}), ""),
		}, nil)

		flagsLocal, _ := cli.GetInitializedFlagsFromContext(ctx)
		test.Require(t, len(flagsLocal) == 1)
		test.Assert(t, flagsLocal[0].FromString("2026-01-02T03:04:05Z") == nil)

		cfg := config{Other: "untouched"}
		test.Require(t, Source(&cfgForFlags)(ctx, &cfg) == nil)
		test.Assert(t, cfg.At.Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)))
		test.Assert(t, cfg.Other == "untouched")
	})

	t.Run("dest is an unexported field", func(t *testing.T) {
		type config struct {
			direct string
			nested *struct{ value int }
		}

		cfgForFlags := config{nested: new(struct{ value int })}

		ctx := cli.NewCommandContext(t.Context())
		cli.SetInitializedFlagsInContext(ctx, []cli.Flag{
			cli.NewBuiltinFlag("direct", "", &cfgForFlags.direct, ""),
			cli.NewBuiltinFlag("value", "", &cfgForFlags.nested.value, ""),
		}, nil)

		flagsLocal, _ := cli.GetInitializedFlagsFromContext(ctx)
		test.Require(t, len(flagsLocal) == 2)
		test.Assert(t, flagsLocal[0].FromString("str") == nil)
		test.Assert(t, flagsLocal[1].FromString("42") == nil)

		var cfg config
		test.Require(t, Source(&cfgForFlags)(ctx, &cfg) == nil)
		test.Assert(t, cfg.direct == "str")
		test.Assert(t, cfg.nested != nil && cfg.nested.value == 42)
	})

	t.Run("handling embedding results in cfg", func(t *testing.T) {
		type (
			simple   struct{ Bar string }
			embedded struct{ *simple }
		)

		var cfgForFlags simple

		ctx := cli.NewCommandContext(t.Context())
		cli.SetInitializedFlagsInContext(ctx, []cli.Flag{cli.NewBuiltinFlag("bar", "", &cfgForFlags.Bar, "")}, nil)

		flagsLocal, flagsPersistent := cli.GetInitializedFlagsFromContext(ctx)
		test.Require(t, len(flagsLocal) == 1 && len(flagsPersistent) == 0)
		test.Assert(t, flagsLocal[0].FromString("bar") == nil)

		var cfg embedded
		test.Require(t, Source(&embedded{simple: &cfgForFlags})(ctx, &cfg) == nil)
		test.Assert(t, cfg.simple != nil && cfg.Bar == "bar")
	})
}

func Test_ensurePointerInitialized(t *testing.T) {
	for name, tc := range map[string]struct {
		setup       func() reflect.Value
		expectValue func(t *testing.T, applyWO func() error, o, v reflect.Value) (test.TestingT, bool)
	}{
		"non-nil pointer": {
			setup: func() reflect.Value {
				v := &struct{ Field int }{Field: 42}
				return reflect.ValueOf(&v).Elem()
			},
			expectValue: func(t *testing.T, _ func() error, o, v reflect.Value) (test.TestingT, bool) {
				a := v.IsValid() && !v.IsNil()
				b := o.Addr().Pointer() == v.Addr().Pointer()
				return t, a && b
			},
		},
		"nil pointer": {
			setup: func() reflect.Value {
				var v *struct{ Field int }
				return reflect.ValueOf(&v).Elem()
			},
			expectValue: func(t *testing.T, applyWO func() error, o, v reflect.Value) (test.TestingT, bool) {
				a := o.IsNil()
				b := v.IsValid() && !v.IsNil()
				err := applyWO()
				c := !o.IsNil()
				d := o.Pointer() == v.Pointer()
				return t, a && b && err == nil && c && d
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			original := tc.setup()
			result, applyWO := ensurePointerInitialized(original)
			test.Assert(tc.expectValue(t, applyWO, original, result))
		})
	}
}

func Test_reflectSetValue(t *testing.T) {
	for name, tc := range map[string]struct {
		setup              func() (reflect.Value, reflect.Value)
		unsafe             bool
		expectValue        func(t *testing.T, dst, src reflect.Value) (test.TestingT, bool)
		expectErrorMessage string
	}{
		"invalid dst": {
			setup: func() (reflect.Value, reflect.Value) {
				return reflect.Value{}, reflect.ValueOf(42)
			},
			expectErrorMessage: "invalid value: dst.IsValid=false",
		},
		"invalid src": {
			setup: func() (reflect.Value, reflect.Value) {
				var v int
				return reflect.ValueOf(&v).Elem(), reflect.Value{}
			},
			expectErrorMessage: "invalid value: dst.IsValid=true src.IsValid=false",
		},
		"type mismatch": {
			setup: func() (reflect.Value, reflect.Value) {
				var dst int

				src := "string"
				return reflect.ValueOf(&dst).Elem(), reflect.ValueOf(src)
			},
			expectErrorMessage: "type mismatch",
		},
		"can set": {
			setup: func() (reflect.Value, reflect.Value) {
				var dst int

				src := 42
				return reflect.ValueOf(&dst).Elem(), reflect.ValueOf(src)
			},
			expectValue: func(t *testing.T, dst, _ reflect.Value) (test.TestingT, bool) {
				return t, dst.Int() == 42
			},
		},
		"can set with unsafe": {
			setup: func() (reflect.Value, reflect.Value) {
				s := struct{ field int }{}
				src := 42
				return reflect.ValueOf(&s).Elem().FieldByName("field"), reflect.ValueOf(src)
			},
			unsafe: true,
			expectValue: func(t *testing.T, dst, _ reflect.Value) (test.TestingT, bool) {
				return t, dst.Int() == 42
			},
		},
		"not addressable": {
			setup: func() (reflect.Value, reflect.Value) {
				s := struct{ Field int }{}
				src := 42
				field := reflect.ValueOf(s).FieldByName("Field")
				return field, reflect.ValueOf(src)
			},
			expectErrorMessage: "dst is not addressable",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dst, src := tc.setup()

			err := reflectSetValue(dst, src)
			if tc.expectErrorMessage != "" {
				test.Require(t, err != nil && strings.Contains(err.Error(), tc.expectErrorMessage), err)
			} else {
				test.Require(t, err == nil, err)
				test.Assert(tc.expectValue(t, dst, src))
			}
		})
	}
}
