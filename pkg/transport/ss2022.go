package transport

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	shadowsocks "github.com/sagernet/sing-shadowsocks"
	"github.com/sagernet/sing-shadowsocks/shadowaead_2022"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	v1 "github.com/fatedier/frp/pkg/config/v1"
)

// Avoid interpreting a random SS2022 salt as a TLS header when TLS is disabled.
const ss2022Magic = "FRPSS2022\x00"

// NewSS2022Client returns nil when the upstream transport is requested.
func NewSS2022Client(cfg v1.SS2022Config) (shadowsocks.Method, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if !cfg.Enabled() {
		return nil, nil
	}
	return shadowaead_2022.NewWithPassword(cfg.SS2022Method, cfg.SS2022Password, nil)
}

// WrapSS2022Client sends the authenticated request before exposing the stream.
// The destination is a fixed protocol marker, never an address to dial.
func WrapSS2022Client(conn net.Conn, method shadowsocks.Method, timeout time.Duration) (net.Conn, error) {
	if method == nil {
		return conn, nil
	}
	_ = conn.SetWriteDeadline(time.Now().Add(timeout))
	if n, err := io.WriteString(conn, ss2022Magic); err != nil || n != len(ss2022Magic) {
		conn.Close()
		if err == nil {
			err = io.ErrShortWrite
		}
		return nil, fmt.Errorf("SS2022 prefix: %w", err)
	}
	encrypted, err := method.DialConn(conn, M.ParseSocksaddr("frp:7000"))
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("SS2022 handshake: %w", err)
	}
	_ = conn.SetWriteDeadline(time.Time{})
	return &ss2022Conn{Conn: encrypted}, nil
}

// SS2022Server shares one replay filter across all transport connections.
type SS2022Server struct {
	service shadowsocks.Service
}

func NewSS2022Server(cfg v1.SS2022Config) (*SS2022Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if !cfg.Enabled() {
		return nil, nil
	}
	service, err := shadowaead_2022.NewServiceWithPassword(
		cfg.SS2022Method, cfg.SS2022Password, 60, ss2022Handler{}, nil)
	if err != nil {
		return nil, err
	}
	return &SS2022Server{service: service}, nil
}

type ss2022AcceptKey struct{}

type ss2022Handler struct{}

//nolint:staticcheck // Required by sing-shadowsocks v0.2.9's handler API.
func (ss2022Handler) NewConnection(ctx context.Context, conn net.Conn, metadata M.Metadata) error {
	if metadata.Destination != M.ParseSocksaddr("frp:7000") {
		return fmt.Errorf("invalid SS2022 frp destination")
	}
	*ctx.Value(ss2022AcceptKey{}).(*net.Conn) = conn
	return nil
}

//nolint:staticcheck // Required by sing-shadowsocks v0.2.9's handler API.
func (ss2022Handler) NewPacketConnection(context.Context, N.PacketConn, M.Metadata) error {
	return fmt.Errorf("SS2022 transport accepts streams only")
}

func (ss2022Handler) NewError(context.Context, error) {}

// Accept authenticates the peer before handing its plaintext stream to frp.
// The caller must set a handshake deadline and close conn on failure.
func (s *SS2022Server) Accept(ctx context.Context, conn net.Conn) (net.Conn, error) {
	if s == nil {
		return conn, nil
	}
	var prefix [len(ss2022Magic)]byte
	if _, err := io.ReadFull(conn, prefix[:]); err != nil {
		return nil, fmt.Errorf("SS2022 prefix: %w", err)
	}
	if string(prefix[:]) != ss2022Magic {
		return nil, fmt.Errorf("invalid SS2022 prefix")
	}
	var accepted net.Conn
	ctx = context.WithValue(ctx, ss2022AcceptKey{}, &accepted)
	//nolint:staticcheck // Required by sing-shadowsocks v0.2.9's handler API.
	err := s.service.NewConnection(ctx, &ss2022HeaderConn{Conn: conn}, M.Metadata{})
	if err != nil {
		return nil, fmt.Errorf("SS2022 handshake: %w", err)
	}
	return &ss2022Conn{Conn: accepted}, nil
}

// The protocol implementation expects the first fixed header in one Read.
// Stream transports may split it across packets or websocket frames.
type ss2022HeaderConn struct {
	net.Conn
	readHeader bool
}

func (c *ss2022HeaderConn) Read(p []byte) (int, error) {
	if !c.readHeader {
		c.readHeader = true
		return io.ReadFull(c.Conn, p)
	}
	return c.Conn.Read(p)
}

// Keep the net.Conn concurrency contract for the cipher's mutable stream state.
type ss2022Conn struct {
	net.Conn
	readMu  sync.Mutex
	writeMu sync.Mutex
}

func (c *ss2022Conn) Read(p []byte) (int, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()
	return c.Conn.Read(p)
}

func (c *ss2022Conn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	// Leave room for response headers in the initial encrypted chunk.
	total := 0
	for len(p) > 0 {
		n, err := c.Conn.Write(p[:min(len(p), 32*1024)])
		total += n
		p = p[n:]
		if err != nil {
			return total, err
		}
		if n == 0 {
			return total, io.ErrShortWrite
		}
	}
	return total, nil
}
