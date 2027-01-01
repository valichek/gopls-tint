//go:build unix

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/textproto"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// gopls refuses more than 100000 bytes at once, so larger files are asked for in ranges
	maxRange = 90_000
	// a request that takes longer means a stuck gopls
	requestTimeout = 90 * time.Second
	scanEvery      = time.Second
)

type message struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method,omitempty"`
	Params  json.RawMessage  `json:"params,omitempty"`
	Result  json.RawMessage  `json:"result,omitempty"`
	Error   *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type stamp struct {
	modified time.Time
	size     int64
}

// gopls is one gopls-tint process that serves one module or workspace
type gopls struct {
	root   string
	module bool
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	types  []string
	mods   []string

	writeMu sync.Mutex
	mu      sync.Mutex
	nextID  int
	waiting map[int]chan message
	done    chan struct{}

	files   map[string]stamp
	scanned time.Time
}

// findRoot returns the outermost go.work directory, else the nearest go.mod one, else the file's own
func findRoot(path string) (string, bool) {
	dir := filepath.Dir(path)
	module := ""
	for d := dir; ; d = filepath.Dir(d) {
		if exists(filepath.Join(d, "go.work")) {
			return d, true
		}
		if module == "" && exists(filepath.Join(d, "go.mod")) {
			module = d
		}
		if d == filepath.Dir(d) {
			break
		}
	}
	if module != "" {
		return module, true
	}
	return dir, false
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func startGopls(root string, module bool, logs io.Writer) (*gopls, error) {
	g := &gopls{root: root, module: module, waiting: map[int]chan message{}, done: make(chan struct{})}
	g.files = g.scan()
	g.scanned = time.Now()

	g.cmd = exec.Command(findBinary("gopls-tint"), "serve")
	g.cmd.Dir = root
	g.cmd.Env = goplsEnv(os.Environ())
	g.cmd.Stderr = logs
	var err error
	g.stdin, err = g.cmd.StdinPipe()
	if err != nil {
		return nil, err
	}

	var stdout io.ReadCloser
	stdout, err = g.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}

	err = g.cmd.Start()
	if err != nil {
		return nil, err
	}
	go g.read(bufio.NewReader(stdout))

	err = g.initialize()
	if err != nil {
		g.stop()
		return nil, err
	}
	return g, nil
}

// goplsEnv adds a go command when PATH has none, and keeps a look at a file from downloading modules
func goplsEnv(env []string) []string {
	path := os.Getenv("PATH")
	if _, err := exec.LookPath("go"); err != nil && goDir != "" {
		path += string(os.PathListSeparator) + goDir
	}
	return append(env, "PATH="+path, "GOPROXY=off")
}

func (g *gopls) initialize() error {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	var result struct {
		Capabilities struct {
			Provider struct {
				Legend struct {
					Types     []string `json:"tokenTypes"`
					Modifiers []string `json:"tokenModifiers"`
				} `json:"legend"`
			} `json:"semanticTokensProvider"`
		} `json:"capabilities"`
	}
	err := g.call(ctx, "initialize", map[string]any{
		"processId":             os.Getpid(),
		"rootUri":               fileURI(g.root),
		"workspaceFolders":      []any{map[string]any{"uri": fileURI(g.root), "name": filepath.Base(g.root)}},
		"initializationOptions": map[string]any{"semanticTokens": true},
		"capabilities": map[string]any{"textDocument": map[string]any{"semanticTokens": map[string]any{
			"requests":       map[string]any{"full": true, "range": true},
			"formats":        []string{"relative"},
			"tokenTypes":     tokenTypes,
			"tokenModifiers": []string{},
		}}},
	}, &result)
	if err != nil {
		return err
	}

	g.types = result.Capabilities.Provider.Legend.Types
	g.mods = result.Capabilities.Provider.Legend.Modifiers
	if len(g.types) == 0 {
		return errors.New("gopls-tint offers no semantic tokens")
	}
	return g.notify("initialized", map[string]any{})
}

// gopls sends only the types a client lists
var tokenTypes = []string{"namespace", "type", "typeParameter", "parameter", "variable", "property", "function",
	"method", "macro", "keyword", "comment", "string", "number", "operator", "label"}

// tokens asks gopls for the tokens of a file, in ranges that stay under its size limit
func (g *gopls) tokens(ctx context.Context, path, src string) ([]token, error) {
	uri := fileURI(path)
	doc := map[string]any{"uri": uri}
	err := g.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": uri, "languageId": "go", "version": 1, "text": src,
	}})
	if err != nil {
		return nil, err
	}
	defer func() { _ = g.notify("textDocument/didClose", map[string]any{"textDocument": doc}) }()

	var tokens []token
	for _, r := range lineRanges(src, maxRange) {
		var result struct {
			Data []int `json:"data"`
		}
		err = g.call(ctx, "textDocument/semanticTokens/range", map[string]any{
			"textDocument": doc,
			"range": map[string]any{
				"start": map[string]any{"line": r[0], "character": 0},
				"end":   map[string]any{"line": r[1], "character": 0},
			},
		}, &result)
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, g.decode(result.Data)...)
	}
	if len(tokens) == 0 {
		return nil, errors.New("gopls-tint sent no tokens")
	}
	return tokens, nil
}

// lineRanges splits src into runs of whole lines, each up to limit bytes, as first line and line after the last
func lineRanges(src string, limit int) [][2]int {
	var ranges [][2]int
	first, line, size := 0, 0, 0
	for _, l := range strings.SplitAfter(src, "\n") {
		if size > 0 && size+len(l) > limit {
			ranges = append(ranges, [2]int{first, line})
			first, size = line, 0
		}
		size += len(l)
		if strings.HasSuffix(l, "\n") {
			line++
		}
	}
	if size > 0 && !strings.HasSuffix(src, "\n") {
		line++
	}
	if line > first {
		ranges = append(ranges, [2]int{first, line})
	}
	return ranges
}

// decode turns lsp's relative numbers into tokens: line, start, length, type and modifier bits
func (g *gopls) decode(data []int) []token {
	var tokens []token
	line, start := 0, 0
	for ; len(data) >= 5; data = data[5:] {
		if data[0] > 0 {
			start = 0
		}
		line += data[0]
		start += data[1]
		t := token{line: line, start: start, length: data[2]}
		if data[3] < len(g.types) {
			t.tokenType = g.types[data[3]]
		}
		for i, m := range g.mods {
			if data[4]&(1<<i) != 0 {
				t.modifiers = append(t.modifiers, m)
			}
		}
		tokens = append(tokens, t)
	}
	return tokens
}

// refresh tells gopls what changed on disk since the last look, and reports whether anything did
func (g *gopls) refresh() (bool, error) {
	if time.Since(g.scanned) < scanEvery {
		return false, nil
	}
	now := g.scan()
	g.scanned = time.Now()

	const created, changed, deleted = 1, 2, 3
	var changes []any
	add := func(path string, kind int) {
		changes = append(changes, map[string]any{"uri": fileURI(path), "type": kind})
	}
	for path, s := range now {
		old, ok := g.files[path]
		switch {
		case !ok:
			add(path, created)
		case old != s:
			add(path, changed)
		}
	}
	for path := range g.files {
		if _, ok := now[path]; !ok {
			add(path, deleted)
		}
	}
	g.files = now
	if len(changes) == 0 {
		return false, nil
	}
	return true, g.notify("workspace/didChangeWatchedFiles", map[string]any{"changes": changes})
}

// scan notes the time and size of every go file; outside a module it reads only the one directory
func (g *gopls) scan() map[string]stamp {
	files := map[string]stamp{}
	_ = filepath.WalkDir(g.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != g.root && (!g.module || strings.HasPrefix(name, ".") || name == "node_modules") {
				return fs.SkipDir
			}
			return nil
		}
		if filepath.Ext(name) != ".go" && name != "go.mod" && name != "go.sum" && name != "go.work" {
			return nil
		}
		info, err := d.Info()
		if err == nil {
			files[path] = stamp{info.ModTime(), info.Size()}
		}
		return nil
	})
	return files
}

func (g *gopls) call(ctx context.Context, method string, params, result any) error {
	reply := make(chan message, 1)
	g.mu.Lock()
	g.nextID++
	id := g.nextID
	g.waiting[id] = reply
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		delete(g.waiting, id)
		g.mu.Unlock()
	}()

	err := g.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return err
	}

	select {
	case m := <-reply:
		if m.Error != nil {
			return fmt.Errorf("%s: %s", method, m.Error.Message)
		}
		return json.Unmarshal(m.Result, result)
	case <-g.done:
		return errors.New("gopls-tint has exited")
	case <-ctx.Done():
		return fmt.Errorf("%s: %w", method, ctx.Err())
	}
}

func (g *gopls) notify(method string, params any) error {
	return g.send(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

func (g *gopls) send(m any) error {
	body, err := json.Marshal(m)
	if err != nil {
		return err
	}
	g.writeMu.Lock()
	defer g.writeMu.Unlock()
	_, err = fmt.Fprintf(g.stdin, "Content-Length: %d\r\n\r\n%s", len(body), body)
	return err
}

// read hands replies to their callers and answers what gopls asks itself, until gopls exits
func (g *gopls) read(r *bufio.Reader) {
	defer func() {
		_ = g.cmd.Process.Kill()
		_ = g.cmd.Wait()
		close(g.done)
	}()
	for {
		header, err := textproto.NewReader(r).ReadMIMEHeader()
		if err != nil {
			return
		}
		size, err := strconv.Atoi(header.Get("Content-Length"))
		if err != nil {
			return
		}
		body := make([]byte, size)
		_, err = io.ReadFull(r, body)
		if err != nil {
			return
		}
		var m message
		err = json.Unmarshal(body, &m)
		if err != nil {
			return
		}

		switch {
		case m.Method != "" && m.ID != nil:
			go g.answer(m)
		case m.ID != nil:
			id, _ := strconv.Atoi(string(*m.ID))
			g.mu.Lock()
			if reply, ok := g.waiting[id]; ok {
				reply <- m
				delete(g.waiting, id)
			}
			g.mu.Unlock()
		}
	}
}

func (g *gopls) answer(m message) {
	var result any
	if m.Method == "workspace/configuration" {
		var params struct {
			Items []any `json:"items"`
		}
		_ = json.Unmarshal(m.Params, &params)
		settings := make([]any, len(params.Items))
		for i := range settings {
			settings[i] = map[string]any{"semanticTokens": true}
		}
		result = settings
	}
	_ = g.send(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": result})
}

func (g *gopls) alive() bool {
	select {
	case <-g.done:
		return false
	default:
		return true
	}
}

func (g *gopls) stop() {
	_ = g.cmd.Process.Kill()
	<-g.done
}

func fileURI(path string) string {
	return (&url.URL{Scheme: "file", Path: path}).String()
}
