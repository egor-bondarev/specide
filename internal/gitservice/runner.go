// Package gitservice is the only place in Spec IDE that talks to git. It runs
// the git CLI without a shell, with arguments passed separately, a timeout and
// an environment that never waits for interactive input.
package gitservice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// DefaultTimeout bounds a single git invocation.
const DefaultTimeout = time.Minute

// Runner executes git commands.
type Runner struct {
	// Env is appended to the server environment for every command.
	Env []string
	// Timeout bounds every command; DefaultTimeout is used when zero.
	Timeout time.Duration
}

// NewRunner returns a Runner for the given SSH key path. An empty path keeps
// the default SSH configuration of the server user.
func NewRunner(sshKeyPath string) Runner {
	env := []string{
		"GIT_TERMINAL_PROMPT=0",
		"GIT_LITERAL_PATHSPECS=1",
		"LC_ALL=C",
	}
	if sshKeyPath != "" {
		env = append(env, "GIT_SSH_COMMAND=ssh -i "+shellQuote(sshKeyPath)+" -o IdentitiesOnly=yes -o BatchMode=yes")
	}
	return Runner{Env: env}
}

// Error describes a failed git command.
type Error struct {
	Args     []string
	ExitCode int
	Stderr   string
}

func (e *Error) Error() string {
	return fmt.Sprintf("git %s: exit %d: %s", strings.Join(e.Args, " "), e.ExitCode, strings.TrimSpace(e.Stderr))
}

// Run executes git with args in dir and returns its standard output.
func (r Runner) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	timeout := r.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), r.Env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return nil, &Error{Args: args, ExitCode: exitErr.ExitCode(), Stderr: stderr.String()}
		}
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return stdout.Bytes(), nil
}

// exitCode returns the git exit code of err, or -1 when err is not a git error.
func exitCode(err error) int {
	var gitErr *Error
	if errors.As(err, &gitErr) {
		return gitErr.ExitCode
	}
	return -1
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
