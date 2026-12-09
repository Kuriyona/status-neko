//go:build !windows

package upload

import "runtime"

func platform() string { return runtime.GOOS }
