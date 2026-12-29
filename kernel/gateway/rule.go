// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package gateway

import (
	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

// Rule 定义了一个协议到另一个协议的转换规则。
// Match 为 nil 时匹配任意请求；SrcVariant/DstVariant 为空时使用协议的第一个变体。
type Rule struct {
	Src        kernel.Protocol
	Dst        kernel.Protocol
	Map        func(srcResp *kernel.Response) *kernel.Request
	Match      func(req *kernel.Request) bool
	SrcVariant string
	DstVariant string
}
