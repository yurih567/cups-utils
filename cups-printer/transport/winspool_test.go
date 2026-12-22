package transport

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

var errSpool = errors.New("spooler failed")

// fakeSpool takes at most limit bytes at a time and fails after failAt bytes.
type fakeSpool struct {
	got               bytes.Buffer
	limit, failAt     int
	onWrite           func()
	finishErr         error
	finished, aborted int
}

func (f *fakeSpool) open(string) (spoolJob, error) { return f, nil }

func (f *fakeSpool) Write(p []byte) (int, error) {
	if f.onWrite != nil {
		f.onWrite()
	}
	if f.failAt > 0 && f.got.Len() >= f.failAt {
		return 0, errSpool
	}
	if f.limit > 0 {
		p = p[:min(len(p), f.limit)]
	}
	if f.limit < 0 {
		return 0, nil
	}
	return f.got.Write(p)
}

func (f *fakeSpool) finish() error { f.finished++; return f.finishErr }
func (f *fakeSpool) abort()        { f.aborted++ }

func TestSpoolReceivesWholePayload(t *testing.T) {
	want := bytes.Repeat([]byte("cupom"), 50_000)
	spool := &fakeSpool{limit: 1000}
	if err := sendSpool(t.Context(), Windows{"Elgin i9"}, want, spool.open); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(spool.got.Bytes(), want) || spool.finished != 1 || spool.aborted != 0 {
		t.Fatalf("got %d bytes of %d, finished %d, aborted %d", spool.got.Len(), len(want), spool.finished, spool.aborted)
	}
}

func TestSpoolFailures(t *testing.T) {
	payload := make([]byte, 3*spoolBlock)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	canceled, cancelNow := context.WithCancel(t.Context())
	cancelNow()

	tests := map[string]struct {
		ctx       context.Context
		spool     *fakeSpool
		openErr   error
		want      error
		maybeSent bool
		aborted   int
	}{
		"printer not found":      {ctx: t.Context(), spool: &fakeSpool{}, openErr: errSpool, want: errSpool},
		"canceled before":        {ctx: canceled, spool: &fakeSpool{}, want: context.Canceled},
		"canceled while writing": {ctx: ctx, spool: &fakeSpool{onWrite: cancel}, want: context.Canceled, maybeSent: true, aborted: 1},
		"write fails":            {ctx: t.Context(), spool: &fakeSpool{failAt: spoolBlock}, want: errSpool, maybeSent: true, aborted: 1},
		"nothing is written":     {ctx: t.Context(), spool: &fakeSpool{limit: -1}, maybeSent: true, aborted: 1},
		"finish fails":           {ctx: t.Context(), spool: &fakeSpool{finishErr: errSpool}, want: errSpool, maybeSent: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			open := tt.spool.open
			if tt.openErr != nil {
				open = func(string) (spoolJob, error) { return nil, tt.openErr }
			}
			err := sendSpool(tt.ctx, Windows{"Elgin i9"}, payload, open)
			if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) {
				t.Fatalf("err = %v want %v", err, tt.want)
			}
			if got := MaybeSent(err); got != tt.maybeSent {
				t.Errorf("MaybeSent = %v want %v", got, tt.maybeSent)
			}
			if tt.spool.aborted != tt.aborted {
				t.Errorf("aborted %d times want %d", tt.spool.aborted, tt.aborted)
			}
		})
	}
}
