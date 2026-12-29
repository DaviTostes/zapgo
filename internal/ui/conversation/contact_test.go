package conversation

import "testing"

func TestParseContactEntriesSingle(t *testing.T) {
	entries, extra := parseContactEntries("👤 Tio Cesar\n+55 22 99940-9935")
	if extra != "" {
		t.Fatalf("extra inesperado: %q", extra)
	}
	if len(entries) != 1 {
		t.Fatalf("esperava 1 contato, veio %d", len(entries))
	}
	if entries[0].Name != "Tio Cesar" || entries[0].Phone != "+55 22 99940-9935" {
		t.Fatalf("contato inesperado: %+v", entries[0])
	}
}

func TestParseContactEntriesSingleNoPhone(t *testing.T) {
	entries, _ := parseContactEntries("👤 Maria Souza")
	if len(entries) != 1 || entries[0].Name != "Maria Souza" || entries[0].Phone != "" {
		t.Fatalf("contato sem telefone inesperado: %+v", entries)
	}
}

func TestParseContactEntriesMultiple(t *testing.T) {
	raw := "👥 Contatos (10)\n• Maria (+55 11 98888-7777)\n• João Silva (+55 21 97777-6666)\n• Sem Telefone\n… e mais 7"
	entries, extra := parseContactEntries(raw)
	if len(entries) != 3 {
		t.Fatalf("esperava 3 contatos, veio %d: %+v", len(entries), entries)
	}
	if entries[0].Name != "Maria" || entries[0].Phone != "+55 11 98888-7777" {
		t.Fatalf("contato 0 inesperado: %+v", entries[0])
	}
	if entries[1].Name != "João Silva" || entries[1].Phone != "+55 21 97777-6666" {
		t.Fatalf("contato 1 inesperado: %+v", entries[1])
	}
	if entries[2].Name != "Sem Telefone" || entries[2].Phone != "" {
		t.Fatalf("contato 2 inesperado: %+v", entries[2])
	}
	if extra != "… e mais 7" {
		t.Fatalf("extra inesperado: %q", extra)
	}
}

func TestParseContactEntriesEmpty(t *testing.T) {
	entries, _ := parseContactEntries("")
	if len(entries) != 1 || entries[0].Name == "" {
		t.Fatalf("fallback inesperado: %+v", entries)
	}
}
