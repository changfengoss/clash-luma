//go:build !ios

package mobile

import (
	"errors"
	"luma.local/client/internal/engine"
	"luma.local/client/internal/release"
	"runtime"
)

func openLibrary(dir string, key []byte, store bool) (*engine.Engine, error) {
	e, err := engine.NewProtected(dir, runtime.GOOS == "android", key, store)
	if err == nil && runtime.GOOS == "android" && !store {
		updater := release.New(dir)
		e.AttachUpdates(func(action, source, wanted string) (any, error) {
			switch action {
			case "checkUpdate", "downloadUpdate", "updateInfo", "autoCheck", "autoDisable", "autoEnable":
				return updater(action, source, wanted)
			}
			return nil, errors.New("此版本不支持应用更新")
		})
	}
	return e, err
}
