//go:build !windows && !darwin && !linux

package desktop

import (
	"context"
	"errors"
	"luma.local/client/internal/engine"
	"os"
)

const Native = false

func Helper(string) error { return errors.New("unsupported platform") }

func Setup(*engine.Engine, *os.File) error { return nil }
func Alert(string)                         {}
func Run(context.Context, *engine.Engine, string, string, bool) error {
	return errors.New("unsupported platform")
}
