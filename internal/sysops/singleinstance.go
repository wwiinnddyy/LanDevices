package sysops

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// InstanceLock guarantees only one desktop client runs per user session.
// Subsequent launches wake the running instance and exit cleanly.
type InstanceLock struct {
	release   func()
	ln        net.Listener
	wakePath  string
	closeOnce sync.Once
}

// Release releases the OS lock and stops the loopback wake listener.
func (l *InstanceLock) Release() {
	if l == nil {
		return
	}
	l.closeOnce.Do(func() {
		if l.ln != nil {
			_ = l.ln.Close()
		}
		if l.wakePath != "" {
			_ = os.Remove(l.wakePath)
		}
		if l.release != nil {
			l.release()
		}
	})
}

func defaultWakePortPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "LanDevices", "instance.port")
}

// AcquireSingleInstance tries to become the primary instance.
// When another instance is already running, it signals that instance to show
// its main window and returns (nil, false).
func AcquireSingleInstance(onWake func()) (*InstanceLock, bool) {
	release, acquired := tryPlatformLock()
	wakePath := defaultWakePortPath()
	if !acquired {
		signalExistingInstance(wakePath)
		return nil, false
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		_ = os.MkdirAll(filepath.Dir(wakePath), 0o700)
		port := ln.Addr().(*net.TCPAddr).Port
		_ = os.WriteFile(wakePath, []byte(strconv.Itoa(port)), 0o600)
		go func() {
			for {
				conn, aErr := ln.Accept()
				if aErr != nil {
					return
				}
				_ = conn.SetReadDeadline(time.Now().Add(time.Second))
				line, _ := bufio.NewReader(conn).ReadString('\n')
				_ = conn.Close()
				if strings.TrimSpace(line) == "WAKE" && onWake != nil {
					onWake()
				}
			}
		}()
	}
	return &InstanceLock{release: release, ln: ln, wakePath: wakePath}, true
}

func signalExistingInstance(wakePath string) {
	raw, err := os.ReadFile(wakePath)
	if err != nil {
		return
	}
	port, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || port <= 0 || port > 65535 {
		return
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 800*time.Millisecond)
	if err != nil {
		return
	}
	defer conn.Close()
	_, _ = conn.Write([]byte("WAKE\n"))
}
