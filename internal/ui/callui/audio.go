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
		s.buffer = s.buffer[len(s.buffer)-audioFrame*8:]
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
	s.buffer = s.buffer[audioFrame:]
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
		s.buffer = nil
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
		s.buffer = s.buffer[len(s.buffer)-audioFrame*16:]
	}
}

func (s *speakerBuffer) pop(max int) []float32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.buffer) == 0 {
		return nil
	}
	n := max
	if n > len(s.buffer) {
		n = len(s.buffer)
	}
	out := make([]float32, n)
	copy(out, s.buffer[:n])
	s.buffer = s.buffer[n:]
	return out
}

func (s *speakerBuffer) close() {
	s.mu.Lock()
	s.closed = true
	s.buffer = nil
	s.mu.Unlock()
}

// audioSession liga o microfone/alto-falante à chamada do meowcaller.
type audioSession struct {
	input    *multimedia.QAudioSource
	output   *multimedia.QAudioSink
	inIO     *qt.QIODevice
	outIO    *qt.QIODevice
	mic      *micSource
	speaker  *speakerBuffer
	inTimer  *qt.QTimer
	outTimer *qt.QTimer
	player   *meowcaller.Player
	call     *meowcaller.Call
	muted    bool
	stopped  bool
}

func newAudioSession(call *meowcaller.Call, parent *qt.QObject) (*audioSession, error) {
	if call == nil {
		return nil, errors.New("chamada inválida")
	}

	format := multimedia.NewQAudioFormat()
	format.SetSampleRate(16000)
	format.SetChannelCount(1)
	format.SetSampleFormat(multimedia.QAudioFormat__Float)

	inputDevice := multimedia.QMediaDevices_DefaultAudioInput()
	if inputDevice == nil || inputDevice.IsNull() {
		return nil, errors.New("microfone não encontrado")
	}
	outputDevice := multimedia.QMediaDevices_DefaultAudioOutput()
	if outputDevice == nil || outputDevice.IsNull() {
		return nil, errors.New("alto-falante não encontrado")
	}

	input := multimedia.NewQAudioSource6(inputDevice, format, parent)
	input.SetBufferSize(3200)
	output := multimedia.NewQAudioSink6(outputDevice, format, parent)
	output.SetBufferSize(3200)

	inIO := input.Start2()
	if inIO == nil {
		return nil, errors.New("formato de microfone não suportado")
	}
	outIO := output.Start2()
	if outIO == nil {
		input.Stop()
		return nil, errors.New("formato de alto-falante não suportado")
	}

	s := &audioSession{
		input:   input,
		output:  output,
		inIO:    inIO,
		outIO:   outIO,
		mic:     newMicSource(),
		speaker: &speakerBuffer{},
		call:    call,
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
	data := s.inIO.ReadWithMaxlen(4096)
	if len(data) < 4 {
		return
	}
	samples := make([]float32, len(data)/4)
	for i := range samples {
		bits := uint32(data[i*4]) | uint32(data[i*4+1])<<8 |
			uint32(data[i*4+2])<<16 | uint32(data[i*4+3])<<24
		samples[i] = math.Float32frombits(bits)
	}
	s.mic.push(samples)
}

func (s *audioSession) playout() {
	if s.stopped || s.outIO == nil {
		return
	}
	samples := s.speaker.pop(4096 / 4)
	if len(samples) == 0 {
		return
	}
	data := make([]byte, len(samples)*4)
	for i, sample := range samples {
		bits := math.Float32bits(sample)
		data[i*4] = byte(bits)
		data[i*4+1] = byte(bits >> 8)
		data[i*4+2] = byte(bits >> 16)
		data[i*4+3] = byte(bits >> 24)
	}
	s.outIO.Write2(data)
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
	s.player.Play(s.mic)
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
