package chat

import (
	"context"

	"localai/internal/llm"
)

// blocked writes two words and then waits to be stopped.
type blocked struct{ written chan struct{} }

func (b *blocked) ID() string                                      { return "blocked" }
func (b *blocked) Window() int                                     { return 8192 }
func (b *blocked) Count(context.Context, llm.Request) (int, error) { return 1, nil }
func (b *blocked) Use(context.Context, llm.Role) (llm.Model, func(), error) {
	return b, func() {}, nil
}
func (b *blocked) Generate(ctx context.Context, _ llm.Request, on func(llm.Piece)) (llm.Answer, error) {
	on(llm.Piece{Text: "Ngày xưa"})
	close(b.written)
	<-ctx.Done()
	return llm.Answer{}, ctx.Err()
}
