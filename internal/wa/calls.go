package wa

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/polymorfa/hypermeow/types"
	"github.com/purpshell/meowcaller"
)

// CallByID devolve a chamada ativa com o ID informado.
func (m *Manager) CallByID(callID string) *meowcaller.Call {
	m.callMu.Lock()
	defer m.callMu.Unlock()
	return m.calls[callID]
}

// StartCall inicia uma chamada de voz 1:1.
func (m *Manager) StartCall(ctx context.Context, chatJID string) (string, error) {
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || cs.calls == nil || !cs.client.IsConnected() {
		return "", errors.New("WhatsApp desconectado")
	}

	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return "", err
	}
	if jid.Server != types.DefaultUserServer || jid.User == "" {
		return "", errors.New("chamadas só estão disponíveis para contatos com número")
	}

	call, err := cs.calls.Call(ctx, jid.User)
	if err != nil {
		return "", fmt.Errorf("iniciar chamada: %w", err)
	}

	m.registerCall(call, "out", chatJID)
	return call.ID(), nil
}

// AnswerCall atende uma chamada recebida.
func (m *Manager) AnswerCall(callID string) error {
	call := m.CallByID(callID)
	if call == nil {
		return errors.New("chamada não encontrada")
	}
	if err := call.Answer(); err != nil {
		return fmt.Errorf("atender chamada: %w", err)
	}
	return nil
}

// RejectCall recusa uma chamada recebida.
func (m *Manager) RejectCall(callID string) error {
	call := m.CallByID(callID)
	if call == nil {
		return errors.New("chamada não encontrada")
	}
	if err := call.Reject(); err != nil {
		return err
	}
	m.callMu.Lock()
	if !m.callAnswered[callID] {
		m.callRejected[callID] = true
	}
	m.callMu.Unlock()
	return nil
}

// HangupCall encerra a chamada.
func (m *Manager) HangupCall(callID string) error {
	call := m.CallByID(callID)
	if call == nil {
		return errors.New("chamada não encontrada")
	}
	return call.Hangup()
}

// CallLog devolve o histórico de chamadas.
func (m *Manager) CallLog(limit int) ([]store.Call, error) {
	return m.db.ListCalls(limit)
}

func (m *Manager) registerCall(call *meowcaller.Call, direction, chatJID string) {
	if call == nil {
		return
	}
	id := call.ID()
	started := time.Now()
	media := "audio"
	if call.IsVideo() {
		media = "video"
	}

	m.callMu.Lock()
	if m.calls == nil {
		m.calls = map[string]*meowcaller.Call{}
		m.callChat = map[string]string{}
		m.callAnswered = map[string]bool{}
		m.callRejected = map[string]bool{}
		m.callStart = map[string]time.Time{}
	}
	m.calls[id] = call
	m.callChat[id] = chatJID
	m.callAnswered[id] = false
	m.callRejected[id] = false
	m.callStart[id] = started
	m.callMu.Unlock()

	status := "ringing"
	if direction == "out" {
		status = "calling"
	}
	_ = m.db.SaveCall(store.Call{
		ID:        id,
		PeerJID:   chatJID,
		Direction: direction,
		Media:     media,
		Status:    status,
		StartedAt: started.UnixMilli(),
	})

	call.OnStateChange(func(phase meowcaller.CallPhase) {
		// OnEnd é o emissor/gravador autoritativo do estado final.
		if phase == meowcaller.CallPhaseEnded {
			return
		}
		phaseName := callPhaseName(phase)
		if phase == meowcaller.CallPhaseActive {
			m.callMu.Lock()
			m.callAnswered[id] = true
			m.callStart[id] = time.Now()
			m.callMu.Unlock()
		}

		dbStatus := phaseName
		if phase == meowcaller.CallPhaseActive {
			dbStatus = "answered"
		}
		_ = m.db.SaveCall(store.Call{
			ID:        id,
			PeerJID:   chatJID,
			Direction: direction,
			Media:     media,
			Status:    dbStatus,
			StartedAt: started.UnixMilli(),
		})

		m.emit(Event{
			Type:       EventCallState,
			CallID:     id,
			PeerJID:    chatJID,
			ChatJID:    chatJID,
			CallPhase:  phaseName,
			CallStatus: dbStatus,
		})
	})

	call.OnEnd(func(reason string) {
		ended := time.Now()

		m.callMu.Lock()
		answered := m.callAnswered[id]
		rejected := m.callRejected[id]
		activeAt := m.callStart[id]
		delete(m.calls, id)
		delete(m.callChat, id)
		delete(m.callAnswered, id)
		delete(m.callRejected, id)
		delete(m.callStart, id)
		m.callMu.Unlock()

		status := "missed"
		switch {
		case answered:
			status = "ended"
		case rejected:
			status = "rejected"
		case direction == "out":
			status = "cancelled"
		}
		var duration int64
		if answered && !activeAt.IsZero() {
			duration = ended.Sub(activeAt).Milliseconds()
			if duration < 0 {
				duration = 0
			}
		}

		_ = m.db.UpdateCall(id, status, ended.UnixMilli(), duration)
		m.emit(Event{
			Type:       EventCallState,
			CallID:     id,
			PeerJID:    chatJID,
			ChatJID:    chatJID,
			CallPhase:  "ended",
			CallStatus: status,
			Label:      reason,
		})
	})

	if direction == "in" {
		m.emit(Event{
			Type:      EventIncomingCall,
			CallID:    id,
			PeerJID:   chatJID,
			ChatJID:   chatJID,
			CallPhase: "ringing",
			CallVideo: call.IsVideo(),
		})
	}
}

func callPhaseName(phase meowcaller.CallPhase) string {
	switch phase {
	case meowcaller.CallPhaseCalling:
		return "calling"
	case meowcaller.CallPhaseRinging:
		return "ringing"
	case meowcaller.CallPhaseConnecting:
		return "connecting"
	case meowcaller.CallPhaseActive:
		return "active"
	case meowcaller.CallPhaseEnded:
		return "ended"
	case meowcaller.CallPhaseWaitingRoom:
		return "waiting"
	default:
		return "idle"
	}
}
