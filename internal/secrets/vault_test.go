package secrets

import (
	"testing"
)

func TestVaultRoundTrip(t *testing.T) {
	dir := t.TempDir()
	vault, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := vault.Set("provider:test", "secret-value"); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	value, ok := reopened.Get("provider:test")
	if !ok || value != "secret-value" {
		t.Fatalf("unexpected secret: %q, %v", value, ok)
	}
	if err := reopened.Delete("provider:test"); err != nil {
		t.Fatal(err)
	}
	if _, ok := reopened.Get("provider:test"); ok {
		t.Fatal("secret was not deleted")
	}
}
