//go:build !windows

package envload

func LoadUserShellEnv() error { return nil }
