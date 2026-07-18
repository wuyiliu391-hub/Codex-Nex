package secrets

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

type Vault struct {
	mu     sync.RWMutex
	path   string
	values map[string]string
}

func Open(dir string) (*Vault, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	vault := &Vault{
		path:   filepath.Join(dir, "secrets.bin"),
		values: map[string]string{},
	}
	data, err := os.ReadFile(vault.path)
	if errors.Is(err, os.ErrNotExist) {
		return vault, nil
	}
	if err != nil {
		return nil, err
	}
	plaintext, err := unprotect(data)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(plaintext, &vault.values); err != nil {
		return nil, err
	}
	return vault, nil
}

func (v *Vault) Get(key string) (string, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	value, ok := v.values[key]
	return value, ok
}

func (v *Vault) Set(key, value string) error {
	if key == "" {
		return errors.New("secret key is required")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if value == "" {
		delete(v.values, key)
	} else {
		v.values[key] = value
	}
	return v.saveLocked()
}

func (v *Vault) Delete(key string) error {
	return v.Set(key, "")
}

func (v *Vault) saveLocked() error {
	plaintext, err := json.Marshal(v.values)
	if err != nil {
		return err
	}
	ciphertext, err := protect(plaintext)
	if err != nil {
		return err
	}
	tmp := v.path + ".tmp"
	if err := os.WriteFile(tmp, ciphertext, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, v.path)
}
