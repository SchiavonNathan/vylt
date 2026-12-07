//go:build windows

package media

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	modCombase                 = syscall.NewLazyDLL("combase.dll")
	procRoInitialize           = modCombase.NewProc("RoInitialize")
	procRoUninitialize         = modCombase.NewProc("RoUninitialize")
	procRoGetActivationFactory = modCombase.NewProc("RoGetActivationFactory")
	procWindowsCreateString    = modCombase.NewProc("WindowsCreateString")
	procWindowsDeleteString    = modCombase.NewProc("WindowsDeleteString")
	procWindowsGetStringRawBuf = modCombase.NewProc("WindowsGetStringRawBuffer")
)

const (
	roInitMultithreaded = 1
	asyncStatusStarted  = 0
	asyncStatusComplete = 1

	gsmtcClassName  = "Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager"
	bufferClassName = "Windows.Storage.Streams.Buffer"
)

var (
	// IGlobalSystemMediaTransportControlsSessionManagerStatics: {2050C4EE-11A0-57DE-AED7-C97C70338245}
	iidGSMTCManagerStatics = winGUID{
		Data1: 0x2050C4EE, Data2: 0x11A0, Data3: 0x57DE,
		Data4: [8]byte{0xAE, 0xD7, 0xC9, 0x7C, 0x70, 0x33, 0x82, 0x45},
	}
	// IAsyncInfo: {00000036-0000-0000-C000-000000000046}
	iidIAsyncInfo = winGUID{
		Data1: 0x00000036, Data2: 0x0000, Data3: 0x0000,
		Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
	// IInputStream: {905A0FE2-BC53-11DF-8C49-001E4FC686DA}
	iidIInputStream = winGUID{
		Data1: 0x905A0FE2, Data2: 0xBC53, Data3: 0x11DF,
		Data4: [8]byte{0x8C, 0x49, 0x00, 0x1E, 0x4F, 0xC6, 0x86, 0xDA},
	}
	// IBufferFactory: {71AF914D-C10F-484B-BC50-14BC623B3A27}
	iidIBufferFactory = winGUID{
		Data1: 0x71AF914D, Data2: 0xC10F, Data3: 0x484B,
		Data4: [8]byte{0xBC, 0x50, 0x14, 0xBC, 0x62, 0x3B, 0x3A, 0x27},
	}
	// IBufferByteAccess: {905A0FEF-BC53-11DF-8C49-001E4FC686DA}
	iidIBufferByteAccess = winGUID{
		Data1: 0x905A0FEF, Data2: 0xBC53, Data3: 0x11DF,
		Data4: [8]byte{0x8C, 0x49, 0x00, 0x1E, 0x4F, 0xC6, 0x86, 0xDA},
	}
)

func createHString(s string) (uintptr, error) {
	u16, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var hs uintptr
	n := uint32(0)
	if len(u16) > 0 {
		n = uint32(len(u16) - 1)
	}
	hr, _, _ := procWindowsCreateString.Call(
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(n),
		uintptr(unsafe.Pointer(&hs)),
	)
	if hr != 0 {
		return 0, fmt.Errorf("WindowsCreateString hr=0x%X", hr)
	}
	return hs, nil
}

func deleteHString(hs uintptr) {
	if hs != 0 {
		procWindowsDeleteString.Call(hs)
	}
}

func readHString(hs uintptr) string {
	if hs == 0 {
		return ""
	}
	var length uint32
	ptr, _, _ := procWindowsGetStringRawBuf.Call(hs, uintptr(unsafe.Pointer(&length)))
	if ptr == 0 || length == 0 {
		return ""
	}
	slice := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), length)
	return syscall.UTF16ToString(slice)
}

// awaitAsyncOp waits for a WinRT IAsyncOperation<T> or IAsyncOperationWithProgress<T,P> to complete.
func awaitAsyncOp(op uintptr, timeout time.Duration) bool {
	if op == 0 {
		return false
	}
	info := comQueryInterface(op, &iidIAsyncInfo)
	if info == 0 {
		return false
	}
	defer comRelease(info)

	iVtbl := (*comObject)(unsafe.Pointer(info)).vtbl
	deadline := time.Now().Add(timeout)
	for {
		var status uint32
		hr, _, _ := syscall.SyscallN(iVtbl[7], info, uintptr(unsafe.Pointer(&status))) // get_Status
		if hr != 0 {
			return false
		}
		if status == asyncStatusComplete {
			return true
		}
		if status != asyncStatusStarted {
			return false
		}
		if time.Now().After(deadline) {
			syscall.SyscallN(iVtbl[9], info) // Cancel
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func awaitAsyncPtr(op uintptr, withProgress bool, timeout time.Duration) uintptr {
	if op == 0 {
		return 0
	}
	defer comRelease(op)
	if !awaitAsyncOp(op, timeout) {
		return 0
	}
	slot := 8
	if withProgress {
		slot = 10
	}
	var result uintptr
	vtbl := (*comObject)(unsafe.Pointer(op)).vtbl
	hr, _, _ := syscall.SyscallN(vtbl[slot], op, uintptr(unsafe.Pointer(&result)))
	if hr != 0 {
		return 0
	}
	return result
}

func awaitAsyncBool(op uintptr, timeout time.Duration) bool {
	if op == 0 {
		return false
	}
	defer comRelease(op)
	if !awaitAsyncOp(op, timeout) {
		return false
	}
	var res byte
	vtbl := (*comObject)(unsafe.Pointer(op)).vtbl
	hr, _, _ := syscall.SyscallN(vtbl[8], op, uintptr(unsafe.Pointer(&res)))
	return hr == 0 && res != 0
}

type gsmtcClient struct {
	mgr       uintptr
	bufFact   uintptr
	thumbCache map[string]*image.NRGBA
}

func newGSMTCClient() *gsmtcClient {
	c := &gsmtcClient{
		thumbCache: make(map[string]*image.NRGBA),
	}
	c.ensureManager()
	return c
}

func (c *gsmtcClient) Close() {
	if c.mgr != 0 {
		comRelease(c.mgr)
		c.mgr = 0
	}
	if c.bufFact != 0 {
		comRelease(c.bufFact)
		c.bufFact = 0
	}
}

func (c *gsmtcClient) ensureManager() bool {
	if c.mgr != 0 {
		return true
	}
	hs, err := createHString(gsmtcClassName)
	if err != nil {
		return false
	}
	defer deleteHString(hs)

	var statics uintptr
	hr, _, _ := procRoGetActivationFactory.Call(hs, uintptr(unsafe.Pointer(&iidGSMTCManagerStatics)), uintptr(unsafe.Pointer(&statics)))
	if hr != 0 || statics == 0 {
		return false
	}
	defer comRelease(statics)

	sVtbl := (*comObject)(unsafe.Pointer(statics)).vtbl
	var asyncOp uintptr
	hr, _, _ = syscall.SyscallN(sVtbl[6], statics, uintptr(unsafe.Pointer(&asyncOp))) // RequestAsync
	if hr != 0 || asyncOp == 0 {
		return false
	}
	c.mgr = awaitAsyncPtr(asyncOp, false, 1500*time.Millisecond)
	return c.mgr != 0
}

func (c *gsmtcClient) ensureBufferFactory() uintptr {
	if c.bufFact != 0 {
		return c.bufFact
	}
	hs, err := createHString(bufferClassName)
	if err != nil {
		return 0
	}
	defer deleteHString(hs)

	var fact uintptr
	hr, _, _ := procRoGetActivationFactory.Call(hs, uintptr(unsafe.Pointer(&iidIBufferFactory)), uintptr(unsafe.Pointer(&fact)))
	if hr == 0 && fact != 0 {
		c.bufFact = fact
	}
	return c.bufFact
}

func (c *gsmtcClient) readThumbnail(thumbRef uintptr) *image.NRGBA {
	if thumbRef == 0 {
		return nil
	}
	refVtbl := (*comObject)(unsafe.Pointer(thumbRef)).vtbl
	var openOp uintptr
	hr, _, _ := syscall.SyscallN(refVtbl[6], thumbRef, uintptr(unsafe.Pointer(&openOp))) // OpenReadAsync
	if hr != 0 || openOp == 0 {
		return nil
	}
	stream := awaitAsyncPtr(openOp, false, 800*time.Millisecond)
	if stream == 0 {
		return nil
	}
	defer comRelease(stream)

	// Query IRandomAccessStream to get Size
	ras := comQueryInterface(stream, &winGUID{
		Data1: 0x905A0FE1, Data2: 0xBC53, Data3: 0x11DF,
		Data4: [8]byte{0x8C, 0x49, 0x00, 0x1E, 0x4F, 0xC6, 0x86, 0xDA},
	})
	if ras == 0 {
		return nil
	}
	defer comRelease(ras)

	rasVtbl := (*comObject)(unsafe.Pointer(ras)).vtbl
	var size uint64
	if hr, _, _ := syscall.SyscallN(rasVtbl[6], ras, uintptr(unsafe.Pointer(&size))); hr != 0 || size == 0 || size > 4*1024*1024 {
		return nil
	}
	// Reset to 0
	syscall.SyscallN(rasVtbl[11], ras, 0) // Seek(0)

	inStream := comQueryInterface(stream, &iidIInputStream)
	if inStream == 0 {
		return nil
	}
	defer comRelease(inStream)

	bf := c.ensureBufferFactory()
	if bf == 0 {
		return nil
	}
	bfVtbl := (*comObject)(unsafe.Pointer(bf)).vtbl
	var ibuf uintptr
	if hr, _, _ := syscall.SyscallN(bfVtbl[6], bf, uintptr(size), uintptr(unsafe.Pointer(&ibuf))); hr != 0 || ibuf == 0 { // Create(capacity)
		return nil
	}
	defer comRelease(ibuf)

	inVtbl := (*comObject)(unsafe.Pointer(inStream)).vtbl
	var readOp uintptr
	// ReadAsync(buffer, count, InputStreamOptions::None=0, &op)
	hr, _, _ = syscall.SyscallN(inVtbl[6], inStream, ibuf, uintptr(size), 0, uintptr(unsafe.Pointer(&readOp)))
	if hr != 0 || readOp == 0 {
		return nil
	}
	outBuf := awaitAsyncPtr(readOp, true, 800*time.Millisecond)
	if outBuf == 0 {
		return nil
	}
	defer comRelease(outBuf)

	bufVtbl := (*comObject)(unsafe.Pointer(outBuf)).vtbl
	var length uint32
	if hr, _, _ := syscall.SyscallN(bufVtbl[7], outBuf, uintptr(unsafe.Pointer(&length))); hr != 0 || length == 0 || length > 4*1024*1024 {
		return nil
	}
	ba := comQueryInterface(outBuf, &iidIBufferByteAccess)
	if ba == 0 {
		return nil
	}
	defer comRelease(ba)

	baVtbl := (*comObject)(unsafe.Pointer(ba)).vtbl
	var rawPtr uintptr
	if hr, _, _ := syscall.SyscallN(baVtbl[3], ba, uintptr(unsafe.Pointer(&rawPtr))); hr != 0 || rawPtr == 0 {
		return nil
	}
	rawBytes := make([]byte, length)
	copy(rawBytes, unsafe.Slice((*byte)(unsafe.Pointer(rawPtr)), length))

	return decodeThumbBytes(rawBytes)
}

func decodeThumbBytes(raw []byte) *image.NRGBA {
	if len(raw) < 16 {
		return nil
	}
	var img image.Image
	var err error
	// Try stdlib PNG / JPEG / GIF first
	img, _, err = image.Decode(bytes.NewReader(raw))
	if err != nil {
		// Fallback minimal 24/32-bit BMP decoder (some Windows UWP apps emit BMP)
		img = decodeSimpleBMP(raw)
	}
	if img == nil {
		return nil
	}
	return resizeSquareNRGBA(img, 96)
}

func decodeSimpleBMP(b []byte) image.Image {
	if len(b) < 54 || b[0] != 'B' || b[1] != 'M' {
		return nil
	}
	dataOff := int(binary.LittleEndian.Uint32(b[10:14]))
	w := int(int32(binary.LittleEndian.Uint32(b[18:22])))
	h := int(int32(binary.LittleEndian.Uint32(b[22:26])))
	bpp := int(binary.LittleEndian.Uint16(b[28:30]))
	comp := binary.LittleEndian.Uint32(b[30:34])
	if w <= 0 || w > 2048 || h == 0 || h > 2048 || h < -2048 || comp != 0 || (bpp != 24 && bpp != 32) {
		return nil
	}
	topDown := false
	if h < 0 {
		topDown = true
		h = -h
	}
	bytesPP := bpp / 8
	stride := ((w*bytesPP + 3) / 4) * 4
	if dataOff+stride*h > len(b) {
		return nil
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy := h - 1 - y
		if topDown {
			sy = y
		}
		row := b[dataOff+sy*stride:]
		for x := 0; x < w; x++ {
			off := x * bytesPP
			a := uint8(255)
			if bytesPP == 4 && row[off+3] > 0 {
				a = row[off+3]
			}
			dst.SetNRGBA(x, y, color.NRGBA{R: row[off+2], G: row[off+1], B: row[off], A: a})
		}
	}
	return dst
}

// resizeSquareNRGBA center-crops img to a square and downscales cleanly to sz x sz.
func resizeSquareNRGBA(src image.Image, sz int) *image.NRGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil
	}
	// Center square crop
	crop := sw
	if sh < crop {
		crop = sh
	}
	ox := b.Min.X + (sw-crop)/2
	oy := b.Min.Y + (sh-crop)/2

	dst := image.NewNRGBA(image.Rect(0, 0, sz, sz))
	for y := 0; y < sz; y++ {
		sy := oy + (y*crop)/sz
		for x := 0; x < sz; x++ {
			sx := ox + (x*crop)/sz
			r, g, bl, a := src.At(sx, sy).RGBA()
			dst.SetNRGBA(x, y, color.NRGBA{
				R: uint8(r >> 8),
				G: uint8(g >> 8),
				B: uint8(bl >> 8),
				A: uint8(a >> 8),
			})
		}
	}
	return dst
}

func (c *gsmtcClient) readSessionInfo(sess uintptr) SessionInfo {
	var info SessionInfo
	if sess == 0 {
		return info
	}
	sVtbl := (*comObject)(unsafe.Pointer(sess)).vtbl

	// [6] get_SourceAppUserModelId
	var hsID uintptr
	if hr, _, _ := syscall.SyscallN(sVtbl[6], sess, uintptr(unsafe.Pointer(&hsID))); hr == 0 {
		info.ID = readHString(hsID)
		deleteHString(hsID)
	}
	info.AppName = FriendlyAppName(info.ID)

	// [9] GetPlaybackInfo
	var pbInfo uintptr
	if hr, _, _ := syscall.SyscallN(sVtbl[9], sess, uintptr(unsafe.Pointer(&pbInfo))); hr == 0 && pbInfo != 0 {
		pbVtbl := (*comObject)(unsafe.Pointer(pbInfo)).vtbl
		var st int32
		if hr2, _, _ := syscall.SyscallN(pbVtbl[7], pbInfo, uintptr(unsafe.Pointer(&st))); hr2 == 0 { // get_PlaybackStatus
			info.Status = PlaybackStatus(st)
		}
		var repRef uintptr
		if hr2, _, _ := syscall.SyscallN(pbVtbl[9], pbInfo, uintptr(unsafe.Pointer(&repRef))); hr2 == 0 && repRef != 0 { // get_AutoRepeatMode (IReference<MediaPlaybackAutoRepeatMode>)
			rv := (*comObject)(unsafe.Pointer(repRef)).vtbl
			var mode int32
			if hr3, _, _ := syscall.SyscallN(rv[6], repRef, uintptr(unsafe.Pointer(&mode))); hr3 == 0 {
				info.Repeat = RepeatMode(mode)
			}
			comRelease(repRef)
		}
		var shufRef uintptr
		if hr2, _, _ := syscall.SyscallN(pbVtbl[11], pbInfo, uintptr(unsafe.Pointer(&shufRef))); hr2 == 0 && shufRef != 0 { // get_IsShuffleActive (IReference<bool>)
			sv := (*comObject)(unsafe.Pointer(shufRef)).vtbl
			var shuf byte
			if hr3, _, _ := syscall.SyscallN(sv[6], shufRef, uintptr(unsafe.Pointer(&shuf))); hr3 == 0 {
				info.Shuffle = shuf != 0
			}
			comRelease(shufRef)
		}
		var ctrls uintptr
		if hr2, _, _ := syscall.SyscallN(pbVtbl[6], pbInfo, uintptr(unsafe.Pointer(&ctrls))); hr2 == 0 && ctrls != 0 { // get_Controls
			cv := (*comObject)(unsafe.Pointer(ctrls)).vtbl
			readB := func(slot int) bool {
				var b byte
				if hr3, _, _ := syscall.SyscallN(cv[slot], ctrls, uintptr(unsafe.Pointer(&b))); hr3 == 0 {
					return b != 0
				}
				return false
			}
			info.CanPlay = readB(6)
			info.CanPause = readB(7)
			info.CanNext = readB(12)
			info.CanPrev = readB(13)
			info.CanShuffle = readB(17)
			info.CanRepeat = readB(18)
			info.CanSeek = readB(20)
			comRelease(ctrls)
		}
		comRelease(pbInfo)
	}

	// [8] GetTimelineProperties
	var tl uintptr
	if hr, _, _ := syscall.SyscallN(sVtbl[8], sess, uintptr(unsafe.Pointer(&tl))); hr == 0 && tl != 0 {
		tv := (*comObject)(unsafe.Pointer(tl)).vtbl
		var start100, end100, pos100, lastUpd100 int64
		syscall.SyscallN(tv[6], tl, uintptr(unsafe.Pointer(&start100)))   // get_StartTime (TimeSpan = 100ns ticks)
		syscall.SyscallN(tv[7], tl, uintptr(unsafe.Pointer(&end100)))     // get_EndTime
		syscall.SyscallN(tv[10], tl, uintptr(unsafe.Pointer(&pos100)))    // get_Position
		syscall.SyscallN(tv[11], tl, uintptr(unsafe.Pointer(&lastUpd100))) // get_LastUpdatedTime (DateTime = 100ns since 1601-01-01)
		comRelease(tl)

		if end100 > start100 {
			info.Duration = time.Duration(end100-start100) * 100 * time.Nanosecond
		}
		if pos100 > start100 {
			info.Position = time.Duration(pos100-start100) * 100 * time.Nanosecond
		}
		if lastUpd100 > 116444736000000000 {
			unix100 := lastUpd100 - 116444736000000000
			info.LastUpdated = time.Unix(unix100/10000000, (unix100%10000000)*100)
		} else {
			info.LastUpdated = time.Now()
		}
	}

	// [7] TryGetMediaPropertiesAsync
	var mpOp uintptr
	if hr, _, _ := syscall.SyscallN(sVtbl[7], sess, uintptr(unsafe.Pointer(&mpOp))); hr == 0 && mpOp != 0 {
		mp := awaitAsyncPtr(mpOp, false, 600*time.Millisecond)
		if mp != 0 {
			mv := (*comObject)(unsafe.Pointer(mp)).vtbl
			readStr := func(slot int) string {
				var hs uintptr
				if hr2, _, _ := syscall.SyscallN(mv[slot], mp, uintptr(unsafe.Pointer(&hs))); hr2 == 0 {
					s := readHString(hs)
					deleteHString(hs)
					return strings.TrimSpace(s)
				}
				return ""
			}
			info.Title = readStr(6)
			info.Artist = readStr(9)
			if info.Artist == "" {
				info.Artist = readStr(8) // AlbumArtist fallback
			}
			if info.Artist == "" {
				info.Artist = readStr(7) // Subtitle fallback
			}
			info.Album = readStr(10)
			info.ThumbKey = info.ID + "|" + info.Title + "|" + info.Artist + "|" + info.Album

			if cached, ok := c.thumbCache[info.ThumbKey]; ok {
				info.Thumb = cached
			} else if info.Title != "" {
				var thumbRef uintptr
				if hr2, _, _ := syscall.SyscallN(mv[15], mp, uintptr(unsafe.Pointer(&thumbRef))); hr2 == 0 && thumbRef != 0 {
					thumb := c.readThumbnail(thumbRef)
					comRelease(thumbRef)
					if thumb != nil {
						if len(c.thumbCache) > 12 {
							c.thumbCache = make(map[string]*image.NRGBA)
						}
						c.thumbCache[info.ThumbKey] = thumb
						info.Thumb = thumb
					}
				}
			}
			comRelease(mp)
		}
	}

	return info
}

func (c *gsmtcClient) listSessions(selectedID string) (*SessionInfo, []SessionInfo) {
	if !c.ensureManager() {
		return nil, nil
	}
	mVtbl := (*comObject)(unsafe.Pointer(c.mgr)).vtbl

	var curID string
	var curSess uintptr
	if hr, _, _ := syscall.SyscallN(mVtbl[6], c.mgr, uintptr(unsafe.Pointer(&curSess))); hr == 0 && curSess != 0 { // GetCurrentSession
		sv := (*comObject)(unsafe.Pointer(curSess)).vtbl
		var hs uintptr
		if hr2, _, _ := syscall.SyscallN(sv[6], curSess, uintptr(unsafe.Pointer(&hs))); hr2 == 0 {
			curID = readHString(hs)
			deleteHString(hs)
		}
		comRelease(curSess)
	}

	var vec uintptr
	if hr, _, _ := syscall.SyscallN(mVtbl[7], c.mgr, uintptr(unsafe.Pointer(&vec))); hr != 0 || vec == 0 { // GetSessions
		return nil, nil
	}
	defer comRelease(vec)

	vVtbl := (*comObject)(unsafe.Pointer(vec)).vtbl
	var count uint32
	if hr, _, _ := syscall.SyscallN(vVtbl[7], vec, uintptr(unsafe.Pointer(&count))); hr != 0 || count == 0 { // get_Size
		return nil, nil
	}
	if count > 8 {
		count = 8
	}

	var sessions []SessionInfo
	for i := uint32(0); i < count; i++ {
		var sess uintptr
		if hr, _, _ := syscall.SyscallN(vVtbl[6], vec, uintptr(i), uintptr(unsafe.Pointer(&sess))); hr == 0 && sess != 0 { // GetAt
			info := c.readSessionInfo(sess)
			comRelease(sess)
			if info.ID != "" && (info.Title != "" || info.Status == StatusPlaying || info.Status == StatusPaused) {
				sessions = append(sessions, info)
			}
		}
	}
	if len(sessions) == 0 {
		return nil, nil
	}

	// Pick active session: explicit user selection > playing > Windows current session > first
	var activeIdx = -1
	if selectedID != "" {
		for i := range sessions {
			if sessions[i].ID == selectedID {
				activeIdx = i
				break
			}
		}
	}
	if activeIdx < 0 {
		for i := range sessions {
			if sessions[i].Status == StatusPlaying {
				activeIdx = i
				break
			}
		}
	}
	if activeIdx < 0 && curID != "" {
		for i := range sessions {
			if sessions[i].ID == curID {
				activeIdx = i
				break
			}
		}
	}
	if activeIdx < 0 {
		activeIdx = 0
	}
	active := sessions[activeIdx]
	return &active, sessions
}

func (c *gsmtcClient) findRawSession(targetID string) uintptr {
	if !c.ensureManager() {
		return 0
	}
	mVtbl := (*comObject)(unsafe.Pointer(c.mgr)).vtbl

	if targetID != "" {
		var vec uintptr
		if hr, _, _ := syscall.SyscallN(mVtbl[7], c.mgr, uintptr(unsafe.Pointer(&vec))); hr == 0 && vec != 0 {
			defer comRelease(vec)
			vVtbl := (*comObject)(unsafe.Pointer(vec)).vtbl
			var count uint32
			syscall.SyscallN(vVtbl[7], vec, uintptr(unsafe.Pointer(&count)))
			for i := uint32(0); i < count && i < 8; i++ {
				var sess uintptr
				if hr2, _, _ := syscall.SyscallN(vVtbl[6], vec, uintptr(i), uintptr(unsafe.Pointer(&sess))); hr2 == 0 && sess != 0 {
					sv := (*comObject)(unsafe.Pointer(sess)).vtbl
					var hs uintptr
					var id string
					if hr3, _, _ := syscall.SyscallN(sv[6], sess, uintptr(unsafe.Pointer(&hs))); hr3 == 0 {
						id = readHString(hs)
						deleteHString(hs)
					}
					if id == targetID {
						return sess
					}
					comRelease(sess)
				}
			}
		}
	}

	var cur uintptr
	if hr, _, _ := syscall.SyscallN(mVtbl[6], c.mgr, uintptr(unsafe.Pointer(&cur))); hr == 0 && cur != 0 {
		return cur
	}
	return 0
}

func (c *gsmtcClient) execSessionMethod(targetID string, vtblSlot int, args ...uintptr) bool {
	sess := c.findRawSession(targetID)
	if sess == 0 {
		return false
	}
	defer comRelease(sess)

	sVtbl := (*comObject)(unsafe.Pointer(sess)).vtbl
	var op uintptr
	callArgs := make([]uintptr, 0, len(args)+2)
	callArgs = append(callArgs, sess)
	callArgs = append(callArgs, args...)
	callArgs = append(callArgs, uintptr(unsafe.Pointer(&op)))
	hr, _, _ := syscall.SyscallN(sVtbl[vtblSlot], callArgs...)
	if hr != 0 || op == 0 {
		return false
	}
	return awaitAsyncBool(op, 800*time.Millisecond)
}

func (c *gsmtcClient) togglePlayPause(targetID string) bool {
	return c.execSessionMethod(targetID, 20) // TryTogglePlayPauseAsync
}

func (c *gsmtcClient) skipNext(targetID string) bool {
	return c.execSessionMethod(targetID, 16) // TrySkipNextAsync
}

func (c *gsmtcClient) skipPrev(targetID string) bool {
	return c.execSessionMethod(targetID, 17) // TrySkipPreviousAsync
}

func (c *gsmtcClient) seekTo(targetID string, pos time.Duration) bool {
	if pos < 0 {
		pos = 0
	}
	ticks100ns := int64(pos / (100 * time.Nanosecond))
	return c.execSessionMethod(targetID, 24, uintptr(ticks100ns)) // TryChangePlaybackPositionAsync
}

func (c *gsmtcClient) setShuffle(targetID string, enabled bool) bool {
	v := uintptr(0)
	if enabled {
		v = 1
	}
	return c.execSessionMethod(targetID, 23, v) // TryChangeShuffleActiveAsync
}

func (c *gsmtcClient) setRepeat(targetID string, mode RepeatMode) bool {
	return c.execSessionMethod(targetID, 21, uintptr(mode)) // TryChangeAutoRepeatModeAsync
}
