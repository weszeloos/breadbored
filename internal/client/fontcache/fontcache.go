// Package fontcache parses the embedded Go Mono font once and caches sized
// GoTextFace instances with reusable text.DrawOptions for zero-churn rendering.
package fontcache

import (
	"bytes"
	"image/color"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/gomono"
)

var (
	//nolint:gochecknoglobals // Process-wide immutable parsed Go Mono font source.
	monoOnce sync.Once
	//nolint:gochecknoglobals // Process-wide immutable parsed Go Mono font source.
	monoSrc *text.GoTextFaceSource
)

// DefaultSource returns the process-wide parsed Go Mono font source.
func DefaultSource() *text.GoTextFaceSource {
	monoOnce.Do(func() {
		src, _ := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
		monoSrc = src
	})

	return monoSrc
}

// Cache caches sized GoTextFace instances and reuses text.DrawOptions across frames.
// It is intended for single-threaded Ebitengine Draw loop use.
type Cache struct {
	src   *text.GoTextFaceSource
	faces map[float64]*text.GoTextFace
	opts  text.DrawOptions
}

// New constructs a Cache backed by DefaultSource().
func New() *Cache {
	return &Cache{
		src:   DefaultSource(),
		faces: make(map[float64]*text.GoTextFace),
	}
}

// Face returns a cached GoTextFace at the requested point size.
func (c *Cache) Face(size float64) *text.GoTextFace {
	if c == nil || c.src == nil {
		return nil
	}

	if f, ok := c.faces[size]; ok {
		return f
	}

	f := &text.GoTextFace{Source: c.src, Size: size}
	c.faces[size] = f

	return f
}

// Draw renders msg at (x, y) with the given size and color using cached font state.
func (c *Cache) Draw(dst *ebiten.Image, msg string, x, y, size float64, col color.Color) {
	if c == nil || c.src == nil || msg == "" {
		return
	}

	c.opts.GeoM.Reset()
	c.opts.GeoM.Translate(x, y)
	c.opts.ColorScale.Reset()
	c.opts.ColorScale.ScaleWithColor(col)

	text.Draw(dst, msg, c.Face(size), &c.opts)
}
