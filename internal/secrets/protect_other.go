//go:build !windows

package secrets

func protect(plaintext []byte) ([]byte, error) {
	return append([]byte(nil), plaintext...), nil
}

func unprotect(ciphertext []byte) ([]byte, error) {
	return append([]byte(nil), ciphertext...), nil
}
