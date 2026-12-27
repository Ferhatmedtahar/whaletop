package app

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Ferhatmedtahar/pip/internal/docker"
)

func TestTabsRemoveAndPrune(t *testing.T) {
	ctx := context.Background()
	m := New(ctx, docker.NewDemo(), Options{Demo: true})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 32})
	load := func() {
		s, _ := m.src.Snapshot(ctx)
		m.Update(snapMsg{s: s})
	}
	load()
	for _, tab := range []string{"1", "2", "3", "4"} {
		m.onKey(tab)
		for i := 0; i < 12; i++ {
			m.onKey("down")
			m.Render()
		}
	}

	m.onKey("4")
	m.onKey("P")
	if m.confirm == nil || m.confirm.kind != "image" {
		t.Fatalf("prune images: no question asked")
	}
	_, cmd := m.onKey("y")
	m.Update(cmd())
	load()
	for _, im := range m.snap.Images {
		if im.Dangling() {
			t.Fatal("dangling image still there after prune")
		}
	}

	m.onKey("3")
	rows := m.volRows()
	m.volSel = len(rows) - 1
	m.onKey("delete")
	if m.confirm == nil || !m.confirm.danger {
		t.Fatal("removing a volume should ask with a warning")
	}
	_, cmd = m.onKey("y")
	m.Update(cmd())
	load()
	if len(m.volRows()) != len(rows)-1 {
		t.Fatal("unused volume was not removed")
	}

	m.volSel = 0
	m.onKey("delete")
	if m.confirm != nil {
		t.Fatal("a volume in use must not be offered for removal")
	}

	m.onKey("2")
	m.netSel = 0
	m.onKey("delete")
	if m.confirm != nil {
		t.Fatal("all networks can't be removed")
	}
}
