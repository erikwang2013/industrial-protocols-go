// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package transport

import (
	"context"
	"time"
)

// DeadlineSetter is implemented by transports that can bound blocking I/O.
type DeadlineSetter interface {
	SetDeadline(t time.Time) error
}

// SetDeadline applies t to tr when the underlying transport supports deadlines.
// Transports without deadline support are left unchanged.
func SetDeadline(tr Transport, t time.Time) error {
	if tr == nil {
		return nil
	}
	if ds, ok := tr.(DeadlineSetter); ok {
		return ds.SetDeadline(t)
	}
	return nil
}

// DeadlineFromContext applies the context deadline (if any) to tr.
func DeadlineFromContext(ctx context.Context, tr Transport) error {
	if ctx == nil || tr == nil {
		return nil
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		return nil
	}
	return SetDeadline(tr, deadline)
}
