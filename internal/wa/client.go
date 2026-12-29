// Package wa é o adaptador de WhatsApp (HyperMeow + meowcaller).
package wa

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"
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
	client    *whatsmeow.Client
	calls     *meowcaller.Client
	device    *store.Device
	handlerID uint32
}

func openContainer(ctx context.Context, cfg *config.Config, logger waLog.Logger) (*sqlstore.Container, error) {
	dsn := fmt.Sprintf("file:%s?_foreign_keys=on&_busy_timeout=5000&_cache_size=-1500&_mmap_size=0", cfg.WADB)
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
	handlerID := cli.AddEventHandler(func(raw any) {
		m.handleClientEvent(cli, raw)
	})
	calls := meowcaller.NewClient(cli)
	calls.OnIncomingCall(func(call *meowcaller.Call) {
		if !m.isCurrentClient(cli) {
			return
		}
		m.registerCall(call, "in", m.canonicalChatJID(call.Peer()))
	})

	m.mu.Lock()
	m.cs = &clientSet{client: cli, calls: calls, device: device, handlerID: handlerID}
	m.st.Paired = device.ID != nil
	if device.ID != nil {
		m.st.Phone = device.ID.User
	}
	m.st.PushName = device.PushName
	m.mu.Unlock()

	m.notify()
	return nil
}

func (m *Manager) isCurrentClient(cli *whatsmeow.Client) bool {
	m.mu.RLock()
	ok := m.cs != nil && m.cs.client == cli
	m.mu.RUnlock()
	return ok
}

var httpTuneOnce sync.Once

// tuneHTTPTransport aumenta os timeouts de conexão usados pelo whatsmeow.
func tuneHTTPTransport() {
	httpTuneOnce.Do(func() {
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
	})
}
