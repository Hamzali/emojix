package model

import "context"

type lineIDKey struct{}

// WithLineID sets the id for the chat line or guess sent with ctx. The page makes
// it up, so that it knows its own line again and may send it twice.
func WithLineID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, lineIDKey{}, id)
}

// LineID returns the id set by WithLineID, or "".
func LineID(ctx context.Context) string {
	id, _ := ctx.Value(lineIDKey{}).(string)
	return id
}
