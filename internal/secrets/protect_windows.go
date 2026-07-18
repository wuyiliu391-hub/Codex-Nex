//go:build windows

package secrets

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

func protect(plaintext []byte) ([]byte, error) {
	input := blob(plaintext)
	var output windows.DataBlob
	if err := windows.CryptProtectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output); err != nil {
		return nil, fmt.Errorf("protect secrets: %w", err)
	}
	return copyAndFree(output), nil
}

func unprotect(ciphertext []byte) ([]byte, error) {
	input := blob(ciphertext)
	var output windows.DataBlob
	if err := windows.CryptUnprotectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output); err != nil {
		return nil, fmt.Errorf("unprotect secrets: %w", err)
	}
	return copyAndFree(output), nil
}

func blob(data []byte) windows.DataBlob {
	if len(data) == 0 {
		return windows.DataBlob{}
	}
	return windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
}

func copyAndFree(data windows.DataBlob) []byte {
	if data.Data == nil || data.Size == 0 {
		return nil
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(data.Data)))
	return append([]byte(nil), unsafe.Slice(data.Data, data.Size)...)
}
