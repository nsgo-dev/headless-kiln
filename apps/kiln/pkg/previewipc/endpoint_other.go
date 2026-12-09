//go:build !(darwin || linux || freebsd || netbsd || openbsd || dragonfly || windows)

package previewipc

import (
	"net"
	"time"
)

func defaultDir() (string, error) { return "", ErrUnsupported }

func listen(string) (*Server, error) { return nil, ErrUnsupported }

func dial(string, time.Duration) (net.Conn, string, error) { return nil, "", ErrUnsupported }

func prepareDir(string) error { return ErrUnsupported }
