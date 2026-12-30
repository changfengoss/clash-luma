package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Keep only the fixed asset URL, never a signed redirect, node or subscription.
// A partial is only a hint until the server confirms the same representation.
type geoPartial struct {
	Stage       string `json:",omitempty"`
	Source      string
	Tag         string
	Size, Total int64
	Digest      [32]byte
}

func strongETag(tag string) bool {
	if len(tag) < 2 || len(tag) > 512 || tag[0] != '"' || tag[len(tag)-1] != '"' {
		return false
	}
	for _, c := range tag[1 : len(tag)-1] {
		if c < 33 || c > 126 || c == '"' {
			return false
		}
	}
	return true
}

func (f geoFile) partialPath(p geoPartial) string {
	if p.Stage != "" {
		prefix := ".luma-geo-" + filepath.Base(f.path) + "-"
		if !strings.HasPrefix(p.Stage, prefix) {
			return ""
		}
		if _, err := strconv.ParseUint(p.Stage[len(prefix):], 10, 64); err != nil {
			return ""
		}
		return filepath.Join(filepath.Dir(f.path), p.Stage)
	}
	return f.path + ".part"
}

func (f geoFile) discardPart() {
	if p := f.partial(); p.Stage != "" {
		_ = os.Remove(f.partialPath(p))
	}
	_ = os.Remove(f.path + ".part.json")
	_ = os.Remove(f.path + ".part")
}

func (f geoFile) partial() (p geoPartial) {
	info, err := os.Lstat(f.path + ".part.json")
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return
	}
	b, err := os.ReadFile(f.path + ".part.json")
	if err != nil || json.Unmarshal(b, &p) != nil || p.Source != f.source || !strongETag(p.Tag) ||
		p.Size <= 0 || p.Total <= p.Size || p.Total > maxGeoSize {
		return geoPartial{}
	}
	info, err = os.Lstat(f.partialPath(p))
	if err != nil || !info.Mode().IsRegular() || info.Size() < p.Size || info.Size() > maxGeoSize || time.Since(info.ModTime()) > 7*24*time.Hour {
		return geoPartial{}
	}
	return
}

func (f geoFile) keepPart(path string, p geoPartial) {
	if p.Size <= 0 || p.Total <= p.Size || p.Total > maxGeoSize || !strongETag(p.Tag) {
		return
	}
	p.Stage = ""
	if os.Rename(path, f.path+".part") != nil {
		return
	}
	if writeJSON(filepath.Dir(f.path), filepath.Base(f.path)+".part.json", p) != nil {
		f.discardPart()
	}
}

func (p geoPartial) matches(resp *http.Response) bool {
	// We ask for the entire suffix. Reject multipart, shifted or truncated ranges.
	return p.Size > 0 && resp.StatusCode == http.StatusPartialContent && resp.Header.Get("ETag") == p.Tag &&
		!strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "multipart/") &&
		resp.Header.Get("Content-Range") == fmt.Sprintf("bytes %d-%d/%d", p.Size, p.Total-1, p.Total) &&
		(resp.ContentLength < 0 || resp.ContentLength == p.Total-p.Size)
}

func (e *Engine) fetchGeo(ctx context.Context, j *geoJob, client *http.Client, f geoFile) error {
	// A cancelled WebView job may still be checkpointing while the user retries.
	e.geoIO.Lock()
	defer e.geoIO.Unlock()
	if ctx.Err() != nil {
		return errGeoChanged
	}
	// Only prune this asset's own expired numeric stages, never an
	// arbitrary path from a manifest or a new stage from another process.
	dir := filepath.Dir(f.path)
	if entries, err := os.ReadDir(dir); err == nil {
		for _, entry := range entries {
			path := f.partialPath(geoPartial{Stage: entry.Name()})
			if path == "" || !entry.Type().IsRegular() {
				continue
			}
			if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) > 7*24*time.Hour {
				_ = os.Remove(path)
			}
		}
	}
	p := f.partial()
	if p.Size == 0 {
		f.discardPart()
	}
	for {
		if ctx.Err() != nil {
			return errGeoChanged
		}
		err := e.transferGeo(ctx, j, client, f, p)
		if err != errGeoRestart || p.Size == 0 {
			return err
		}
		f.discardPart()
		p = geoPartial{}
	}
}

// Copy from a separate file. Never append to a path supplied by metadata.
func (f geoFile) copyPrefix(out io.Writer, p geoPartial) bool {
	file, err := os.Open(f.partialPath(p))
	if err != nil {
		return false
	}
	defer file.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(file, p.Size))
	return err == nil && n == p.Size && p.Digest == [32]byte(h.Sum(nil))
}

func identityEncoding(r *http.Response) bool {
	return !r.Uncompressed && (r.Header.Get("Content-Encoding") == "" || strings.EqualFold(r.Header.Get("Content-Encoding"), "identity"))
}

// Publish a checkpoint only after flushing its prefix. A process kill may
// leave extra bytes in the stage. A retry authenticates exactly Size bytes,
// discards the unsaved suffix and copies into an independent new stage.
type geoCheckpoint struct {
	f    geoFile
	part geoPartial
	file *os.File
	hash hash.Hash
	last time.Time
	size int64
}

func (w *geoCheckpoint) Write(b []byte) (int, error) {
	w.size += int64(len(b))
	if w.part.Total <= w.size || w.part.Total > maxGeoSize || !strongETag(w.part.Tag) ||
		(w.size-w.part.Size < 1<<20 && time.Since(w.last) < 8*time.Second) {
		return len(b), nil
	}
	w.last = time.Now()
	next := w.part
	next.Size = w.size
	next.Digest = [32]byte(w.hash.Sum(nil))
	next.Stage = filepath.Base(w.file.Name())
	if w.f.partialPath(next) != w.file.Name() || w.file.Sync() != nil {
		return len(b), nil
	}
	if writeJSON(filepath.Dir(w.f.path), filepath.Base(w.f.path)+".part.json", next) == nil {
		if w.part.Stage != "" && w.part.Stage != next.Stage {
			_ = os.Remove(w.f.partialPath(w.part))
		}
		w.part = next
	}
	return len(b), nil
}
