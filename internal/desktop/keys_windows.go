package desktop

import (
	"golang.org/x/sys/windows"
	"os"
	"unsafe"
)

type Keys struct{}

func dpapi(id string, data []byte, protect bool) ([]byte, error) {
	if len(data) == 0 || len(data) > 65536 {
		return nil, os.ErrInvalid
	}
	b := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	entropy := []byte("app.luma.profile." + id)
	e := windows.DataBlob{Size: uint32(len(entropy)), Data: &entropy[0]}
	var result windows.DataBlob
	var err error
	if protect {
		err = windows.CryptProtectData(&b, nil, &e, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &result)
	} else {
		err = windows.CryptUnprotectData(&b, nil, &e, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &result)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(result.Data)))
	raw := unsafe.Slice(result.Data, result.Size)
	defer clear(raw)
	return append([]byte(nil), raw...), nil
}
func (Keys) Seal(id string, key []byte) ([]byte, error)     { return dpapi(id, key, true) }
func (Keys) Open(id string, wrapped []byte) ([]byte, error) { return dpapi(id, wrapped, false) }
