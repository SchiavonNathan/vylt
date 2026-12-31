//go:build windows

package study

import (
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"unsafe"
)

// Ambient soundscape modes supported by the procedural offline synthesizer.
const (
	AmbientOff   = "off"
	AmbientBrown = "brown"
	AmbientPink  = "pink"
	AmbientRain  = "rain"
)

// NormalizeAmbientMode normalizes a raw ambient mode string to a supported constant.
func NormalizeAmbientMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case AmbientBrown:
		return AmbientBrown
	case AmbientPink:
		return AmbientPink
	case AmbientRain:
		return AmbientRain
	default:
		return AmbientOff
	}
}

const (
	ambientSampleRate    = 22050
	ambientChannels      = 1
	ambientBitsPerSample = 16
	ambientBufferSamples = 4410 // 200ms per buffer at 22050 Hz
	ambientNumBuffers    = 3
	ambientFadeInSamples = 441 // ~20ms soft fade-in to avoid startup click

	waveFormatPCM = 1
	waveMapper    = uintptr(0xFFFFFFFF)
	callbackEvent = 0x00050000
	whdrDone      = 0x00000001
	whdrPrepared  = 0x00000002
)

var (
	procWaveOutOpen            = winmmDLL.NewProc("waveOutOpen")
	procWaveOutPrepareHeader   = winmmDLL.NewProc("waveOutPrepareHeader")
	procWaveOutWrite           = winmmDLL.NewProc("waveOutWrite")
	procWaveOutUnprepareHeader = winmmDLL.NewProc("waveOutUnprepareHeader")
	procWaveOutReset           = winmmDLL.NewProc("waveOutReset")
	procWaveOutClose           = winmmDLL.NewProc("waveOutClose")

	kernel32AmbientDLL      = syscall.NewLazyDLL("kernel32.dll")
	procCreateEventW        = kernel32AmbientDLL.NewProc("CreateEventW")
	procSetEvent            = kernel32AmbientDLL.NewProc("SetEvent")
	procWaitForSingleObject = kernel32AmbientDLL.NewProc("WaitForSingleObject")
	procCloseHandle         = kernel32AmbientDLL.NewProc("CloseHandle")
)

type waveFormatEx struct {
	FormatTag      uint16
	Channels       uint16
	SamplesPerSec  uint32
	AvgBytesPerSec uint32
	BlockAlign     uint16
	BitsPerSample  uint16
	Size           uint16
}

type waveHdr struct {
	Data          uintptr
	BufferLength  uint32
	BytesRecorded uint32
	User          uintptr
	Flags         uint32
	Loops         uint32
	Next          uintptr
	Reserved      uintptr
}

// ambientGenState holds the continuous filter and oscillator state across audio buffers.
type ambientGenState struct {
	rng uint64

	// Brown noise leaky integrator state.
	brownLast float64

	// Paul Kellet 7-pole pink noise filter state.
	b0, b1, b2, b3, b4, b5, b6 float64

	// Rain low-pass, slow wind LFO, and micro-droplet resonator state.
	rainLP    float64
	lfoPhase  float64
	dropEnv   float64
	dropPhase float64
	dropFreq  float64

	// Smooth gain envelope to avoid clicks on start or volume changes.
	gainCurrent float64
}

func (s *ambientGenState) nextUint64() uint64 {
	if s.rng == 0 {
		s.rng = 0x9e3779b97f4a7c15
	}
	x := s.rng
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	s.rng = x
	return x * 0x2545f4914f6cdd1d
}

// nextUnit returns a uniform random float64 in [0, 1).
func (s *ambientGenState) nextUnit() float64 {
	// Use top 53 bits for IEEE-754 float64 precision.
	return float64(s.nextUint64()>>11) * (1.0 / (1 << 53))
}

// nextWhite returns a uniform white-noise sample in [-1, 1].
func (s *ambientGenState) nextWhite() float64 {
	return s.nextUnit()*2.0 - 1.0
}

// FillAmbientSamples synthesizes 16-bit signed PCM samples for the given ambient mode.
// It is a pure, allocation-free function suitable for both real-time streaming and unit tests.
func FillAmbientSamples(mode string, vol float64, state *ambientGenState, dst []int16) {
	if len(dst) == 0 {
		return
	}
	mode = NormalizeAmbientMode(mode)
	if mode == AmbientOff || vol <= 0 || math.IsNaN(vol) || math.IsInf(vol, 0) {
		for i := range dst {
			dst[i] = 0
		}
		if state != nil {
			state.gainCurrent = 0
		}
		return
	}
	if vol > 1 {
		vol = 1
	}
	if state == nil {
		state = &ambientGenState{}
	}

	const (
		pcmScale    = 28000.0
		lfoInc      = 2.0 * math.Pi * 0.15 / ambientSampleRate
		twoPi       = 2.0 * math.Pi
		dropDecay   = 0.992
		dropTrigger = 0.0007 // ~15 micro-droplets per second at 22050 Hz
	)

	gainStep := 1.0 / float64(ambientFadeInSamples)

	for i := range dst {
		// Smoothly ramp gain toward target volume to prevent clicks/pops.
		if state.gainCurrent < vol {
			state.gainCurrent += gainStep
			if state.gainCurrent > vol {
				state.gainCurrent = vol
			}
		} else if state.gainCurrent > vol {
			state.gainCurrent -= gainStep
			if state.gainCurrent < vol {
				state.gainCurrent = vol
			}
		}

		white := state.nextWhite()
		var sample float64

		switch mode {
		case AmbientBrown:
			state.brownLast = (state.brownLast + 0.02*white) / 1.02
			sample = math.Tanh(state.brownLast * 3.8)

		case AmbientPink:
			state.b0 = 0.99886*state.b0 + white*0.0555179
			state.b1 = 0.99332*state.b1 + white*0.0750759
			state.b2 = 0.96900*state.b2 + white*0.1538520
			state.b3 = 0.86650*state.b3 + white*0.3104856
			state.b4 = 0.55000*state.b4 + white*0.5329522
			state.b5 = -0.7616*state.b5 - white*0.0168980
			pink := state.b0 + state.b1 + state.b2 + state.b3 + state.b4 + state.b5 + state.b6 + white*0.5362
			state.b6 = white * 0.115926
			sample = math.Tanh(pink * 0.15)

		case AmbientRain:
			// Warm low-frequency rumble (brown) + filtered broadband patter (pink).
			state.brownLast = (state.brownLast + 0.02*white) / 1.02

			state.b0 = 0.99886*state.b0 + white*0.0555179
			state.b1 = 0.99332*state.b1 + white*0.0750759
			state.b2 = 0.96900*state.b2 + white*0.1538520
			state.b3 = 0.86650*state.b3 + white*0.3104856
			state.b4 = 0.55000*state.b4 + white*0.5329522
			state.b5 = -0.7616*state.b5 - white*0.0168980
			pink := state.b0 + state.b1 + state.b2 + state.b3 + state.b4 + state.b5 + state.b6 + white*0.5362
			state.b6 = white * 0.115926

			state.rainLP += 0.35 * (pink*0.11 - state.rainLP)

			// Slow wind/intensity LFO (~0.15 Hz).
			state.lfoPhase += lfoInc
			if state.lfoPhase >= twoPi {
				state.lfoPhase -= twoPi
			}
			lfo := 0.80 + 0.20*math.Sin(state.lfoPhase)

			// Occasional micro-droplet taps with short exponential decay.
			state.dropEnv *= dropDecay
			if state.nextUnit() < dropTrigger {
				amp := 0.18 + 0.28*state.nextUnit()
				if amp > state.dropEnv {
					state.dropEnv = amp
				}
				freqHz := 1200.0 + 1600.0*state.nextUnit()
				state.dropFreq = twoPi * freqHz / ambientSampleRate
			}
			drop := 0.0
			if state.dropEnv > 1e-4 {
				state.dropPhase += state.dropFreq
				if state.dropPhase >= twoPi {
					state.dropPhase -= twoPi
				}
				drop = math.Sin(state.dropPhase) * state.dropEnv * 0.45
			}

			raw := (state.brownLast*2.2+state.rainLP*0.95)*lfo + drop
			sample = math.Tanh(raw)
		}

		v := sample * state.gainCurrent * pcmScale
		if v > 32767 {
			v = 32767
		} else if v < -32767 {
			v = -32767
		}
		dst[i] = int16(v)
	}
}

// AmbientPlayer streams procedural offline ambient soundscapes via Windows winmm waveOut.
// It is thread-safe and suppresses hardware access during `go test` or when muted for tests.
type AmbientPlayer struct {
	mu        sync.Mutex
	mode      string
	volumePct int
	playing   bool

	stopping atomic.Bool
	hEvent   uintptr
	running  bool
	doneCh   chan struct{}
}

// NewAmbientPlayer creates an idle AmbientPlayer.
func NewAmbientPlayer() *AmbientPlayer {
	return &AmbientPlayer{
		mode:      AmbientOff,
		volumePct: 35,
	}
}

// Mode returns the currently configured ambient mode.
func (p *AmbientPlayer) Mode() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.mode
}

// Volume returns the currently configured ambient volume percentage (0..100).
func (p *AmbientPlayer) Volume() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.volumePct
}

// IsPlaying reports whether ambient playback is logically active.
func (p *AmbientPlayer) IsPlaying() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.playing
}

// Configure updates the ambient mode and volume (0..100).
// If mode is "off" or volumePct <= 0, playback stops cleanly.
func (p *AmbientPlayer) Configure(mode string, volumePct int) {
	mode = NormalizeAmbientMode(mode)
	if volumePct < 0 {
		volumePct = 0
	} else if volumePct > 100 {
		volumePct = 100
	}

	if mode == AmbientOff || volumePct == 0 {
		p.mu.Lock()
		p.mode = mode
		p.volumePct = volumePct
		p.mu.Unlock()
		p.Stop()
		return
	}

	p.mu.Lock()
	p.mode = mode
	p.volumePct = volumePct
	p.playing = true

	// Never open audio hardware under `go test` or when muted for tests.
	if testing.Testing() || soundMutedDirect.Load() {
		p.mu.Unlock()
		return
	}

	if p.running {
		// Stream goroutine is already active; it will smoothly pick up the new mode/volume.
		p.mu.Unlock()
		return
	}

	p.stopping.Store(false)
	doneCh := make(chan struct{})
	p.doneCh = doneCh
	p.running = true
	p.mu.Unlock()

	go p.streamLoop(doneCh)
}

// Stop halts ambient playback and releases all Windows waveOut resources.
// Safe to call multiple times or from multiple goroutines.
func (p *AmbientPlayer) Stop() {
	p.mu.Lock()
	p.playing = false
	if !p.running {
		p.mu.Unlock()
		return
	}
	p.stopping.Store(true)
	ev := p.hEvent
	doneCh := p.doneCh
	p.mu.Unlock()

	if ev != 0 {
		_, _, _ = procSetEvent.Call(ev)
	}
	if doneCh != nil {
		<-doneCh
	}
}

func (p *AmbientPlayer) currentConfig() (string, float64) {
	p.mu.Lock()
	mode := p.mode
	vol := float64(p.volumePct) / 100.0
	p.mu.Unlock()
	return mode, vol
}

func (p *AmbientPlayer) streamLoop(doneCh chan struct{}) {
	defer func() {
		p.mu.Lock()
		p.running = false
		p.hEvent = 0
		if p.doneCh == doneCh {
			p.doneCh = nil
		}
		p.mu.Unlock()
		close(doneCh)
	}()

	if err := procWaveOutOpen.Find(); err != nil {
		return
	}

	// Auto-reset event signaled by waveOut whenever a buffer finishes playing.
	hEvent, _, _ := procCreateEventW.Call(0, 0, 0, 0)
	if hEvent == 0 {
		return
	}
	defer func() {
		_, _, _ = procCloseHandle.Call(hEvent)
	}()

	p.mu.Lock()
	p.hEvent = hEvent
	if p.stopping.Load() {
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	wfx := waveFormatEx{
		FormatTag:      waveFormatPCM,
		Channels:       ambientChannels,
		SamplesPerSec:  ambientSampleRate,
		BlockAlign:     ambientChannels * (ambientBitsPerSample / 8),
		BitsPerSample:  ambientBitsPerSample,
		AvgBytesPerSec: ambientSampleRate * ambientChannels * (ambientBitsPerSample / 8),
		Size:           0,
	}

	var hwo uintptr
	ret, _, _ := procWaveOutOpen.Call(
		uintptr(unsafe.Pointer(&hwo)),
		waveMapper,
		uintptr(unsafe.Pointer(&wfx)),
		hEvent,
		0,
		callbackEvent,
	)
	if ret != 0 || hwo == 0 {
		return
	}

	bufs := make([][]int16, ambientNumBuffers)
	hdrs := make([]waveHdr, ambientNumBuffers)
	bufBytes := uint32(ambientBufferSamples * (ambientBitsPerSample / 8))
	hdrSize := uintptr(unsafe.Sizeof(waveHdr{}))

	for i := 0; i < ambientNumBuffers; i++ {
		bufs[i] = make([]int16, ambientBufferSamples)
		hdrs[i] = waveHdr{
			Data:         uintptr(unsafe.Pointer(&bufs[i][0])),
			BufferLength: bufBytes,
		}
		r, _, _ := procWaveOutPrepareHeader.Call(hwo, uintptr(unsafe.Pointer(&hdrs[i])), hdrSize)
		if r != 0 {
			for j := 0; j < i; j++ {
				_, _, _ = procWaveOutUnprepareHeader.Call(hwo, uintptr(unsafe.Pointer(&hdrs[j])), hdrSize)
			}
			_, _, _ = procWaveOutClose.Call(hwo)
			runtime.KeepAlive(bufs)
			runtime.KeepAlive(hdrs)
			return
		}
	}

	defer func() {
		_, _, _ = procWaveOutReset.Call(hwo)
		for i := 0; i < ambientNumBuffers; i++ {
			if hdrs[i].Flags&whdrPrepared != 0 {
				_, _, _ = procWaveOutUnprepareHeader.Call(hwo, uintptr(unsafe.Pointer(&hdrs[i])), hdrSize)
			}
		}
		_, _, _ = procWaveOutClose.Call(hwo)
		runtime.KeepAlive(bufs)
		runtime.KeepAlive(hdrs)
	}()

	gen := &ambientGenState{}

	// Prime all buffers so playback starts smoothly without underruns.
	for i := 0; i < ambientNumBuffers; i++ {
		if p.stopping.Load() {
			return
		}
		mode, vol := p.currentConfig()
		FillAmbientSamples(mode, vol, gen, bufs[i])
		r, _, _ := procWaveOutWrite.Call(hwo, uintptr(unsafe.Pointer(&hdrs[i])), hdrSize)
		if r != 0 {
			return
		}
	}

	for !p.stopping.Load() {
		_, _, _ = procWaitForSingleObject.Call(hEvent, 250)
		if p.stopping.Load() {
			break
		}
		for i := 0; i < ambientNumBuffers; i++ {
			if p.stopping.Load() {
				break
			}
			if hdrs[i].Flags&whdrDone != 0 {
				mode, vol := p.currentConfig()
				FillAmbientSamples(mode, vol, gen, bufs[i])
				r, _, _ := procWaveOutWrite.Call(hwo, uintptr(unsafe.Pointer(&hdrs[i])), hdrSize)
				if r != 0 {
					return
				}
			}
		}
	}
}
