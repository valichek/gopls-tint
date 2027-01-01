//go:build unix

// gopls-tint-preview prints a go file in gopls-tint's colors. It keeps gopls running in a helper between calls.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// goDir is set by yazi/install.sh: where the go command is, for programs started without it in PATH
var goDir string

const usage = `usage:
  gopls-tint-preview [-skip N] [-rows N] [-tab N] [-numbers] FILE
  gopls-tint-preview stop

Prints "pending" when the colors take a moment, then "ok" with the number of lines, then the lines.
`

func main() {
	err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "gopls-tint-preview:", err)
		os.Exit(1)
	}
}

func run() error {
	skip := flag.Int("skip", 0, "lines to leave out at the top")
	rows := flag.Int("rows", 1<<30, "lines to print")
	tab := flag.Int("tab", 4, "spaces for a tab")
	numbers := flag.Bool("numbers", false, "put line numbers before the lines, as bat does")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}

	err := os.MkdirAll(cachePath(""), 0o700)
	if err != nil {
		return err
	}
	switch flag.Arg(0) {
	case "serve":
		log.SetPrefix(fmt.Sprintf("[%d] ", os.Getpid()))
		return serve()
	case "stop":
		return stop()
	}

	var path string
	path, err = filepath.Abs(flag.Arg(0))
	if err != nil {
		return err
	}
	return show(request{Path: path, Skip: *skip, Rows: *rows}, *tab, *numbers)
}

func show(req request, tab int, numbers bool) error {
	conn, err := connect()
	if err != nil {
		return err
	}
	defer conn.Close()
	err = json.NewEncoder(conn).Encode(req)
	if err != nil {
		return err
	}

	in := json.NewDecoder(conn)
	for {
		var resp response
		err = in.Decode(&resp)
		if err != nil {
			return fmt.Errorf("helper: %w", err)
		}
		if resp.Pending {
			fmt.Println("pending")
			continue
		}
		if resp.Error != "" {
			return errors.New(resp.Error)
		}

		out := bufio.NewWriter(os.Stdout)
		fmt.Fprintln(out, "ok", resp.Total)
		for i, line := range resp.Lines {
			if numbers {
				writeNumber(out, req.Skip+i+1)
			}
			fmt.Fprintln(out, strings.ReplaceAll(line, "\t", strings.Repeat(" ", max(0, tab))))
		}
		return out.Flush()
	}
}

// writeNumber has the width and color of bat's numbers, so yazi's two previews of a file line up
func writeNumber(w io.Writer, n int) {
	fmt.Fprintf(w, "\x1b[38;2;96;99;102m%4d%s ", n, reset)
}

// connect reaches the helper, and starts it first when none is running
func connect() (net.Conn, error) {
	socket := cachePath("preview.sock")
	conn, err := net.Dial("unix", socket)
	if err == nil {
		return conn, nil
	}

	err = launch()
	if err != nil {
		return nil, err
	}
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		conn, err = net.Dial("unix", socket)
		if err == nil {
			return conn, nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil, fmt.Errorf("helper did not start, see %s", cachePath("preview.log"))
}

// launch starts the helper in a session of its own, so it outlives yazi and the popup
func launch() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}

	var logs *os.File
	logs, err = os.OpenFile(cachePath("preview.log"), logFlags(), 0o600)
	if err != nil {
		return err
	}
	defer logs.Close()

	cmd := exec.Command(self, "serve")
	cmd.Dir = "/"
	cmd.Stdout, cmd.Stderr = logs, logs
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	// the helper serves every terminal, so it must not carry the ids of the agterm pane that started it
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "AGTERM_") && !strings.HasPrefix(v, "AGT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	err = cmd.Start()
	if err != nil {
		return err
	}
	return cmd.Process.Release()
}

// logFlags starts the log over once it is over a megabyte
func logFlags() int {
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	info, err := os.Stat(cachePath("preview.log"))
	if err == nil && info.Size() > 1<<20 {
		flags |= os.O_TRUNC
	}
	return flags
}

func stop() error {
	conn, err := net.Dial("unix", cachePath("preview.sock"))
	if err != nil {
		fmt.Println("not running")
		return nil
	}
	defer conn.Close()
	err = json.NewEncoder(conn).Encode(request{Stop: true})
	if err != nil {
		return err
	}
	_, _ = conn.Read(make([]byte, 1))
	fmt.Println("stopped")
	return nil
}

func cachePath(name string) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "gopls-tint", name)
}

// findBinary looks beside this program first, since install.sh puts both in the same directory
func findBinary(name string) string {
	self, err := os.Executable()
	if err == nil {
		beside := filepath.Join(filepath.Dir(self), name)
		if exists(beside) {
			return beside
		}
	}
	return name
}
