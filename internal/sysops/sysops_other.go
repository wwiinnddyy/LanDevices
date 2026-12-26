//go:build !windows && !linux

package sysops

import "errors"

type platformProvider struct{}

func (platformProvider) AutostartEnabled() bool                        { return false }
func (platformProvider) SetAutostart(bool) error                       { return errors.New("当前系统暂不支持设置开机自启") }
func (platformProvider) CheckFirewall() FirewallStatus                 { return FirewallStatus{Summary: "当前系统暂未接入防火墙检测"} }
func (platformProvider) ListStartupItems() ([]StartupItem, error)      { return nil, nil }
func (platformProvider) SetStartupEnabled(StartupItem, bool) error     { return errors.New("当前系统暂不支持修改启动项") }
func (platformProvider) ListSoftware() ([]SoftwareItem, error)         { return nil, nil }
func (platformProvider) KillProcess(int, string) error                 { return errors.New("当前系统暂不支持结束进程") }
