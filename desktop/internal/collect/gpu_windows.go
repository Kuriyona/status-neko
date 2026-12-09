//go:build windows

package collect

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// GPU utilization comes from the "GPU Engine" performance counter set, which
// has one instance per engine per process. Summing the instances approximates
// the machine-wide load; the total is capped at 100 like Task Manager.
const gpuCounterPath = `\GPU Engine(*)\Utilization Percentage`

var (
	pdh                              = windows.NewLazySystemDLL("pdh.dll")
	procPdhOpenQueryW                = pdh.NewProc("PdhOpenQueryW")
	procPdhAddEnglishCounterW        = pdh.NewProc("PdhAddEnglishCounterW")
	procPdhCollectQueryData          = pdh.NewProc("PdhCollectQueryData")
	procPdhGetFormattedCounterArrayW = pdh.NewProc("PdhGetFormattedCounterArrayW")
)

const (
	pdhFmtDouble = 0x00000200
	pdhMoreData  = 0x800007d2
)

// pdhCounterValue mirrors PDH_FMT_COUNTERVALUE for PDH_FMT_DOUBLE.
type pdhCounterValue struct {
	status uint32
	_      uint32
	value  float64
}

// pdhCounterItem mirrors PDH_FMT_COUNTERVALUE_ITEM_W.
type pdhCounterItem struct {
	name  *uint16
	value pdhCounterValue
}

type gpuSampler struct {
	mu      sync.Mutex
	query   uintptr
	counter uintptr
}

// newGPUSampler opens the counter query and primes it. It returns nil where
// the counter set is unavailable, for example on a machine without a GPU
// driver exposing performance counters.
func newGPUSampler() *gpuSampler {
	var query uintptr
	if hr, _, _ := procPdhOpenQueryW.Call(0, 0, uintptr(unsafe.Pointer(&query))); hr != 0 {
		return nil
	}
	path, err := windows.UTF16PtrFromString(gpuCounterPath)
	if err != nil {
		return nil
	}
	var counter uintptr
	if hr, _, _ := procPdhAddEnglishCounterW.Call(query, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&counter))); hr != 0 {
		return nil
	}
	// The first collection only primes the rate counters.
	procPdhCollectQueryData.Call(query)
	return &gpuSampler{query: query, counter: counter}
}

func (s *gpuSampler) sample() float64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if hr, _, _ := procPdhCollectQueryData.Call(s.query); hr != 0 {
		return 0
	}
	var size, count uint32
	hr, _, _ := procPdhGetFormattedCounterArrayW.Call(
		s.counter,
		pdhFmtDouble,
		uintptr(unsafe.Pointer(&size)),
		uintptr(unsafe.Pointer(&count)),
		0,
	)
	if uint32(hr) != pdhMoreData || size == 0 {
		return 0
	}
	buf := make([]byte, size)
	hr, _, _ = procPdhGetFormattedCounterArrayW.Call(
		s.counter,
		pdhFmtDouble,
		uintptr(unsafe.Pointer(&size)),
		uintptr(unsafe.Pointer(&count)),
		uintptr(unsafe.Pointer(&buf[0])),
	)
	if hr != 0 || count == 0 {
		return 0
	}
	items := unsafe.Slice((*pdhCounterItem)(unsafe.Pointer(&buf[0])), count)
	total := 0.0
	for _, item := range items {
		if item.value.status == 0 {
			total += item.value.value
		}
	}
	return clampPct(total)
}
