// Package banco abre o arquivo SQLite, aplica as migrações e cifra segredos.
package banco

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite" // driver "sqlite", sem CGO
)

//go:embed migracoes/*.sql
var migracoes embed.FS

// Banco guarda uma conexão de escrita e um grupo de leitura. O SQLite aceita
// um escritor por vez; separar os dois evita "database is locked".
type Banco struct {
	Escrita *sql.DB
	Leitura *sql.DB
	Cofre   *Cofre
	Pasta   string
}

// Abrir abre (ou cria) o banco dentro da pasta de dados.
func Abrir(ctx context.Context, pasta string) (*Banco, error) {
	if err := os.MkdirAll(pasta, 0o700); err != nil {
		return nil, fmt.Errorf("criar a pasta de dados: %w", err)
	}
	cofre, err := AbrirCofre(pasta)
	if err != nil {
		return nil, err
	}
	arquivo := filepath.ToSlash(filepath.Join(pasta, "decisoes.db"))
	dsn := "file:" + strings.ReplaceAll(strings.ReplaceAll(arquivo, "%", "%25"), "?", "%3f") +
		"?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_txlock=immediate"
	escrita, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	escrita.SetMaxOpenConns(1)
	// Num banco novo, quem liga o WAL tranca o arquivo sem respeitar a espera do
	// SQLite. Dois programas abrindo juntos: o segundo insiste um pouco.
	err = migrar(ctx, escrita)
	for vez := 0; vez < 50 && err != nil && strings.Contains(err.Error(), "SQLITE_BUSY"); vez++ {
		time.Sleep(100 * time.Millisecond)
		err = migrar(ctx, escrita)
	}
	if err != nil {
		escrita.Close()
		return nil, fmt.Errorf("preparar o banco: %w", err)
	}
	leitura, err := sql.Open("sqlite", strings.Replace(dsn, "&_txlock=immediate", "&_pragma=query_only(ON)", 1))
	if err != nil {
		escrita.Close()
		return nil, err
	}
	leitura.SetMaxOpenConns(8)
	return &Banco{Escrita: escrita, Leitura: leitura, Cofre: cofre, Pasta: pasta}, nil
}

// Fechar encerra as conexões.
func (b *Banco) Fechar() error { return errors.Join(b.Leitura.Close(), b.Escrita.Close()) }

// Transacao roda f numa transação de escrita e desfaz tudo se ela falhar.
func (b *Banco) Transacao(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := b.Escrita.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // depois do Commit não faz nada
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func migrar(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS migracoes (nome TEXT PRIMARY KEY, aplicada_em INTEGER NOT NULL DEFAULT (unixepoch())) STRICT`); err != nil {
		return err
	}
	nomes, err := fs.Glob(migracoes, "migracoes/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(nomes)
	for _, nome := range nomes {
		texto, err := migracoes.ReadFile(nome)
		if err != nil {
			return err
		}
		// A conferência fica dentro da transação: dois comandos abrindo o banco
		// juntos não aplicam a mesma migração duas vezes.
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		var existe bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM migracoes WHERE nome = ?)`, nome).Scan(&existe); err != nil || existe {
			tx.Rollback() //nolint:errcheck // nada foi escrito
			if err != nil {
				return err
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, string(texto)); err != nil {
			tx.Rollback() //nolint:errcheck // o erro que importa é o da migração
			return fmt.Errorf("%s: %w", nome, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO migracoes (nome) VALUES (?)`, nome); err != nil {
			tx.Rollback() //nolint:errcheck // idem
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
