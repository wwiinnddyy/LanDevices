package stun

import (
	"context"
	"encoding/binary"
	"net"
)

const (
	magicCookie        uint32 = 0x2112A442
	headerLen                 = 20
	msgBindingRequest  uint16 = 0x0001
	msgBindingResponse uint16 = 0x0101
	attrXORMappedAddr  uint16 = 0x0020
)

// BuildBindingResponse builds an RFC 5389 Binding Success Response containing XOR-MAPPED-ADDRESS.
func BuildBindingResponse(pkt []byte, src *net.UDPAddr) ([]byte, bool) {
	if len(pkt) < headerLen || src == nil || pkt[0]&0xC0 != 0 {
		return nil, false
	}
	if binary.BigEndian.Uint32(pkt[4:8]) != magicCookie {
		return nil, false
	}
	if binary.BigEndian.Uint16(pkt[0:2]) != msgBindingRequest {
		return nil, false
	}
	msgLen := int(binary.BigEndian.Uint16(pkt[2:4]))
	if headerLen+msgLen > len(pkt) {
		return nil, false
	}

	var ipBytes []byte
	var family byte
	if ip4 := src.IP.To4(); ip4 != nil {
		family = 0x01
		ipBytes = make([]byte, 4)
		var cookie [4]byte
		binary.BigEndian.PutUint32(cookie[:], magicCookie)
		for i := 0; i < 4; i++ {
			ipBytes[i] = ip4[i] ^ cookie[i]
		}
	} else if ip16 := src.IP.To16(); ip16 != nil {
		family = 0x02
		ipBytes = make([]byte, 16)
		var mask [16]byte
		binary.BigEndian.PutUint32(mask[0:4], magicCookie)
		copy(mask[4:16], pkt[8:20])
		for i := 0; i < 16; i++ {
			ipBytes[i] = ip16[i] ^ mask[i]
		}
	} else {
		return nil, false
	}

	attrValLen := 4 + len(ipBytes)
	attrTotal := 4 + attrValLen
	resp := make([]byte, headerLen+attrTotal)
	binary.BigEndian.PutUint16(resp[0:2], msgBindingResponse)
	binary.BigEndian.PutUint16(resp[2:4], uint16(attrTotal))
	binary.BigEndian.PutUint32(resp[4:8], magicCookie)
	copy(resp[8:20], pkt[8:20])

	binary.BigEndian.PutUint16(resp[20:22], attrXORMappedAddr)
	binary.BigEndian.PutUint16(resp[22:24], uint16(attrValLen))
	resp[24] = 0
	resp[25] = family
	binary.BigEndian.PutUint16(resp[26:28], uint16(src.Port)^uint16(magicCookie>>16))
	copy(resp[28:], ipBytes)
	return resp, true
}

// Serve runs a minimal pure-Go UDP STUN responder until ctx is cancelled.
func Serve(ctx context.Context, addr string) (string, error) {
	ua, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return "", err
	}
	conn, err := net.ListenUDP("udp", ua)
	if err != nil {
		return "", err
	}
	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()
	go func() {
		buf := make([]byte, 1500)
		for {
			n, src, rErr := conn.ReadFromUDP(buf)
			if rErr != nil {
				return
			}
			if resp, ok := BuildBindingResponse(buf[:n], src); ok {
				_, _ = conn.WriteToUDP(resp, src)
			}
		}
	}()
	return conn.LocalAddr().String(), nil
}
