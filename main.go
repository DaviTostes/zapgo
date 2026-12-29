package main

import (
	"context"
	"log"
	"os"
	"runtime"
	"runtime/debug"

	"github.com/davitostes/zapgo/internal/config"
	"github.com/davitostes/zapgo/internal/memtrim"
	"github.com/davitostes/zapgo/internal/singleinstance"
	"github.com/davitostes/zapgo/internal/store"
	"github.com/davitostes/zapgo/internal/ui"
	"github.com/davitostes/zapgo/internal/wa"
)

func main() {
	// Ajusta o alocador C e o GC antes de abrir bancos/threads para manter o RSS baixo.
	memtrim.Init()
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(40)
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(64 << 20)
	}

	// Qt exige que a UI rode na thread principal do processo.
	runtime.LockOSThread()

	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("zapgo: ")

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("configuração: %v", err)
	}

	// Só uma instância por banco de dados. A segunda tentativa avisa a que já
	// está aberta para trazer a janela para frente e encerra.
	lock, primary := singleinstance.Acquire(singleinstance.NameFor(cfg.AppDB))
	if !primary {
		return
	}
	defer lock.Close()

	db, err := store.Open(cfg.AppDB)
	if err != nil {
		log.Fatalf("banco do app: %v", err)
	}
	defer func() { _ = db.Close() }()

	ctx, cancel := context.WithCancel(context.Background())

	mgr, err := wa.NewManager(ctx, cfg, db)
	if err != nil {
		cancel()
		log.Fatalf("whatsapp: %v", err)
	}
	// A ordem importa: cancelar o contexto primeiro encerra os laços de
	// pareamento, depois o manager fecha o socket e a sessão.
	defer mgr.Close()
	defer cancel()

	app := ui.New(cfg, mgr, cancel)
	lock.SetNotify(app.NotifyShow)
	app.Run(func() {
		if os.Getenv("ZAPGO_SMOKE") == "1" && os.Getenv("ZAPGO_SMOKE_PAIR") != "1" {
			return
		}
		if os.Getenv("ZAPGO_PREVIEW") == "1" {
			return
		}
		if err := mgr.Start(); err != nil {
			log.Printf("iniciar WhatsApp: %v", err)
		}
	})
}
