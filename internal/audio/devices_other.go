//go:build !windows

package audio

func ListInputDevices() []string {
	return []string{"Default"}
}
