//go:build windows

package upload

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

type systemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

var (
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemPowerStatus = kernel32.NewProc("GetSystemPowerStatus")
)

// platform reports the Windows device type. A system battery means laptop;
// desktops and unknown readings fall back to desktop.
func platform() string {
	var status systemPowerStatus
	ok, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&status)))
	if ok != 0 && status.BatteryFlag&128 == 0 && status.BatteryFlag != 255 {
		return "windows-laptop"
	}
	return "windows-desktop"
}
