//go:build !windows && !linux

package sysops

func ListListeningPorts() ([]ListeningPort, error) { return nil, nil }
func ListKeyServices() []ServiceStatus            { return nil }
