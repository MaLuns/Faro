package studio

import (
	"context"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui"
)

func (b book) graphPositions() (map[int64]ui.Point, error) {
	rows, err := b.db.Query(context.Background(), `SELECT p.character_id,p.x,p.y FROM graph_positions p
		JOIN characters c ON c.id=p.character_id WHERE p.book_id=? AND c.trashed=0`, b.id)
	if err != nil {
		return nil, err
	}
	points := make(map[int64]ui.Point, len(rows.Values))
	for _, r := range rows.Values {
		points[r[0].(int64)] = ui.Point{X: float32(r[1].(float64)), Y: float32(r[2].(float64))}
	}
	return points, nil
}

func (b book) saveGraphPositions(points map[int64]ui.Point) error {
	const upsert = `INSERT INTO graph_positions(book_id,character_id,x,y) VALUES (?,?,?,?)
		ON CONFLICT(book_id,character_id) DO UPDATE SET x=excluded.x,y=excluded.y`
	batch := make([]sqlite.Statement, 0, len(points))
	for id, p := range points {
		batch = append(batch, sqlite.Statement{SQL: upsert, Args: []any{b.id, id, p.X, p.Y}})
	}
	_, err := b.db.Transaction(context.Background(), batch)
	return err
}

func (b book) resetGraphPositions() error {
	_, err := b.db.Execute(context.Background(), "DELETE FROM graph_positions WHERE book_id=?", b.id)
	return err
}
