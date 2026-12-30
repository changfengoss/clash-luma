package mobile

import "luma.local/client/internal/engine"

func openLibrary(dir string, key []byte, _ bool) (*engine.Engine, error) {
	return engine.NewSharedProtected(dir, key)
}
