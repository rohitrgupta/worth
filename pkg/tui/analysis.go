package tui

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"worth/pkg/portfolio"
	"worth/pkg/storage"
)

func (m *Model) openAnalysisPicker() {
	m.analysisPicker = true
	m.analysisDetail = false
	m.sidebar = false
	m.cursor = 0
	m.analysisSearch = textinput.New()
	m.analysisSearch.Placeholder = "Search NSE/BSE ticker or ETF symbol"
	m.analysisSearch.Width = max(15, m.view.Width-6)
	m.analysisSearch.CharLimit = 100
	m.analysisSearch.Focus()
	m.view.GotoTop()
}

func (m *Model) analysisMatches() []storage.Security {
	query := strings.ToUpper(strings.TrimSpace(m.analysisSearch.Value()))
	watched := map[string]bool{}
	for _, w := range m.snapshot.Watchlist {
		watched[w.Symbol] = true
	}
	var out []storage.Security
	for _, s := range m.snapshot.Securities {
		if !watched[s.Symbol] && strings.Contains(s.Symbol, query) {
			out = append(out, s)
		}
	}
	return out
}

func (m *Model) updateAnalysisPicker(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.analysisPicker = false
		m.cursor = 0
		m.view.GotoTop()
	case "up":
		m.cursor--
	case "down":
		m.cursor++
	case "enter":
		matches := m.analysisMatches()
		if len(matches) == 0 {
			m.failed = true
			m.status = "No matching unwatched securities. Import bhavcopy prices or change the search."
			return nil
		}
		symbol := matches[m.cursor].Symbol
		m.analysisPicker = false
		m.cursor = 0
		m.view.GotoTop()
		return m.work(func() (string, error) {
			return "Added " + symbol + " to Stock Analysis.", m.store.AddWatch(m.ctx, symbol)
		})
	default:
		var cmd tea.Cmd
		m.analysisSearch, cmd = m.analysisSearch.Update(msg)
		m.cursor = 0
		m.clamp()
		m.renderContent()
		return cmd
	}
	m.clamp()
	m.renderContent()
	return nil
}

func (m *Model) analysisPickerView() string {
	var b strings.Builder
	b.WriteString(accent.Render("ADD STOCK / ETF FROM IMPORTED PRICES") + "\n")
	b.WriteString("Type to filter | Up/Down select | Enter add | Esc cancel\n")
	b.WriteString(m.analysisSearch.View() + "\n\n")
	matches := m.analysisMatches()
	fmt.Fprintf(&b, "%d matching unwatched securities\n", len(matches))
	if len(m.snapshot.Securities) == 0 {
		b.WriteString("No stock/ETF prices. Import a bhavcopy into this database first.\n")
	}
	start := max(0, m.cursor-max(1, m.view.Height-9)+1)
	for i := start; i < min(len(matches), start+max(1, m.view.Height-8)); i++ {
		s := matches[i]
		line := fmt.Sprintf("%-24s %10.2f  %s", s.Symbol, s.Price, s.Date)
		if i == m.cursor {
			line = selected.Render(line)
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func metric(v *float64, percent bool) string {
	if v == nil {
		return "N/A"
	}
	if percent {
		return fmt.Sprintf("%+.2f%%", *v)
	}
	return fmt.Sprintf("%.2f", *v)
}

func (m *Model) analysisView() string {
	var b strings.Builder
	b.WriteString(accent.Render("STOCK PRICE ANALYSIS") + "\n")
	b.WriteString("n add from bhavcopy | d remove watch | Enter details | r reload\n")
	b.WriteString("Local unadjusted closes only. Descriptive trends, not buy/sell advice.\n\n")
	if len(m.snapshot.Watchlist) == 0 {
		b.WriteString("No watched securities. Press n to search imported stocks/ETFs.\nHoldings and watchlist are independent; no purchase is required.\n")
		return b.String()
	}
	if !m.analysisDetail {
		b.WriteString("Security                  Latest INR    Change %\n")
		for i, w := range m.snapshot.Watchlist {
			trend, err := portfolio.Analyze(w.Points)
			if err != nil {
				b.WriteString(bad.Render(w.Symbol+": "+err.Error()) + "\n")
				continue
			}
			line := fmt.Sprintf("%-25s %10.2f %11s", w.Symbol, trend.Latest.Price, metric(trend.Change, true))
			if i == m.cursor {
				line = selected.Render(line)
			}
			b.WriteString(line + "\n")
		}
		b.WriteString("\nSelect a security and press Enter for chart and indicators.\n")
		return b.String()
	}
	w := m.snapshot.Watchlist[m.cursor]
	t, err := portfolio.Analyze(w.Points)
	if err != nil {
		return bad.Render(err.Error())
	}
	fmt.Fprintf(&b, "%s | %d imported observations (latest 250 max)\n", w.Symbol, len(w.Points))
	if len(w.Points) == 0 {
		b.WriteString("Insufficient history: import dated bhavcopies.\n")
		return b.String()
	}
	fmt.Fprintf(&b, "Latest: %s | Close: %s\n", t.Latest.Date, portfolio.INR(t.Latest.Price))
	fmt.Fprintf(&b, "Previous imported close change: %s\n20-observation momentum: %s\n", metric(t.Change, true), metric(t.Momentum, true))
	fmt.Fprintf(&b, "SMA 5: %s | SMA 20: %s | SMA 50: %s\nTrend: %s\n\n", metric(t.SMA5, false), metric(t.SMA20, false), metric(t.SMA50, false), t.Label)
	b.WriteString(priceChart(w.Points, min(70, m.view.Width-4), 8) + "\n")
	b.WriteString("\nImport more dates to build history; missing trading dates are not filled.\n")
	b.WriteString("Change may span several sessions if imports have gaps.\n")
	b.WriteString("SMAs need 5/20/50 closes; momentum needs 21; trend needs 50.\n")
	b.WriteString("Uptrend: close > SMA5 > SMA20 > SMA50 and positive momentum.\n")
	b.WriteString("Downtrend: reverse ordering and negative momentum; else mixed.\n")
	b.WriteString("Splits, dividends and corporate actions are NOT adjusted.\n")
	b.WriteString("An apparent trend may reflect sparse data or a corporate action.\n")
	b.WriteString("\nImported closes (newest first):\n")
	for i := len(w.Points) - 1; i >= 0; i-- {
		fmt.Fprintf(&b, "%s  %.4f\n", w.Points[i].Date, w.Points[i].Price)
	}
	return b.String()
}

func priceChart(points []portfolio.Close, width, height int) string {
	if len(points) == 0 {
		return "No price history."
	}
	width = max(1, width)
	height = max(2, height)
	start := max(0, len(points)-width)
	ps := points[start:]
	low, high := ps[0].Price, ps[0].Price
	for _, p := range ps {
		low = math.Min(low, p.Price)
		high = math.Max(high, p.Price)
	}
	grid := make([][]byte, height)
	for i := range grid {
		grid[i] = []byte(strings.Repeat(" ", len(ps)))
	}
	for x, p := range ps {
		y := height / 2
		if high > low {
			y = int(math.Round((high - p.Price) / (high - low) * float64(height-1)))
		}
		grid[y][x] = '*'
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Close chart: low %.2f | high %.2f\n", low, high)
	for _, row := range grid {
		b.WriteString("|" + string(row) + "\n")
	}
	b.WriteString("+" + strings.Repeat("-", len(ps)) + "\n")
	fmt.Fprintf(&b, "%s to %s (last %d observations)", ps[0].Date, ps[len(ps)-1].Date, len(ps))
	return b.String()
}
