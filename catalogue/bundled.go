// Package catalogue holds the list of models that is built into the app, so that the first start works offline.
package catalogue

import _ "embed"

// List is the content of catalogue.json.
//
//go:embed catalogue.json
var List []byte
