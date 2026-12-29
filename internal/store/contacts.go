package store

import (
	"database/sql"
	"time"
)

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// UpsertContactName guarda/atualiza o push name de um contato.
func (d *DB) UpsertContactName(jid, pushName string) error {
	if jid == "" || pushName == "" {
		return nil
	}
	_, err := d.sql.Exec(`
		INSERT INTO contacts (jid, push_name, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET
			push_name = excluded.push_name,
			updated_at = excluded.updated_at`,
		jid, pushName, time.Now().UnixMilli(),
	)
	return err
}

// UpsertContactNamesBatch grava vários push names em uma única transação SQLite,
// evitando contenção de escrita durante a sincronização de histórico.
func (d *DB) UpsertContactNamesBatch(names map[string]string) error {
	if len(names) == 0 {
		return nil
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`
		INSERT INTO contacts (jid, push_name, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET
			push_name = excluded.push_name,
			updated_at = excluded.updated_at`)
	if err != nil {
		return err
	}
	defer func() { _ = stmt.Close() }()

	now := time.Now().UnixMilli()
	for jid, pushName := range names {
		if jid == "" || pushName == "" {
			continue
		}
		if _, err := stmt.Exec(jid, pushName, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const (
	// contactDisplaySelect prioriza o nome salvo na agenda (full_name) sem "~",
	// e marca números não salvos com "~" + nome do WhatsApp (push_name/business_name).
	contactDisplaySelect = `CASE
		WHEN COALESCE(full_name, '') <> '' THEN full_name
		WHEN COALESCE(push_name, '') <> '' THEN '~' || LTRIM(push_name, '~')
		WHEN COALESCE(business_name, '') <> '' THEN '~' || LTRIM(business_name, '~')
		ELSE ''
	END`
	contactDisplayFilter = `(full_name <> '' OR push_name <> '' OR business_name <> '')`
	contactDisplayOrder  = `ORDER BY (full_name <> '') DESC, (push_name <> '') DESC, updated_at DESC`
)

// ContactName devolve o nome de exibição conhecido do contato (ou "").
func (d *DB) ContactName(jid string) (string, error) {
	return d.ContactDisplayName(jid)
}

// UpsertContactFull grava dados completos de contato (histórico/perfil).
func (d *DB) UpsertContactFull(jid, pushName, fullName, businessName string) error {
	return d.UpsertContactAliases(jid, "", "", pushName, fullName, businessName)
}

// UpsertContactAliases grava o contato junto dos aliases LID/telefone e sincroniza
// nome salvo/aliases com linhas irmãs (ex.: @lid <-> @s.whatsapp.net).
func (d *DB) UpsertContactAliases(jid, lid, phone, pushName, fullName, businessName string) error {
	if jid == "" {
		return nil
	}
	now := time.Now().UnixMilli()
	_, err := d.sql.Exec(`
		INSERT INTO contacts (jid, lid, phone, push_name, full_name, business_name, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET
			lid = CASE WHEN excluded.lid IS NOT NULL AND excluded.lid <> '' THEN excluded.lid ELSE contacts.lid END,
			phone = CASE WHEN excluded.phone IS NOT NULL AND excluded.phone <> '' THEN excluded.phone ELSE contacts.phone END,
			push_name = CASE WHEN excluded.push_name <> '' THEN excluded.push_name ELSE contacts.push_name END,
			full_name = CASE WHEN excluded.full_name <> '' THEN excluded.full_name ELSE contacts.full_name END,
			business_name = CASE WHEN excluded.business_name <> '' THEN excluded.business_name ELSE contacts.business_name END,
			updated_at = excluded.updated_at`,
		jid, nullIfEmpty(lid), nullIfEmpty(phone), pushName, fullName, businessName, now,
	)
	if err != nil {
		return err
	}
	if lid != "" && lid != jid {
		_, _ = d.sql.Exec(`
			UPDATE contacts SET
				lid = COALESCE(NULLIF(lid, ''), ?),
				phone = CASE WHEN ? <> '' THEN ? ELSE phone END,
				full_name = CASE WHEN ? <> '' THEN ? ELSE full_name END,
				push_name = CASE WHEN ? <> '' THEN ? ELSE push_name END,
				business_name = CASE WHEN ? <> '' THEN ? ELSE business_name END,
				updated_at = ?
			WHERE jid = ?`,
			lid, phone, phone, fullName, fullName, pushName, pushName, businessName, businessName, now, lid,
		)
	}
	if phone != "" && phone != jid {
		_, _ = d.sql.Exec(`
			UPDATE contacts SET
				phone = COALESCE(NULLIF(phone, ''), ?),
				lid = CASE WHEN ? <> '' THEN ? ELSE lid END,
				full_name = CASE WHEN ? <> '' THEN ? ELSE full_name END,
				push_name = CASE WHEN ? <> '' THEN ? ELSE push_name END,
				business_name = CASE WHEN ? <> '' THEN ? ELSE business_name END,
				updated_at = ?
			WHERE jid = ?`,
			phone, lid, lid, fullName, fullName, pushName, pushName, businessName, businessName, now, phone,
		)
	}
	return nil
}

// ContactAliases devolve os aliases LID/telefone de um contato.
func (d *DB) ContactAliases(jid string) (lid, phone string, err error) {
	if jid == "" {
		return "", "", nil
	}
	err = d.sql.QueryRow(
		`SELECT COALESCE(lid, ''), COALESCE(phone, '')
		 FROM contacts
		 WHERE jid = ? OR lid = ? OR phone = ?
		 ORDER BY (COALESCE(lid, '') <> '' AND COALESCE(phone, '') <> '') DESC, updated_at DESC
		 LIMIT 1`, jid, jid, jid,
	).Scan(&lid, &phone)
	if err == sql.ErrNoRows {
		return "", "", nil
	}
	return lid, phone, err
}

// ContactNameByUserPart acha o nome pelo número (sem servidor) em qualquer alias.
func (d *DB) ContactNameByUserPart(part string) (string, error) {
	if part == "" {
		return "", nil
	}
	// '@' (0x40) e 'A' (0x41) formam uma faixa exata que aproveita índices B-tree
	// sem risco de curingas LIKE.
	lo := part + "@"
	hi := part + "A"
	var name string
	err := d.sql.QueryRow(
		`SELECT `+contactDisplaySelect+`
		 FROM contacts
		 WHERE ((jid >= ? AND jid < ?) OR (lid >= ? AND lid < ?) OR (phone >= ? AND phone < ?))
		   AND `+contactDisplayFilter+`
		 `+contactDisplayOrder+`
		 LIMIT 1`,
		lo, hi, lo, hi, lo, hi,
	).Scan(&name)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return name, err
}

// ContactDisplayName prioriza o nome salvo (sem "~"), depois "~Nome" do WhatsApp.
// Procura também pelos aliases LID/telefone.
func (d *DB) ContactDisplayName(jid string) (string, error) {
	if jid == "" {
		return "", nil
	}
	var name string
	err := d.sql.QueryRow(
		`SELECT `+contactDisplaySelect+`
		 FROM contacts
		 WHERE (jid = ? OR lid = ? OR phone = ?)
		   AND `+contactDisplayFilter+`
		 `+contactDisplayOrder+`
		 LIMIT 1`, jid, jid, jid,
	).Scan(&name)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return name, err
}
