// Package fetch brings a program that the app knows by its size and checksum.
package fetch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"localai/internal/netgate"
)

// Err means the file did not arrive whole.
var Err = errors.New("the file could not be fetched")

const stall = 60 * time.Second // without a single byte

// Getter makes requests, like netgate.Gate.
type Getter interface {
	Get(ctx context.Context, purpose netgate.Purpose, url string, headers map[string]string) (status int, header map[string][]string, body io.ReadCloser, err error)
}

// File is what has to arrive.
type File struct {
	Address string
	Size    int64
	SHA256  string
	// Purpose is what the person sees in the list of connections. Empty: a program that the app needs.
	Purpose netgate.Purpose
}

// To writes the file to a name in root, which the caller removes after an error. arrived is told of every few bytes.
func (f File) To(ctx context.Context, net Getter, root *os.Root, name string, arrived func(n int)) error {
	ctx, giveUp := context.WithCancel(ctx)
	defer giveUp()
	silent := time.AfterFunc(stall, giveUp)
	defer silent.Stop()
	purpose := f.Purpose
	if purpose == "" {
		purpose = netgate.Tool
	}
	status, _, body, err := net.Get(ctx, purpose, f.Address, nil)
	if errors.Is(err, netgate.ErrOffline) {
		return err
	}
	if err != nil {
		return errors.Join(Err, err)
	}
	defer body.Close()
	if status != 200 {
		return fmt.Errorf("%w: status %d", Err, status)
	}
	out, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	sum := sha256.New()
	var broken error
	from := readerFunc(func(p []byte) (int, error) {
		n, err := body.Read(p)
		if n > 0 {
			silent.Reset(stall)
			arrived(n)
		}
		if err != nil && err != io.EOF {
			broken = err
		}
		return n, err
	})
	n, err := io.Copy(io.MultiWriter(out, sum), io.LimitReader(from, f.Size+1))
	err = errors.Join(err, out.Close())
	switch {
	case broken != nil:
		return errors.Join(Err, broken)
	case err != nil:
		return err // of the disk
	case n != f.Size || hex.EncodeToString(sum.Sum(nil)) != f.SHA256:
		return fmt.Errorf("%w: it is not the file it should be", Err)
	}
	return nil
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }
