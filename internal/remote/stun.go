package remote

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"slices"
	"sync"
	"time"
)

const (
	stunMagicCookie uint32 = 0x2112A442
	stunHeaderLen          = 20

	stunMsgBindingRequest  uint16 = 0x0001
	stunMsgBindingResponse uint16 = 0x0101

	stunAttrMappedAddress    uint16 = 0x0001
	stunAttrXORMappedAddress uint16 = 0x0020
)

// DefaultSTUNServers lists reliable public STUN endpoints used when no custom STUN server is set.
var DefaultSTUNServers = []string{
	"stun.miwifi.com:3478",
	"stun.chat.bilibili.com:3478",
	"stun.qq.com:3478",
	"stun.cloudflare.com:3478",
}

func isSTUNPacket(pkt []byte) bool {
	if len(pkt) < stunHeaderLen {
		return false
	}
	// RFC 5389 section 6: top two bits of the first byte are 00.
	if pkt[0]&0xC0 != 0 {
		return false
	}
	return binary.BigEndian.Uint32(pkt[4:8]) == stunMagicCookie
}

func buildSTUNBindingRequest(txID [12]byte) []byte {
	pkt := make([]byte, stunHeaderLen)
	binary.BigEndian.PutUint16(pkt[0:2], stunMsgBindingRequest)
	binary.BigEndian.PutUint16(pkt[2:4], 0)
	binary.BigEndian.PutUint32(pkt[4:8], stunMagicCookie)
	copy(pkt[8:20], txID[:])
	return pkt
}

// HandleSTUNBinding builds an RFC 5389 Binding Success Response containing XOR-MAPPED-ADDRESS.
// Servers can invoke this on a UDP socket to embed a lightweight, zero-dependency STUN service.
func HandleSTUNBinding(pkt []byte, src *net.UDPAddr) ([]byte, bool) {
	if !isSTUNPacket(pkt) || src == nil {
		return nil, false
	}
	if binary.BigEndian.Uint16(pkt[0:2]) != stunMsgBindingRequest {
		return nil, false
	}
	msgLen := int(binary.BigEndian.Uint16(pkt[2:4]))
	if stunHeaderLen+msgLen > len(pkt) {
		return nil, false
	}

	var ipBytes []byte
	var family byte
	if ip4 := src.IP.To4(); ip4 != nil {
		family = 0x01
		ipBytes = make([]byte, 4)
		cookieBytes := make([]byte, 4)
		binary.BigEndian.PutUint32(cookieBytes, stunMagicCookie)
		for i := 0; i < 4; i++ {
			ipBytes[i] = ip4[i] ^ cookieBytes[i]
		}
	} else if ip16 := src.IP.To16(); ip16 != nil {
		family = 0x02
		ipBytes = make([]byte, 16)
		var mask [16]byte
		binary.BigEndian.PutUint32(mask[0:4], stunMagicCookie)
		copy(mask[4:16], pkt[8:20])
		for i := 0; i < 16; i++ {
			ipBytes[i] = ip16[i] ^ mask[i]
		}
	} else {
		return nil, false
	}

	attrValLen := 4 + len(ipBytes)
	attrTotal := 4 + attrValLen
	resp := make([]byte, stunHeaderLen+attrTotal)
	binary.BigEndian.PutUint16(resp[0:2], stunMsgBindingResponse)
	binary.BigEndian.PutUint16(resp[2:4], uint16(attrTotal))
	binary.BigEndian.PutUint32(resp[4:8], stunMagicCookie)
	copy(resp[8:20], pkt[8:20])

	binary.BigEndian.PutUint16(resp[20:22], stunAttrXORMappedAddress)
	binary.BigEndian.PutUint16(resp[22:24], uint16(attrValLen))
	resp[24] = 0
	resp[25] = family
	xPort := uint16(src.Port) ^ uint16(stunMagicCookie>>16)
	binary.BigEndian.PutUint16(resp[26:28], xPort)
	copy(resp[28:], ipBytes)
	return resp, true
}

func parseSTUNBindingResponse(pkt []byte, wantTx [12]byte) (*net.UDPAddr, error) {
	if !isSTUNPacket(pkt) {
		return nil, errors.New("无效的 STUN 响应")
	}
	if binary.BigEndian.Uint16(pkt[0:2]) != stunMsgBindingResponse {
		return nil, errors.New("非 STUN Binding 响应")
	}
	var gotTx [12]byte
	copy(gotTx[:], pkt[8:20])
	if gotTx != wantTx {
		return nil, errors.New("STUN 事务标识不匹配")
	}
	msgLen := int(binary.BigEndian.Uint16(pkt[2:4]))
	end := stunHeaderLen + msgLen
	if end > len(pkt) {
		return nil, errors.New("STUN 响应长度截断")
	}

	var fallback *net.UDPAddr
	for off := stunHeaderLen; off+4 <= end; {
		typ := binary.BigEndian.Uint16(pkt[off : off+2])
		aLen := int(binary.BigEndian.Uint16(pkt[off+2 : off+4]))
		off += 4
		if off+aLen > end {
			break
		}
		val := pkt[off : off+aLen]
		switch typ {
		case stunAttrXORMappedAddress:
			if addr := parseSTUNAddrAttr(val, true, pkt[8:20]); addr != nil {
				return addr, nil
			}
		case stunAttrMappedAddress:
			if addr := parseSTUNAddrAttr(val, false, nil); addr != nil {
				fallback = addr
			}
		}
		// STUN attributes are padded to 4-byte boundaries.
		if pad := (4 - (aLen % 4)) % 4; pad > 0 {
			off += aLen + pad
		} else {
			off += aLen
		}
	}
	if fallback != nil {
		return fallback, nil
	}
	return nil, errors.New("STUN 响应未包含公网映射地址")
}

func parseSTUNAddrAttr(val []byte, xor bool, txID []byte) *net.UDPAddr {
	if len(val) < 4 {
		return nil
	}
	family := val[1]
	port := binary.BigEndian.Uint16(val[2:4])
	if xor {
		port ^= uint16(stunMagicCookie >> 16)
	}
	switch family {
	case 0x01:
		if len(val) < 8 {
			return nil
		}
		ip := make(net.IP, 4)
		copy(ip, val[4:8])
		if xor {
			var cookie [4]byte
			binary.BigEndian.PutUint32(cookie[:], stunMagicCookie)
			for i := 0; i < 4; i++ {
				ip[i] ^= cookie[i]
			}
		}
		return &net.UDPAddr{IP: ip, Port: int(port)}
	case 0x02:
		if len(val) < 20 {
			return nil
		}
		ip := make(net.IP, 16)
		copy(ip, val[4:20])
		if xor {
			var mask [16]byte
			binary.BigEndian.PutUint32(mask[0:4], stunMagicCookie)
			copy(mask[4:16], txID)
			for i := 0; i < 16; i++ {
				ip[i] ^= mask[i]
			}
		}
		return &net.UDPAddr{IP: ip, Port: int(port)}
	default:
		return nil
	}
}

// ProbeSTUN discovers the public reflexive UDP address seen by serverAddr over demux's shared socket.
func ProbeSTUN(ctx context.Context, demux *DemuxConn, serverAddr string) (*net.UDPAddr, error) {
	rAddr, err := net.ResolveUDPAddr("udp4", serverAddr)
	if err != nil {
		return nil, err
	}
	var txID [12]byte
	if _, err := rand.Read(txID[:]); err != nil {
		return nil, err
	}
	req := buildSTUNBindingRequest(txID)
	ch := demux.registerSTUN(txID)
	defer demux.unregisterSTUN(txID)

	for attempt := 0; attempt < 3; attempt++ {
		if _, err := demux.udp.WriteToUDP(req, rAddr); err != nil {
			return nil, err
		}
		timer := time.NewTimer(450 * time.Millisecond)
		select {
		case pkt := <-ch:
			timer.Stop()
			return parseSTUNBindingResponse(pkt, txID)
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return nil, errors.New("STUN 探测超时")
}

// GatherLocalCandidates enumerates non-loopback local interface addresses paired with port.
func GatherLocalCandidates(port int) []string {
	if port <= 0 {
		return nil
	}
	var out []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP == nil || ipNet.IP.IsLoopback() || ipNet.IP.IsLinkLocalUnicast() {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil {
				continue
			}
			cand := net.JoinHostPort(ip4.String(), itoa(port))
			if !slices.Contains(out, cand) {
				out = append(out, cand)
			}
		}
	}
	return out
}

// CandidateResult captures local and STUN-discovered reflexive endpoints plus NAT symmetry hints.
type CandidateResult struct {
	Candidates   []string
	PublicAddr   string
	SymmetricNAT bool
}

// GatherCandidates collects LAN endpoints and probes up to two STUN servers concurrently
// over demux's socket so the discovered ports match the exact socket used by QUIC.
func GatherCandidates(ctx context.Context, demux *DemuxConn, stunServers []string) CandidateResult {
	res := CandidateResult{}
	localPort := 0
	if ua, ok := demux.LocalAddr().(*net.UDPAddr); ok {
		localPort = ua.Port
	}
	res.Candidates = GatherLocalCandidates(localPort)

	servers := stunServers
	if len(servers) == 0 {
		servers = DefaultSTUNServers
	}
	if len(servers) > 2 {
		servers = servers[:2]
	}

	probeCtx, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	defer cancel()

	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		mapped []*net.UDPAddr
	)
	for _, srv := range servers {
		srv := srv
		wg.Add(1)
		go func() {
			defer wg.Done()
			addr, err := ProbeSTUN(probeCtx, demux, srv)
			if err != nil || addr == nil {
				return
			}
			mu.Lock()
			mapped = append(mapped, addr)
			mu.Unlock()
		}()
	}
	wg.Wait()

	if len(mapped) > 0 {
		res.PublicAddr = mapped[0].String()
		for _, m := range mapped {
			s := m.String()
			if !slices.Contains(res.Candidates, s) {
				res.Candidates = append(res.Candidates, s)
			}
		}
		if len(mapped) >= 2 && mapped[0].Port != mapped[1].Port {
			res.SymmetricNAT = true
		}
	}
	return res
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
