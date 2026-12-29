// Package callui implementa a janela de chamada e o pipeline de áudio.
package callui

import (
	"errors"
	"math"
	"sync"

	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/multimedia"
	"github.com/purpshell/meowcaller"
)

const audioFrame = 960 // 60 ms a 16 kHz

// micSource expõe o microfone como AudioSource do meowcaller.
type micSource struct {
	mu      sync.Mutex
	cond    *sync.Cond
	buffer  []float32
	closed  bool
	dropped bool
}

func newMicSource() *micSource {
	s := &micSource{}
	s.cond = sync.NewCond(&s.mu)
	return s
}

func (s *micSource) push(frame []float32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.dropped {
		s.cond.Broadcast()
		return
	}
	s.buffer = append(s.buffer, frame...)
	if len(s.buffer) > audioFrame*8 {
		keep := audioFrame * 8
		copy(s.buffer[:keep], s.buffer[len(s.buffer)-keep:])
		s.buffer = s.buffer[:keep]
	}
	s.cond.Broadcast()
}

func (s *micSource) ReadFrame() ([]float32, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for len(s.buffer) < audioFrame && !s.closed {
		s.cond.Wait()
	}
	if s.closed && len(s.buffer) < audioFrame {
		return nil, errors.New("microfone encerrado")
	}

	frame := make([]float32, audioFrame)
	copy(frame, s.buffer[:audioFrame])
	rem := len(s.buffer) - audioFrame
	copy(s.buffer[:rem], s.buffer[audioFrame:])
	s.buffer = s.buffer[:rem]
	return frame, nil
}

func (s *micSource) Close() error {
	s.mu.Lock()
	s.closed = true
	s.cond.Broadcast()
	s.mu.Unlock()
	return nil
}

func (s *micSource) setDropped(dropped bool) {
	s.mu.Lock()
	s.dropped = dropped
	if dropped {
		s.buffer = s.buffer[:0]
	}
	s.cond.Broadcast()
	s.mu.Unlock()
}

type speakerBuffer struct {
	mu     sync.Mutex
	buffer []float32
	closed bool
}

func (s *speakerBuffer) push(frame []float32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.buffer = append(s.buffer, frame...)
	if len(s.buffer) > audioFrame*16 {
		keep := audioFrame * 16
		copy(s.buffer[:keep], s.buffer[len(s.buffer)-keep:])
		s.buffer = s.buffer[:keep]
	}
}

func (s *speakerBuffer) popInto(dst []float32, maxSamples int) []float32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.buffer) == 0 || maxSamples <= 0 {
		return dst[:0]
	}
	n := min(maxSamples, len(s.buffer))
	if cap(dst) < n {
		dst = make([]float32, n)
	} else {
		dst = dst[:n]
	}
	copy(dst, s.buffer[:n])
	rem := len(s.buffer) - n
	copy(s.buffer[:rem], s.buffer[n:])
	s.buffer = s.buffer[:rem]
	return dst
}

func (s *speakerBuffer) pushFront(samples []float32) {
	if len(samples) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	combined := make([]float32, len(samples)+len(s.buffer))
	copy(combined, samples)
	copy(combined[len(samples):], s.buffer)
	if len(combined) > audioFrame*16 {
		combined = combined[:audioFrame*16]
	}
	s.buffer = combined
}

func (s *speakerBuffer) close() {
	s.mu.Lock()
	s.closed = true
	s.buffer = nil
	s.mu.Unlock()
}

// audioSession liga o microfone/alto-falante à chamada do meowcaller.
type audioSession struct {
	input       *multimedia.QAudioSource
	output      *multimedia.QAudioSink
	inIO        *qt.QIODevice
	outIO       *qt.QIODevice
	inChannels  int
	outChannels int
	mic         *micSource
	speaker     *speakerBuffer
	inTimer     *qt.QTimer
	outTimer    *qt.QTimer
	player      *meowcaller.Player
	call        *meowcaller.Call
	muted       bool
	stopped     bool

	inRem      []byte
	captureBuf []float32
	playoutF32 []float32
	playoutRaw []byte
}

func newAudioSession(call *meowcaller.Call, parent *qt.QObject) (*audioSession, error) {
	if call == nil {
		return nil, errors.New("chamada inválida")
	}

	inputDevice := multimedia.QMediaDevices_DefaultAudioInput()
	if inputDevice == nil || inputDevice.IsNull() {
		return nil, errors.New("microfone não encontrado")
	}

	outputDevice := multimedia.QMediaDevices_DefaultAudioOutput()
	if outputDevice == nil || outputDevice.IsNull() {
		return nil, errors.New("alto-falante não encontrado")
	}

	inFormat := multimedia.NewQAudioFormat()
	defer inFormat.Delete()
	inFormat.SetSampleRate(16000)
	inFormat.SetChannelCount(1)
	inFormat.SetChannelConfig(multimedia.QAudioFormat__ChannelConfigMono)
	inFormat.SetSampleFormat(multimedia.QAudioFormat__Float)
	inChannels := 1
	if !inputDevice.IsFormatSupported(inFormat) {
		inFormat.SetChannelCount(2)
		inFormat.SetChannelConfig(multimedia.QAudioFormat__ChannelConfigStereo)
		inChannels = 2
	}

	// Saída em estéreo (L=R): evita o bug do Qt6/PipeWire onde stream mono
	// acaba mapeado apenas para o canal esquerdo do fone.
	outFormat := multimedia.NewQAudioFormat()
	defer outFormat.Delete()
	outFormat.SetSampleRate(16000)
	outFormat.SetChannelCount(2)
	outFormat.SetChannelConfig(multimedia.QAudioFormat__ChannelConfigStereo)
	outFormat.SetSampleFormat(multimedia.QAudioFormat__Float)
	outChannels := 2
	if !outputDevice.IsFormatSupported(outFormat) {
		outFormat.SetChannelCount(1)
		outFormat.SetChannelConfig(multimedia.QAudioFormat__ChannelConfigMono)
		outChannels = 1
	}

	input := multimedia.NewQAudioSource6(inputDevice, inFormat, parent)
	input.SetBufferSize(int64(8192 * inChannels))
	output := multimedia.NewQAudioSink6(outputDevice, outFormat, parent)
	output.SetBufferSize(int64(8192 * outChannels))

	inIO := input.Start2()
	if inIO == nil {
		input.DeleteLater()
		output.DeleteLater()
		return nil, errors.New("formato de microfone não suportado")
	}
	outIO := output.Start2()
	if outIO == nil {
		input.Stop()
		input.DeleteLater()
		output.DeleteLater()
		return nil, errors.New("formato de alto-falante não suportado")
	}

	s := &audioSession{
		input:       input,
		output:      output,
		inIO:        inIO,
		outIO:       outIO,
		inChannels:  inChannels,
		outChannels: outChannels,
		mic:         newMicSource(),
		speaker:     &speakerBuffer{},
		call:        call,
		captureBuf:  make([]float32, 0, 1024),
		playoutF32:  make([]float32, 0, 1024),
		playoutRaw:  make([]byte, 0, 4096*outChannels),
	}
	s.player = call.Play(s.mic)
	call.Receive(meowcaller.SinkFunc(func(frame []float32) {
		s.speaker.push(frame)
	}))

	s.inTimer = qt.NewQTimer2(parent)
	s.inTimer.SetInterval(20)
	s.inTimer.OnTimeout(func() { s.capture() })
	s.inTimer.Start(20)

	s.outTimer = qt.NewQTimer2(parent)
	s.outTimer.SetInterval(20)
	s.outTimer.OnTimeout(func() { s.playout() })
	s.outTimer.Start(20)

	return s, nil
}

func (s *audioSession) capture() {
	if s.stopped || s.inIO == nil {
		return
	}
	channels := max(1, s.inChannels)
	frameBytes := channels * 4
	data := s.inIO.ReadWithMaxlen(int64(4096 * channels))
	if s.muted || len(data) == 0 {
		s.inRem = s.inRem[:0]
		return
	}
	if len(s.inRem) > 0 {
		combined := make([]byte, len(s.inRem)+len(data))
		copy(combined, s.inRem)
		copy(combined[len(s.inRem):], data)
		data = combined
		s.inRem = s.inRem[:0]
	}
	aligned := (len(data) / frameBytes) * frameBytes
	if rem := len(data) - aligned; rem > 0 {
		s.inRem = append(s.inRem[:0], data[aligned:]...)
	}
	if aligned == 0 {
		return
	}
	s.captureBuf = decodeCapturePCM(s.captureBuf, data[:aligned], channels)
	s.mic.push(s.captureBuf)
}

func (s *audioSession) playout() {
	if s.stopped || s.outIO == nil || s.output == nil {
		return
	}
	channels := max(1, s.outChannels)
	frameBytes := channels * 4
	free := int(s.output.BytesFree())
	maxSamples := min(free/frameBytes, 1024)
	if maxSamples <= 0 {
		return
	}
	s.playoutF32 = s.speaker.popInto(s.playoutF32, maxSamples)
	if len(s.playoutF32) == 0 {
		return
	}
	s.playoutRaw = encodePlayoutPCM(s.playoutRaw, s.playoutF32, channels)
	rawLen := len(s.playoutRaw)
	written := int(s.outIO.Write2(s.playoutRaw))
	if written >= 0 && written < rawLen {
		writtenSamples := written / frameBytes
		if writtenSamples < len(s.playoutF32) {
			s.speaker.pushFront(s.playoutF32[writtenSamples:])
		}
	}
}

// encodePlayoutPCM serializa amostras mono float32 em PCM little-endian,
// replicando a mesma amostra para todos os canais (L=R em estéreo).
func encodePlayoutPCM(dst []byte, samples []float32, channels int) []byte {
	if channels < 1 {
		channels = 1
	}
	rawLen := len(samples) * channels * 4
	if cap(dst) < rawLen {
		dst = make([]byte, rawLen)
	} else {
		dst = dst[:rawLen]
	}
	off := 0
	for _, sample := range samples {
		bits := math.Float32bits(sample)
		b0, b1, b2, b3 := byte(bits), byte(bits>>8), byte(bits>>16), byte(bits>>24)
		for ch := 0; ch < channels; ch++ {
			dst[off] = b0
			dst[off+1] = b1
			dst[off+2] = b2
			dst[off+3] = b3
			off += 4
		}
	}
	return dst
}

// decodeCapturePCM decodifica PCM float32 little-endian para mono (média dos canais).
func decodeCapturePCM(dst []float32, raw []byte, channels int) []float32 {
	if channels < 1 {
		channels = 1
	}
	frameBytes := channels * 4
	frames := len(raw) / frameBytes
	if cap(dst) < frames {
		dst = make([]float32, frames)
	} else {
		dst = dst[:frames]
	}
	inv := float32(1.0) / float32(channels)
	for i := 0; i < frames; i++ {
		base := i * frameBytes
		if channels == 1 {
			bits := uint32(raw[base]) | uint32(raw[base+1])<<8 |
				uint32(raw[base+2])<<16 | uint32(raw[base+3])<<24
			dst[i] = math.Float32frombits(bits)
			continue
		}
		var sum float32
		for ch := 0; ch < channels; ch++ {
			off := base + ch*4
			bits := uint32(raw[off]) | uint32(raw[off+1])<<8 |
				uint32(raw[off+2])<<16 | uint32(raw[off+3])<<24
			sum += math.Float32frombits(bits)
		}
		dst[i] = sum * inv
	}
	return dst
}

func (s *audioSession) setMuted(muted bool) {
	if s == nil || s.player == nil {
		return
	}
	s.muted = muted
	if muted {
		s.mic.setDropped(true)
		s.player.Pause()
		return
	}
	s.mic.setDropped(false)
	s.player.Resume()
}

func (s *audioSession) close() {
	if s == nil || s.stopped {
		return
	}
	s.stopped = true

	if s.inTimer != nil {
		s.inTimer.Stop()
	}
	if s.outTimer != nil {
		s.outTimer.Stop()
	}
	if s.input != nil {
		s.input.Stop()
	}
	if s.output != nil {
		s.output.Stop()
	}
	if s.mic != nil {
		_ = s.mic.Close()
	}
	if s.speaker != nil {
		s.speaker.close()
	}
	if s.player != nil {
		s.player.Stop()
	}
	if s.call != nil {
		s.call.Receive(meowcaller.SinkFunc(func([]float32) {}))
	}
}
