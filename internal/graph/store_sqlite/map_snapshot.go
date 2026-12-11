package store_sqlite

import (
	"context"
	"database/sql"

	"github.com/zzet/gortex/internal/graph"
)

// VisitRelationshipMap reads one committed generation using a single read
// transaction. Streaming keeps large source bodies and edge metadata out of
// the viewer's retained working set.
func (s *Store) VisitRelationshipMap(ctx context.Context, repo string, node func(*graph.Node), edge func(*graph.Edge)) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "SELECT id,name,kind,file_path,language,meta FROM nodes WHERE repo_prefix=? AND view_gen=?", repo, s.viewGen)
	if err != nil {
		return err
	}
	for rows.Next() {
		var n graph.Node
		var meta []byte
		if err := rows.Scan(&n.ID, &n.Name, &n.Kind, &n.FilePath, &n.Language, &meta); err != nil {
			rows.Close()
			return err
		}
		n.Meta, err = decodeMeta(meta)
		if err != nil {
			rows.Close()
			return err
		}
		node(&n)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	rows, err = tx.QueryContext(ctx, `SELECT e.from_id,e.to_id,e.kind,e.line FROM edges e JOIN nodes n ON n.id=e.from_id AND n.view_gen=e.view_gen WHERE n.repo_prefix=? AND e.view_gen=?`, repo, s.viewGen)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var e graph.Edge
		if err := rows.Scan(&e.From, &e.To, &e.Kind, &e.Line); err != nil {
			return err
		}
		edge(&e)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return tx.Commit()
}
