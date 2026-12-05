package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"worth/pkg/market"
	"worth/pkg/portfolio"
	"worth/pkg/storage"
)

var pages = []string{"Overview", "Accounts", "All holdings", "Indian stocks", "Mutual funds", "Home loans", "Land", "Cash & other", "Projections", "Price updates", "Gold ETFs", "Silver ETFs", "Debt", "Stock Analysis"}

const (
	pageDebt     = 12
	pageAnalysis = 13
)

// pageKinds is the default kind for new holdings and trade imports on each holding page.
var pageKinds = map[int]portfolio.Kind{
	3: portfolio.Stock, 4: portfolio.MutualFund, 5: portfolio.HomeLoan, 6: portfolio.Land, 7: portfolio.Cash,
	10: portfolio.Gold, 11: portfolio.Silver, pageDebt: portfolio.Debt,
}

func holdingPage(page int) bool { return page >= 3 && page <= 7 || page >= 10 && page <= pageDebt }

var accent = lipgloss.NewStyle().Foreground(lipgloss.Color("#A78BFA")).Bold(true)
var muted = lipgloss.NewStyle().Foreground(lipgloss.Color("#9CA3AF"))
var selected = lipgloss.NewStyle().Foreground(lipgloss.Color("#F9FAFB")).Background(lipgloss.Color("#4C1D95"))
var bad = lipgloss.NewStyle().Foreground(lipgloss.Color("#F87171"))
var panel = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)

type resultMsg struct {
	text      string
	err       error
	snapshot  *storage.Snapshot
	history   []storage.Valuation
	historyID int64
}
type field struct {
	label string
	input textinput.Model
}
type editor struct {
	kind   string
	fields []field
	focus  int
	id     int64
}
type deletion struct {
	account           bool
	id                int64
	name              string
	purchaseHoldingID int64
	sale              bool
}

type Model struct {
	ctx               context.Context
	store             *storage.Store
	path              string
	snapshot          storage.Snapshot
	page              int
	sidebar           bool
	cursor            int
	width, height     int
	view              viewport.Model
	status            string
	failed            bool
	busy              bool
	years             int
	editor            *editor
	confirm           *deletion
	priceReport       string
	history           []storage.Valuation
	historyID         int64
	purchaseHoldingID int64
	salesMode         bool
	analysisPicker    bool
	analysisSearch    textinput.Model
	analysisDetail    bool
}

func New(ctx context.Context, store *storage.Store, path string) *Model {
	return &Model{ctx: ctx, store: store, path: path, sidebar: true, years: 10, view: viewport.New(70, 20), busy: true, status: "Loading portfolio..."}
}

func (m *Model) Init() tea.Cmd { return m.reload("Ready. Add an account, then holdings.") }

func (m *Model) reload(text string) tea.Cmd {
	return func() tea.Msg {
		s, err := m.store.Snapshot(m.ctx)
		return resultMsg{text: text, err: err, snapshot: &s}
	}
}

func (m *Model) work(fn func() (string, error)) tea.Cmd {
	m.busy = true
	m.status = "Working..."
	m.failed = false
	return func() tea.Msg {
		text, err := fn()
		if err != nil {
			return resultMsg{err: err}
		}
		s, err := m.store.Snapshot(m.ctx)
		return resultMsg{text: text, err: err, snapshot: &s}
	}
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
		return m, nil
	case resultMsg:
		m.busy = false
		m.failed = msg.err != nil
		if msg.err != nil {
			m.status = msg.err.Error()
		} else {
			m.status = msg.text
			if strings.HasPrefix(msg.text, "Stored ") {
				m.priceReport = msg.text
			}
			if msg.snapshot != nil {
				m.snapshot = *msg.snapshot
				if m.editor != nil {
					m.view.GotoTop()
				}
				m.editor = nil
				m.historyID = 0
			}
			if msg.historyID != 0 {
				m.historyID = msg.historyID
				m.history = msg.history
			}
			m.confirm = nil
		}
		m.clamp()
		m.renderContent()
		return m, nil
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.busy {
			if msg.String() == "q" {
				return m, tea.Quit
			}
			return m, nil
		}
		if m.editor != nil {
			return m, m.updateEditor(msg)
		}
		if m.confirm != nil {
			if msg.String() == "y" {
				d := *m.confirm
				return m, m.work(func() (string, error) {
					var err error
					if d.purchaseHoldingID != 0 {
						if d.sale {
							err = m.store.DeleteSale(m.ctx, d.id, d.purchaseHoldingID)
						} else {
							err = m.store.DeletePurchase(m.ctx, d.id, d.purchaseHoldingID)
						}
					} else if d.account {
						err = m.store.DeleteAccount(m.ctx, d.id)
					} else {
						err = m.store.DeleteHolding(m.ctx, d.id)
					}
					return "Deleted " + d.name, err
				})
			}
			if msg.String() == "n" || msg.String() == "esc" {
				m.confirm = nil
				m.renderContent()
			}
			return m, nil
		}
		if m.page == pageAnalysis && m.analysisPicker {
			return m, m.updateAnalysisPicker(msg)
		}
		switch msg.String() {
		case "q":
			return m, tea.Quit
		case "tab", "shift+tab":
			m.sidebar = !m.sidebar
		case "esc":
			m.analysisDetail = false
			m.purchaseHoldingID = 0
			m.cursor = 0
			m.historyID = 0
			m.sidebar = true
			m.view.GotoTop()
		case "r":
			m.busy = true
			return m, m.reload("Reloaded portfolio.")
		case "up", "k", "down", "j":
			delta := 1
			if msg.String() == "up" || msg.String() == "k" {
				delta = -1
			}
			if m.sidebar {
				m.analysisDetail = false
				m.purchaseHoldingID = 0
				m.page = (m.page + delta + len(pages)) % len(pages)
				m.cursor = 0
				m.historyID = 0
				m.view.GotoTop()
			} else if m.page == pageAnalysis && !m.analysisDetail {
				m.cursor += delta
				m.clamp()
				m.view.SetYOffset(max(0, m.cursor-m.view.Height+6))
			} else if m.purchaseHoldingID != 0 {
				m.cursor += delta
				m.clamp()
			} else if m.historyID == 0 && (m.page == 1 || holdingPage(m.page)) {
				m.cursor += delta
				m.clamp()
				row := m.cursor
				if holdingPage(m.page) && m.view.Width < 116 {
					row *= 2
				}
				if row < m.view.YOffset+2 {
					m.view.SetYOffset(max(0, row-2))
				}
				if row >= m.view.YOffset+m.view.Height-4 {
					m.view.SetYOffset(max(0, row-m.view.Height+5))
				}
			} else {
				if delta < 0 {
					m.view.ScrollUp(-delta)
				} else {
					m.view.ScrollDown(delta)
				}
			}
		case "enter", "l":
			m.sidebar = false
			if m.page == pageAnalysis && len(m.snapshot.Watchlist) > 0 {
				m.analysisDetail = true
				m.view.GotoTop()
			}
		case "n":
			if m.page == pageAnalysis {
				m.openAnalysisPicker()
			} else if m.purchaseHoldingID != 0 {
				if m.salesMode {
					m.openSale(nil)
				} else {
					m.openPurchase(nil)
				}
			} else if m.page == 1 {
				m.openAccount(nil)
			} else if holdingPage(m.page) {
				m.openHolding(nil)
			} else if m.page == 9 {
				m.openSimple("nse", "NSE trading date (YYYY-MM-DD)", storage.Today())
			}
		case "e":
			if m.purchaseHoldingID != 0 {
				if m.salesMode {
					sales := m.sales()
					if len(sales) > 0 {
						sale := sales[m.cursor]
						m.openSale(&sale)
					}
				} else if ps := m.purchases(); len(ps) > 0 {
					p := ps[m.cursor]
					m.openPurchase(&p)
				}
			} else if m.page == 1 && len(m.snapshot.Accounts) > 0 {
				a := m.snapshot.Accounts[m.cursor]
				m.openAccount(&a)
			} else if h := m.currentHolding(); h != nil {
				m.openHolding(h)
			}
		case "d":
			if m.page == pageAnalysis && len(m.snapshot.Watchlist) > 0 {
				symbol := m.snapshot.Watchlist[m.cursor].Symbol
				m.analysisDetail = false
				return m, m.work(func() (string, error) {
					return "Removed " + symbol + " from watchlist (price history retained).", m.store.RemoveWatch(m.ctx, symbol)
				})
			} else if m.purchaseHoldingID != 0 {
				if m.salesMode {
					sales := m.sales()
					if len(sales) > 0 {
						sale := sales[m.cursor]
						m.confirm = &deletion{id: sale.ID, name: "sale " + sale.Date, purchaseHoldingID: sale.HoldingID, sale: true}
					}
				} else if ps := m.purchases(); len(ps) > 0 {
					p := ps[m.cursor]
					m.confirm = &deletion{id: p.ID, name: "purchase " + p.Date, purchaseHoldingID: p.HoldingID}
				}
			} else if m.page == 1 && len(m.snapshot.Accounts) > 0 {
				a := m.snapshot.Accounts[m.cursor]
				m.confirm = &deletion{account: true, id: a.ID, name: a.Name}
			} else if h := m.currentHolding(); h != nil {
				m.confirm = &deletion{id: h.ID, name: h.Name}
			}
		case "h":
			if m.purchaseHoldingID != 0 {
				break
			}
			if h := m.currentHolding(); h != nil {
				id := h.ID
				m.busy = true
				return m, func() tea.Msg {
					history, err := m.store.History(m.ctx, id)
					return resultMsg{text: "Valuation history. Esc to return.", err: err, history: history, historyID: id}
				}
			}
		case "p":
			if h := m.currentHolding(); h != nil && h.Kind.Investment() {
				m.purchaseHoldingID = h.ID
				m.salesMode = false
				m.historyID = 0
				m.cursor = 0
				m.sidebar = false
				m.view.GotoTop()
			}
		case "s":
			if m.purchaseHoldingID != 0 {
				m.salesMode = true
				m.cursor = 0
				m.openSale(nil)
			} else if h := m.currentHolding(); h != nil && h.Kind.Investment() {
				m.purchaseHoldingID = h.ID
				m.salesMode = true
				m.cursor = 0
				m.sidebar = false
				m.openSale(nil)
			}
		case "v":
			if m.purchaseHoldingID != 0 {
				m.salesMode = !m.salesMode
				m.cursor = 0
				m.view.GotoTop()
			}
		case "+", "=":
			if m.page == 8 && m.years < 50 {
				m.years++
			}
		case "-":
			if m.page == 8 && m.years > 1 {
				m.years--
			}
		case "i":
			if m.page == 1 && len(m.snapshot.Accounts) > 0 {
				a := m.snapshot.Accounts[m.cursor]
				m.openTradeImport(a.ID, portfolio.Stock)
			} else if kind, ok := pageKinds[m.page]; ok && kind.Investment() && m.purchaseHoldingID == 0 && len(m.snapshot.Accounts) > 0 {
				account := m.snapshot.Accounts[0].ID
				if h := m.currentHolding(); h != nil {
					account = h.AccountID
				}
				m.openTradeImport(account, kind)
			} else if m.page == 9 {
				m.openSimple("import", "CSV / ZIP / AMFI file path", "")
			}
		case "a":
			if m.page == 9 {
				return m, m.work(func() (string, error) {
					data, err := market.Download(m.ctx, market.AMFIURL)
					if err != nil {
						return "", err
					}
					return market.Import(m.ctx, m.store, data)
				})
			}
		case "pgdown", "pgup", "home", "end":
			var cmd tea.Cmd
			m.view, cmd = m.view.Update(msg)
			return m, cmd
		}
		m.renderContent()
		return m, nil
	}
	if m.editor != nil {
		f := &m.editor.fields[m.editor.focus]
		var cmd tea.Cmd
		f.input, cmd = f.input.Update(msg)
		m.renderContent()
		return m, cmd
	}
	var cmd tea.Cmd
	m.view, cmd = m.view.Update(msg)
	return m, cmd
}

func (m *Model) resize() {
	m.view.Width = max(20, m.width-28)
	m.view.Height = max(3, m.height-7)
	m.analysisSearch.Width = max(15, m.view.Width-6)
	if m.editor != nil {
		for i := range m.editor.fields {
			m.editor.fields[i].input.Width = max(12, m.view.Width-4)
		}
	}
	m.renderContent()
}

func (m *Model) holdings() []portfolio.Holding {
	var out []portfolio.Holding
	for _, h := range m.snapshot.Holdings {
		match := m.page == 3 && h.Kind == portfolio.Stock ||
			m.page == 4 && h.Kind == portfolio.MutualFund ||
			m.page == 5 && h.Kind == portfolio.HomeLoan ||
			m.page == 6 && h.Kind == portfolio.Land ||
			m.page == 7 && (h.Kind == portfolio.Cash || h.Kind == portfolio.Other)
		match = match || m.page == 10 && h.Kind == portfolio.Gold || m.page == 11 && h.Kind == portfolio.Silver ||
			m.page == pageDebt && h.Kind == portfolio.Debt
		if match {
			out = append(out, h)
		}
	}
	return out
}

func (m *Model) currentHolding() *portfolio.Holding {
	if !holdingPage(m.page) || m.purchaseHoldingID != 0 {
		return nil
	}
	hs := m.holdings()
	if m.cursor < 0 || m.cursor >= len(hs) {
		return nil
	}
	return &hs[m.cursor]
}

func (m *Model) clamp() {
	n := len(m.holdings())
	if m.page == 1 {
		n = len(m.snapshot.Accounts)
	}
	if m.purchaseHoldingID != 0 {
		n = len(m.purchases())
		if m.salesMode {
			n = len(m.sales())
		}
	}
	if m.page == pageAnalysis {
		n = len(m.snapshot.Watchlist)
		if m.analysisPicker {
			n = len(m.analysisMatches())
		}
	}
	m.cursor = max(0, min(m.cursor, n-1))
}

func (m *Model) accountName(id int64) string {
	for _, a := range m.snapshot.Accounts {
		if a.ID == id {
			return a.Name
		}
	}
	return "(missing account)"
}

func (m *Model) renderContent() {
	content := ""
	switch {
	case m.page == pageAnalysis && m.analysisPicker:
		content = m.analysisPickerView()
	case m.editor != nil:
		e := m.editor
		var b strings.Builder
		b.WriteString(accent.Render(strings.ToUpper(e.kind)+" EDITOR") + "\n")
		b.WriteString("Tab / Shift+Tab: fields | Ctrl+S: save | Esc: cancel\n\n")
		if e.kind == "holding" {
			b.WriteString("Kinds: stock, mutual_fund, gold, silver, debt, home_loan, land, cash, other\n")
			b.WriteString("Loan: price = outstanding, units = 1, return = interest, flow = EMI.\n")
			b.WriteString("Other assets: price per unit, flow = monthly contribution.\n")
			b.WriteString("Identifiers: RELIANCE (NSE) | BSE:500325 | 120503 (AMFI)\n")
			var accounts []string
			for _, a := range m.snapshot.Accounts {
				accounts = append(accounts, fmt.Sprintf("%d=%s", a.ID, a.Name))
			}
			b.WriteString("Account IDs: " + strings.Join(accounts, ", ") + "\n\n")
		}
		for i, f := range e.fields {
			label := f.label
			if i == e.focus {
				label = accent.Render("> " + label)
			}
			b.WriteString(label + "\n" + f.input.View() + "\n\n")
		}
		content = b.String()
	case m.confirm != nil:
		content = bad.Render("Delete "+m.confirm.name+"?") + "\n\nPress y to delete, n / Esc to cancel.\nAccounts with holdings cannot be deleted.\nHolding deletion also deletes its valuation history."
	case m.purchaseHoldingID != 0:
		content = m.purchasesView()
	case m.historyID != 0:
		var b strings.Builder
		b.WriteString(accent.Render("VALUATION HISTORY (latest 100)") + "\n\n")
		for _, v := range m.history {
			fmt.Fprintf(&b, "%s  %s  %s\n", v.Date, portfolio.INR(v.Price), v.Source)
		}
		content = b.String()
	default:
		switch m.page {
		case 0:
			content = m.overview()
		case 1:
			content = m.accountsView()
		case 2:
			content = m.accountTotalsView()
		case 8:
			content = m.projectionsView()
		case 9:
			content = m.pricesView()
		case pageAnalysis:
			content = m.analysisView()
		default:
			content = m.holdingsView()
		}
	}
	m.view.SetContent(lipgloss.NewStyle().Width(m.view.Width).Render(content))
}

func (m *Model) overview() string {
	var assets, debt float64
	byKind := map[portfolio.Kind]float64{}
	var oldest string
	for _, h := range m.snapshot.Holdings {
		v := h.Value()
		if v < 0 {
			debt -= v
		} else {
			assets += v
		}
		byKind[h.Kind] += v
		if oldest == "" || h.AsOf < oldest {
			oldest = h.AsOf
		}
	}
	var b strings.Builder
	b.WriteString(accent.Render("YOUR NET WORTH") + "\n\n")
	fmt.Fprintf(&b, "Net worth    %s\nAssets       %s\nLiabilities  %s\n\n", portfolio.INR(assets-debt), portfolio.INR(assets), portfolio.INR(debt))
	fmt.Fprintf(&b, "%d accounts  |  %d holdings\n\n", len(m.snapshot.Accounts), len(m.snapshot.Holdings))
	for _, k := range portfolio.Kinds {
		fmt.Fprintf(&b, "%-14s %s\n", k, portfolio.INR(byKind[k]))
	}
	if oldest != "" {
		fmt.Fprintf(&b, "\nOldest holding valuation: %s\nPrices are dated snapshots, not live quotes.\n", oldest)
	}
	if len(m.snapshot.Accounts) == 0 {
		b.WriteString("\nGet started:\n1. Select Accounts, press n to add an account.\n2. Select an asset category, press n to add an asset or loan.\n3. Use Price updates to import EOD prices or AMFI NAVs.\n")
	}
	b.WriteString("\nAll amounts in INR. Home loans reduce net worth.\nReference numbers are stored locally; do not store passwords.")
	return b.String()
}

func (m *Model) accountsView() string {
	var b strings.Builder
	b.WriteString(accent.Render("ACCOUNTS") + "   n new | e edit | d delete | i import trades\n\n")
	if len(m.snapshot.Accounts) == 0 {
		b.WriteString("No accounts yet. Press n to add a bank, broker, lender or property account.")
	}
	for i, a := range m.snapshot.Accounts {
		var balance float64
		for _, h := range m.snapshot.Holdings {
			if h.AccountID == a.ID {
				balance += h.Value()
			}
		}
		nameWidth := max(10, min(22, m.view.Width-44))
		line := fmt.Sprintf("%-4d %-*s %-14s %s", a.ID, nameWidth, clip(a.Name, nameWidth), clip(a.Institution, 14), portfolio.INR(balance))
		if i == m.cursor {
			line = selected.Render(line)
		}
		b.WriteString(line + "\n")
	}
	if len(m.snapshot.Accounts) > 0 {
		a := m.snapshot.Accounts[m.cursor]
		fmt.Fprintf(&b, "\nSelected: %s\nInstitution: %s\nReference: %s\nNotes: %s\n", a.Name, a.Institution, a.Reference, a.Notes)
	}
	return b.String()
}

func (m *Model) accountTotalsView() string {
	type kindKey struct {
		account int64
		kind    portfolio.Kind
	}
	breakdown := []struct {
		kind  portfolio.Kind
		label string
	}{
		{portfolio.Stock, "Stocks"}, {portfolio.MutualFund, "Mutual funds"}, {portfolio.Gold, "Gold"}, {portfolio.Silver, "Silver"}, {portfolio.Debt, "Debt"},
	}
	balances := make(map[int64]float64)
	byKind := make(map[kindKey]float64)
	present := make(map[kindKey]bool)
	var total float64
	for _, h := range m.snapshot.Holdings {
		balances[h.AccountID] += h.Value()
		// Account ID 0 collects the overall per-kind totals.
		for _, key := range []kindKey{{h.AccountID, h.Kind}, {0, h.Kind}} {
			byKind[key] += h.Value()
			present[key] = true
		}
		total += h.Value()
	}
	share := func(value float64) string {
		if total == 0 {
			return "N/A"
		}
		return fmt.Sprintf("%.2f%%", value/total*100)
	}
	nameWidth := max(12, min(30, m.view.Width-40))
	writeBreakdown := func(b *strings.Builder, account int64) {
		for _, k := range breakdown {
			if key := (kindKey{account, k.kind}); present[key] {
				fmt.Fprintf(b, "  %-*s %22s %15s\n", nameWidth-2, k.label, portfolio.INR(byKind[key]), share(byKind[key]))
			}
		}
	}
	var b strings.Builder
	b.WriteString(accent.Render("ALL HOLDINGS - ACCOUNT TOTALS") + "\n\n")
	fmt.Fprintf(&b, "%-*s %22s %15s\n", nameWidth, "Account", "Value INR", "% of net worth")
	for _, a := range m.snapshot.Accounts {
		value := balances[a.ID]
		fmt.Fprintf(&b, "%-*s %22s %15s\n", nameWidth, clip(a.Name, nameWidth), portfolio.INR(value), share(value))
		writeBreakdown(&b, a.ID)
	}
	if len(m.snapshot.Accounts) == 0 {
		b.WriteString("No accounts yet. Add an account in Accounts.\n")
	}
	b.WriteString(strings.Repeat("-", nameWidth+39) + "\n")
	fmt.Fprintf(&b, "%-*s %22s %15s\n", nameWidth, "TOTAL", portfolio.INR(total), share(total))
	writeBreakdown(&b, 0)
	return b.String()
}

func clip(s string, n int) string {
	return lipgloss.NewStyle().MaxWidth(n).Render(strings.ReplaceAll(strings.ReplaceAll(s, "\n", " "), "\t", " "))
}

func (m *Model) holdingsView() string {
	var b strings.Builder
	keys := "   n new | e edit | d delete | h history | p buys | s sell"
	if pageKinds[m.page].Investment() {
		keys += " | i import trades"
	}
	b.WriteString(accent.Render(strings.ToUpper(pages[m.page])) + keys + "\n")
	nameWidth := max(10, min(22, m.view.Width-46))
	wide := m.view.Width >= 116
	if wide {
		nameWidth = max(10, min(22, m.view.Width-103))
	}
	if wide {
		fmt.Fprintf(&b, "%-*s %7s %12s %10s %14s %14s %9s %10s\n", nameWidth, "Holding", "Units", "Avg Buy INR", "Latest INR", "Invested INR", "Value INR", "Gain %", "As of")
	} else {
		nameWidth = max(8, min(22, m.view.Width-49))
		fmt.Fprintf(&b, "%-*s %7s %8s %7s %9s %5s %7s\n", nameWidth, "Holding", "Units", "Avg Buy", "Latest", "Invested", "Value", "Gain %")
	}
	hs := m.holdings()
	if len(hs) == 0 {
		b.WriteString("\nNo holdings here. Press n to add one (create an account first).\n")
	}
	for i, h := range hs {
		gain, avg, invested := "N/A", "N/A", "N/A"
		if h.Kind.Investment() && h.PurchaseCount > 0 {
			invested = fmt.Sprintf("%.2f", h.Cost)
		}
		if v, ok := h.AverageCost(); ok {
			avg = fmt.Sprintf("%.2f", v)
		}
		if v, ok := h.GainPercent(); ok {
			gain = fmt.Sprintf("%+.2f%%", v)
		}
		line := fmt.Sprintf("%-*s %7g %8s %7.2f %9s %5.2f %7s", nameWidth, clip(h.Name, nameWidth), h.Units, avg, h.Price, invested, h.Value(), gain)
		if wide {
			line = fmt.Sprintf("%-*s %7g %12s %10.2f %14s %14.2f %9s %10s", nameWidth, clip(h.Name, nameWidth), h.Units, avg, h.Price, invested, h.Value(), gain, h.AsOf)
		}
		if i == m.cursor {
			line = selected.Render(line)
		}
		b.WriteString(line + "\n")
		if !wide {
			fmt.Fprintf(&b, "  As of %s\n", h.AsOf)
		}
	}
	if len(hs) > 0 {
		h := hs[m.cursor]
		fmt.Fprintf(&b, "\nSelected: %s\nAccount: %s | ID: %d\nIdentifier: %s\nUnits: %g | Unit price: %s\nAnnual return / loan interest: %.2f%%\nMonthly contribution / EMI: %s\nNotes: %s\n",
			h.Name, m.accountName(h.AccountID), h.ID, h.Symbol, h.Units, portfolio.INR(h.Price), h.AnnualReturn, portfolio.INR(h.MonthlyFlow), h.Notes)
		if avg, ok := h.AverageCost(); ok {
			gain, _ := h.GainPercent()
			fmt.Fprintf(&b, "Average purchase price: %s\nInvested: %s | Unrealized gain/loss: %s (%+.2f%%)\n", portfolio.INR(avg), portfolio.INR(h.Cost), portfolio.INR(h.Value()-h.Cost), gain)
		} else if h.Kind.Investment() {
			if h.PurchaseCount > 0 {
				b.WriteString("Position closed: no remaining invested cost or unrealized gain.\n")
			} else {
				b.WriteString("Purchase cost unknown. Press p to record purchases; gain/loss is N/A.\n")
			}
		}
		if h.PurchaseCount > 0 {
			fmt.Fprintf(&b, "Total purchased: %s | Realized FIFO gain/loss: %s\n", portfolio.INR(h.TotalPurchased), portfolio.INR(h.Realized))
		}
	}
	return b.String()
}

func (m *Model) projectionsView() string {
	points, err := portfolio.Project(m.snapshot.Holdings, m.years)
	if err != nil {
		return bad.Render(err.Error())
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s  +/- horizon: %d years\n\n", accent.Render("FUTURE NET WORTH"), m.years)
	b.WriteString("Scenario from current recorded balances (not a guaranteed return).\n")
	b.WriteString("Assets compound at expected annual return; contributions at month end.\n")
	b.WriteString("Loans accrue interest monthly less EMI, floored at zero.\n")
	b.WriteString("Contributions/EMIs are external cash flows, not debited from cash holdings.\n")
	b.WriteString("No taxes, inflation, fees or cross-account transfers modeled.\n\n")
	fmt.Fprintf(&b, "%-5s %20s %20s %20s\n", "Year", "Assets", "Debt", "Net worth")
	for _, p := range points {
		fmt.Fprintf(&b, "%-5d %20s %20s %20s\n", p.Year, portfolio.INR(p.Assets), portfolio.INR(p.Liabilities), portfolio.INR(p.NetWorth))
	}
	for _, h := range m.snapshot.Holdings {
		if h.Kind == portfolio.HomeLoan && h.MonthlyFlow <= h.Units*h.Price*h.AnnualReturn/1200 && h.Price > 0 {
			fmt.Fprintf(&b, "\nWARNING: %s EMI does not cover initial monthly interest.\n", h.Name)
		}
	}
	return b.String()
}

func (m *Model) pricesView() string {
	report := ""
	if m.priceReport != "" {
		report = "\n\nLAST IMPORT RESULT\n" + m.priceReport + "\n"
	}
	return accent.Render("END-OF-DAY PRICE UPDATES") + report + `

i  Import local CSV, ZIP bhavcopy, or AMFI NAVAll.txt
n  Download NSE equity bhavcopy for a trading date
a  Download and apply latest published AMFI mutual-fund NAVs

Price identifiers must match the holding:
  NSE:RELIANCE or RELIANCE (NSE EQ series only)
  BSE:500325    (BSE security code)
  AMFI:120503 or 120503 (AMFI scheme code, not fund name)

Use the same database for TUI and CLI (check the database path).
After a CLI import, press r to reload an already-open TUI.
Saving a holding applies eligible cached prices automatically.
Gold/silver/debt ETFs use the same NSE/BSE bhavcopy prices as stocks.
Examples: NSE:GOLDBEES, NSE:SILVERBEES and NSE:LIQUIDBEES.

If automatic NSE download is blocked, get the cash-market
UDiFF bhavcopy CSV/ZIP in your browser, then import it:
` + market.NSEReportsURL + "\n" + market.BSEReportsURL + `

CLI alternatives:
  worth -db portfolio.db import /path/to/bhav.csv.zip
  worth -db portfolio.db refresh -source nse -date YYYY-MM-DD
  worth -db portfolio.db refresh -source amfi

Generic CSV header: kind,symbol,price,date
  stock,NSE:RELIANCE,1400.50,2026-10-20
  mutual_fund,AMFI:120503,99.50,2026-10-20

Home loans, land, cash and other assets use manual valuations.
Select a holding and press e to update its price and date.
Imports retain dated prices and per-holding unit-price history.
Older EOD data will not overwrite a newer holding valuation.
No account information is sent to market-data sources.`
}

func (m *Model) View() string {
	if m.width == 0 {
		return "Loading Worth..."
	}
	if m.width < 86 || m.height < 22 {
		return clip("Worth needs a terminal at least 86 columns x 22 rows.\nResize the window, or press Ctrl+C to quit.", max(1, m.width))
	}
	var sidebar strings.Builder
	sidebar.WriteString(accent.Render("PORTFOLIO") + "\n\n")
	// Scroll the page list around the selection when the terminal is short.
	visible := max(1, m.view.Height-2)
	first := max(0, min(m.page-visible/2, len(pages)-visible))
	for i, p := range pages {
		if i < first || i >= first+visible {
			continue
		}
		line := "  " + p
		if i == m.page {
			line = selected.Render("> " + p)
		}
		sidebar.WriteString(line + "\n")
	}
	left, right := panel, panel
	if m.sidebar {
		left = left.BorderForeground(lipgloss.Color("#A78BFA"))
	} else {
		right = right.BorderForeground(lipgloss.Color("#A78BFA"))
	}
	header := accent.Render("WORTH") + "  Net worth & accounts  |  INR"
	body := lipgloss.JoinHorizontal(lipgloss.Top,
		left.Width(20).Height(m.view.Height).Render(strings.TrimRight(sidebar.String(), "\n")),
		right.Width(m.view.Width+2).Height(m.view.Height).Render(m.view.View()))
	status := m.status
	if m.failed {
		status = bad.Render("Error: " + status)
	} else if m.busy {
		status = accent.Render(status)
	}
	return lipgloss.JoinVertical(lipgloss.Left, header, body,
		clip(status, m.width),
		muted.Render("Tab panel | Up/Down navigate | PgUp/PgDn scroll | r reload | q quit"),
		muted.Render(clip("Database: "+m.path, m.width)))
}

func (m *Model) openEditor(kind string, id int64, labels, values []string) {
	e := &editor{kind: kind, id: id}
	for i, label := range labels {
		input := textinput.New()
		input.CharLimit = 500
		input.Width = max(12, m.view.Width-4)
		input.SetValue(values[i])
		if i == 0 {
			input.Focus()
		}
		e.fields = append(e.fields, field{label: label, input: input})
	}
	m.editor = e
	m.sidebar = false
	m.historyID = 0
	m.view.GotoTop()
}

func (m *Model) openAccount(a *portfolio.Account) {
	if a == nil {
		a = &portfolio.Account{}
	}
	m.openEditor("account", a.ID, []string{"Name", "Institution / broker / lender", "Reference (prefer masked number)", "Notes"}, []string{a.Name, a.Institution, a.Reference, a.Notes})
}

func (m *Model) openTradeImport(account int64, kind portfolio.Kind) {
	m.openEditor("trade import", account,
		[]string{"Trade TXT path (account: " + m.accountName(account) + ")", "Kind for missing holdings: stock, mutual_fund, gold, silver, debt"},
		[]string{"", string(kind)})
}

func (m *Model) openHolding(h *portfolio.Holding) {
	if len(m.snapshot.Accounts) == 0 {
		m.failed = true
		m.status = "Create an account first (Accounts > n)."
		return
	}
	if h == nil {
		kind, ok := pageKinds[m.page]
		if !ok {
			kind = portfolio.Other
		}
		h = &portfolio.Holding{AccountID: m.snapshot.Accounts[0].ID, Kind: kind, Units: 1, AsOf: storage.Today()}
	}
	if h.PurchaseCount > 0 {
		m.status = "Units come from purchases. Use p to add/edit buys; stock/gold/silver/debt categories may be reclassified."
		m.failed = false
	}
	m.openEditor("holding", h.ID,
		[]string{"Name", "Account ID", "Kind", "Price identifier (stocks / funds)", "Units (1 for balances / loans)", "Price per unit / outstanding INR", "Valuation date YYYY-MM-DD", "Expected annual return / loan interest %", "Monthly contribution / EMI INR", "Notes"},
		[]string{h.Name, strconv.FormatInt(h.AccountID, 10), string(h.Kind), h.Symbol, number(h.Units), number(h.Price), h.AsOf, number(h.AnnualReturn), number(h.MonthlyFlow), h.Notes})
}

func number(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func (m *Model) openSimple(kind, label, value string) {
	m.openEditor(kind, 0, []string{label}, []string{value})
}

func (m *Model) updateEditor(msg tea.KeyMsg) tea.Cmd {
	e := m.editor
	switch msg.String() {
	case "esc":
		m.editor = nil
		m.view.GotoTop()
		m.renderContent()
		return nil
	case "tab", "shift+tab", "down", "up", "enter":
		delta := 1
		if msg.String() == "shift+tab" || msg.String() == "up" {
			delta = -1
		}
		e.fields[e.focus].input.Blur()
		e.focus = (e.focus + delta + len(e.fields)) % len(e.fields)
		cmd := e.fields[e.focus].input.Focus()
		m.renderContent()
		line := 3 + e.focus*3
		if e.kind == "holding" {
			line += 7
		}
		m.view.SetYOffset(max(0, line-m.view.Height+4))
		return cmd
	case "ctrl+s":
		fn, err := m.saveEditor()
		if err != nil {
			m.failed = true
			m.status = err.Error()
			return nil
		}
		return m.work(fn)
	}
	var cmd tea.Cmd
	e.fields[e.focus].input, cmd = e.fields[e.focus].input.Update(msg)
	m.renderContent()
	return cmd
}

func (m *Model) saveEditor() (func() (string, error), error) {
	e := m.editor
	v := func(i int) string { return strings.TrimSpace(e.fields[i].input.Value()) }
	switch e.kind {
	case "trade import":
		filename, kind, account := v(0), portfolio.Kind(v(1)), e.id
		if filename == "" {
			return nil, fmt.Errorf("trade TXT path is required")
		}
		if !kind.Investment() {
			return nil, fmt.Errorf("kind must be stock, mutual_fund, gold, silver or debt")
		}
		return func() (string, error) {
			data, err := market.ReadFile(filename)
			if err != nil {
				return "", err
			}
			return m.store.ImportTrades(m.ctx, account, kind, data)
		}, nil
	case "purchase", "sale":
		units, err := strconv.ParseFloat(v(1), 64)
		if err != nil {
			return nil, fmt.Errorf("purchase units must be a number")
		}
		price, err := strconv.ParseFloat(v(2), 64)
		if err != nil {
			return nil, fmt.Errorf("purchase price must be a number")
		}
		p := portfolio.Purchase{ID: e.id, HoldingID: m.purchaseHoldingID, Date: v(0), Units: units, Price: price}
		if err := p.Validate(); err != nil {
			return nil, err
		}
		if e.kind == "sale" {
			return func() (string, error) {
				return "Sale saved; remaining units, FIFO cost and realized gain updated.", m.store.SaveSale(m.ctx, portfolio.Sale(p))
			}, nil
		}
		return func() (string, error) {
			return "Purchase saved; holding units and FIFO cost updated.", m.store.SavePurchase(m.ctx, p)
		}, nil
	case "account":
		a := portfolio.Account{ID: e.id, Name: v(0), Institution: v(1), Reference: v(2), Notes: v(3)}
		if a.Name == "" {
			return nil, fmt.Errorf("account name is required")
		}
		return func() (string, error) { return "Account saved.", m.store.SaveAccount(m.ctx, a) }, nil
	case "holding":
		account, err := strconv.ParseInt(v(1), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("account ID must be a number")
		}
		h := portfolio.Holding{ID: e.id, Name: v(0), AccountID: account, Kind: portfolio.Kind(strings.ToLower(v(2))), Symbol: v(3), AsOf: v(6), Notes: v(9)}
		for _, existing := range m.snapshot.Holdings {
			if existing.ID == h.ID {
				h.PurchaseCount = existing.PurchaseCount
			}
		}
		for _, f := range []struct {
			index  int
			target *float64
		}{{4, &h.Units}, {5, &h.Price}, {7, &h.AnnualReturn}, {8, &h.MonthlyFlow}} {
			value, err := strconv.ParseFloat(v(f.index), 64)
			if err != nil {
				return nil, fmt.Errorf("%s must be a number (no commas)", e.fields[f.index].label)
			}
			*f.target = value
		}
		if err := h.Validate(); err != nil {
			return nil, err
		}
		return func() (string, error) { return "Holding saved.", m.store.SaveHolding(m.ctx, h) }, nil
	case "import":
		filename := v(0)
		if filename == "" {
			return nil, fmt.Errorf("file path is required")
		}
		return func() (string, error) {
			data, err := market.ReadFile(filename)
			if err != nil {
				return "", err
			}
			return market.Import(m.ctx, m.store, data)
		}, nil
	case "nse":
		address, err := market.NSEURL(v(0))
		if err != nil {
			return nil, err
		}
		return func() (string, error) {
			data, err := market.Download(m.ctx, address)
			if err != nil {
				return "", err
			}
			return market.Import(m.ctx, m.store, data)
		}, nil
	}
	return nil, fmt.Errorf("unknown editor %q", e.kind)
}

// Run owns the Bubble Tea session; cancellation also stops any pending downloads.
func Run(ctx context.Context, store *storage.Store, path string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	_, err := tea.NewProgram(New(ctx, store, path), tea.WithAltScreen(), tea.WithContext(ctx)).Run()
	return err
}

var _ tea.Model = (*Model)(nil)
