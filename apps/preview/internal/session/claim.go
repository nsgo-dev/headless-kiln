package session

import (
	"errors"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/previewipc"
)

// ForwardWait is how long a kiln-preview that finds the endpoint taken keeps trying to hand its asset over: the owner may still be starting up, between taking the lock and listening.
const ForwardWait = 3 * time.Second

// forwardRetry is the pause between hand-over attempts.
const forwardRetry = 50 * time.Millisecond

// Claim settles which kiln-preview shows req. It returns a server when this process now owns the endpoint in dir and should open a window and serve it. It returns a response when another kiln-preview owns it and took req, and this process should exit. It returns neither when this process should open a window of its own without serving: newWindow is set and another owns the endpoint, or the endpoint cannot be used, which err then says; the caller warns and carries on.
func Claim(dir string, req previewipc.Request, newWindow bool, wait time.Duration) (*previewipc.Server, *previewipc.Response, error) {
	srv, err := previewipc.Listen(dir)
	if err == nil {
		return srv, nil, nil
	}
	if !errors.Is(err, previewipc.ErrBusy) {
		return nil, nil, err
	}
	if newWindow {
		return nil, nil, nil
	}
	deadline := time.Now().Add(wait)
	for {
		left := time.Until(deadline)
		if left <= 0 {
			return nil, nil, err
		}
		var resp previewipc.Response
		resp, err = previewipc.Send(dir, req, left)
		if err == nil {
			return nil, &resp, nil
		}
		if errors.Is(err, previewipc.ErrNoInstance) {
			// The owner may have quit since: then this process takes over.
			if srv, lerr := previewipc.Listen(dir); lerr == nil {
				return srv, nil, nil
			}
		}
		time.Sleep(min(forwardRetry, max(time.Until(deadline), 0)))
	}
}
