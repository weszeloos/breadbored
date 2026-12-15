module github.com/weszeloos/breadbored

go 1.26.6

require (
	github.com/hajimehoshi/ebiten/v2 v2.10.6
	github.com/stretchr/testify v1.10.0
	github.com/weszeloos/crestodian/pkg/api v0.0.0-00010101000000-000000000000
	github.com/weszeloos/doppelbanger v0.0.0-00010101000000-000000000000
	github.com/weszeloos/platato/contract v0.0.0-00010101000000-000000000000
	github.com/weszeloos/spork v0.0.0-00010101000000-000000000000
	github.com/weszeloos/sprocketry v0.0.0-00010101000000-000000000000
	github.com/weszeloos/sprocketry/pkg/ebitkit v0.0.0-00010101000000-000000000000
	golang.org/x/image v0.48.0
)

require (
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/davecgh/go-spew v1.1.2-0.20180830191138-d8f796af33cc // indirect
	github.com/ebitengine/gomobile v0.0.0-20260820040257-d11f821a26a6 // indirect
	github.com/ebitengine/hideconsole v1.0.0 // indirect
	github.com/ebitengine/oto/v3 v3.5.0 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/jfreymuth/pulse v0.1.3 // indirect
	github.com/mattn/go-colorable v0.1.14 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	github.com/munnerz/goautoneg v0.0.0-20191010083416-a7dc8b61c822 // indirect
	github.com/pmezard/go-difflib v1.0.1-0.20181226105442-5d4384ee4fb2 // indirect
	github.com/prometheus/client_golang v1.21.1 // indirect
	github.com/prometheus/client_model v0.6.1 // indirect
	github.com/prometheus/common v0.62.0 // indirect
	github.com/prometheus/procfs v0.15.1 // indirect
	github.com/rs/zerolog v1.35.1 // indirect
	github.com/srwiley/rasterx v0.0.0-20220730225603-2ab79fcdd4ef // indirect
	github.com/stretchr/objx v0.5.2 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace (
	github.com/weszeloos/crestodian/pkg/api => ../crestodian/pkg/api
	github.com/weszeloos/doppelbanger => ../doppelbanger
	github.com/weszeloos/platato => ../platato
	github.com/weszeloos/platato/contract => ../platato/contract
	github.com/weszeloos/spork => ../spork
	github.com/weszeloos/sprocketry => ../sprocketry
	github.com/weszeloos/sprocketry/pkg/ebitkit => ../sprocketry/pkg/ebitkit
)
