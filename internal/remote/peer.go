package remote

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net"
	"strconv"
	"strings"
)

const passwordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789"

// ValidateDirectAddress parses and normalizes a direct QUIC peer address.
// Accepts IPv4, IPv4:port, IPv6, [IPv6]:port, hostname, or hostname:port.
// Defaults to DefaultPort (52888) when port is omitted.
func ValidateDirectAddress(raw string) (normalized, host string, port int, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", 0, errors.New("请输入目标设备的 IP 地址或主机名")
	}
	if strings.ContainsAny(s, " \t\r\n/\\?#") {
		return "", "", 0, errors.New("直连地址不要包含空格、协议前缀或路径")
	}

	port = DefaultPort
	if ip := net.ParseIP(s); ip != nil {
		host = ip.String()
		return net.JoinHostPort(host, strconv.Itoa(port)), host, port, nil
	}

	if h, pStr, splitErr := net.SplitHostPort(s); splitErr == nil {
		if h == "" {
			return "", "", 0, errors.New("主机地址不能为空")
		}
		p, convErr := strconv.Atoi(pStr)
		if convErr != nil || p < 1 || p > 65535 {
			return "", "", 0, errors.New("端口必须在 1–65535 之间")
		}
		host = h
		port = p
		return net.JoinHostPort(host, strconv.Itoa(port)), host, port, nil
	}

	if strings.Contains(s, ":") {
		return "", "", 0, errors.New("IPv6 地址指定端口时请使用方括号格式，例如 [2001:db8::20]:52888")
	}
	if !isValidHostname(s) {
		return "", "", 0, errors.New("请输入有效的 IPv4、IPv6 或局域网主机名")
	}
	host = s
	return net.JoinHostPort(host, strconv.Itoa(port)), host, port, nil
}

// ValidateConnectionPassword enforces a 6-character ASCII alphanumeric access code.
func ValidateConnectionPassword(pwd string) error {
	if len(pwd) != 6 {
		return errors.New("访问验证码必须为 6 位英文字母或数字")
	}
	for i := 0; i < len(pwd); i++ {
		c := pwd[i]
		isDigit := c >= '0' && c <= '9'
		isUpper := c >= 'A' && c <= 'Z'
		isLower := c >= 'a' && c <= 'z'
		if !isDigit && !isUpper && !isLower {
			return errors.New("访问验证码仅允许 ASCII 英文字母和数字")
		}
	}
	return nil
}

// GeneratePassword creates a cryptographically random 6-character alphanumeric access code.
func GeneratePassword() (string, error) {
	var b strings.Builder
	b.Grow(6)
	max := big.NewInt(int64(len(passwordAlphabet)))
	for i := 0; i < 6; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("生成访问验证码失败：%w", err)
		}
		b.WriteByte(passwordAlphabet[n.Int64()])
	}
	return b.String(), nil
}

func isValidHostname(h string) bool {
	if len(h) == 0 || len(h) > 253 {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-'
			if !ok {
				return false
			}
		}
	}
	return true
}
