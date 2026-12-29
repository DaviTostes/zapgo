# ZapGo

Cliente desktop de WhatsApp construído com Go, Qt 6 e whatsmeow.

- UI nativa em **Qt 6 Widgets** via [MIQT](https://github.com/mappu/miqt)
- WhatsApp via [HyperMeow](https://github.com/polymorfa/hypermeow)
- Chamadas de voz via [meowcaller](https://github.com/purpshell/meowcaller)
- Banco local em SQLite (WAL + FTS5)

## Status

**M0 — Fundação**

- [x] Janela Qt, tema escuro, bandeja do sistema
- [x] SQLite com migrations, FTS5 e tabelas do app
- [x] Sessão do WhatsApp (sqlstore), cliente e meowcaller
- [x] Pareamento por QR code e por código de 8 dígitos
- [x] Persistência da sessão, reconexão e desvínculo

**M1 — Conversas**

- [x] Importação do histórico (`HistorySync`) em lotes, com progresso
- [x] Lista de conversas com busca local, não lidas, fixadas e horário
- [x] Mensagens com bolhas, autor em grupos e rolagem
- [x] Envio e recebimento de texto em tempo real
- [x] Recibos de entrega/leitura (ticks)
- [x] Presença ("online", "visto por último") e "digitando…"
- [x] Marcação de conversa lida ao abrir
- [x] Paginação de mensagens anteriores

**M2 — Mídia**

- [x] Imagem, vídeo, áudio/voz, documento e figurinha
- [x] Download sob demanda com barra de ações e cache local
- [x] Miniaturas embutidas e geração com ffmpeg
- [x] Repetição automática de download e pedido de reenvio (`media retry`)
- [x] Envio com legenda, anexo e arrastar/soltar
- [x] Gravação de voz (ffmpeg + PulseAudio/PipeWire)
- [x] Visualizador de imagem, player de vídeo e abertura de documentos
- [x] Reprodução de áudio dentro da conversa
- [x] Figurinhas favoritas sincronizadas do celular (envio e seletor em grade)

**M3 — Interações**

- [x] Responder com citação
- [x] Reações (enviar, receber e remover)
- [x] Editar e apagar para todos
- [x] Copiar texto e favoritar mensagem
- [x] Busca global e por conversa (FTS5) com Ctrl+K
- [x] Filtros: todas, não lidas e grupos
- [x] Formatação do WhatsApp (*negrito*, _itálico_, ~riscado~, `mono`)
- [x] Fixar, silenciar e arquivar conversa
- [x] Rascunhos por conversa
- [x] Notificações nativas com clique para abrir a conversa
- [x] Prévia de links (recebida e enviada) com cartão clicável
- [x] Enquetes: criar, votar e ver contagem
- [x] Menções exibidas com nomes e envio de menção real em grupos
- [x] Arquivadas (ver/desarquivar), marcar como não lida e limpar conversa
- [x] Indicador de mensagem editada e divisor de não lidas
- [x] Rolagem carrega mensagens antigas automaticamente ao chegar no topo

**M4 — Grupos e extras**

- [x] Criar grupo
- [x] Informações do grupo, participantes, link de convite
- [x] Adicionar/remover participantes e sair do grupo
- [x] Bloquear contato
- [x] Mensagens temporárias (24h, 7d, 90d)
- [x] Mídia de visualização única (download e abertura)
- [x] Enquetes interativas (criar, votar, apuração)
- [x] Avatares de contato/grupo

**M5 — Chamadas**

- [x] Chamada de voz 1:1 (receber, atender, recusar, desligar)
- [x] Mudo e timer de chamada
- [x] Pipeline de áudio Qt + meowcaller (16 kHz mono float32)
- [x] Histórico de chamadas
- [ ] Vídeo em chamadas
- [ ] Chamadas em grupo

**Aparência**

- [x] 30 temas: Aurora, Obsidian, Emerald, Midnight, Sakura, Nord, Dracula, Gruvbox, Oceano, Grafite, Vinho, Solar, Âmbar, Floresta, Neon, Café, Vulcão, Noite, Musgo, Vapor, Daylight, Rosé, Latte, Menta, Areia, Céu, Lavanda, Gelo, Pêssego e Papel (os dez últimos claros)
- [x] Troca de tema ao vivo pelo ⚙ em "Mensagens"
- [x] Ícone da bandeja do sistema com 12 opções e imagem personalizada
- [x] Wallpaper com imagem do usuário, recorte cover e overlay ajustável
- [x] Bolhas com gradiente, chips de filtro, avatares redondos e ícones recoloridos
- [x] Formatação do WhatsApp e links com a cor do tema
- [x] Nomes salvos de contatos (inclusive aliases LID/telefone) e fotos de contatos/grupos

**M6 — Polimento**

- [x] Exportar backup do banco (`VACUUM INTO`)
- [x] Atalho Ctrl+K para busca
- [x] Botões da interface em ícones
- [x] Data separators (Hoje/Ontem)
- [x] Aparência: temas e wallpaper
- [x] Empacotamento (`make dist`) e instalação (`make install`)
- [x] Ícone e arquivo `.desktop`
- [x] Documentação e testes
- [ ] Tema claro
- [ ] UI bilíngue (pt-BR/en)

## Requisitos

- Go 1.27+
- Qt 6.12 (`qt6-base`, `qt6-multimedia`, `qt6-svg`, `qt6-tools`, `qt6-wayland`)
- `gcc`, `pkg-config`
- `ffmpeg`/`ffprobe`
- PipeWire ou PulseAudio (voz e chamadas)
- Uma conta de WhatsApp (preferencialmente secundária)

## Build

```bash
make build     # gera ./zapgo
make run       # desenvolvimento
make test      # testes Go
make smoke     # smoke test headless
make dist      # binário otimizado + .desktop + ícone em dist/
make install   # instala em ~/.local
```

A build tag `sqlite_fts5` é obrigatória (Makefile já aplica).

## Aparência

Clique no **⚙** ao lado de "Mensagens" para abrir a aparência:

- escolha entre 30 temas (incluindo os claros Daylight, Rosé, Latte, Menta, Areia, Céu, Lavanda, Gelo, Pêssego e Papel);
- troque o ícone da bandeja do sistema entre 12 estilos ou use uma imagem sua;
- selecione qualquer imagem de wallpaper;
- ajuste o escurecimento com o slider.

O tema, o ícone da bandeja e o wallpaper são aplicados na hora e ficam salvos
em `app.db`.

## Uso

1. Abra o ZapGo e escaneie o QR (ou use o código de 8 dígitos).
2. Aguarde o histórico inicial.
3. Clique numa conversa para abrir.
4. **Clipe** envia arquivos; **emoji** abre a paleta; **imagem** envia fotos; **microfone** grava voz.
5. `Ctrl+V` cola a imagem da área de transferência (o texto do campo vira legenda);
   também funciona copiar uma imagem no gerenciador de arquivos e colar.
6. **Ligar** inicia uma chamada de voz 1:1.
7. **Chamadas** abre o histórico; **Backup** exporta o banco.
8. `Ctrl+K` busca em todas as mensagens.
9. O **⚙** em "Mensagens" abre temas, ícone da bandeja e wallpaper.
10. O menu `⋯` do cabeçalho traz informações do grupo, bloqueio, mensagens
   temporárias e busca na conversa. O `⋯` da bolha traz responder, reagir,
   editar/apagar, copiar e favoritar.

## Dados

```
~/.local/share/zapgo/
├── app.db     # chats, mensagens, chamadas, configurações
├── wa.db      # sessão do WhatsApp
├── media/     # mídia baixada (files/, thumbs/, links/, stickers/, avatars/)
└── logs/
```

`ZAPGO_DATA_DIR` sobrescreve o diretório de dados.

## Desenvolvimento de UI

`ZAPGO_PREVIEW=1` abre direto no workspace, sem conectar ao WhatsApp, usando
os dados já presentes em `app.db`. Combine com
`ZAPGO_SMOKE=1 ZAPGO_SMOKE_SHOT=/tmp/shot.png` para capturar a janela.

## Limitações conhecidas

- **Chamadas**: apenas áudio 1:1. Vídeo e grupo ainda não; sem cancelamento
  de eco (use headset).
- **Grupos**: sem edição de nome/tema/foto nem promoção/rebaixamento de admins.
- **Mídia**: vídeos não-MP4 são convertidos com ffmpeg antes do envio.
- **i18n**: pendente (UI em pt-BR).
- **Recibos de leitura de grupo**: só o contador local é zerado.
- **Histórico**: apenas o que o celular envia no `HistorySync` e o que é
  compartilhado por quem adiciona você a um grupo.
- **Prévia de links**: o envio busca OpenGraph do site (pode falhar em páginas
  com bloqueio/blur); desative em Aparência se quiser enviar só o texto.
- **Ainda não implementado**: Status/Stories, Canais/Comunidades completos,
  vídeo/chamadas em grupo, edição de perfil/contatos, seleção múltipla,
  envio de localização/contato/GIF e restauração de backup.

## Aviso

Este é um cliente **não oficial** da API do WhatsApp. O uso pode violar os
termos da Meta e resultar em banimento da conta. Use com uma conta secundária
durante o desenvolvimento.
