package images

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	FetchTimeout = 20 * time.Second
	stderrLimit  = 64 << 10
	waitDelay    = time.Second
)

type timeoutError struct {
	after time.Duration
}

func (e timeoutError) Error() string {
	return fmt.Sprintf("image download timed out after %s", e.after)
}

func (e timeoutError) Unwrap() error {
	return forge.ErrTimeout
}

// Run starts the command built by start and keeps at most limit bytes of its stdout: more stops the command
// with ErrTooLarge. It never waits longer than timeout. runErr is the command's own exit error for the caller
// to classify with stderr.
func Run(ctx context.Context, start func(context.Context) *exec.Cmd, limit int64, timeout time.Duration) (stdout, stderr []byte, runErr, err error) {
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	out := &limitedBuffer{limit: limit, stop: cancel}
	errOut := &limitedBuffer{limit: stderrLimit}
	cmd := start(runCtx)
	cmd.Stdout = out
	cmd.Stderr = errOut
	cmd.WaitDelay = waitDelay
	runErr = cmd.Run()

	switch {
	case out.over:
		return nil, nil, nil, ErrTooLarge
	case ctx.Err() != nil:
		return nil, nil, nil, ctx.Err()
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		return nil, nil, nil, timeoutError{after: timeout}
	}

	return out.data.Bytes(), errOut.data.Bytes(), runErr, nil
}

// limitedBuffer does not embed bytes.Buffer: its ReadFrom would let exec's io.Copy bypass Write and the limit.
type limitedBuffer struct {
	data  bytes.Buffer
	limit int64
	over  bool
	stop  context.CancelFunc
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if int64(b.data.Len()+len(p)) <= b.limit {
		return b.data.Write(p)
	}

	if b.stop == nil {
		b.data.Write(p[:max(b.limit-int64(b.data.Len()), 0)])

		return len(p), nil
	}

	b.over = true
	b.stop()

	return 0, io.ErrShortWrite
}
