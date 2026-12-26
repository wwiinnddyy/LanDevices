package remote

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"
)

const (
	// ALPN identifies the built-in LanDevices QUIC remote control protocol.
	ALPN = "landevices-remote/1"
	// DefaultPort is the default UDP/QUIC listen port for direct connections (no relay).
	DefaultPort = 52888
	// maxFramePayload caps any single protocol message to guard against OOM.
	maxFramePayload = 16 << 20 // 16 MiB
)

const (
	msgAuthReq   byte = 1
	msgAuthResp  byte = 2
	msgFrame     byte = 3
	msgInput     byte = 4
	msgPing      byte = 5
	msgPong      byte = 6
	msgClipSync  byte = 7
	msgFileBegin byte = 8
	msgFileChunk byte = 9
	msgFileEnd   byte = 10
	msgFileAck   byte = 11
)

// InputKind identifies a remote mouse or keyboard event forwarded over QUIC.
type InputKind string

const (
	InputMove    InputKind = "move"
	InputDown    InputKind = "down"
	InputUp      InputKind = "up"
	InputWheel   InputKind = "wheel"
	InputKeyDown InputKind = "key_down"
	InputKeyUp   InputKind = "key_up"
)

// InputEvent represents a normalized pointer/keyboard event independent of screen resolution.
type InputEvent struct {
	Kind    InputKind `json:"k"`
	NX      float64   `json:"x,omitempty"` // 0..1 relative to remote screen width
	NY      float64   `json:"y,omitempty"` // 0..1 relative to remote screen height
	Button  int       `json:"b,omitempty"` // 0=left, 1=right, 2=middle
	DX      float64   `json:"dx,omitempty"`
	DY      float64   `json:"dy,omitempty"`
	HIDCode uint16    `json:"c,omitempty"` // USB HID keyboard usage page 0x07
}

type authRequest struct {
	Password   string `json:"password"`
	ClientName string `json:"client_name"`
}

type authResponse struct {
	OK       bool   `json:"ok"`
	Error    string `json:"error,omitempty"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	HostName string `json:"host_name,omitempty"`
	Platform string `json:"platform,omitempty"`
}

type frameHeader struct {
	Seq  uint32
	TSMs int64
	X    uint16
	Y    uint16
	W    uint16
	H    uint16
}

const frameHeaderSize = 4 + 8 + 2 + 2 + 2 + 2 // 20 bytes

func encodeFramePacket(h frameHeader, jpegData []byte) []byte {
	buf := make([]byte, frameHeaderSize+len(jpegData))
	binary.BigEndian.PutUint32(buf[0:4], h.Seq)
	binary.BigEndian.PutUint64(buf[4:12], uint64(h.TSMs))
	binary.BigEndian.PutUint16(buf[12:14], h.X)
	binary.BigEndian.PutUint16(buf[14:16], h.Y)
	binary.BigEndian.PutUint16(buf[16:18], h.W)
	binary.BigEndian.PutUint16(buf[18:20], h.H)
	copy(buf[frameHeaderSize:], jpegData)
	return buf
}

func decodeFramePacket(payload []byte) (frameHeader, []byte, error) {
	if len(payload) < frameHeaderSize {
		return frameHeader{}, nil, errors.New("视频帧头长度不足")
	}
	h := frameHeader{
		Seq:  binary.BigEndian.Uint32(payload[0:4]),
		TSMs: int64(binary.BigEndian.Uint64(payload[4:12])),
		X:    binary.BigEndian.Uint16(payload[12:14]),
		Y:    binary.BigEndian.Uint16(payload[14:16]),
		W:    binary.BigEndian.Uint16(payload[16:18]),
		H:    binary.BigEndian.Uint16(payload[18:20]),
	}
	return h, payload[frameHeaderSize:], nil
}

func writeMsg(w io.Writer, msgType byte, payload []byte) error {
	if len(payload) > maxFramePayload {
		return fmt.Errorf("消息体超过上限 (%d bytes)", len(payload))
	}
	var hdr [5]byte
	hdr[0] = msgType
	binary.BigEndian.PutUint32(hdr[1:5], uint32(len(payload)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if len(payload) > 0 {
		_, err := w.Write(payload)
		return err
	}
	return nil
}

func readMsg(r io.Reader) (byte, []byte, error) {
	var hdr [5]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(hdr[1:5])
	if n > maxFramePayload {
		return 0, nil, fmt.Errorf("收到超大消息 (%d bytes)", n)
	}
	var payload []byte
	if n > 0 {
		payload = make([]byte, n)
		if _, err := io.ReadFull(r, payload); err != nil {
			return 0, nil, err
		}
	}
	return hdr[0], payload, nil
}

func writeJSON(w io.Writer, msgType byte, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeMsg(w, msgType, data)
}

func generateSelfSignedCert() (tls.Certificate, string, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		// Fallback to P-256 ECDSA if needed (never expected on Go 1.27+).
		key, e2 := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if e2 != nil {
			return tls.Certificate{}, "", err
		}
		return certFromKey(key, &key.PublicKey)
	}
	return certFromKey(priv, pub)
}

func certFromKey(priv, pub any) (tls.Certificate, string, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, "", err
	}
	now := time.Now()
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "LanDevices Direct Host"},
		NotBefore:    now.Add(-1 * time.Hour),
		NotAfter:     now.Add(365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, pub, priv)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	cert := tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
	}
	return cert, certFingerprint(der), nil
}

func certFingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	hexStr := strings.ToUpper(hex.EncodeToString(sum[:8])) // compact 16-hex display ID
	var parts []string
	for i := 0; i < len(hexStr); i += 4 {
		parts = append(parts, hexStr[i:i+4])
	}
	return strings.Join(parts, "-")
}
