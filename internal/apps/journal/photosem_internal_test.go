package journal

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// countingReader records how many bytes were read from it.
type countingReader struct {
	r strings.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

// processPhoto waits for a decode slot before it reads the upload, so
// uploads queued behind the two decodes stay on disk rather than in memory
// (#655).
func TestProcessPhotoReadsOnlyWithASlot(t *testing.T) {
	a := &App{photoSem: make(chan struct{}, 2)}
	a.photoSem <- struct{}{}
	a.photoSem <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	up := &countingReader{r: *strings.NewReader("not read yet")}
	if _, err := a.processPhoto(ctx, up); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if up.n != 0 {
		t.Errorf("read %d bytes while waiting for a slot, want 0", up.n)
	}

	// With a slot free it reads and processes, and gives the slot back.
	<-a.photoSem
	up = &countingReader{r: *strings.NewReader("still not an image")}
	_, err := a.processPhoto(context.Background(), up)
	var pe *PhotoError
	if !errors.As(err, &pe) || up.n == 0 {
		t.Errorf("err = %v, read %d bytes; want a PhotoError after reading", err, up.n)
	}
	if len(a.photoSem) != 1 {
		t.Errorf("slots held = %d, want 1 (the slot was not returned)", len(a.photoSem))
	}
}
