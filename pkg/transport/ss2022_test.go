package transport

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	v1 "github.com/fatedier/frp/pkg/config/v1"
)

type fragmentedConn struct{ net.Conn }

func (c fragmentedConn) Read(p []byte) (int, error) {
	return c.Conn.Read(p[:min(len(p), 3)])
}

func TestSS2022Stream(t *testing.T) {
	for _, method := range []string{
		"2022-blake3-aes-128-gcm",
		"2022-blake3-aes-256-gcm",
		"2022-blake3-chacha20-poly1305",
	} {
		t.Run(method, func(t *testing.T) {
			keySize := 32
			if method == "2022-blake3-aes-128-gcm" {
				keySize = 16
			}
			cfg := v1.SS2022Config{
				SS2022Method: method, SS2022Password: base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, keySize)),
			}
			server, err := NewSS2022Server(cfg)
			require.NoError(t, err)
			client, err := NewSS2022Client(cfg)
			require.NoError(t, err)
			left, right := net.Pipe()
			defer left.Close()
			defer right.Close()
			require.NoError(t, left.SetDeadline(time.Now().Add(5*time.Second)))
			require.NoError(t, right.SetDeadline(time.Now().Add(5*time.Second)))
			payload := bytes.Repeat([]byte("frp encrypted forwarding"), 10000)
			done := make(chan error, 1)
			go func() {
				conn, err := server.Accept(context.Background(), fragmentedConn{right})
				if err == nil {
					_, err = io.CopyN(conn, conn, int64(len(payload)))
				}
				done <- err
			}()
			conn, err := WrapSS2022Client(left, client, time.Second)
			require.NoError(t, err)
			written := make(chan error, 1)
			go func() {
				_, err := conn.Write(payload)
				written <- err
			}()
			response := make([]byte, len(payload))
			_, err = io.ReadFull(conn, response)
			require.NoError(t, err)
			require.Equal(t, payload, response)
			require.NoError(t, <-written)
			require.NoError(t, <-done)
		})
	}
}

func TestSS2022RejectsWrongKeyAndReplay(t *testing.T) {
	cfg := v1.SS2022Config{
		SS2022Method:   "2022-blake3-aes-256-gcm",
		SS2022Password: base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)),
	}
	server, err := NewSS2022Server(cfg)
	require.NoError(t, err)
	client, err := NewSS2022Client(cfg)
	require.NoError(t, err)
	left, right := net.Pipe()
	capture := make(chan []byte, 1)
	go func() {
		packet, _ := io.ReadAll(right)
		capture <- packet
		right.Close()
	}()
	conn, err := WrapSS2022Client(left, client, time.Second)
	require.NoError(t, err)
	conn.Close()
	packet := <-capture
	accept := func(server *SS2022Server) error {
		t.Helper()
		left, right := net.Pipe()
		defer left.Close()
		defer right.Close()
		right.SetDeadline(time.Now().Add(time.Second))
		go func() { left.Write(packet) }()
		_, err := server.Accept(context.Background(), right)
		return err
	}
	require.NoError(t, accept(server))
	require.Error(t, accept(server))
	cfg.SS2022Password = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{8}, 32))
	wrongServer, err := NewSS2022Server(cfg)
	require.NoError(t, err)
	require.Error(t, accept(wrongServer))
}
