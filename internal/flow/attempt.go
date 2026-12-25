package flow

import (
	"context"
	"errors"
	"strconv"
	"time"
)

// attempts runs a call until it works, or until the node's number of tries is used up.
func (p *pass) attempts(ctx context.Context, s *step, c *Call, t *tally) (outputs, int, error) {
	pol := s.policy()
	for n := 1; ; n++ {
		out, err := p.try(ctx, s, c, time.Duration(pol.Timeout)*time.Second)
		if err == nil {
			if err = s.accept(out, t.bytes); err == nil {
				return out, n, nil
			}
		}
		if ctx.Err() != nil || errors.As(err, new(*Ask)) || n > pol.Retry {
			return nil, n, err
		}
		if f := asFailure(err); f.Final || f.Halt {
			return nil, n, err
		}
		select {
		case <-time.After(time.Duration(pol.Pause) * time.Second):
		case <-ctx.Done():
			return nil, n, context.Cause(ctx)
		}
	}
}

func (p *pass) try(ctx context.Context, s *step, c *Call, limit time.Duration) (out outputs, err error) {
	if s.def.Can.Heavy {
		release, err := p.e.o.Heavy.Take(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	work := ctx
	if limit > 0 { // the wait for the turn does not count
		var stop context.CancelFunc
		work, stop = context.WithTimeout(ctx, limit)
		defer stop()
	}
	defer func() { // a workflow of a stranger must not bring the app down
		if recover() != nil {
			out, err = nil, Fail("unexpected")
		}
	}()
	out, err = s.def.Run(work, c)
	if err != nil && work.Err() != nil && ctx.Err() == nil {
		err = &Failure{Code: "timeout"}
	}
	return out, err
}

// ResultPort is where a node that ends a workflow puts what it shows. No wire can start there.
const ResultPort = "result"

// accept holds the outputs of a node against what it declared.
func (s *step) accept(out outputs, before int) error {
	total := before
	for id, v := range out {
		t, ok := s.each[id]
		if s.def.Can.Result && id == ResultPort {
			ok = true
		} else if ok = ok && v.fits(t) && !v.has(GapFailed); !ok {
			return Fail("unexpected")
		}
		if v.longest() > MaxItems {
			return Fail("list_too_long", "max", strconv.Itoa(MaxItems))
		}
		n := size(v)
		if total += n; n > MaxResult || total > maxTotal {
			return Fail("value_too_big")
		}
	}
	return nil
}
