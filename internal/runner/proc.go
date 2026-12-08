package runner

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"

	"github.com/creack/pty"
)

// process is a started tool process in its own process group.
type process struct {
	cmd    *exec.Cmd
	output io.ReadCloser // merged stdout+stderr (or the pty master)
	pgid   int
}

// startProcess starts cmd in a new process group (or a new session with a
// controlling pty when tty is set). stdin is /dev/null for non-tty tools.
func startProcess(cmd *exec.Cmd, tty bool) (*process, error) {
	if tty {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
		f, err := pty.StartWithAttrs(cmd, &pty.Winsize{Rows: 40, Cols: 160}, cmd.SysProcAttr)
		if err != nil {
			return nil, err
		}
		return &process{cmd: cmd, output: &ptyReader{f}, pgid: cmd.Process.Pid}, nil
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdin = nil // /dev/null
	cmd.Stdout = w
	cmd.Stderr = w
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		_ = r.Close()
		_ = w.Close()
		return nil, err
	}
	// The child has its own copy; close ours so reads see EOF when it exits.
	_ = w.Close()
	return &process{cmd: cmd, output: r, pgid: cmd.Process.Pid}, nil
}

// signal sends sig to the whole process group.
func (p *process) signal(sig syscall.Signal) error {
	err := syscall.Kill(-p.pgid, sig)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

// exitCode maps the wait result to an exit code; death by signal N is 128+N.
func exitCode(err error, ps *os.ProcessState) int {
	if ps == nil {
		if err != nil {
			return -1
		}
		return 0
	}
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return ps.ExitCode()
}

// ptyReader turns the EIO a pty master returns after the child exits into EOF.
type ptyReader struct{ f *os.File }

func (r *ptyReader) Read(p []byte) (int, error) {
	n, err := r.f.Read(p)
	if err != nil && errors.Is(err, syscall.EIO) {
		return n, io.EOF
	}
	return n, err
}

func (r *ptyReader) Close() error { return r.f.Close() }
