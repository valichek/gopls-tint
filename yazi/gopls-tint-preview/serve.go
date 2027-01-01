//go:build unix

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	goplstint "github.com/valichek/gopls-tint"
)

const (
	idleLimit = 10 * time.Minute
	// each repository costs 0.5 to 1 gb, so only the ones looked at last stay open
	maxRepos = 3
	// a cursor that only passes over a file shouldn't start gopls for its repository
	settle = 300 * time.Millisecond
	// a cached answer arrives sooner than this, so the plain colors never flash while scrolling
	pendingAfter = 60 * time.Millisecond
	retryAfter   = 30 * time.Second
	maxPainted   = 200
	maxFile      = 8 << 20
)

type request struct {
	Path string `json:"path"`
	Skip int    `json:"skip"`
	Rows int    `json:"rows"`
	Stop bool   `json:"stop"`
}

type response struct {
	Pending bool     `json:"pending,omitempty"`
	Error   string   `json:"error,omitempty"`
	Total   int      `json:"total"`
	Lines   []string `json:"lines,omitempty"`
}

type painted struct {
	stamp stamp
	lines []string
}

// repo serves one module; its lock also keeps requests to gopls one at a time
type repo struct {
	mu       sync.Mutex
	gopls    atomic.Pointer[gopls]
	closed   atomic.Bool
	painted  map[string]painted
	failed   time.Time
	failure  error
	lastUsed time.Time
}

type server struct {
	painter painter
	mu      sync.Mutex
	repos   map[string]*repo
	used    time.Time
	quit    chan struct{}
	once    sync.Once
}

// serve runs the helper until it has been idle for a while; a second one exits at once
func serve() error {
	rules, err := goplstint.Rules()
	if err != nil {
		return err
	}

	var lock *os.File
	lock, err = os.OpenFile(cachePath("preview.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return nil
	}
	if err != nil {
		return err
	}

	socket := cachePath("preview.sock")
	err = os.Remove(socket)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var listener net.Listener
	listener, err = net.Listen("unix", socket)
	if err != nil {
		return err
	}
	err = os.Chmod(socket, 0o600)
	if err != nil {
		return err
	}

	s := &server{painter: painter{rules}, repos: map[string]*repo{}, used: time.Now(), quit: make(chan struct{})}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-signals
		s.stop()
	}()
	go s.expire()
	go func() {
		<-s.quit
		_ = listener.Close()
	}()

	for {
		var conn net.Conn
		conn, err = listener.Accept()
		if err != nil {
			s.close()
			return nil
		}
		go s.handle(conn)
	}
}

func (s *server) stop() { s.once.Do(func() { close(s.quit) }) }

func (s *server) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for root, r := range s.repos {
		r.drop()
		delete(s.repos, root)
	}
}

// drop ends a repo the server no longer keeps; it doesn't wait for the lock, so a running request ends too
func (r *repo) drop() {
	r.closed.Store(true)
	r.kill()
}

func (r *repo) kill() {
	if g := r.gopls.Load(); g != nil {
		_ = g.cmd.Process.Kill()
	}
}

func (s *server) expire() {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-s.quit:
			return
		case <-tick.C:
		}
		if s.sweep(time.Now()) {
			s.stop()
			return
		}
	}
}

// sweep closes the repos nobody looked at for a while, and reports whether the helper itself can go
func (s *server) sweep(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for root, r := range s.repos {
		if now.Sub(r.lastUsed) > idleLimit {
			log.Printf("%s: closed after %s without use", root, idleLimit)
			r.drop()
			delete(s.repos, root)
		}
	}
	return len(s.repos) == 0 && now.Sub(s.used) > idleLimit
}

func (s *server) handle(conn net.Conn) {
	defer conn.Close()
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return
	}
	var req request
	err = json.Unmarshal(line, &req)
	if err != nil {
		return
	}
	if req.Stop {
		s.stop()
		return
	}

	// the client sends nothing more, so a read returns only when yazi has moved on and killed it
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_, _ = conn.Read(make([]byte, 1))
		cancel()
	}()

	type answer struct {
		lines []string
		err   error
	}
	ready := make(chan answer, 1)
	go func() {
		lines, err := s.lines(ctx, req.Path)
		ready <- answer{lines, err}
	}()

	out := json.NewEncoder(conn)
	out.SetEscapeHTML(false)
	var a answer
	select {
	case a = <-ready:
	case <-time.After(pendingAfter):
		if out.Encode(response{Pending: true}) != nil {
			return
		}
		a = <-ready
	}
	if a.err != nil {
		if ctx.Err() == nil {
			log.Printf("%s: %v", req.Path, a.err)
		}
		_ = out.Encode(response{Error: a.err.Error()})
		return
	}
	from := min(max(0, req.Skip), len(a.lines))
	to := min(from+max(0, req.Rows), len(a.lines))
	_ = out.Encode(response{Total: len(a.lines), Lines: a.lines[from:to]})
}

func (s *server) repo(root string) *repo {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.used = time.Now()
	r, ok := s.repos[root]
	if !ok {
		r = &repo{painted: map[string]painted{}}
		s.repos[root] = r
	}
	r.lastUsed = time.Now()

	for len(s.repos) > maxRepos {
		oldest := ""
		for other, o := range s.repos {
			if oldest == "" || o.lastUsed.Before(s.repos[oldest].lastUsed) {
				oldest = other
			}
		}
		log.Printf("%s: closed to make room", oldest)
		s.repos[oldest].drop()
		delete(s.repos, oldest)
	}
	return r
}

func (s *server) lines(ctx context.Context, path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > maxFile {
		return nil, errors.New("not a file that can be colored")
	}

	root, module := findRoot(path)
	if s.isNew(root) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(settle):
		}
	}

	r := s.repo(root)
	r.mu.Lock()
	defer r.mu.Unlock()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	err = r.ensure(root, module)
	if err != nil {
		return nil, err
	}

	var changed bool
	g := r.gopls.Load()
	changed, err = g.refresh()
	if err != nil {
		return nil, err
	}
	if changed || len(r.painted) > maxPainted {
		r.painted = map[string]painted{}
	}

	info, err = os.Stat(path)
	if err != nil {
		return nil, err
	}
	now := stamp{info.ModTime(), info.Size()}
	if p, ok := r.painted[path]; ok && p.stamp == now {
		return p.lines, nil
	}

	var src []byte
	src, err = os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// not the client's context: a first load is slow, and the next look at the file can use its result
	limit, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	var tokens []token
	tokens, err = g.tokens(limit, path, string(src))
	if limit.Err() != nil {
		r.kill()
	}
	if err != nil {
		return nil, err
	}

	lines := s.painter.paint(string(src), tokens)
	r.painted[path] = painted{now, lines}
	return lines, nil
}

func (s *server) isNew(root string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.repos[root]
	return !ok
}

// ensure starts gopls for the repo when it isn't running, but not again right after a failure
func (r *repo) ensure(root string, module bool) error {
	if g := r.gopls.Load(); g != nil && g.alive() {
		return nil
	}
	if r.failure != nil && time.Since(r.failed) < retryAfter {
		return r.failure
	}

	g, err := startGopls(root, module, log.Writer())
	if err != nil {
		r.failed, r.failure = time.Now(), fmt.Errorf("start gopls-tint: %w", err)
		return r.failure
	}
	r.gopls.Store(g)
	if r.closed.Load() {
		r.kill()
		return errors.New("closed while gopls-tint was starting")
	}
	r.failure = nil
	r.painted = map[string]painted{}
	log.Printf("%s: started", root)
	return nil
}
