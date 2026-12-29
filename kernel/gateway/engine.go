// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package gateway

import (
	"context"
	"fmt"
	"sync"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
	"github.com/erikwang2013/industrial-protocols-go/kernel/transport"
)

// GatewayEngine 协议转换引擎。通过规则将源协议响应映射为目标协议请求。
type GatewayEngine struct {
	mu    sync.RWMutex
	rules []Rule
}

// New 创建协议转换引擎。
func New() *GatewayEngine { return &GatewayEngine{} }

// Add 添加转换规则。
func (e *GatewayEngine) Add(rule Rule) {
	e.mu.Lock()
	e.rules = append(e.rules, rule)
	e.mu.Unlock()
}

// Transform 执行一次协议转换：读源设备 → 解码 → 映射 → 编码 → 写目标设备。
func (e *GatewayEngine) Transform(ctx context.Context, srcTransport, dstTransport transport.Transport, req *kernel.Request) (*kernel.Response, error) {
	e.mu.RLock()
	rules := make([]Rule, len(e.rules))
	copy(rules, e.rules)
	e.mu.RUnlock()

	var lastCodecErr error
	for _, rule := range rules {
		if rule.Src == nil || rule.Dst == nil || rule.Map == nil {
			continue // 跳过未配置完整的规则
		}
		if rule.Match != nil && !rule.Match(req) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		srcCodec, err := rule.Src.NewCodec(variant(rule.SrcVariant, rule.Src))
		if err != nil {
			lastCodecErr = fmt.Errorf("gateway: src codec: %w", err)
			continue
		}

		srcRaw, err := srcCodec.Encode(req)
		if err != nil {
			return nil, fmt.Errorf("gateway: src encode: %w", err)
		}
		if err := transport.DeadlineFromContext(ctx, srcTransport); err != nil {
			return nil, fmt.Errorf("gateway: src deadline: %w", err)
		}
		if _, err := srcTransport.Write(srcRaw); err != nil {
			return nil, fmt.Errorf("gateway: src write: %w", err)
		}
		// shortcut: single 4096-byte read assumes one response per read; upgrade to
		// protocol framing if large or fragmented responses are needed.
		buf := make([]byte, 4096)
		n, err := srcTransport.Read(buf)
		if err != nil {
			return nil, fmt.Errorf("gateway: src read: %w", err)
		}
		srcResp, err := srcCodec.Decode(buf[:n])
		if err != nil {
			return nil, fmt.Errorf("gateway: src decode: %w", err)
		}

		dstCodec, err := rule.Dst.NewCodec(variant(rule.DstVariant, rule.Dst))
		if err != nil {
			return nil, fmt.Errorf("gateway: dst codec: %w", err)
		}
		dstReq := rule.Map(srcResp)
		if dstReq == nil {
			return nil, fmt.Errorf("gateway: map returned nil request")
		}
		dstRaw, err := dstCodec.Encode(dstReq)
		if err != nil {
			return nil, fmt.Errorf("gateway: dst encode: %w", err)
		}
		if err := transport.DeadlineFromContext(ctx, dstTransport); err != nil {
			return nil, fmt.Errorf("gateway: dst deadline: %w", err)
		}
		if _, err := dstTransport.Write(dstRaw); err != nil {
			return nil, fmt.Errorf("gateway: dst write: %w", err)
		}
		n2, err := dstTransport.Read(buf)
		if err != nil {
			return nil, fmt.Errorf("gateway: dst read: %w", err)
		}
		return dstCodec.Decode(buf[:n2])
	}
	if lastCodecErr != nil {
		return nil, fmt.Errorf("gateway: no matching rule found: %w", lastCodecErr)
	}
	return nil, fmt.Errorf("gateway: no matching rule found")
}

func variant(configured string, p kernel.Protocol) string {
	if configured != "" {
		return configured
	}
	return defaultVariant(p)
}

// defaultVariant returns the protocol's first supported variant (the variant
// name, not the protocol name) for codec construction.
func defaultVariant(p kernel.Protocol) string {
	if vs := p.Variants(); len(vs) > 0 {
		return vs[0]
	}
	return p.Name()
}
