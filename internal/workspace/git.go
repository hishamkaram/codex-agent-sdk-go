package workspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// maxDefaultGitDiffBytes caps Thread.GitDiff's captured stdout when
// the caller leaves GitDiffOptions.MaxBytes unset.
const maxDefaultGitDiffBytes = 1 << 20 // 1 MiB

// GitDiff runs the requested local git command in cwd and captures its output.
func GitDiff(ctx context.Context, cwd string, opts *types.GitDiffOptions) (*types.GitDiffResult, error) {
	if cwd == "" {
		return nil, errors.New("codex.Thread.GitDiff: thread cwd is empty")
	}
	if !filepath.IsAbs(cwd) || strings.ContainsRune(cwd, 0) {
		return nil, errors.New("codex.Thread.GitDiff: thread cwd must be a valid absolute path on this host")
	}
	args := buildGitArgs(cwd, opts)
	maxBytes := maxDefaultGitDiffBytes
	if opts != nil && opts.MaxBytes > 0 {
		maxBytes = opts.MaxBytes
	}

	cmd := exec.CommandContext(ctx, "git", args...)
	var stdout, stderr bytes.Buffer
	// Record truncation while limiting the captured stdout to maxBytes.
	cappedStdout := &cappedWriter{buf: &stdout, limit: maxBytes}
	cmd.Stdout = cappedStdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()

	result := &types.GitDiffResult{
		Command:   append([]string{"git"}, args...),
		Stdout:    stdout.String(),
		Stderr:    stderr.String(),
		Truncated: cappedStdout.truncated,
		ExitCode:  0,
	}
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			result.ExitCode = exitErr.ExitCode()
			// Exit code 1 from `git diff` means "differences exist" —
			// that's success, not an error. Only return errors for
			// non-0/1 exit codes (or for non-ExitError failures like
			// "git not found" / ctx-canceled).
			if result.ExitCode == 1 {
				return result, nil
			}
			return result, fmt.Errorf("codex.Thread.GitDiff: git exited %d: %s",
				result.ExitCode, bytes.TrimSpace(stderr.Bytes()))
		}
		return result, fmt.Errorf("codex.Thread.GitDiff: %w", runErr)
	}
	return result, nil
}

// buildGitArgs composes the argv vector for Thread.GitDiff based on
// the options. Always leads with `-C <cwd>` so the working directory
// is explicit regardless of the caller's cwd.
func buildGitArgs(cwd string, opts *types.GitDiffOptions) []string {
	args := []string{"-C", cwd}
	switch {
	case opts != nil && opts.IncludeAll:
		args = append(args, "diff", "HEAD")
	case opts != nil && opts.StatusOnly:
		args = append(args, "status", "--porcelain")
	case opts != nil && opts.Staged:
		args = append(args, "diff", "--staged")
	default:
		args = append(args, "diff")
	}
	return args
}

// cappedWriter is a bytes.Buffer wrapper that stops writing once
// `limit` bytes have been accumulated. The truncated flag flips the
// first time a write was partial or fully-dropped.
type cappedWriter struct {
	buf       *bytes.Buffer
	limit     int
	truncated bool
}

// Write implements io.Writer.
func (w *cappedWriter) Write(p []byte) (int, error) {
	remaining := w.limit - w.buf.Len()
	if remaining <= 0 {
		w.truncated = true
		return len(p), nil // claim acceptance, discard
	}
	if len(p) > remaining {
		w.truncated = true
		_, _ = w.buf.Write(p[:remaining])
		return len(p), nil // drop the excess but report full accept
	}
	return w.buf.Write(p)
}
