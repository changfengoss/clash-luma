//go:build !ios

package mobile

import (
	"luma.local/client/internal/engine"
	"runtime"
)

func openLibrary(dir string, key []byte, store bool) (*engine.Engine, error) {
	return engine.NewProtected(dir, runtime.GOOS == "android", key, store)
}
