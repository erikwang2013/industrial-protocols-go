// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package bridge

import (
	"errors"
	"io"
	"os/exec"
	"sync"

	"github.com/erikwang2013/industrial-protocols-go/kernel/transport"
)

// Bridge 是最小化的硬件桥接接口。
// 每个硬件协议 SDK 实现具体的 Bridge（CmdBridge、GatewayBridge、CANBridge 等）。
type Bridge interface {
	Start() error
	Stop() error
	Transport() transport.Transport
}

// CmdBridge 包装一个外部命令行工具，通过 stdin/stdout 与硬件通信。
type CmdBridge struct {
	mu       sync.Mutex
	cmd      *exec.Cmd
	pipe     transport.Transport
	running  bool
	waitDone chan struct{}
}

// NewCmdBridge 创建一个命令行桥接器。
func NewCmdBridge(name string, args ...string) *CmdBridge {
	return &CmdBridge{cmd: exec.Command(name, args...)}
}

// Start launches the underlying command and wires its stdin/stdout to a PipeTransport.
func (b *CmdBridge) Start() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.running {
		return errors.New("bridge: command already running")
	}
	r, w := io.Pipe()
	r2, w2 := io.Pipe()
	b.cmd.Stdin = r
	b.cmd.Stdout = w2
	b.cmd.Stderr = nil
	if err := b.cmd.Start(); err != nil {
		r.Close()
		w.Close()
		r2.Close()
		w2.Close()
		return err
	}
	b.pipe = transport.NewPipeTransport(r2, w, b.cmd.Path)
	b.running = true
	done := make(chan struct{})
	b.waitDone = done
	go func() {
		_ = b.cmd.Wait()
		b.mu.Lock()
		b.running = false
		b.mu.Unlock()
		close(done)
	}()
	return nil
}

// Stop closes the transport and kills the underlying process. Safe to call twice.
func (b *CmdBridge) Stop() error {
	b.mu.Lock()
	if !b.running && b.waitDone == nil {
		b.mu.Unlock()
		return nil
	}
	pipe := b.pipe
	cmd := b.cmd
	done := b.waitDone
	b.running = false
	b.pipe = nil
	b.waitDone = nil
	b.mu.Unlock()
	if pipe != nil {
		pipe.Close()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill() // may race with natural exit; Wait below collects it
	}
	if done != nil {
		<-done
	}
	return nil
}

// Transport returns the underlying PipeTransport. It returns nil before Start.
func (b *CmdBridge) Transport() transport.Transport {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.pipe
}
