//go:build !js || !wasm

package client

import (
	"image/png"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/weszeloos/spork/pkg/errors"
)

func saveImagePNG(img *ebiten.Image, path string) error {
	if img == nil || path == "" {
		return errors.NewAssertionError(nil, "client.saveImagePNG", "image and path must be non-empty")
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return errors.NewCreateError(err, "client.Screenshot", "create output directory")
	}

	f, err := os.Create(filepath.Clean(path))
	if err != nil {
		return errors.NewCreateError(err, "client.Screenshot", "create png file")
	}

	encErr := png.Encode(f, img)
	closeErr := f.Close()

	if encErr != nil {
		return errors.NewCreateError(encErr, "client.Screenshot", "encode png")
	}

	if closeErr != nil {
		return errors.NewCloseError(closeErr, "client.Screenshot", "close png file")
	}

	return nil
}
