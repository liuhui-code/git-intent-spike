package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Command struct {
	Time     string
	Cwd      string
	Argv     []string
	ExitCode int
	Stdout   string
	Stderr   string
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func id() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func execute(ctx context.Context, dir string, argv ...string) Command {
	c := Command{Time: now(), Cwd: dir, Argv: argv, ExitCode: -1}
	if len(argv) == 0 {
		c.Stderr = "missing executable"
		return c
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	// No shell, no prompts; no implicit stash. Preserve caller's other environment.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_MERGE_AUTOEDIT=no")
	var out, errout bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errout
	err := cmd.Run()
	c.Stdout = out.String()
	c.Stderr = errout.String()
	if err == nil {
		c.ExitCode = 0
	} else if e, ok := err.(*exec.ExitError); ok {
		c.ExitCode = e.ExitCode()
	} else {
		c.Stderr += err.Error()
	}
	if ctx.Err() != nil {
		c.ExitCode = -1
		c.Stderr += "\n" + ctx.Err().Error()
	}
	return c
}
func git(ctx context.Context, dir string, args ...string) (string, error) {
	c := execute(ctx, dir, append([]string{"git"}, args...)...)
	if c.ExitCode != 0 {
		return "", fmt.Errorf("git %q exit %d: %s%s", args, c.ExitCode, c.Stdout, c.Stderr)
	}
	return strings.TrimRight(c.Stdout, "\r\n"), nil
}

// Serialize conflict saves across local MCP processes without creating AI tasks.
func lockVisual(common string) (func(), error) {
	dir := filepath.Join(common, "git-intent-visual")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "lock")
	if err := os.Mkdir(path, 0700); err != nil {
		return nil, fmt.Errorf("conflict save locked; inspect before retrying: %w", err)
	}
	return func() { _ = os.Remove(path) }, nil
}
