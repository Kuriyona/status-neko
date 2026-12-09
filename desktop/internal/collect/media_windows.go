//go:build windows

// The WinRT binding below is adapted from oh-my-posh's smtc_windows.go
// (github.com/JanDeDobbeleer/oh-my-posh, MIT): a minimal in-tree WinRT
// binding over combase.dll exports and COM vtable dispatch. Vtable slots and
// IIDs were verified there against Windows.Media.Control.winmd.
package collect

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"status-neko/internal/model"
)

// COM vtable layout: the object starts with a pointer to its vtable, whose
// entries are function pointers. Modelling both as structs keeps unsafe rules
// satisfied; dispatch indexes the vtable instead of doing uintptr math.
type comVTable struct {
	methods [64]uintptr
}

type comObj struct {
	vtable *comVTable
}

const (
	iunknownQueryInterface = 0
	iunknownRelease        = 2

	staticsRequestAsync = 6 // IGlobalSystemMediaTransportControlsSessionManagerStatics

	managerGetSessions = 7 // IGlobalSystemMediaTransportControlsSessionManager

	vectorViewGetAt   = 6 // IVectorView<T>
	vectorViewGetSize = 7

	sessionGetSourceAppUserModelID    = 6 // IGlobalSystemMediaTransportControlsSession
	sessionTryGetMediaPropertiesAsync = 7
	sessionGetPlaybackInfo            = 9

	playbackInfoGetPlaybackStatus = 7 // IGlobalSystemMediaTransportControlsSessionPlaybackInfo

	mediaPropsGetTitle       = 6 // IGlobalSystemMediaTransportControlsSessionMediaProperties
	mediaPropsGetArtist      = 9
	mediaPropsGetAlbumTitle  = 10
	mediaPropsGetTrackNumber = 11

	asyncOpGetResults  = 8 // IAsyncOperation<T>
	asyncInfoGetStatus = 7 // IAsyncInfo
)

const (
	smtcStatusClosed   = 0
	smtcStatusOpened   = 1
	smtcStatusChanging = 2
	smtcStatusStopped  = 3
	smtcStatusPlaying  = 4
	smtcStatusPaused   = 5
)

const (
	asyncStatusCompleted = 1
	asyncStatusCanceled  = 2
	asyncStatusError     = 3
)

const (
	smtcAsyncTimeout      = 5 * time.Second
	smtcAsyncPollInterval = 5 * time.Millisecond
)

var (
	iidSMTCSessionManagerStatics = windows.GUID{
		Data1: 0x2050c4ee,
		Data2: 0x11a0,
		Data3: 0x57de,
		Data4: [8]byte{0xae, 0xd7, 0xc9, 0x7c, 0x70, 0x33, 0x82, 0x45},
	}
	iidAsyncInfo = windows.GUID{
		Data1: 0x00000036,
		Data2: 0x0000,
		Data3: 0x0000,
		Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
)

var (
	combase                       = windows.NewLazySystemDLL("combase.dll")
	procRoInitialize              = combase.NewProc("RoInitialize")
	procRoUninitialize            = combase.NewProc("RoUninitialize")
	procRoGetActivationFactory    = combase.NewProc("RoGetActivationFactory")
	procWindowsCreateString       = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString       = combase.NewProc("WindowsDeleteString")
	procWindowsGetStringRawBuffer = combase.NewProc("WindowsGetStringRawBuffer")
	procRtlMoveMemory             = windows.NewLazySystemDLL("kernel32.dll").NewProc("RtlMoveMemory")
)

type hstring uintptr

func newHString(s string) (hstring, error) {
	utf16, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var hs hstring
	hr, _, _ := procWindowsCreateString.Call(
		uintptr(unsafe.Pointer(&utf16[0])),
		uintptr(len(utf16)-1),
		uintptr(unsafe.Pointer(&hs)),
	)
	if hr != 0 {
		return 0, fmt.Errorf("WindowsCreateString: 0x%08x", hr)
	}
	return hs, nil
}

func (hs hstring) String() string {
	if hs == 0 {
		return ""
	}
	var length uint32
	ptr, _, _ := procWindowsGetStringRawBuffer.Call(uintptr(hs), uintptr(unsafe.Pointer(&length)))
	if ptr == 0 || length == 0 {
		return ""
	}
	out := make([]uint16, length)
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&out[0])), ptr, uintptr(length)*2)
	return syscall.UTF16ToString(out)
}

func (hs hstring) Close() {
	if hs != 0 {
		procWindowsDeleteString.Call(uintptr(hs))
	}
}

func comCall(ptr unsafe.Pointer, idx uintptr, args ...uintptr) uintptr {
	fn := (*comObj)(ptr).vtable.methods[idx]
	all := make([]uintptr, 0, 1+len(args))
	all = append(all, uintptr(ptr))
	all = append(all, args...)
	ret, _, _ := syscall.SyscallN(fn, all...)
	return ret
}

func comRelease(ptr unsafe.Pointer) {
	if ptr != nil {
		comCall(ptr, iunknownRelease)
	}
}

// awaitAsync polls IAsyncInfo instead of registering a COM callback.
func awaitAsync(asyncOp unsafe.Pointer) error {
	var asyncInfo unsafe.Pointer
	if hr := comCall(asyncOp, iunknownQueryInterface,
		uintptr(unsafe.Pointer(&iidAsyncInfo)),
		uintptr(unsafe.Pointer(&asyncInfo)),
	); hr != 0 {
		return fmt.Errorf("QueryInterface IAsyncInfo: 0x%08x", hr)
	}
	defer comRelease(asyncInfo)

	deadline := time.Now().Add(smtcAsyncTimeout)
	for {
		var status uint32
		comCall(asyncInfo, asyncInfoGetStatus, uintptr(unsafe.Pointer(&status)))
		switch status {
		case asyncStatusCompleted:
			return nil
		case asyncStatusCanceled:
			return errors.New("async cancelled")
		case asyncStatusError:
			return errors.New("async failed")
		}
		if time.Now().After(deadline) {
			return errors.New("async timed out")
		}
		time.Sleep(smtcAsyncPollInterval)
	}
}

// MediaCollector reads the system media sessions over SMTC.
type MediaCollector struct{}

// NewMediaCollector returns an SMTC-backed collector.
func NewMediaCollector() *MediaCollector { return &MediaCollector{} }

type mediaSession struct {
	obj    unsafe.Pointer
	app    string
	status int32
}

// Sample returns the most relevant session (playing, else paused, else any),
// or nil when no app publishes one.
func (c *MediaCollector) Sample() *model.Media {
	// RoInitialize state is per thread, so pin the goroutine for the call.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procRoInitialize.Call(1) // RO_INIT_MULTITHREADED
	if hr != 0 && hr != 1 {
		return nil
	}
	defer procRoUninitialize.Call()

	classID, err := newHString("Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager")
	if err != nil {
		return nil
	}
	defer classID.Close()

	var factory unsafe.Pointer
	hr, _, _ = procRoGetActivationFactory.Call(
		uintptr(classID),
		uintptr(unsafe.Pointer(&iidSMTCSessionManagerStatics)),
		uintptr(unsafe.Pointer(&factory)),
	)
	if hr != 0 {
		return nil
	}
	defer comRelease(factory)

	var asyncOp unsafe.Pointer
	if hr := comCall(factory, staticsRequestAsync, uintptr(unsafe.Pointer(&asyncOp))); hr != 0 {
		return nil
	}
	defer comRelease(asyncOp)
	if err := awaitAsync(asyncOp); err != nil {
		return nil
	}

	var manager unsafe.Pointer
	if hr := comCall(asyncOp, asyncOpGetResults, uintptr(unsafe.Pointer(&manager))); hr != 0 {
		return nil
	}
	defer comRelease(manager)

	var sessions unsafe.Pointer
	if hr := comCall(manager, managerGetSessions, uintptr(unsafe.Pointer(&sessions))); hr != 0 {
		return nil
	}
	defer comRelease(sessions)

	var size uint32
	if hr := comCall(sessions, vectorViewGetSize, uintptr(unsafe.Pointer(&size))); hr != 0 {
		return nil
	}

	refs := make([]mediaSession, 0, size)
	defer func() {
		for _, r := range refs {
			comRelease(r.obj)
		}
	}()

	for i := range size {
		var session unsafe.Pointer
		if hr := comCall(sessions, vectorViewGetAt, uintptr(i), uintptr(unsafe.Pointer(&session))); hr != 0 {
			continue
		}
		var appHS hstring
		comCall(session, sessionGetSourceAppUserModelID, uintptr(unsafe.Pointer(&appHS)))
		app := appHS.String()
		appHS.Close()

		var playbackInfo unsafe.Pointer
		status := int32(smtcStatusClosed)
		if hr := comCall(session, sessionGetPlaybackInfo, uintptr(unsafe.Pointer(&playbackInfo))); hr == 0 {
			comCall(playbackInfo, playbackInfoGetPlaybackStatus, uintptr(unsafe.Pointer(&status)))
			comRelease(playbackInfo)
		}
		refs = append(refs, mediaSession{obj: session, app: app, status: status})
	}

	best := -1
	for i, r := range refs {
		if best < 0 || statusPriority(r.status) > statusPriority(refs[best].status) {
			best = i
		}
	}
	if best < 0 {
		return nil
	}

	chosen := refs[best]
	title, artist, album := readMediaProperties(chosen.obj)
	return &model.Media{
		App:    chosen.app,
		Title:  title,
		Artist: artist,
		Album:  album,
		Status: smtcStatusString(chosen.status),
	}
}

func statusPriority(status int32) int {
	switch status {
	case smtcStatusPlaying:
		return 5
	case smtcStatusPaused:
		return 4
	case smtcStatusOpened:
		return 3
	case smtcStatusChanging:
		return 2
	case smtcStatusStopped:
		return 1
	default:
		return 0
	}
}

func smtcStatusString(status int32) string {
	switch status {
	case smtcStatusPlaying:
		return "playing"
	case smtcStatusPaused:
		return "paused"
	case smtcStatusStopped:
		return "stopped"
	case smtcStatusOpened:
		return "opened"
	case smtcStatusChanging:
		return "changing"
	default:
		return "closed"
	}
}

func readMediaProperties(session unsafe.Pointer) (title, artist, album string) {
	var asyncOp unsafe.Pointer
	if hr := comCall(session, sessionTryGetMediaPropertiesAsync, uintptr(unsafe.Pointer(&asyncOp))); hr != 0 {
		return
	}
	defer comRelease(asyncOp)
	if err := awaitAsync(asyncOp); err != nil {
		return
	}
	var props unsafe.Pointer
	if hr := comCall(asyncOp, asyncOpGetResults, uintptr(unsafe.Pointer(&props))); hr != 0 {
		return
	}
	defer comRelease(props)
	title = readHStringMethod(props, mediaPropsGetTitle)
	artist = readHStringMethod(props, mediaPropsGetArtist)
	album = readHStringMethod(props, mediaPropsGetAlbumTitle)
	return
}

func readHStringMethod(obj unsafe.Pointer, slot uintptr) string {
	var hs hstring
	if hr := comCall(obj, slot, uintptr(unsafe.Pointer(&hs))); hr != 0 {
		return ""
	}
	s := hs.String()
	hs.Close()
	return s
}
