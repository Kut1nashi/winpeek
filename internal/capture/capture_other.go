//go:build !windows

package capture

import (
	"errors"
	"image"

	"github.com/Kut1nashi/winpeek/internal/window"
)

var errUnsupported = errors.New("winpeek screen capture requires Windows")

func VirtualScreenBounds() (window.Rect, error) {
	return window.Rect{}, errUnsupported
}

func Region(rect window.Rect) (*image.NRGBA, error) {
	return nil, errUnsupported
}

func Screen() (*image.NRGBA, window.Rect, error) {
	return nil, window.Rect{}, errUnsupported
}

func Window(info window.Info, screenFallback bool) (*image.NRGBA, string, error) {
	return nil, "", errUnsupported
}
