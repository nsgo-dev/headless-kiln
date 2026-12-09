// Package previewipc is the local protocol between `kiln preview` and a running kiln-preview window: the request that opens or reloads an asset, the response, and the per-user endpoint they travel over. It imports only the standard library, so the headless kiln CLI can speak it without any UI code.
//
// The endpoint is a Unix domain socket on macOS and Linux and a loopback TCP port on Windows, whose port, token and process ID are in a file only the user can read. Either way one server owns it at a time: the server holds an exclusive lock on a file next to the endpoint for as long as it runs, and the operating system releases that lock when the process exits or crashes, so a later server knows any endpoint it finds is stale.
//
// A message is one line of JSON: the client writes a Request, the server answers with a Response and closes the connection.
package previewipc

import (
	"bufio"
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Version is the protocol version every Request and Response carries; a peer refuses any other.
const Version = 1

// ActionOpen asks the window to show the asset at Request.Path, reloading it in place when it is the asset already shown, and to come to the front.
const ActionOpen = "open"

// DirEnv names the environment variable that overrides DefaultDir, the directory holding the endpoint.
const DirEnv = "KILN_PREVIEW_DIR"

// maxMessage bounds one message, so a peer that never ends its line cannot make the other read without limit.
const maxMessage = 64 << 10

// ioTimeout bounds how long either side waits for the other to write or read one message.
const ioTimeout = 5 * time.Second

var (
	// ErrNoInstance means no kiln-preview answers on the endpoint: nothing listens there, or what is left there is stale.
	ErrNoInstance = errors.New("no kiln-preview instance is running")
	// ErrBusy means another live kiln-preview owns the endpoint, so Listen cannot.
	ErrBusy = errors.New("another kiln-preview instance owns the preview endpoint")
	// ErrUnsupported means this operating system has no preview endpoint.
	ErrUnsupported = errors.New("the preview endpoint is not supported on this operating system")
)

// Request asks a running kiln-preview to do Action.
type Request struct {
	Version int    `json:"version"`
	Action  string `json:"action"`
	// Path is the absolute path of the asset to show.
	Path string `json:"path"`
	// Anim is the absolute path of an optional cutscene that animates Path.
	Anim string `json:"anim,omitempty"`
	// Token proves on Windows that the client can read the user's endpoint file; Send fills it in.
	Token string `json:"token,omitempty"`
}

// Validate checks what a server needs from a request before acting on it.
func (r Request) Validate() error {
	if r.Version != Version {
		return fmt.Errorf("protocol version %d, want %d", r.Version, Version)
	}
	if r.Action != ActionOpen {
		return fmt.Errorf("unknown action %q", r.Action)
	}
	if r.Path == "" || !filepath.IsAbs(r.Path) {
		return fmt.Errorf("path must be absolute, got %q", r.Path)
	}
	if r.Anim != "" && !filepath.IsAbs(r.Anim) {
		return fmt.Errorf("anim must be absolute, got %q", r.Anim)
	}
	return nil
}

// Response is the server's answer to one Request.
type Response struct {
	Version int    `json:"version"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	// PID is the process ID of the kiln-preview that answered.
	PID int `json:"pid"`
}

// WriteRequest writes req to w as one line of JSON.
func WriteRequest(w io.Writer, req Request) error { return writeLine(w, req) }

// ReadRequest reads one request line from r and validates it.
func ReadRequest(r io.Reader) (Request, error) {
	var req Request
	if err := readLine(r, &req); err != nil {
		return Request{}, err
	}
	if err := req.Validate(); err != nil {
		return Request{}, err
	}
	return req, nil
}

// WriteResponse writes resp to w as one line of JSON.
func WriteResponse(w io.Writer, resp Response) error { return writeLine(w, resp) }

// ReadResponse reads one response line from r; a response of another protocol version is an error.
func ReadResponse(r io.Reader) (Response, error) {
	var resp Response
	if err := readLine(r, &resp); err != nil {
		return Response{}, err
	}
	if resp.Version != Version {
		return Response{}, fmt.Errorf("protocol version %d, want %d", resp.Version, Version)
	}
	return resp, nil
}

func writeLine(w io.Writer, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = w.Write(append(data, '\n'))
	return err
}

func readLine(r io.Reader, v any) error {
	// A line without its newline is accepted at EOF; the limit reader stops one byte past the largest message, so a longer one shows as too long.
	line, err := bufio.NewReader(io.LimitReader(r, maxMessage+1)).ReadBytes('\n')
	if len(line) > maxMessage {
		return fmt.Errorf("message longer than %d bytes", maxMessage)
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("reading message: %w", err)
	}
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return errors.New("empty message")
	}
	if err := json.Unmarshal(line, v); err != nil {
		return fmt.Errorf("decoding message: %w", err)
	}
	return nil
}

// DefaultDir returns the per-user directory that holds the endpoint: $KILN_PREVIEW_DIR when set; else $XDG_RUNTIME_DIR/kiln when that is set, or kiln-<uid> in the temporary directory, on macOS and Linux; and kiln\preview in the user cache directory (%LocalAppData%) on Windows.
func DefaultDir() (string, error) {
	if dir := os.Getenv(DirEnv); dir != "" {
		return filepath.Abs(dir)
	}
	return defaultDir()
}

// PrepareDir creates the endpoint directory dir when missing, private to the user, and refuses one on macOS or Linux that another user could reach into. Listen does the same; a client calls it before writing files of its own there.
func PrepareDir(dir string) error { return prepareDir(dir) }

// Handler acts on one validated request. It runs on the connection's goroutine, so it should hand the work off and return quickly; its error goes back to the client.
type Handler func(Request) error

// Server owns the endpoint in one directory until Close.
type Server struct {
	ln      net.Listener
	token   string
	release func()

	closeOnce sync.Once
	closeErr  error
	wg        sync.WaitGroup
}

// Listen makes the caller the server of the endpoint in dir, creating dir when missing. It returns ErrBusy when another live server owns it, and removes an endpoint a crashed server left behind.
func Listen(dir string) (*Server, error) {
	return listen(dir)
}

// Serve accepts connections until Close, answering each request after handle returns. It returns nil once the server is closed.
func (s *Server) Serve(handle Handler) error {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				s.wg.Wait()
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			s.wg.Wait()
			return err
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.serveConn(conn, handle)
		}()
	}
}

func (s *Server) serveConn(conn net.Conn, handle Handler) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(ioTimeout))
	resp := Response{Version: Version, PID: os.Getpid()}
	req, err := ReadRequest(conn)
	switch {
	case err != nil:
		resp.Error = err.Error()
	case s.token != "" && subtle.ConstantTimeCompare([]byte(req.Token), []byte(s.token)) != 1:
		resp.Error = "invalid token"
	default:
		if err := handle(req); err != nil {
			resp.Error = err.Error()
		} else {
			resp.OK = true
		}
	}
	_ = WriteResponse(conn, resp)
}

// Close stops accepting, removes the endpoint and releases the lock, so the next kiln-preview can become the server.
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		s.closeErr = s.ln.Close()
		s.release()
	})
	return s.closeErr
}

// Send delivers req to the server of the endpoint in dir and returns its response, waiting at most timeout for it. It returns an error wrapping ErrNoInstance when nothing answers there; a response with OK false is returned as an error too.
func Send(dir string, req Request, timeout time.Duration) (Response, error) {
	req.Version = Version
	if err := req.Validate(); err != nil {
		return Response{}, err
	}
	conn, token, err := dial(dir, timeout)
	if err != nil {
		return Response{}, err
	}
	defer conn.Close()
	req.Token = token
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if err := WriteRequest(conn, req); err != nil {
		return Response{}, fmt.Errorf("sending to kiln-preview: %w", err)
	}
	resp, err := ReadResponse(conn)
	if err != nil {
		return Response{}, fmt.Errorf("reading kiln-preview's answer: %w", err)
	}
	if !resp.OK {
		return resp, fmt.Errorf("kiln-preview (pid %d) refused the request: %s", resp.PID, resp.Error)
	}
	return resp, nil
}
