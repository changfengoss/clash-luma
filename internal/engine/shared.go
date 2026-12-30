package engine

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// The iOS app and packet tunnel can outlive one another. The app manages
// profiles offline. The tunnel can persist selections but cannot replace
// a profile. All writers use atomic rename and compare the file identity
// under the same short-lived App Group lock before committing.
type catalogSync struct {
	calls      sync.Mutex
	coordinate func(func() error) error
	stamp      os.FileInfo
}

var errChangedCatalog = errors.New("配置库已变化，请重新打开配置后重试")

func (e *Engine) stamp() (os.FileInfo, error) {
	return os.Stat(filepath.Join(e.dir, "profiles.json"))
}

func (s *catalogSync) unchanged(f os.FileInfo) bool {
	return s.stamp != nil && os.SameFile(s.stamp, f) && s.stamp.Size() == f.Size() && s.stamp.ModTime().Equal(f.ModTime())
}

// Call with e.mu held. An unchanged catalog costs one stat and no decrypt.
// Never initialize a new catalog if a previously opened file disappears.
func (e *Engine) syncCatalog() error {
	s := e.shared
	f, err := e.stamp()
	if err != nil {
		return errChangedCatalog
	}
	if s.unchanged(f) {
		return nil
	}
	return s.coordinate(func() error {
		f, err := e.stamp()
		if err != nil {
			return errChangedCatalog
		}
		if err = e.openCatalog(); err != nil {
			return err
		}
		s.stamp = f
		clear(e.updates)
		e.loadFailures()
		return nil
	})
}

func (e *Engine) saveShared(c catalog) error {
	s := e.shared
	return s.coordinate(func() error {
		f, err := e.stamp()
		if err != nil || !s.unchanged(f) {
			return errChangedCatalog
		}
		if err = e.writeProfile("profiles.json", c); err != nil {
			return err
		}
		s.stamp, err = e.stamp()
		if err != nil {
			return errChangedCatalog
		}
		e.replaceCatalog(c)
		return nil
	})
}

func (e *Engine) sharedRequest(r Request) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active != nil {
		switch r.Action {
		case "sceneApply", "sceneSave", "sceneDelete", "scenePause", "dnsLog", "dnsQuery", "dnsClear", "dnsCapture", "dnsFlush", "matchImport", "resourceList", "resourceUpdate", "connections", "disconnect", "disconnectAll", "state", "mode", "select", "favorite", "delay", "monitor", "diagnose", "privacyCheck", "nodeSummary", "nodeInfo", "nodeLabel", "bulkFavorite", "batch", "subsetBatch", "cancelBatch", "speed", "cancelSpeed", "usageReport", "exportUsage", "budget", "layout", "exitCheck", "geoList", "geoFetch", "geoPolicy", "geoStatus", "geoPause":
			return nil
		default:
			return errors.New("请先断开 VPN 再管理配置")
		}
	}
	switch r.Action {
	case "folder", "createInbox", "searchProfiles", "draftRead", "draftWrite", "draftDrop", "editNodes", "reviewLinks", "repairIndent", "vpnCheck", "sceneSave", "sceneDelete", "state", "mode", "edit", "download", "parseImport", "previewImport", "previewStoreNodes", "previewAppend", "appendNodes", "mergeDraft", "example", "add", "activate", "refresh", "save", "delete", "previewRefresh", "previewRollback", "applyVersion", "versions", "mixPlan", "mixMembers", "previewMix", "applyMix", "compareProfiles", "guard", "privacyDNS", "usageReport", "exportUsage", "budget", "layout", "resourceList", "resourceUpdate", "connections", "matchImport", "davTest", "davCompare", "davApply", "davStatus", "policy", "applyPolicy", "inspectRules", "importRules", "traceRules", "fetchSet", "archiveList", "autoArchive", "backup", "previewBackup", "restore",
		"batch", "cancelBatch", "geoPlan", "geoBegin", "geoStatus", "geoCancel", "diagnose", "privacyCheck", "exitCheck", "geoList", "geoFetch", "geoPolicy", "geoPause":
	default:
		return errors.New("不支持的操作")
	}
	if r.Profile.Hours != 0 {
		return errors.New("iOS 仅支持手动更新订阅")
	}
	return e.syncCatalog()
}
