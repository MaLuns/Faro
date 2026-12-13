package studio

import (
	"slices"
	"testing"

	"github.com/MaLuns/faro/internal/library"
)

func storyLines(t *testing.T, b book, count int) []storyLine {
	t.Helper()
	lines, err := b.lines()
	check(t, err)
	if len(lines) != count || !lines[0].main {
		t.Fatalf("expected %d lines with main first, got %+v", count, lines)
	}
	return lines
}

func expectEvents(t *testing.T, line storyLine, want ...event) {
	t.Helper()
	got, err := line.events()
	check(t, err)
	if !slices.Equal(got, want) {
		t.Fatalf("%s: got %+v, want %+v", line.name, got, want)
	}
}

func TestStoryLineNamesAndSelection(t *testing.T) {
	a, b := books(t)
	main := storyLines(t, a, 1)[0]
	if main.name != "故事时间线" || !main.active || main.deleteLine() == nil {
		t.Fatal("invalid default line", main)
	}
	check(t, main.rename("主线"))
	check(t, main.createLine("  往事  "))
	lines := storyLines(t, a, 2)
	branch := lines[1]
	if lines[0].name != "主线" || lines[0].active || branch.main || !branch.active || branch.name != "往事" {
		t.Fatal(lines)
	}
	for _, name := range []string{"  ", " 主线 "} {
		if branch.createLine(name) == nil || branch.rename(name) == nil {
			t.Fatalf("accepted empty or duplicate name %q", name)
		}
	}
	check(t, branch.rename("回忆"))
	check(t, main.selectLine())
	check(t, Init(a.db))
	lines = storyLines(t, a, 2)
	if !lines[0].active || lines[1].active || lines[1].name != "回忆" || lines[1].lineID != branch.lineID {
		t.Fatal(lines)
	}
	check(t, mainLine(t, b).createLine("回忆"))
	_ = storyLines(t, b, 2)
}

func TestStoryLineIsolationAndMoves(t *testing.T) {
	a, b := books(t)
	main, other := mainLine(t, a), mainLine(t, b)
	check(t, main.createLine("支线"))
	branch := storyLines(t, a, 2)[1]
	first, second := event{body: "相遇"}, event{moment: "秋分"}
	check(t, main.saveEvent(&first))
	check(t, branch.saveEvent(&second))
	if first.id <= 0 || second.id <= 0 || first.id == second.id {
		t.Fatal(first, second)
	}
	first.title = "重逢"
	check(t, main.saveEvent(&first))
	for _, wrong := range []storyLine{branch, other} {
		edit := first
		edit.title = "误改"
		if wrong.saveEvent(&edit) == nil || wrong.deleteEvent(first.id) == nil ||
			wrong.reorder(groupEvents([]event{first})) == nil || wrong.moveEvent(first.id, main) == nil {
			t.Fatalf("another line changed event %d", first.id)
		}
	}
	if main.moveEvent(first.id, other) == nil {
		t.Fatal("event moved to another book")
	}
	expectEvents(t, other)
	expectEvents(t, main, first)
	expectEvents(t, branch, second)
	check(t, main.moveEvent(first.id, branch))
	expectEvents(t, main)
	expectEvents(t, branch, second, first)
	check(t, branch.moveEvent(second.id, main))
	expectEvents(t, main, second)
	expectEvents(t, branch, first)
	check(t, branch.deleteLine())
	lines := storyLines(t, a, 1)
	if !lines[0].active {
		t.Fatal("deleting the active branch left no selection")
	}
	expectEvents(t, main, second, first)
}

func TestStoryLineCascade(t *testing.T) {
	a, _ := books(t)
	main := mainLine(t, a)
	check(t, main.createLine("支线"))
	branch := storyLines(t, a, 2)[1]
	v := event{title: "相遇"}
	check(t, branch.saveEvent(&v))
	check(t, branch.deleteEvent(v.id))
	expectEvents(t, branch)
	expectEvents(t, main)
	rows, err := a.db.Query(t.Context(), "SELECT count(*) FROM timeline_members WHERE event_id=?", v.id)
	check(t, err)
	if rows.Values[0][0].(int64) != 0 {
		t.Fatal("deleted event still belongs to a line")
	}
	check(t, branch.saveEvent(&event{title: "重逢"}))
	check(t, library.Trash(a.db, a.id, true))
	check(t, library.RecycleAction(a.db, library.Recycled{Kind: "book", ID: a.id}, true))
	for _, table := range []string{"timeline", "timeline_lines", "timeline_members"} {
		rows, err := a.db.Query(t.Context(), "SELECT count(*) FROM "+table+" WHERE book_id=?", a.id)
		check(t, err)
		if rows.Values[0][0].(int64) != 0 {
			t.Fatalf("%s retained deleted book data", table)
		}
	}
}
