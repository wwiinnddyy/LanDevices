//go:build !windows && !linux

package usb

import "errors"

type stubProvider struct{}

func newPlatformProvider() Provider { return stubProvider{} }
func (stubProvider) ListDrives() []Drive { return nil }
func (stubProvider) Eject(string) error {
	return errors.New("当前平台暂不支持安全弹出")
}
