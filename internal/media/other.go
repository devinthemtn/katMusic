//go:build !linux && !windows

package media

// Start returns controls that do nothing on systems without an integration.
func Start(Handler, uintptr) (Controls, error) { return nop{}, nil }
