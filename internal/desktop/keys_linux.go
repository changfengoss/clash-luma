package desktop

import (
	"bytes"
	"context"
	"encoding/hex"
	"os/exec"
	"time"
)

type Keys struct{}

// Linux Secret Service via libsecret. No secret is passed in argv or the environment.
func (Keys) Seal(id string, key []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/secret-tool", "store", "--label=Luma profile key", "application", "app.luma.client", "catalog", id)
	data := hex.AppendEncode(nil, key)
	defer clear(data)
	cmd.Stdin = bytes.NewReader(data)
	return nil, cmd.Run()
}
func (Keys) Open(id string, _ []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "/usr/bin/secret-tool", "lookup", "application", "app.luma.client", "catalog", id).Output()
	defer clear(data)
	if err != nil {
		return nil, err
	}
	return hex.AppendDecode(nil, bytes.TrimSpace(data))
}
