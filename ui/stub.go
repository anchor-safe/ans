//go:build !ui

package ui

import (
	"errors"
	"net/http"
)

// ErrNotBuilt reports that the binary was compiled without the ui tag.
var ErrNotBuilt = errors.New("ui: run `make ui` and build with `-tags ui` to embed the web interface")

// New reports that the assets were not embedded; the backend serves the API only.
func New() (http.Handler, error) { return nil, ErrNotBuilt }

// NewWithBase reports that the assets were not embedded.
func NewWithBase(string) (http.Handler, error) { return nil, ErrNotBuilt }
