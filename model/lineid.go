package model

import "context"

type lineIDKey struct{}

func WithLineID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, lineIDKey{}, id)
}

func LineID(ctx context.Context) string {
	id, _ := ctx.Value(lineIDKey{}).(string)
	return id
}
