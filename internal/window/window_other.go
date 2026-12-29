//go:build !windows

package window

import "errors"

var errUnsupported = errors.New("winpeek window enumeration requires Windows")

func EnableDPIAwareness() {}

func List() ([]Info, error) {
	return nil, errUnsupported
}
