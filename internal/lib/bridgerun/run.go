// Package bridgerun runs one adapter-bridge process and collects its
// stdout lines.
package bridgerun

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"time"
)

// defaultTimeoutSeconds is the adapter request timeout default.
const defaultTimeoutSeconds = 600

// TransportError is an adapter request failure: the adapter
// exited non-zero, timed out, or broke the protocol. Kind is one of
// "crash", "timeout", "violation". Records received before the
// failure are returned alongside it.
type TransportError struct {
	Kind   string
	Msg    string
	Stderr string
}

func (e *TransportError) Error() string { return e.Msg }

// Run executes `<bridge> <lang> <op>` in dir ("" = the caller's
// working directory) with body on stdin and returns the non-blank
// stdout lines. Cancelling parent, or exceeding timeoutSeconds (<= 0
// means the default), kills the bridge and the payload it spawned. On
// failure the lines read so far come back with a *TransportError.
func Run(parent context.Context, bridge, lang, op, dir string, timeoutSeconds int, body []byte) ([][]byte, error) {
	if timeoutSeconds <= 0 {
		timeoutSeconds = defaultTimeoutSeconds
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(timeoutSeconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bridge, lang, op)
	killTree(cmd)
	cmd.WaitDelay = 2 * time.Second
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Stdin = bytes.NewReader(body)
	var stderrBuf cappedBuffer
	cmd.Stderr = &stderrBuf
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, &TransportError{Kind: "crash", Msg: err.Error(), Stderr: stderrBuf.String()}
	}
	if err := cmd.Start(); err != nil {
		return nil, &TransportError{Kind: "crash", Msg: err.Error(), Stderr: stderrBuf.String()}
	}
	var lines [][]byte
	reader := bufio.NewReaderSize(stdout, 1<<20)
	for {
		line, rerr := reader.ReadBytes('\n')
		trimmed := bytes.TrimRight(line, "\r\n")
		if len(bytes.TrimSpace(trimmed)) > 0 {
			cp := make([]byte, len(trimmed))
			copy(cp, trimmed)
			lines = append(lines, cp)
		}
		if rerr != nil {
			if rerr != io.EOF {
				_ = cmd.Wait()
				return lines, &TransportError{Kind: "crash", Msg: rerr.Error(), Stderr: stderrBuf.String()}
			}
			break
		}
	}
	werr := cmd.Wait()
	if ctx.Err() != nil {
		return lines, &TransportError{Kind: "timeout", Msg: fmt.Sprintf("adapter %s timed out after %ds", op, timeoutSeconds), Stderr: stderrBuf.String()}
	}
	if werr != nil {
		return lines, &TransportError{Kind: "crash", Msg: fmt.Sprintf("adapter %s exited: %v", op, werr), Stderr: stderrBuf.String()}
	}
	return lines, nil
}

type cappedBuffer struct {
	buf bytes.Buffer
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	const capBytes = 1 << 20
	n := len(p)
	if c.buf.Len() < capBytes {
		room := capBytes - c.buf.Len()
		if len(p) > room {
			p = p[:room]
		}
		_, _ = c.buf.Write(p)
	}
	return n, nil
}

func (c *cappedBuffer) String() string { return c.buf.String() }
