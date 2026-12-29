// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package kernel

import (
	"errors"
	"fmt"
)

// ErrInvalidToken 表示请求字段包含空白或控制字符，不能安全拼入行式命令。
var ErrInvalidToken = errors.New("protocol: invalid token")

// ValidateToken rejects strings containing whitespace or control characters
// (including \r and \n) so they cannot inject extra commands into line-based
// CLI, serial or AT protocols.
func ValidateToken(s string) error {
	for i := 0; i < len(s); i++ {
		if s[i] <= 0x20 || s[i] == 0x7f {
			return fmt.Errorf("%w: %q", ErrInvalidToken, s)
		}
	}
	return nil
}
