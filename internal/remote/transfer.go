package remote

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	maxClipboardBytes = 256 << 10 // 256 KiB
	maxTransferBytes  = 256 << 20 // 256 MiB
	fileChunkSize     = 64 << 10  // 64 KiB
)

type clipPayload struct {
	Text string `json:"text"`
}

type fileBeginMsg struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type fileEndMsg struct {
	ID     string `json:"id"`
	SHA256 string `json:"sha256"`
}

type fileAckMsg struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	OK    bool   `json:"ok"`
	Path  string `json:"path,omitempty"`
	Error string `json:"error,omitempty"`
}

// DefaultReceiveDir returns the safe local folder where remotely transferred files are saved.
func DefaultReceiveDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(os.TempDir(), "LanDevicesReceived")
	}
	return filepath.Join(home, "Downloads", "LanDevices")
}

// SanitizeFileName strips any path traversal segments and invalid filename characters.
func SanitizeFileName(raw string) string {
	name := filepath.Base(strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/"))
	name = strings.Map(func(r rune) rune {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			return '_'
		default:
			if r < 32 {
				return -1
			}
			return r
		}
	}, name)
	name = strings.Trim(name, ". ")
	if name == "" || name == "." || name == ".." {
		return "received.bin"
	}
	if len(name) > 120 {
		ext := filepath.Ext(name)
		name = name[:120-len(ext)] + ext
	}
	return name
}

func uniqueSavePath(dir, name string) string {
	base := filepath.Join(dir, name)
	if _, err := os.Stat(base); os.IsNotExist(err) {
		return base
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; i < 1000; i++ {
		cand := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	var b [4]byte
	_, _ = rand.Read(b[:])
	return filepath.Join(dir, fmt.Sprintf("%s-%s%s", stem, hex.EncodeToString(b[:]), ext))
}

type incomingFile struct {
	id      string
	name    string
	tmpPath string
	file    *os.File
	hasher  hash.Hash
	written int64
	limit   int64
}

type fileReceiver struct {
	mu      sync.Mutex
	dir     string
	pending map[string]*incomingFile
	onRecv  func(name, path string)
}

func newFileReceiver(dir string, onRecv func(name, path string)) *fileReceiver {
	if dir == "" {
		dir = DefaultReceiveDir()
	}
	return &fileReceiver{
		dir:     dir,
		pending: map[string]*incomingFile{},
		onRecv:  onRecv,
	}
}

func (r *fileReceiver) closeAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, f := range r.pending {
		_ = f.file.Close()
		_ = os.Remove(f.tmpPath)
		delete(r.pending, id)
	}
}

func (r *fileReceiver) handleBegin(body []byte) error {
	var msg fileBeginMsg
	if err := json.Unmarshal(body, &msg); err != nil {
		return err
	}
	if msg.ID == "" || msg.Size < 0 || msg.Size > maxTransferBytes {
		return errors.New("文件信息无效或超过大小上限（256 MB）")
	}
	if err := os.MkdirAll(r.dir, 0o700); err != nil {
		return err
	}
	safeName := SanitizeFileName(msg.Name)
	tmp, err := os.CreateTemp(r.dir, "recv-*.part")
	if err != nil {
		return err
	}
	r.mu.Lock()
	if prev := r.pending[msg.ID]; prev != nil {
		_ = prev.file.Close()
		_ = os.Remove(prev.tmpPath)
	}
	r.pending[msg.ID] = &incomingFile{
		id:      msg.ID,
		name:    safeName,
		tmpPath: tmp.Name(),
		file:    tmp,
		hasher:  sha256.New(),
		limit:   msg.Size,
	}
	r.mu.Unlock()
	return nil
}

func (r *fileReceiver) handleChunk(body []byte) error {
	if len(body) < 2 {
		return errors.New("文件分片格式无效")
	}
	idLen := int(body[0])
	if 1+idLen > len(body) {
		return errors.New("文件分片标识截断")
	}
	id := string(body[1 : 1+idLen])
	chunk := body[1+idLen:]

	r.mu.Lock()
	f := r.pending[id]
	r.mu.Unlock()
	if f == nil {
		return nil
	}
	if f.written+int64(len(chunk)) > maxTransferBytes {
		r.abort(id)
		return errors.New("接收文件超出大小限制")
	}
	if _, err := f.file.Write(chunk); err != nil {
		r.abort(id)
		return err
	}
	_, _ = f.hasher.Write(chunk)
	f.written += int64(len(chunk))
	return nil
}

func (r *fileReceiver) handleEnd(body []byte) (fileAckMsg, error) {
	var msg fileEndMsg
	if err := json.Unmarshal(body, &msg); err != nil {
		return fileAckMsg{OK: false, Error: "校验报文无效"}, err
	}
	r.mu.Lock()
	f := r.pending[msg.ID]
	delete(r.pending, msg.ID)
	r.mu.Unlock()
	if f == nil {
		return fileAckMsg{ID: msg.ID, OK: false, Error: "未找到传输会话"}, errors.New("missing file transfer")
	}
	_ = f.file.Close()
	gotSum := hex.EncodeToString(f.hasher.Sum(nil))
	if msg.SHA256 != "" && !strings.EqualFold(gotSum, msg.SHA256) {
		_ = os.Remove(f.tmpPath)
		return fileAckMsg{ID: msg.ID, Name: f.name, OK: false, Error: "文件校验失败"}, errors.New("sha256 mismatch")
	}
	finalPath := uniqueSavePath(r.dir, f.name)
	if err := os.Rename(f.tmpPath, finalPath); err != nil {
		_ = os.Remove(f.tmpPath)
		return fileAckMsg{ID: msg.ID, Name: f.name, OK: false, Error: err.Error()}, err
	}
	if r.onRecv != nil {
		r.onRecv(f.name, finalPath)
	}
	return fileAckMsg{ID: msg.ID, Name: f.name, OK: true, Path: finalPath}, nil
}

func (r *fileReceiver) abort(id string) {
	r.mu.Lock()
	f := r.pending[id]
	delete(r.pending, id)
	r.mu.Unlock()
	if f != nil {
		_ = f.file.Close()
		_ = os.Remove(f.tmpPath)
	}
}

func encodeChunk(id string, data []byte) []byte {
	pkt := make([]byte, 1+len(id)+len(data))
	pkt[0] = byte(len(id))
	copy(pkt[1:1+len(id)], id)
	copy(pkt[1+len(id):], data)
	return pkt
}

func streamFileChunks(filePath string, writeFn func(msgType byte, payload []byte) error, onProgress func(sent, total int64)) (string, error) {
	fi, err := os.Stat(filePath)
	if err != nil {
		return "", fmt.Errorf("读取文件失败：%w", err)
	}
	if fi.IsDir() {
		return "", errors.New("暂不支持直接发送文件夹")
	}
	if fi.Size() > maxTransferBytes {
		return "", errors.New("单个文件不能超过 256 MB")
	}
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	var idBytes [8]byte
	_, _ = rand.Read(idBytes[:])
	id := hex.EncodeToString(idBytes[:])
	name := SanitizeFileName(filepath.Base(filePath))

	beginBytes, err := json.Marshal(fileBeginMsg{ID: id, Name: name, Size: fi.Size()})
	if err != nil {
		return "", err
	}
	if err := writeFn(msgFileBegin, beginBytes); err != nil {
		return "", err
	}

	hasher := sha256.New()
	buf := make([]byte, fileChunkSize)
	var sent int64
	for {
		n, rErr := f.Read(buf)
		if n > 0 {
			_, _ = hasher.Write(buf[:n])
			if wErr := writeFn(msgFileChunk, encodeChunk(id, buf[:n])); wErr != nil {
				return "", wErr
			}
			sent += int64(n)
			if onProgress != nil {
				onProgress(sent, fi.Size())
			}
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			return "", rErr
		}
	}

	endBytes, err := json.Marshal(fileEndMsg{ID: id, SHA256: hex.EncodeToString(hasher.Sum(nil))})
	if err != nil {
		return "", err
	}
	if err := writeFn(msgFileEnd, endBytes); err != nil {
		return "", err
	}
	return name, nil
}
