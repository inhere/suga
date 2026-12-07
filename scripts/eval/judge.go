package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// judgeMinVariants and judgeMaxVariants bound the candidates of one blind
// judgement: `suga decide` takes 2..8 options.
const (
	judgeMinVariants = 2
	judgeMaxVariants = 8
)

// judgeHome is the SUGA_HOME of the judge, under the output directory.
func judgeHome(out string) string { return filepath.Join(out, "judge-home") }

// judgePreflight checks the --judge preconditions before any result is
// written: the variant count, a config source for the judge, a judge-home with
// a config.yaml and a suga binary that has `decide`. Any failure is an
// argument error, never a silent skip.
func judgePreflight(o options) error {
	if n := len(o.variants); n < judgeMinVariants || n > judgeMaxVariants {
		return fmt.Errorf("--judge needs %d..%d variants, got %d", judgeMinVariants, judgeMaxVariants, n)
	}
	if o.judgeConfigFrom == "" {
		return errors.New("--judge needs a judge config source: give --config-from or --judge-config-from")
	}
	home := judgeHome(o.out)
	if err := os.MkdirAll(home, 0o755); err != nil {
		return fmt.Errorf("judge-home: %w", err)
	}
	// writeConfig does not create the directory and always writes config.yaml
	// on success, so a source dir without config.yaml fails right here.
	if err := writeConfig(home, o.judgeConfigFrom, 0, nil); err != nil {
		return fmt.Errorf("judge-home config.yaml: %w", err)
	}
	bin, err := filepath.Abs(o.bin)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := runCmd(ctx, bin, []string{"decide", "--help"}, home, isolatedEnv(home)); err != nil {
		return fmt.Errorf("--judge: this suga binary cannot run `decide --help` (too old?): %w", err)
	}
	return nil
}
