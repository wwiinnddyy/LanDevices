package usb

import (
	"context"
	"slices"
	"sync"
	"time"
)

// Drive describes a mounted removable storage device (e.g. USB flash drive).
type Drive struct {
	MountPath  string
	Label      string
	FileSystem string
	TotalBytes uint64
	FreeBytes  uint64
	UsedPct    float64
	DetectedAt string
}

// EventKind describes a hot-plug transition detected by Monitor.
type EventKind string

const (
	EventInsert EventKind = "insert"
	EventRemove EventKind = "remove"
)

// Event represents a removable drive insertion or removal.
type Event struct {
	Kind  EventKind
	Drive Drive
}

// Provider lists mounted removable drives and safely ejects one.
type Provider interface {
	ListDrives() []Drive
	Eject(mountPath string) error
}

// NewProvider returns the platform-native removable USB storage provider.
func NewProvider() Provider {
	return newPlatformProvider()
}

// Monitor polls a Provider and emits insert/remove events for newly attached or detached drives.
type Monitor struct {
	provider Provider
	interval time.Duration
	mu       sync.Mutex
	cancel   context.CancelFunc
	known    map[string]Drive
}

// NewMonitor creates a removable drive monitor polling at interval (defaults to 1.5s).
func NewMonitor(p Provider, interval time.Duration) *Monitor {
	if p == nil {
		p = NewProvider()
	}
	if interval <= 0 {
		interval = 1500 * time.Millisecond
	}
	return &Monitor{
		provider: p,
		interval: interval,
		known:    map[string]Drive{},
	}
}

// ListDrives returns the current snapshot of connected removable drives.
func (m *Monitor) ListDrives() []Drive {
	return m.provider.ListDrives()
}

// Eject safely unmounts/ejects the specified removable drive.
func (m *Monitor) Eject(mountPath string) error {
	return m.provider.Eject(mountPath)
}

// Start captures the initial baseline without firing popups, then invokes onEvent
// whenever a removable drive is inserted or removed.
func (m *Monitor) Start(onEvent func(Event)) {
	m.mu.Lock()
	if m.cancel != nil {
		m.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	base := m.provider.ListDrives()
	m.known = make(map[string]Drive, len(base))
	for _, d := range base {
		m.known[d.MountPath] = d
	}
	m.mu.Unlock()

	go func() {
		t := time.NewTicker(m.interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				cur := m.provider.ListDrives()
				events := m.Diff(cur)
				if onEvent != nil {
					for _, ev := range events {
						onEvent(ev)
					}
				}
			}
		}
	}()
}

// Diff compares cur against the last seen snapshot and updates internal state.
func (m *Monitor) Diff(cur []Drive) []Event {
	m.mu.Lock()
	defer m.mu.Unlock()

	next := make(map[string]Drive, len(cur))
	var events []Event
	for _, d := range cur {
		next[d.MountPath] = d
		if _, existed := m.known[d.MountPath]; !existed {
			events = append(events, Event{Kind: EventInsert, Drive: d})
		}
	}
	for path, old := range m.known {
		if _, still := next[path]; !still {
			events = append(events, Event{Kind: EventRemove, Drive: old})
		}
	}
	m.known = next
	return events
}

// Stop halts background polling cleanly.
func (m *Monitor) Stop() {
	m.mu.Lock()
	cancel := m.cancel
	m.cancel = nil
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// EqualDrives reports whether two drive slices match cleanly for UI memo comparison.
func EqualDrives(a, b []Drive) bool {
	return slices.Equal(a, b)
}
