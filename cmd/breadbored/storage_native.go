//go:build !js || !wasm

package main

import (
	"os"
	"path/filepath"
	"strings"

	blobfs "github.com/weszeloos/doppelbanger/blob/fs"
	"github.com/weszeloos/spork/pkg/blob"
)

func defaultBlobStore() blob.Store { //nolint:ireturn // platform-specific blob.Store factory
	return blob.NewFakeStore()
}

func defaultJobPackCache() blob.Store { //nolint:ireturn // platform-specific blob.Store factory
	cacheRoot := strings.TrimSpace(os.Getenv("BREADBORED_CACHE_DIR"))
	if cacheRoot == "" {
		if userCache, err := os.UserCacheDir(); err == nil && strings.TrimSpace(userCache) != "" {
			cacheRoot = filepath.Join(userCache, "breadbored")
		}
	}

	if cacheRoot != "" {
		if store, err := blobfs.New(cacheRoot); err == nil {
			return store
		}
	}

	return blob.NewFakeStore()
}
