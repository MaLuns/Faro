package studio

import (
	"maps"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestGraphPositionsByBook(t *testing.T) {
	a, b := books(t)
	first, second, other := person{name: "阿青"}, person{name: "小石"}, person{name: "阿青"}
	check(t, a.savePerson(&first))
	check(t, a.savePerson(&second))
	check(t, b.savePerson(&other))
	want := map[int64]ui.Point{first.id: {}, second.id: {X: -123.75, Y: 84}}
	check(t, a.saveGraphPositions(want))
	want[first.id] = ui.Point{X: 10, Y: -5.5}
	check(t, a.saveGraphPositions(map[int64]ui.Point{first.id: want[first.id]}))
	otherBook := map[int64]ui.Point{other.id: {X: 28, Y: 31}}
	check(t, b.saveGraphPositions(otherBook))

	if err := a.saveGraphPositions(map[int64]ui.Point{first.id: {}, other.id: {}}); err == nil {
		t.Fatal("saved a position for a character from another book")
	}
	got, err := a.graphPositions()
	check(t, err)
	if !maps.Equal(got, want) {
		t.Fatalf("positions after failed batch = %v, want %v", got, want)
	}
	check(t, a.resetGraphPositions())
	got, err = a.graphPositions()
	check(t, err)
	if len(got) != 0 {
		t.Fatal("reset left positions behind", got)
	}
	got, err = b.graphPositions()
	check(t, err)
	if !maps.Equal(got, otherBook) {
		t.Fatal("reset changed a different book", got)
	}
}

func TestGraphPositionsRecycle(t *testing.T) {
	a, _ := books(t)
	p := person{name: "小石"}
	check(t, a.savePerson(&p))
	want := map[int64]ui.Point{p.id: {X: 99.5, Y: -87.25}}
	check(t, a.saveGraphPositions(want))
	check(t, change(a.db, "UPDATE characters SET trashed=1 WHERE id=?", p.id))
	got, err := a.graphPositions()
	check(t, err)
	if len(got) != 0 {
		t.Fatal("trashed character affects layout", got)
	}
	items, err := Recycled(a.db)
	check(t, err)
	check(t, RecycleAction(a.db, items[0], false))
	got, err = a.graphPositions()
	check(t, err)
	if !maps.Equal(got, want) {
		t.Fatal("restoring a character lost its position", got)
	}
	check(t, change(a.db, "UPDATE characters SET trashed=1 WHERE id=?", p.id))
	check(t, RecycleAction(a.db, items[0], true))
	rows, err := a.db.Query(t.Context(), "SELECT character_id FROM graph_positions WHERE book_id=?", a.id)
	check(t, err)
	if len(rows.Values) != 0 {
		t.Fatal("dangling position after permanent deletion", rows.Values)
	}
}
