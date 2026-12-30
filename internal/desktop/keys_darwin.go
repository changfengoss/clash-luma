package desktop

import (
	"github.com/ebitengine/purego"
	"os"
	"unsafe"
)

type Keys struct{}

const service = "app.luma.client.profile"

func securityAPI() (uintptr, error) {
	return purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_NOW|purego.RTLD_LOCAL)
}
func (Keys) Seal(id string, key []byte) ([]byte, error) {
	lib, err := securityAPI()
	if err != nil {
		return nil, err
	}
	defer purego.Dlclose(lib)
	var add func(uintptr, uint32, string, uint32, string, uint32, *byte, uintptr) int32
	purego.RegisterLibFunc(&add, lib, "SecKeychainAddGenericPassword")
	if add(0, uint32(len(service)), service, uint32(len(id)), id, uint32(len(key)), &key[0], 0) != 0 {
		return nil, os.ErrPermission
	}
	return nil, nil
}
func (Keys) Open(id string, _ []byte) ([]byte, error) {
	lib, err := securityAPI()
	if err != nil {
		return nil, err
	}
	defer purego.Dlclose(lib)
	var find func(uintptr, uint32, string, uint32, string, *uint32, *unsafe.Pointer, uintptr) int32
	var release func(uintptr, unsafe.Pointer) int32
	purego.RegisterLibFunc(&find, lib, "SecKeychainFindGenericPassword")
	purego.RegisterLibFunc(&release, lib, "SecKeychainItemFreeContent")
	var size uint32
	var raw unsafe.Pointer
	if find(0, uint32(len(service)), service, uint32(len(id)), id, &size, &raw, 0) != 0 {
		return nil, os.ErrPermission
	}
	defer release(0, raw)
	if size != 32 || raw == nil {
		return nil, os.ErrInvalid
	}
	return append([]byte(nil), unsafe.Slice((*byte)(raw), 32)...), nil
}
