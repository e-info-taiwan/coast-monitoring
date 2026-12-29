package main

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"net"
	"os"
	"os/exec"
	"time"
)

// Native PostgreSQL remains the default. The optional stdio adapter runs the
// same repository SQL in isolated PostgreSQL WASM when OS IPC is unavailable.
func browserPreviewPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	path := os.Getenv("REEF_PGLITE_RUNNER")
	if path == "" {
		return pgxpool.New(ctx, dsn)
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	config.MaxConns = 1
	config.ConnConfig.DialFunc = func(ctx context.Context, _, _ string) (net.Conn, error) {
		cmd := exec.Command("node", path)
		cmd.Stderr = os.Stderr
		in, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		if err = cmd.Start(); err != nil {
			return nil, err
		}
		return &previewPipeConn{Reader: out, Writer: in, cmd: cmd}, nil
	}
	return pgxpool.NewWithConfig(ctx, config)
}

type previewPipeConn struct {
	io.Reader
	io.Writer
	cmd *exec.Cmd
}

func (c *previewPipeConn) Close() error {
	_ = c.Writer.(io.Closer).Close()
	_ = c.Reader.(io.Closer).Close()
	_ = c.cmd.Process.Kill()
	return c.cmd.Wait()
}
func (c *previewPipeConn) LocalAddr() net.Addr              { return previewPipeAddr("local") }
func (c *previewPipeConn) RemoteAddr() net.Addr             { return previewPipeAddr("embedded") }
func (c *previewPipeConn) SetDeadline(time.Time) error      { return nil }
func (c *previewPipeConn) SetReadDeadline(time.Time) error  { return nil }
func (c *previewPipeConn) SetWriteDeadline(time.Time) error { return nil }

type previewPipeAddr string

func (p previewPipeAddr) Network() string { return "stdio" }
func (p previewPipeAddr) String() string  { return string(p) }
