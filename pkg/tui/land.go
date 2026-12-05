package tui

import (
	"strings"

	"worth/pkg/storage"
)

func (m *Model) openLandCalculation() {
	h := m.currentHolding()
	if h == nil {
		m.failed = true
		m.status = "No land holding selected."
		return
	}
	m.openEditor("land calculation", h.ID, []string{"New valuation date YYYY-MM-DD"}, []string{storage.Today()})
}

func (m *Model) saveLandEditor(e *editor) (func() (string, error), error) {
	date := strings.TrimSpace(e.fields[0].input.Value())
	return func() (string, error) {
		return "Land valuation saved.", m.store.UpdateLandPrice(m.ctx, e.id, date, nil)
	}, nil
}

func (m *Model) openUnlistedStockCalculation() {
	h := m.currentHolding()
	if h == nil {
		m.failed = true
		m.status = "No unlisted stock holding selected."
		return
	}
	m.openEditor("unlisted stock calculation", h.ID, []string{"New valuation date YYYY-MM-DD"}, []string{storage.Today()})
}

func (m *Model) saveUnlistedStockEditor(e *editor) (func() (string, error), error) {
	date := strings.TrimSpace(e.fields[0].input.Value())
	return func() (string, error) {
		return "Unlisted stock valuation saved.", m.store.UpdateUnlistedStockPrice(m.ctx, e.id, date, nil)
	}, nil
}
