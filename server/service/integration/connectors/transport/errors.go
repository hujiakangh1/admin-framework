package transport

import "errors"

// ErrNotImplemented marks a business connector call whose external API has
// not been implemented yet. Callers report it as "connector not ready"
// instead of treating the run as a remote failure of a working connector.
var ErrNotImplemented = errors.New("connector_not_ready")
