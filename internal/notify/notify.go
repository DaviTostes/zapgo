// Package notify envia notificações desktop via org.freedesktop.Notifications.
package notify

import (
	"context"
	"errors"
	"html"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	busName    = "org.freedesktop.Notifications"
	objectPath = "/org/freedesktop/Notifications"
	iface      = "org.freedesktop.Notifications"
)

// Notifier envia notificações nativas que empilham e suportam clique.
type Notifier struct {
	conn *dbus.Conn
	obj  dbus.BusObject

	mu         sync.Mutex
	known      map[uint32]bool
	earlyClick map[uint32]bool
	earlyClose map[uint32]bool
	onClick    func(id uint32)
	onClose    func(id uint32)
	closed     bool
}

// New conecta ao barramento da sessão em uma conexão própria. Retorna nil se indisponível.
func New() *Notifier {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil
	}
	n := &Notifier{
		conn:       conn,
		obj:        conn.Object(busName, dbus.ObjectPath(objectPath)),
		known:      map[uint32]bool{},
		earlyClick: map[uint32]bool{},
		earlyClose: map[uint32]bool{},
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchInterface(iface),
		dbus.WithMatchMember("ActionInvoked"),
	); err != nil {
		_ = conn.Close()
		return nil
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchInterface(iface),
		dbus.WithMatchMember("NotificationClosed"),
	); err != nil {
		_ = conn.Close()
		return nil
	}
	ch := make(chan *dbus.Signal, 32)
	// Registra o canal sincronamente antes de retornar para evitar perda de sinais
	// ou vazamento da goroutine caso Stop() aconteça logo após New().
	conn.Signal(ch)
	go n.listen(ch)
	return n
}

// SetOnClick define o callback quando a notificação é clicada.
func (n *Notifier) SetOnClick(fn func(id uint32)) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.onClick = fn
	n.mu.Unlock()
}

// SetOnClose define o callback quando uma notificação é fechada/expirada.
func (n *Notifier) SetOnClose(fn func(id uint32)) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.onClose = fn
	n.mu.Unlock()
}

// Show exibe uma notificação e devolve o ID criado.
func (n *Notifier) Show(title, body, chatJID string) (uint32, error) {
	if n == nil {
		return 0, errors.New("notificação indisponível")
	}
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return 0, errors.New("notificador encerrado")
	}
	n.mu.Unlock()

	hints := map[string]dbus.Variant{
		"desktop-entry": dbus.MakeVariant("zapgo"),
		"urgency":       dbus.MakeVariant(byte(1)),
		"category":      dbus.MakeVariant("im.received"),
	}
	if chatJID != "" {
		hints["x-zapgo-chat"] = dbus.MakeVariant(chatJID)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var id uint32
	err := n.obj.CallWithContext(ctx, iface+".Notify", 0,
		"ZapGo",                      // app name
		uint32(0),                    // replaces_id: 0 = nova notificação (empilha)
		"zapgo",                      // app icon
		title,                        // summary
		html.EscapeString(body),      // body escapado para daemons com body-markup
		[]string{"default", "Abrir"}, // actions
		hints,
		int32(8000), // expire timeout ms
	).Store(&id)
	if err != nil {
		return 0, err
	}

	var lateClick, lateClose func(uint32)
	n.mu.Lock()
	switch {
	case n.earlyClick[id]:
		delete(n.earlyClick, id)
		delete(n.earlyClose, id)
		lateClick = n.onClick
	case n.earlyClose[id]:
		delete(n.earlyClose, id)
		lateClose = n.onClose
	default:
		n.known[id] = true
	}
	n.mu.Unlock()

	if lateClick != nil {
		go lateClick(id)
	} else if lateClose != nil {
		go lateClose(id)
	}
	return id, nil
}

// Close remove uma notificação exibida.
func (n *Notifier) Close(id uint32) {
	if n == nil {
		return
	}
	n.mu.Lock()
	closed := n.closed
	delete(n.known, id)
	n.mu.Unlock()
	if closed {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = n.obj.CallWithContext(ctx, iface+".CloseNotification", 0, id).Err
}

func (n *Notifier) listen(ch <-chan *dbus.Signal) {
	for signal := range ch {
		if signal == nil || len(signal.Body) < 2 {
			continue
		}
		id, ok := signal.Body[0].(uint32)
		if !ok {
			continue
		}

		switch signal.Name {
		case iface + ".ActionInvoked":
			n.mu.Lock()
			known := n.known[id]
			cb := n.onClick
			delete(n.known, id)
			if !known && len(n.earlyClick) < 64 {
				n.earlyClick[id] = true
			}
			n.mu.Unlock()
			if known && cb != nil {
				cb(id)
			}
		case iface + ".NotificationClosed":
			n.mu.Lock()
			known := n.known[id]
			cb := n.onClose
			delete(n.known, id)
			if !known && len(n.earlyClose) < 64 {
				n.earlyClose[id] = true
			}
			n.mu.Unlock()
			if known && cb != nil {
				cb(id)
			}
		}
	}
}

// Stop encerra a conexão com o barramento.
func (n *Notifier) Stop() {
	if n == nil {
		return
	}
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	n.closed = true
	n.mu.Unlock()
	_ = n.conn.Close()
}
