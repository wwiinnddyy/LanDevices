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

// ValidateDirectAddress parses and normalizes a CrossDesk Direct IP target.
// Accepts IPv4, IPv4:port, IPv6, [IPv6]:port, hostname, or hostname:port (including .local mDNS).
// When port is omitted, DefaultDirectPort (52888) is appended.
func ValidateDirectAddress(raw string) (normalized, host string, port int, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", 0, errors.New("请输入目标设备的 IP 地址或主机名")
	}
	if strings.ContainsAny(s, " \t\r\n/\\?#") {
		return "", "", 0, errors.New("直连地址不要包含空格、协议前缀或路径")
	}

	port = DefaultDirectPort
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

	// Reject bare malformed host:port strings with extra colons (not valid IPv6).
	if strings.Contains(s, ":") {
		return "", "", 0, errors.New("IPv6 地址指定端口时请使用方括号格式，例如 [2001:db8::20]:52888")
	}

	if !isValidHostname(s) {
		return "", "", 0, errors.New("请输入有效的 IPv4、IPv6 或局域网主机名（如 mini.local）")
	}
	host = s
	return net.JoinHostPort(host, strconv.Itoa(port)), host, port, nil
}

// ValidateConnectionPassword enforces CrossDesk's 6-character ASCII alphanumeric password rule.
func ValidateConnectionPassword(pwd string) error {
	if len(pwd) != 6 {
		return errors.New("连接密码必须为 6 位英文字母或数字")
	}
	for i := 0; i < len(pwd); i++ {
		c := pwd[i]
		isDigit := c >= '0' && c <= '9'
		isUpper := c >= 'A' && c <= 'Z'
		isLower := c >= 'a' && c <= 'z'
		if !isDigit && !isUpper && !isLower {
			return errors.New("连接密码仅允许 ASCII 英文字母和数字")
		}
	}
	return nil
}

// ValidateServerEndpoint validates CrossDesk's --device-set-server argument ("public" or host:port[/path]).
func ValidateServerEndpoint(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("请输入自建信令服务器地址（host:port[/path]）或 public")
	}
	if strings.EqualFold(s, "public") {
		return "public", nil
	}
	if strings.Contains(s, "://") || strings.ContainsAny(s, " \t\r\n?#") {
		return "", errors.New("服务器地址不要包含协议前缀或查询参数，格式示例：rd.example.com:443/team")
	}
	hostPort := s
	if slash := strings.IndexByte(s, '/'); slash >= 0 {
		hostPort = s[:slash]
	}
	h, pStr, err := net.SplitHostPort(hostPort)
	if err != nil || h == "" {
		return "", errors.New("服务器地址必须包含端口，格式示例：rd.example.com:443")
	}
	p, convErr := strconv.Atoi(pStr)
	if convErr != nil || p < 1 || p > 65535 {
		return "", errors.New("服务器端口必须在 1–65535 之间")
	}
	return s, nil
}

// GeneratePassword creates a cryptographically random 6-character alphanumeric password.
func GeneratePassword() (string, error) {
	var b strings.Builder
	b.Grow(6)
	max := big.NewInt(int64(len(passwordAlphabet)))
	for i := 0; i < 6; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("生成随机密码失败：%w", err)
		}
		b.WriteByte(passwordAlphabet[n.Int64()])
	}
	return b.String(), nil
}

// ParseConfigINI reads [Settings] fields from CrossDesk's config.ini without modifying it.
func ParseConfigINI(data []byte) LocalSettings {
	var out LocalSettings
	inSettings := false
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			sec := strings.TrimSpace(line[1 : len(line)-1])
			inSettings = strings.EqualFold(sec, "Settings")
			continue
		}
		if !inSettings {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(k))
		val := strings.TrimSpace(v)
		switch key {
		case "signal_server_host":
			out.SignalServerHost = val
			out.HasConfig = true
		case "signal_server_port":
			if p, err := strconv.Atoi(val); err == nil && p >= 1 && p <= 65535 {
				out.SignalServerPort = p
				out.HasConfig = true
			}
		case "enable_self_hosted":
			out.EnableSelfHosted = strings.EqualFold(val, "true") || val == "1"
			out.HasConfig = true
		case "turn_mode":
			switch val {
			case "0":
				out.TurnMode = TurnOff
				out.HasConfig = true
			case "1":
				out.TurnMode = TurnAuto
				out.HasConfig = true
			case "2":
				out.TurnMode = TurnUDP
				out.HasConfig = true
			case "3":
				out.TurnMode = TurnTCP
				out.HasConfig = true
			case "4":
				out.TurnMode = TurnRelay
				out.HasConfig = true
			}
		}
	}
	return out
}

func isValidHostname(h string) bool {
	if len(h) == 0 || len(h) > 253 {
		return false
	}
	labels := strings.Split(h, ".")
	for _, label := range labels {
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
