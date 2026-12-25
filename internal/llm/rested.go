package llm

import (
	"context"
	"time"
)

// Pace lets the computer rest between two answers.
type Pace interface {
	Worked(took time.Duration)
	Wait(ctx context.Context) error
}

// Rested returns a source whose models rest before they answer again.
func Rested(s Source, p Pace) Source { return rested{s, p} }

type rested struct {
	s Source
	p Pace
}

func (r rested) Use(ctx context.Context, role Role) (Model, func(), error) {
	m, release, err := r.s.Use(ctx, role)
	if err != nil {
		return nil, nil, err
	}
	return pacedModel{m, r.p}, release, nil
}

type pacedModel struct {
	Model
	p Pace
}

func (m pacedModel) Generate(ctx context.Context, r Request, onPiece func(Piece)) (Answer, error) {
	if err := m.p.Wait(ctx); err != nil {
		return Answer{}, err
	}
	start := time.Now()
	defer func() { m.p.Worked(time.Since(start)) }()
	return m.Model.Generate(ctx, r, onPiece)
}
