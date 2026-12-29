// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package connection

import (
	"errors"
	"net"
	"sync"
	"time"
)

// ErrPoolClosed 表示连接池已关闭。
var ErrPoolClosed = errors.New("connection: pool closed")

// ErrPoolExhausted 表示连接池已耗尽，无可用连接。
var ErrPoolExhausted = errors.New("connection: pool exhausted")

type idleConn struct {
	conn  net.Conn
	since time.Time
}

// ConnPool 基于 mutex+条件变量的通用连接池。
// 使用工厂函数创建新连接，支持最大连接数限制、空闲超时和平滑关闭。
type ConnPool struct {
	mu          sync.Mutex
	cond        *sync.Cond
	idle        []idleConn
	factory     func() (net.Conn, error)
	maxSize     int
	active      int // created connections: idle + checked out + dialing
	closed      bool
	idleTimeout time.Duration
}

// NewConnPool 创建连接池。idleTimeout 可选，大于 0 时惰性回收过期空闲连接。
func NewConnPool(factory func() (net.Conn, error), maxSize int, idleTimeout ...time.Duration) *ConnPool {
	if maxSize < 1 {
		maxSize = 1
	}
	p := &ConnPool{
		factory: factory,
		maxSize: maxSize,
	}
	if len(idleTimeout) > 0 && idleTimeout[0] > 0 {
		p.idleTimeout = idleTimeout[0]
	}
	p.cond = sync.NewCond(&p.mu)
	return p
}

// Get returns a pooled connection, dialing a new one when below maxSize.
// When the pool is full it waits until a connection is returned or the pool closes.
func (p *ConnPool) Get() (net.Conn, error) {
	p.mu.Lock()
	for {
		if p.closed {
			p.mu.Unlock()
			return nil, ErrPoolClosed
		}
		if n := len(p.idle); n > 0 {
			ic := p.idle[n-1]
			p.idle = p.idle[:n-1]
			if p.idleTimeout > 0 && time.Since(ic.since) > p.idleTimeout {
				p.active--
				p.mu.Unlock()
				ic.conn.Close()
				p.mu.Lock()
				continue
			}
			p.mu.Unlock()
			return ic.conn, nil
		}
		if p.active < p.maxSize {
			p.active++
			p.mu.Unlock()
			conn, err := p.factory()
			if err != nil {
				p.mu.Lock()
				p.active--
				p.cond.Broadcast()
				p.mu.Unlock()
				return nil, err
			}
			p.mu.Lock()
			if p.closed {
				p.active--
				p.cond.Broadcast()
				p.mu.Unlock()
				conn.Close()
				return nil, ErrPoolClosed
			}
			p.mu.Unlock()
			return conn, nil
		}
		p.cond.Wait()
	}
}

// Put returns a healthy connection to the pool.
func (p *ConnPool) Put(conn net.Conn) {
	if conn == nil {
		return
	}
	p.mu.Lock()
	if p.closed {
		if p.active > 0 {
			p.active--
		}
		p.cond.Broadcast()
		p.mu.Unlock()
		conn.Close()
		return
	}
	p.idle = append(p.idle, idleConn{conn: conn, since: time.Now()})
	p.cond.Signal()
	p.mu.Unlock()
}

// Discard closes a broken connection and frees its pool slot.
func (p *ConnPool) Discard(conn net.Conn) {
	p.mu.Lock()
	if p.active > 0 {
		p.active--
	}
	p.cond.Broadcast()
	p.mu.Unlock()
	if conn != nil {
		conn.Close()
	}
}

// Close closes all idle connections and unblocks waiting callers.
func (p *ConnPool) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	idle := p.idle
	p.idle = nil
	p.active -= len(idle)
	if p.active < 0 {
		p.active = 0
	}
	p.cond.Broadcast()
	p.mu.Unlock()
	for _, ic := range idle {
		ic.conn.Close()
	}
	return nil
}
