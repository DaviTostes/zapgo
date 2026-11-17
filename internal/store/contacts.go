package store

import (
	"database/sql"
	"time"
)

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

// ContactName devolve o nome conhecido do contato (ou "").
func (d *DB) ContactName(jid string) (string, error) {
	var name string
	err := d.sql.QueryRow(
		`SELECT COALESCE(NULLIF(push_name, ''), NULLIF(full_name, ''), '')
		 FROM contacts WHERE jid = ?`, jid,
	).Scan(&name)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return name, err
}

// UpsertContactFull grava dados completos de contato (histórico/perfil).
func (d *DB) UpsertContactFull(jid, pushName, fullName, businessName string) error {
	return d.UpsertContactAliases(jid, "", "", pushName, fullName, businessName)
}

// UpsertContactAliases grava o contato junto dos aliases LID/telefone.
func (d *DB) UpsertContactAliases(jid, lid, phone, pushName, fullName, businessName string) error {
	if jid == "" {
		return nil
	}
	_, err := d.sql.Exec(`
		INSERT INTO contacts (jid, lid, phone, push_name, full_name, business_name, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET
			lid = CASE WHEN excluded.lid <> '' THEN excluded.lid ELSE contacts.lid END,
			phone = CASE WHEN excluded.phone <> '' THEN excluded.phone ELSE contacts.phone END,
			push_name = CASE WHEN excluded.push_name <> '' THEN excluded.push_name ELSE contacts.push_name END,
			full_name = CASE WHEN excluded.full_name <> '' THEN excluded.full_name ELSE contacts.full_name END,
			business_name = CASE WHEN excluded.business_name <> '' THEN excluded.business_name ELSE contacts.business_name END,
			updated_at = excluded.updated_at`,
		jid, lid, phone, pushName, fullName, businessName, time.Now().UnixMilli(),
	)
	return err
}

// ContactAliases devolve os aliases LID/telefone de um contato.
func (d *DB) ContactAliases(jid string) (lid, phone string, err error) {
	err = d.sql.QueryRow(
		`SELECT COALESCE(lid, ''), COALESCE(phone, '')
		 FROM contacts WHERE jid = ? OR lid = ? OR phone = ? LIMIT 1`, jid, jid, jid,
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
	pattern := part + "@%"
	var name string
	err := d.sql.QueryRow(
		`SELECT COALESCE(NULLIF(full_name, ''), NULLIF(push_name, ''), '')
		 FROM contacts WHERE jid LIKE ? OR lid LIKE ? OR phone LIKE ? LIMIT 1`,
		pattern, pattern, pattern,
	).Scan(&name)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return name, err
}

// ContactDisplayName prioriza o nome salvo, depois o push name.
// Procura também pelos aliases LID/telefone.
func (d *DB) ContactDisplayName(jid string) (string, error) {
	var name string
	err := d.sql.QueryRow(
		`SELECT COALESCE(NULLIF(full_name, ''), NULLIF(push_name, ''), '')
		 FROM contacts WHERE jid = ? OR lid = ? OR phone = ? LIMIT 1`, jid, jid, jid,
	).Scan(&name)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return name, err
}
