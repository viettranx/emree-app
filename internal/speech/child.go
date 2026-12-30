package speech

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"sync/atomic"
)

// RunChild answers questions until its input ends, which also happens when the app is gone. The app calls it in a process of its own, as "worker speech".
func RunChild(stdin io.Reader, stdout io.Writer) error {
	from, to := io.Pipe()
	var working atomic.Bool
	go func() {
		_, err := io.Copy(to, stdin)
		if working.Load() {
			os.Exit(1) // the app is gone and nobody waits for the answer
		}
		_ = to.CloseWithError(err)
	}()
	in, out := bufio.NewReaderSize(from, maxHead), json.NewEncoder(stdout)
	var e listener
	for {
		line, err := readLine(in, maxHead)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		var q question
		if err := json.Unmarshal(line, &q); err != nil || q.Sound < 0 || q.Sound > maxSound || q.Sound%2 != 0 {
			return errors.New("bad question")
		}
		var a reply
		switch {
		case q.Load != nil && e == nil:
			working.Store(true)
			e, a.Device, err = loadModel(*q.Load)
			working.Store(false)
		case q.Load == nil && e != nil:
			sound := make([]byte, q.Sound)
			if _, err := io.ReadFull(in, sound); err != nil {
				return err
			}
			working.Store(true)
			a.Heard, err = e.hear(sound, q.Options)
			working.Store(false)
		default:
			return errors.New("question out of order")
		}
		if err != nil {
			a = reply{Error: CodeFailed}
			var known *Error
			if errors.As(err, &known) {
				a.Error = known.Code
			}
		}
		if err := out.Encode(a); err != nil {
			return err
		}
	}
}

// listener is a loaded model of either engine.
type listener interface {
	hear(sound []byte, o Options) (*Heard, error)
}

// loadModel loads a model with the engine its file belongs to.
func loadModel(q load) (listener, string, error) {
	if strings.HasSuffix(q.Model, tinySuffix) {
		e, device, err := loadTiny(q)
		if err != nil {
			return nil, "", err // not e: a nil ear in an interface is not nil
		}
		return e, device, nil
	}
	l, err := openLibrary(q.Library)
	if err != nil {
		return nil, "", err
	}
	e, device, err := l.load(q)
	if err != nil {
		return nil, "", err
	}
	return e, device, nil
}
