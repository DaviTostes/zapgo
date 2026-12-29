// Package memtrim ajusta o alocador C (glibc) e devolve páginas livres ao sistema operacional.
package memtrim

/*
#include <malloc.h>
*/
import "C"

import (
	"runtime/debug"
)

// Init limita o número de arenas do malloc do glibc e reduz o limiar de trim,
// evitando que múltiplas goroutines/threads do Qt/SQLite multipliquem o RSS.
// Deve ser chamado bem no início de main(), antes de criar threads.
func Init() {
	C.mallopt(C.M_ARENA_MAX, 2)
	C.mallopt(C.M_TRIM_THRESHOLD, 128*1024)
}

// TrimC devolve páginas livres do heap C/C++ (Qt, SQLite, libjpeg/pdf) ao kernel.
// É muito rápido (<1 ms) e não dispara GC completo do Go.
func TrimC() {
	C.malloc_trim(0)
}

// Trim devolve tanto páginas livres do heap Go quanto do heap C/C++ ao kernel.
func Trim() {
	debug.FreeOSMemory()
	C.malloc_trim(0)
}
