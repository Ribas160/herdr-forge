package herdr

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	socketName       = pluginID + ".sock"
	opPing           = "ping"
	OpOpen           = "open"
	exchangeTimeout  = 2 * time.Second
	tabLookupTimeout = time.Second
)

var (
	errNoPaneID = errors.New(pluginID + " answered without a pane id")
	errLocked   = errors.New("locked by another process")
)

type Request struct {
	Op       string `json:"op"`
	URL      string `json:"url,omitempty"`
	FromPane string `json:"from_pane,omitempty"`
}

type Response struct {
	PaneID string `json:"pane_id,omitempty"`
	TabID  string `json:"tab_id,omitempty"`
	Error  string `json:"error,omitempty"`
}

type OpenHandler func(Request) error

type AlreadyRunningError struct {
	PaneID string
	TabID  string
}

func (e AlreadyRunningError) Error() string {
	return fmt.Sprintf("already running in pane %s", e.PaneID)
}

type Server struct {
	paneID   string
	tabOf    TabResolver
	onOpen   OpenHandler
	listener net.Listener
	lock     *os.File
	wg       sync.WaitGroup
	once     sync.Once
}

func SocketPath(dir string) string {
	return filepath.Join(dir, socketName)
}

func Listen(path, paneID string, tabOf TabResolver, onOpen OpenHandler) (*Server, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create socket dir: %w", err)
	}

	lock, err := lockSocket(path)

	if err != nil {
		return nil, err
	}

	listener, err := replaceSocket(path)

	if err != nil {
		lock.Close()
		return nil, err
	}

	server := &Server{paneID: paneID, tabOf: tabOf, onOpen: onOpen, listener: listener, lock: lock}
	server.wg.Add(1)

	go server.serve()

	return server, nil
}

func lockSocket(path string) (*os.File, error) {
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)

	if err != nil {
		return nil, fmt.Errorf("open socket lock: %w", err)
	}

	err = lockFile(lock)

	if err == nil {
		return lock, nil
	}

	lock.Close()

	if !errors.Is(err, errLocked) {
		return nil, fmt.Errorf("lock socket: %w", err)
	}

	return nil, runningInstance(path)
}

func runningInstance(path string) error {
	live, err := Ping(path)

	if err != nil {
		return fmt.Errorf("another herdr-forge holds %s but does not answer: %w", path, err)
	}

	return AlreadyRunningError{PaneID: live.PaneID, TabID: live.TabID}
}

func replaceSocket(path string) (net.Listener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("remove stale socket: %w", err)
	}

	listener, err := net.Listen("unix", path)

	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", path, err)
	}

	return listener, nil
}

func (s *Server) Close() error {
	var err error

	s.once.Do(func() {
		err = s.listener.Close()
		s.wg.Wait()
		unlockFile(s.lock)
		s.lock.Close()
	})

	return err
}

func (s *Server) serve() {
	defer s.wg.Done()

	for {
		conn, err := s.listener.Accept()

		if err != nil {
			return
		}

		s.wg.Add(1)

		go s.handleConn(conn)
	}
}

func (s *Server) handleConn(conn net.Conn) {
	defer s.wg.Done()
	defer conn.Close()

	if err := conn.SetDeadline(time.Now().Add(exchangeTimeout)); err != nil {
		return
	}

	scanner := bufio.NewScanner(conn)
	encoder := json.NewEncoder(conn)

	for scanner.Scan() {
		if err := encoder.Encode(s.respond(scanner.Bytes())); err != nil {
			return
		}
	}
}

func (s *Server) respond(line []byte) Response {
	var req Request

	if err := json.Unmarshal(line, &req); err != nil {
		return Response{Error: "malformed request"}
	}

	switch req.Op {
	case opPing:
		return s.identity()
	case OpOpen:
		return s.open(req)
	default:
		return Response{Error: fmt.Sprintf("unknown op %q", req.Op)}
	}
}

func (s *Server) open(req Request) Response {
	if req.URL == "" {
		return Response{Error: "open needs a url"}
	}

	if err := s.onOpen(req); err != nil {
		return Response{Error: err.Error()}
	}

	return s.identity()
}

func (s *Server) identity() Response {
	return Response{PaneID: s.paneID, TabID: s.currentTab()}
}

func (s *Server) currentTab() string {
	if s.tabOf == nil {
		return ""
	}

	ctx, cancel := context.WithTimeout(context.Background(), tabLookupTimeout)
	defer cancel()

	tabID, err := s.tabOf(ctx)

	if err != nil {
		return ""
	}

	return tabID
}

func Ping(path string) (Response, error) {
	resp, err := Send(path, Request{Op: opPing})

	if err != nil {
		return Response{}, err
	}

	if resp.PaneID == "" {
		return Response{}, errNoPaneID
	}

	return resp, nil
}

func Send(path string, req Request) (Response, error) {
	conn, err := net.DialTimeout("unix", path, exchangeTimeout)

	if err != nil {
		return Response{}, err
	}

	defer conn.Close()

	if err := conn.SetDeadline(time.Now().Add(exchangeTimeout)); err != nil {
		return Response{}, err
	}

	return exchange(conn, req)
}

func exchange(conn net.Conn, req Request) (Response, error) {
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return Response{}, fmt.Errorf("send %s: %w", req.Op, err)
	}

	var resp Response

	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return Response{}, fmt.Errorf("read %s reply: %w", req.Op, err)
	}

	if resp.Error != "" {
		return resp, errors.New(resp.Error)
	}

	return resp, nil
}
