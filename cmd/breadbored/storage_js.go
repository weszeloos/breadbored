//go:build js && wasm

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"syscall/js"
	"time"

	"github.com/weszeloos/spork/pkg/blob"
	"github.com/weszeloos/spork/pkg/errors"
)

type localStorageStore struct {
	prefix string
}

func defaultBlobStore() blob.Store {
	return &localStorageStore{prefix: "breadbored:"}
}

func defaultJobPackCache() blob.Store {
	return &localStorageStore{prefix: "breadbored:cache:"}
}

func (s *localStorageStore) Put(
	_ context.Context,
	key string,
	r io.Reader,
	_ ...blob.PutOption,
) (blob.ObjectInfo, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return blob.ObjectInfo{}, errors.NewOpenError(err, "localStorage.Put", "read payload")
	}

	storage := js.Global().Get("localStorage")
	storage.Call("setItem", s.prefix+key, base64.StdEncoding.EncodeToString(data))

	return blob.ObjectInfo{
		Key:       key,
		SizeBytes: int64(len(data)),
	}, nil
}

func (s *localStorageStore) Get(_ context.Context, key string) (io.ReadCloser, blob.ObjectInfo, error) {
	storage := js.Global().Get("localStorage")
	val := storage.Call("getItem", s.prefix+key)
	if val.IsNull() || val.IsUndefined() {
		return nil, blob.ObjectInfo{}, blob.ErrObjectNotFound
	}

	data, err := base64.StdEncoding.DecodeString(val.String())
	if err != nil {
		return nil, blob.ObjectInfo{}, errors.NewParseError(err, "localStorage.Get", "decode base64")
	}

	return io.NopCloser(bytes.NewReader(data)), blob.ObjectInfo{
		Key:       key,
		SizeBytes: int64(len(data)),
	}, nil
}

func (s *localStorageStore) Head(_ context.Context, key string) (blob.ObjectInfo, error) {
	storage := js.Global().Get("localStorage")
	val := storage.Call("getItem", s.prefix+key)
	if val.IsNull() || val.IsUndefined() {
		return blob.ObjectInfo{}, blob.ErrObjectNotFound
	}

	return blob.ObjectInfo{Key: key}, nil
}

func (s *localStorageStore) Delete(_ context.Context, key string) error {
	js.Global().Get("localStorage").Call("removeItem", s.prefix+key)

	return nil
}

func (s *localStorageStore) List(_ context.Context, _ string, _ ...blob.ListOption) ([]blob.ObjectInfo, error) {
	return nil, nil
}

func (s *localStorageStore) SignedURL(_ context.Context, _ string, _ blob.Mode, _ time.Duration) (string, error) {
	return "", errors.NewImplementationError(nil, "localStorage.SignedURL", "unsupported in browser")
}
