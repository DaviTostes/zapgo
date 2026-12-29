package wa

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/davitostes/zapgo/internal/config"
	"github.com/davitostes/zapgo/internal/memtrim"
	"github.com/davitostes/zapgo/internal/store"
	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waCompanionReg"
	wastore "github.com/polymorfa/hypermeow/store"
	"github.com/polymorfa/hypermeow/store/sqlstore"
	waLog "github.com/polymorfa/hypermeow/util/log"
	"github.com/purpshell/meowcaller"
)

// Status é o estado exposto para a interface.
type Status struct {
	Paired      bool      `json:"paired"`
	Connected   bool      `json:"connected"`
	Phone       string    `json:"phone,omitempty"`
	PushName    string    `json:"push_name,omitempty"`
	QR          string    `json:"qr,omitempty"`
	QRExpiresAt time.Time `json:"qr_expires_at,omitempty"`
	LastError   string    `json:"last_error,omitempty"`
}

// Manager controla o ciclo de vida da sessão do WhatsApp.
type Manager struct {
	cfg       *config.Config
	db        *store.DB
	log       waLog.Logger
	container *sqlstore.Container

	mu       sync.RWMutex
	cs       *clientSet
	st       Status
	onChange func(Status)
	onEvent  func(Event)
	root     context.Context

	activeChat     string
	uiVisible      bool
	qrStop         context.CancelFunc
	qrActive       bool
	connecting     bool
	retryScheduled bool
	retryStep      int

	mediaSem           chan struct{}
	mediaMu            sync.Mutex
	inflightMedia      map[string]*mediaInflight
	mediaRetryAt       map[string]time.Time
	videoThumbInflight map[string]bool

	callMu       sync.Mutex
	calls        map[string]*meowcaller.Call
	callChat     map[string]string
	callAnswered map[string]bool
	callRejected map[string]bool
	callStart    map[string]time.Time

	avatarSem      chan struct{}
	avatarMu       sync.Mutex
	avatarInflight map[string]bool
	avatarTried    map[string]time.Time

	directoryMu      sync.Mutex
	directoryRunning bool

	mergeMu      sync.Mutex
	mergeAt      time.Time
	mergeRunning bool

	historyMu sync.Mutex
	pollMu    sync.Mutex

	groupRefreshMu sync.Mutex
	groupRefreshAt map[string]time.Time

	stickerSyncMu   sync.Mutex
	stickerSyncing  atomic.Bool
	stickerSem      chan struct{}
	stickerMu       sync.Mutex
	stickerInflight map[string]chan struct{}

	linkSem chan struct{}

	contactCacheMu   sync.RWMutex
	contactNameCache map[string]cachedContactName
	userPartCache    map[string]cachedContactName
	mentionCandCache map[string]cachedMentionCands
}

type cachedContactName struct {
	name string
	at   time.Time
}

type cachedMentionCands struct {
	list []string
	at   time.Time
}

const contactCacheTTL = 60 * time.Second

func (m *Manager) invalidateContactCache() {
	m.contactCacheMu.Lock()
	clear(m.contactNameCache)
	clear(m.userPartCache)
	clear(m.mentionCandCache)
	m.contactCacheMu.Unlock()
}

type mediaInflight struct {
	done  chan struct{}
	media store.Media
	err   error
}

// NewManager abre a sessão e monta o cliente. A conexão só começa em Start.
func NewManager(ctx context.Context, cfg *config.Config, db *store.DB) (*Manager, error) {
	logger := waLog.Stdout("WhatsApp", "WARN", true)
	container, err := openContainer(ctx, cfg, logger)
	if err != nil {
		return nil, err
	}

	m := &Manager{
		cfg:             cfg,
		db:              db,
		log:             logger,
		container:       container,
		root:            ctx,
		mediaSem:        make(chan struct{}, 3),
		inflightMedia:   map[string]*mediaInflight{},
		mediaRetryAt:    map[string]time.Time{},
		calls:           map[string]*meowcaller.Call{},
		callChat:        map[string]string{},
		callAnswered:    map[string]bool{},
		callRejected:    map[string]bool{},
		callStart:       map[string]time.Time{},
		avatarSem:       make(chan struct{}, 2),
		avatarInflight:  map[string]bool{},
		avatarTried:     map[string]time.Time{},
		groupRefreshAt:  map[string]time.Time{},
		stickerSem:      make(chan struct{}, 4),
		stickerInflight: map[string]chan struct{}{},
		linkSem:         make(chan struct{}, 3),
	}
	m.applyDeviceName()
	if err := m.buildClient(ctx); err != nil {
		_ = container.Close()
		return nil, err
	}
	go m.mergeDuplicateChats()
	go m.expirationLoop()
	return m, nil
}

// ShrinkMemory libera páginas ociosas do cache SQLite e devolve blocos livres ao kernel.
func (m *Manager) ShrinkMemory() {
	if m == nil {
		return
	}
	if m.db != nil {
		m.db.ShrinkMemory()
	}
	memtrim.TrimC()
}

// expirationLoop limpa mensagens temporárias expiradas e faz trim periódico do heap.
func (m *Manager) expirationLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	ticks := 0
	for {
		select {
		case <-m.root.Done():
			return
		case <-ticker.C:
			ticks++
			if n, err := m.db.DeleteExpiredMessages(time.Now().UnixMilli()); err == nil && n > 0 {
				m.emit(Event{Type: EventRefresh})
			}
			if ticks%2 == 0 {
				m.ShrinkMemory()
			}
		}
	}
}

// DeviceName devolve o nome exibido em "Dispositivos conectados" ao parear.
func (m *Manager) DeviceName() string {
	name, err := m.db.GetSetting("device.name")
	if err != nil || strings.TrimSpace(name) == "" {
		return "ZapGo"
	}
	return strings.TrimSpace(name)
}

// SetDeviceName define o nome usado em novos pareamentos.
func (m *Manager) SetDeviceName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "ZapGo"
	}
	if err := m.db.SetSetting("device.name", name); err != nil {
		return err
	}
	wastore.SetOSInfo(name, [3]uint32{1, 0, 0})
	return nil
}

func (m *Manager) applyDeviceName() {
	wastore.SetOSInfo(m.DeviceName(), [3]uint32{1, 0, 0})
	wastore.DeviceProps.PlatformType = waCompanionReg.DeviceProps_DESKTOP.Enum()
}

// SetOnChange registra o observador de status. O callback pode ser chamado de
// qualquer goroutine; a UI deve agendar no thread do Qt.
func (m *Manager) SetOnChange(fn func(Status)) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
	if fn != nil {
		fn(m.Status())
	}
}

// SetOnEvent registra o observador de eventos (mensagens, recibos, presença).
func (m *Manager) SetOnEvent(fn func(Event)) {
	m.mu.Lock()
	m.onEvent = fn
	m.mu.Unlock()
}

func (m *Manager) emit(ev Event) {
	m.mu.RLock()
	fn := m.onEvent
	m.mu.RUnlock()
	if fn != nil {
		fn(ev)
	}
}

// NameForUserPart resolve o nome de um número (usado para menções antigas), com cache em memória.
func (m *Manager) NameForUserPart(part string) string {
	if part == "" || m.db == nil {
		return ""
	}
	now := time.Now()
	m.contactCacheMu.RLock()
	if entry, ok := m.userPartCache[part]; ok && now.Sub(entry.at) < contactCacheTTL {
		m.contactCacheMu.RUnlock()
		return entry.name
	}
	m.contactCacheMu.RUnlock()

	name, _ := m.db.ContactNameByUserPart(part)
	clean := sanitizeName(name)
	if clean == "" {
		m.mu.RLock()
		cs := m.cs
		m.mu.RUnlock()
		if cs != nil && cs.client != nil && cs.client.Store != nil {
			if (cs.client.Store.ID != nil && cs.client.Store.ID.User == part) ||
				(!cs.client.Store.LID.IsEmpty() && cs.client.Store.LID.User == part) {
				clean = "Você"
			}
		}
	}

	m.contactCacheMu.Lock()
	if m.userPartCache == nil {
		m.userPartCache = map[string]cachedContactName{}
	} else if len(m.userPartCache) > 2000 {
		clear(m.userPartCache)
	}
	m.userPartCache[part] = cachedContactName{name: clean, at: now}
	m.contactCacheMu.Unlock()
	return clean
}

// MentionCandidates devolve as formas do usuário (JID, LID, telefone) para casar
// com o texto "@número" das menções, com cache em memória.
func (m *Manager) MentionCandidates(jid string) []string {
	if jid == "" {
		return nil
	}
	now := time.Now()
	m.contactCacheMu.RLock()
	if entry, ok := m.mentionCandCache[jid]; ok && now.Sub(entry.at) < contactCacheTTL {
		m.contactCacheMu.RUnlock()
		return entry.list
	}
	m.contactCacheMu.RUnlock()

	base := jid
	if i := strings.IndexByte(base, '@'); i > 0 {
		base = base[:i]
	}
	out := []string{base}
	seen := map[string]bool{base: true}
	add := func(value string) {
		if value == "" {
			return
		}
		if i := strings.IndexByte(value, '@'); i > 0 {
			value = value[:i]
		}
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		out = append(out, value)
	}
	if m.db != nil {
		if lid, phone, err := m.db.ContactAliases(jid); err == nil {
			add(lid)
			add(phone)
		}
	}

	m.contactCacheMu.Lock()
	if m.mentionCandCache == nil {
		m.mentionCandCache = map[string]cachedMentionCands{}
	} else if len(m.mentionCandCache) > 2000 {
		clear(m.mentionCandCache)
	}
	m.mentionCandCache[jid] = cachedMentionCands{list: out, at: now}
	m.contactCacheMu.Unlock()
	return out
}

// MentionsFor devolve os JIDs mencionados em várias mensagens.
func (m *Manager) MentionsFor(ids []string) (map[string][]string, error) {
	return m.db.MentionsForMessages(ids)
}

// Receipts devolve as confirmações individuais de uma mensagem.
func (m *Manager) Receipts(messageID string) ([]store.Receipt, error) {
	return m.db.ReceiptsFor(messageID)
}

// SetUIVisible informa se a janela está realmente visível. Mensagens recebidas
// com a janela oculta na bandeja contam como não lidas.
func (m *Manager) SetUIVisible(visible bool) {
	m.mu.Lock()
	m.uiVisible = visible
	m.mu.Unlock()
}

// UIVisible devolve se a janela está visível.
func (m *Manager) UIVisible() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.uiVisible
}

// Retry tenta conectar de novo (ou reabrir o QR, se ainda não estiver pareado).
func (m *Manager) Retry() error {
	if m.Status().Paired {
		return m.Connect()
	}
	return m.StartPairing()
}

// Status devolve uma cópia do estado atual.
func (m *Manager) Status() Status {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.st
}

// Start conecta uma sessão existente ou abre o fluxo de QR.
func (m *Manager) Start() error {
	if m.Status().Paired {
		return m.Connect()
	}
	return m.StartPairing()
}

// StartPairing abre o canal de QR e conecta. É seguro chamar mais de uma vez.
func (m *Manager) StartPairing() error {
	m.mu.Lock()
	if m.qrActive {
		m.mu.Unlock()
		return nil
	}
	cs := m.cs
	if cs == nil {
		m.mu.Unlock()
		return errors.New("cliente do WhatsApp indisponível")
	}
	if cs.device != nil && cs.device.ID != nil {
		m.mu.Unlock()
		return m.Connect()
	}

	ctx, cancel := context.WithCancel(m.root)
	m.qrStop = cancel
	m.qrActive = true
	m.mu.Unlock()

	if cs.client.IsConnected() {
		cs.client.Disconnect()
	}

	qrChan, err := cs.client.GetQRChannel(ctx)
	if err != nil {
		m.finishQR()
		m.log.Warnf("abrir canal de QR: %v", err)
		m.setError(fmt.Errorf("Sem conexão com o WhatsApp. Verifique sua internet — tentando de novo…"))
		m.schedulePairingRetry()
		return err
	}

	if err := cs.client.Connect(); err != nil {
		m.finishQR()
		m.log.Warnf("conectar: %v", err)
		m.setError(fmt.Errorf("Sem conexão com o WhatsApp. Verifique sua internet — tentando de novo…"))
		m.schedulePairingRetry()
		return err
	}

	go m.consumeQR(ctx, qrChan)
	return nil
}

// Connect conecta uma sessão já pareada.
func (m *Manager) Connect() error {
	m.mu.Lock()
	if m.connecting {
		m.mu.Unlock()
		return nil
	}
	cs := m.cs
	m.connecting = true
	m.mu.Unlock()

	if cs == nil || cs.client == nil {
		m.mu.Lock()
		m.connecting = false
		m.mu.Unlock()
		return errors.New("cliente do WhatsApp indisponível")
	}
	if cs.client.IsConnected() {
		m.mu.Lock()
		m.connecting = false
		m.mu.Unlock()
		return nil
	}

	if err := cs.client.Connect(); err != nil {
		m.mu.Lock()
		m.connecting = false
		m.mu.Unlock()
		m.setError(fmt.Errorf("conectar: %w", err))
		return err
	}
	return nil
}

// PairPhone gera um código de 8 dígitos para parear sem QR.
func (m *Manager) PairPhone(ctx context.Context, rawPhone string) (string, error) {
	phone := digitsOnly(rawPhone)
	if len(phone) < 8 {
		return "", errors.New("informe o número com DDI e DDD")
	}

	deadline := time.Now().Add(20 * time.Second)
	for m.Status().QR == "" {
		if time.Now().After(deadline) {
			return "", errors.New("a conexão ainda não está pronta para gerar o código")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil {
		return "", errors.New("cliente do WhatsApp indisponível")
	}

	code, err := cs.client.PairPhone(ctx, phone, true, whatsmeow.PairClientChrome, m.DeviceName())
	if err != nil {
		return "", fmt.Errorf("gerar código de pareamento: %w", err)
	}
	return code, nil
}

// Unlink desvincula o dispositivo e volta para o fluxo de QR.
func (m *Manager) Unlink(ctx context.Context) error {
	m.mu.Lock()
	cs := m.cs
	stop := m.qrStop
	m.cs = nil
	m.qrStop = nil
	m.qrActive = false
	m.connecting = false
	m.activeChat = ""
	m.retryScheduled = false
	m.retryStep = 0
	m.st = Status{}
	m.mu.Unlock()

	if stop != nil {
		stop()
	}

	m.callMu.Lock()
	activeCalls := make([]*meowcaller.Call, 0, len(m.calls))
	for _, c := range m.calls {
		if c != nil {
			activeCalls = append(activeCalls, c)
		}
	}
	m.calls = map[string]*meowcaller.Call{}
	m.callChat = map[string]string{}
	m.callAnswered = map[string]bool{}
	m.callRejected = map[string]bool{}
	m.callStart = map[string]time.Time{}
	m.callMu.Unlock()
	for _, c := range activeCalls {
		_ = c.Hangup()
	}

	if cs != nil {
		if cs.handlerID != 0 {
			cs.client.RemoveEventHandler(cs.handlerID)
		}
		if cs.device != nil && cs.device.ID != nil {
			_ = cs.client.Logout(ctx)
			_ = cs.device.Delete(ctx)
		}
		cs.client.Disconnect()
	}
	m.notify()

	if err := m.buildClient(ctx); err != nil {
		return err
	}
	return m.StartPairing()
}

// Disconnect fecha o socket mantendo a sessão salva.
func (m *Manager) Disconnect() {
	m.mu.Lock()
	cs := m.cs
	m.mu.Unlock()
	if cs != nil {
		cs.client.Disconnect()
	}
}

// Close encerra a conexão e libera a sessão do WhatsApp.
func (m *Manager) Close() {
	m.mu.Lock()
	if m.qrStop != nil {
		m.qrStop()
		m.qrStop = nil
	}
	cs := m.cs
	m.mu.Unlock()

	if cs != nil {
		cs.client.Disconnect()
	}
	if m.container != nil {
		_ = m.container.Close()
	}
}

func (m *Manager) consumeQR(ctx context.Context, ch <-chan whatsmeow.QRChannelItem) {
	defer m.finishQR()

	for {
		select {
		case <-ctx.Done():
			return
		case item, ok := <-ch:
			if !ok {
				return
			}

			switch item.Event {
			case whatsmeow.QRChannelEventCode:
				m.mu.Lock()
				m.retryStep = 0
				m.mu.Unlock()
				m.update(func(st *Status) {
					st.QR = item.Code
					st.QRExpiresAt = time.Now().Add(item.Timeout)
					st.LastError = ""
				})

			case whatsmeow.QRChannelSuccess.Event:
				m.mu.RLock()
				cs := m.cs
				m.mu.RUnlock()
				var phone, pushName string
				if cs != nil && cs.device != nil {
					pushName = cs.device.PushName
					if cs.device.ID != nil {
						phone = cs.device.ID.User
					}
				}
				m.update(func(st *Status) {
					st.QR = ""
					st.QRExpiresAt = time.Time{}
					st.Paired = true
					st.Phone = phone
					st.PushName = pushName
				})

			case whatsmeow.QRChannelTimeout.Event:
				m.update(func(st *Status) {
					st.QR = ""
					st.QRExpiresAt = time.Time{}
					st.LastError = "o QR expirou; gerando um novo"
				})
				m.schedulePairingRetry()

			case whatsmeow.QRChannelEventError:
				m.update(func(st *Status) {
					st.QR = ""
					st.QRExpiresAt = time.Time{}
					st.LastError = fmt.Sprintf("pareamento: %v", item.Error)
				})
				m.schedulePairingRetry()

			default:
				// QRChannelErrUnexpectedEvent, QRChannelClientOutdated, etc.
				m.update(func(st *Status) {
					st.QR = ""
					st.QRExpiresAt = time.Time{}
					st.LastError = fmt.Sprintf("pareamento: %s", item.Event)
				})
				m.schedulePairingRetry()
			}
		}
	}
}

// schedulePairingRetry tenta reabrir o pareamento depois de falhas de rede.
func (m *Manager) schedulePairingRetry() {
	m.mu.Lock()
	if m.retryScheduled || m.st.Paired {
		m.mu.Unlock()
		return
	}
	m.retryScheduled = true
	delays := []time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second, 60 * time.Second}
	step := m.retryStep
	if step >= len(delays) {
		step = len(delays) - 1
	}
	delay := delays[step]
	m.retryStep++
	ctx := m.root
	m.mu.Unlock()

	go func() {
		select {
		case <-ctx.Done():
			m.mu.Lock()
			m.retryScheduled = false
			m.mu.Unlock()
			return
		case <-time.After(delay):
		}

		m.mu.Lock()
		m.retryScheduled = false
		paired := m.st.Paired
		qrActive := m.qrActive
		m.mu.Unlock()

		if paired {
			_ = m.Connect()
			return
		}
		if !qrActive {
			_ = m.StartPairing()
		}
	}()
}

func (m *Manager) finishQR() {
	m.mu.Lock()
	stop := m.qrStop
	m.qrActive = false
	m.qrStop = nil
	m.mu.Unlock()
	if stop != nil {
		stop()
	}
}

func (m *Manager) rootDone() <-chan struct{} {
	if m.root != nil {
		return m.root.Done()
	}
	return nil
}

func (m *Manager) setError(err error) {
	if err == nil {
		return
	}
	m.update(func(st *Status) {
		st.LastError = err.Error()
	})
}

func (m *Manager) update(fn func(*Status)) {
	m.mu.Lock()
	fn(&m.st)
	st := m.st
	cb := m.onChange
	m.mu.Unlock()

	if cb != nil {
		cb(st)
	}
}

func (m *Manager) notify() {
	m.mu.RLock()
	cb := m.onChange
	st := m.st
	m.mu.RUnlock()

	if cb != nil {
		cb(st)
	}
}

func digitsOnly(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
