//go:build !js || !wasm

package main

import (
	"github.com/weszeloos/spork/pkg/blob"
)

func defaultBlobStore() blob.Store { //nolint:ireturn // platform-specific blob.Store factory
	return blob.NewFakeStore()
}
