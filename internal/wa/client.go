// Package wa é o adaptador de WhatsApp (HyperMeow + meowcaller).
package wa

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/davitostes/zapgo/internal/config"
	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/store"
	"github.com/polymorfa/hypermeow/store/sqlstore"
	waLog "github.com/polymorfa/hypermeow/util/log"
	"github.com/purpshell/meowcaller"
)

// clientSet agrupa o cliente whatsmeow e a pilha de chamadas. Os dois precisam
// ser recriados juntos quando a sessão é descartada.
type clientSet struct {
	client *whatsmeow.Client
	calls  *meowcaller.Client
	device *store.Device
}

func openContainer(ctx context.Context, cfg *config.Config, logger waLog.Logger) (*sqlstore.Container, error) {
	dsn := fmt.Sprintf("file:%s?_foreign_keys=on&_busy_timeout=5000", cfg.WADB)
	container, err := sqlstore.New(ctx, "sqlite3", dsn, logger)
	if err != nil {
		return nil, fmt.Errorf("abrir sessão do WhatsApp: %w", err)
	}
	return container, nil
}

// buildClient carrega (ou cria) o dispositivo e monta o cliente whatsmeow.
// O meowcaller precisa ser criado antes de qualquer Connect.
func (m *Manager) buildClient(ctx context.Context) error {
	device, err := m.container.GetFirstDevice(ctx)
	if err != nil {
		return fmt.Errorf("carregar dispositivo: %w", err)
	}
	if device == nil {
		device = m.container.NewDevice()
	}

	cli := whatsmeow.NewClient(device, m.log)
	// Necessário para receber a lista completa de figurinhas favoritas na sincronização.
	cli.EmitStickerEventsOnFullSync = true
	// Timeouts maiores para redes instáveis (3G/4G ruim, Wi-Fi oscilando).
	tuneHTTPTransport()
	cli.SetProxy(http.ProxyFromEnvironment)
	cli.AddEventHandler(m.handleEvent)
	calls := meowcaller.NewClient(cli)
	calls.OnIncomingCall(func(call *meowcaller.Call) {
		m.registerCall(call, "in", normalizeJID(call.Peer()))
	})

	m.mu.Lock()
	m.cs = &clientSet{client: cli, calls: calls, device: device}
	m.st.Paired = device.ID != nil
	if device.ID != nil {
		m.st.Phone = device.ID.User
	}
	m.st.PushName = device.PushName
	m.mu.Unlock()

	m.notify()
	return nil
}

var httpTuned bool

// tuneHTTPTransport aumenta os timeouts de conexão usados pelo whatsmeow.
func tuneHTTPTransport() {
	if httpTuned {
		return
	}
	httpTuned = true

	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return
	}
	transport := base.Clone()
	transport.DialContext = (&net.Dialer{
		Timeout:   60 * time.Second,
		KeepAlive: 30 * time.Second,
	}).DialContext
	transport.TLSHandshakeTimeout = 30 * time.Second
	transport.ResponseHeaderTimeout = 60 * time.Second
	http.DefaultTransport = transport
}
