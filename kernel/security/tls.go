// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package security

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/erikwang2013/industrial-protocols-go/kernel/transport"
)

// TLSConfig 从证书文件创建 TLS 配置。
// caFile 可选，传入空字符串表示使用系统根证书。serverName 可选，作为客户端时用于校验服务端名称。
func TLSConfig(certFile, keyFile, caFile string, serverName ...string) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	cfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}
	if len(serverName) > 0 {
		cfg.ServerName = serverName[0]
	}
	if caFile != "" {
		caCert, err := os.ReadFile(caFile)
		if err != nil {
			return nil, err
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caCert) {
			return nil, fmt.Errorf("security: no valid certificates in CA file %s", caFile)
		}
		cfg.RootCAs = pool
	}
	return cfg, nil
}

// TLSConfigServer creates a server-side TLS config. When caFile is provided,
// clients must present a certificate signed by that CA.
func TLSConfigServer(certFile, keyFile, caFile string) (*tls.Config, error) {
	cfg, err := TLSConfig(certFile, keyFile, caFile)
	if err != nil {
		return nil, err
	}
	if caFile != "" {
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
	}
	return cfg, nil
}

// netConnAdapter wraps a transport.Transport to satisfy net.Conn so it can
// be passed to tls.Client.
type netConnAdapter struct {
	transport.Transport
}

func (a *netConnAdapter) LocalAddr() net.Addr  { return stringAddr(a.Addr()) }
func (a *netConnAdapter) RemoteAddr() net.Addr { return stringAddr(a.Addr()) }
func (a *netConnAdapter) SetDeadline(t time.Time) error {
	if ds, ok := a.Transport.(transport.DeadlineSetter); ok {
		return ds.SetDeadline(t)
	}
	return nil
}
func (a *netConnAdapter) SetReadDeadline(t time.Time) error  { return a.SetDeadline(t) }
func (a *netConnAdapter) SetWriteDeadline(t time.Time) error { return a.SetDeadline(t) }

type stringAddr string

func (s stringAddr) Network() string { return "tcp" }
func (s stringAddr) String() string  { return string(s) }

// secureTransport decorates an underlying Transport with TLS encryption.
type secureTransport struct {
	inner transport.Transport
	conn  *tls.Conn
}

const handshakeTimeout = 10 * time.Second

// NewSecureTransport 用 TLS 包装一个已有的 Transport，返回加密传输层。
func NewSecureTransport(inner transport.Transport, cfg *tls.Config) (transport.Transport, error) {
	if inner == nil || cfg == nil {
		return nil, fmt.Errorf("security: nil transport or TLS config")
	}
	cc := cfg.Clone()
	if cc.ServerName == "" && !cc.InsecureSkipVerify {
		if host, _, err := net.SplitHostPort(inner.Addr()); err == nil {
			cc.ServerName = host
		} else if inner.Addr() != "" {
			cc.ServerName = inner.Addr()
		}
		if cc.ServerName == "" {
			return nil, fmt.Errorf("security: server name required (set ServerName or pass it to TLSConfig)")
		}
	}
	adapter := &netConnAdapter{inner}
	conn := tls.Client(adapter, cc)
	ctx, cancel := context.WithTimeout(context.Background(), handshakeTimeout)
	defer cancel()
	if err := conn.HandshakeContext(ctx); err != nil {
		inner.Close()
		return nil, err
	}
	return &secureTransport{inner: inner, conn: conn}, nil
}

func (s *secureTransport) Read(p []byte) (int, error)  { return s.conn.Read(p) }
func (s *secureTransport) Write(p []byte) (int, error) { return s.conn.Write(p) }
func (s *secureTransport) Close() error                { return s.conn.Close() }
func (s *secureTransport) Addr() string                { return s.inner.Addr() }
func (s *secureTransport) Alive() bool                 { return s.inner.Alive() }
func (s *secureTransport) SetDeadline(t time.Time) error {
	return s.conn.SetDeadline(t)
}

var _ transport.Transport = (*secureTransport)(nil)
