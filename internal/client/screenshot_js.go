//go:build js && wasm

package client

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/weszeloos/spork/pkg/errors"
)

func saveImagePNG(_ *ebiten.Image, _ string) error {
	return errors.NewImplementationError(nil, "client.Screenshot", "file screenshots unsupported in wasm")
}
