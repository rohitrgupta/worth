# Worth

A local-first INR net-worth tracker built with Go, Bubble Tea, Bubbles,
Lip Gloss and SQLite. No server, signup, API key, or C compiler is needed.

The layout follows the supplied `ref/bb/debug` program: a catalog sidebar,
rounded panels with a purple focus border, keyboard navigation, and a detail
area. The reference sources are isolated under a separate Go module so their
unrelated application dependencies are not built with Worth.

## Run

Requires **Go 1.24 or newer**.

```sh
go build -o worth ./cmd/worth
./worth
# Or choose a database:
./worth -db ./portfolio.db
```

The default database is `worth/worth.db` under the OS user config directory
(`$XDG_CONFIG_HOME`, otherwise `~/.config` on Linux). New directories and
databases are created with owner-only permissions. Existing permissions are
not changed. The database is **not encrypted**; prefer masked account references
and never store passwords. No sample balances are inserted.

Use a terminal at least 86 columns by 22 rows, preferably 120 by 36.

## Workflow and controls

1. Select **Accounts**, press `n`, enter the bank, broker, lender or property
   account details, then `Ctrl+S` to save.
2. Select **All holdings** or an asset category and press `n`. The editor shows
   available account IDs. Enter a holding, its quantity, current unit price,
   valuation date, expected annual return, and optional monthly contribution.
3. Select **Price updates** to import market prices or download published NAVs.
4. Select **Projections**, then `+` / `-` to change the 1–50 year horizon.

| Key | Action |
| --- | --- |
| `Tab` / `Shift+Tab` | Switch sidebar / content focus |
| `Up` / `Down`, `k` / `j` | Navigate pages or records in the focused panel |
| `Enter` | Focus content |
| `PgUp` / `PgDn`, `Home` / `End` | Scroll content |
| `n` | New account / holding; on Price updates, download NSE for a date |
| `e` | Edit selected account / holding |
| `d` | Delete selected record, with `y` / `n` confirmation |
| `h` | Show selected holding's latest 100 unit-price valuations |
| `r` | Reload local data (does not fetch online prices) |
| `Esc` | Cancel editor / confirmation, or leave history |
| `q` / `Ctrl+C` | Quit (`Ctrl+C` also works inside editors) |

Inside editors, `Tab` / `Shift+Tab` or arrows select fields; `Ctrl+S` saves.
Validation or database errors leave the editor open with an explicit error.
Accounts with holdings cannot be deleted. Deleting a holding deletes its history.
Use scrolling to reach record details below longer lists.

### Asset types

| Kind | Units and price | Annual rate | Monthly flow |
| --- | --- | --- | --- |
| `stock` | Shares and price per share | Expected annual return | New investment |
| `mutual_fund` | Units and NAV | Expected annual return | SIP contribution |
| `home_loan` | **1** and positive outstanding balance | Loan interest | EMI |
| `land` | **1** and total estimated value, or area and price per unit | Expected appreciation | Additional investment |
| `cash` | **1** and current bank / cash balance | Expected interest, or zero | Savings contribution |
| `other` | Units and manual value | Expected annual return | Additional investment |

All amounts are INR. Loans are stored as positive balances and subtracted from
net worth. Annual rates are percentages, not decimals: enter `12` for 12%.
Use ungrouped numeric input, for example `125000.50`, not `1,25,000.50`.
Manual valuations require an explicit `YYYY-MM-DD` date.

## EOD prices

This is **not a live trading terminal**. Values come from dated EOD reports,
published NAVs, or manual estimates. The overview shows the oldest valuation;
each holding displays its own date. Expected returns are independent assumptions,
not estimated from a single day's market data.

Use the **same database** for the TUI and imports. Launching `./worth` without
`-db` uses the user config database, whereas `./worth -db worth.db` uses a file
relative to the current directory. CLI commands print the absolute database
path; compare it with the TUI's database footer. An import into a database
without holdings now explicitly warns about this.

Prices can be imported before or after creating holdings. Saving a stock or
mutual fund applies its latest cached price if that price's date is at least the
entered valuation date (including same-date corrections). This also works when
editing an existing holding's identifier. Set the initial valuation date
accurately: it defaults to today, and older EOD data intentionally does not
override newer manual valuations.

Use these exact identifiers:

* NSE EQ shares: `NSE:RELIANCE` or `RELIANCE` (ticker, **EQ series only**).
* BSE shares: `BSE:500325` (security code, not BSE ticker text).
* Mutual funds: `AMFI:120503` or `120503` (scheme code for the precise plan/option).

NSE and BSE are deliberately separate identifiers; imports cannot accidentally
replace an NSE valuation with a same-named BSE security.
Bare stock tickers default to NSE; BSE codes always require `BSE:`. Existing
bare identifiers are recognized during import and standardized when updated.
Import results distinguish updated holdings, holdings protected by newer
valuation dates, and market holdings with no matching price in this report.
After a CLI import, press `r` in an already-open TUI to reload the database.

### NSE download or manual fallback

```sh
./worth -db ./portfolio.db refresh -source nse -date 2026-10-19
```

This attempts the official UDiFF cash-market archive URL:

```text
https://nsearchives.nseindia.com/content/cm/BhavCopy_NSE_CM_0_0_0_YYYYMMDD_F_0000.csv.zip
```

Exchanges may block automatic requests. Weekends, holidays, and not-yet-published
reports also have no file. In that case, download the **cash-market UDiFF bhavcopy**
from [NSE reports](https://www.nseindia.com/all-reports), then:

```sh
./worth -db ./portfolio.db import ~/Downloads/BhavCopy_NSE_CM_0_0_0_20261019_F_0000.csv.zip
```

The same import is available with `i` in **Price updates**. CSV and ZIP containing
one CSV are supported. ZIP contents are read in memory, never extracted to disk.

### BSE

Download the equity UDiFF report from
[BSE Bhav Copy](https://www.bseindia.com/markets/MarketInfo/BhavCopy.aspx), then import
the CSV or ZIP. Modern UDiFF is identified using `Src=BSE`, and `FinInstrmId` is
matched to the holding's BSE security code.

Legacy NSE `SYMBOL,SERIES,CLOSE,TIMESTAMP` reports are also supported. Legacy
BSE `SC_CODE,CLOSE` files have no valuation date, so **add a `DATE` column** with
the report's actual trading date before import. Worth does not silently assume
today's date.

### Mutual funds / AMFI

```sh
./worth -db ./portfolio.db refresh -source amfi
```

Or press `a` in **Price updates**. This downloads the public
[AMFI NAV file](https://portal.amfiindia.com/spages/NAVAll.txt).
Both six-column and newer eight-column AMFI layouts are supported; NAV and Date
are located by column name. Alternatively, download the text file and import it:

```sh
curl --fail --location https://portal.amfiindia.com/spages/NAVAll.txt -o NAVAll.txt
./worth -db ./portfolio.db import NAVAll.txt
```

Only public report requests are sent; account details and balances never leave
the app. Downloads have a 45-second timeout and a 64 MiB size limit.

### Generic price CSV

For other EOD sources, convert to this format:

```csv
kind,symbol,price,date
stock,NSE:RELIANCE,1400.50,2026-10-19
stock,BSE:500325,1400.75,2026-10-19
mutual_fund,AMFI:120503,99.50,2026-10-19
```

CSV imports are validated before being committed in one transaction. Invalid
records fail the import, rather than partially changing a portfolio.
Non-EQ NSE rows and unavailable or zero source NAVs/prices are skipped and counted
(zero prices in a generic CSV are rejected).
Imports retain source/date prices, including unmatched securities, and
per-holding unit-price history. Older reports never replace newer holding
valuations; a same-date import can correct a price. Neither units nor expected
returns are changed by a price import.

## Forecast assumptions

* Assets: monthly rate `(1 + annual_return/100)^(1/12) - 1`, with contributions
  at each month's end.
* Loans: nominal annual interest divided by 12, then EMI deducted at month end.
  Balances stop at zero; insufficient EMI can increase debt and triggers a
  warning in the TUI.
* Contributions and EMIs are **external cash flows**. They are not also debited
  from a tracked cash account, and freed EMI is not reinvested after payoff.
* Each scenario starts from the currently recorded balances, even if their
  valuation dates differ. Year 0 is the current snapshot.
* No inflation, tax, fees, corporate actions, transaction ledger, currency
  conversion, or historical net-worth reconstruction is modeled. History
  records **unit prices**, not historical quantities or loan payments.
* Calculations use floating-point values to support fractional NAVs and units.
  This is a planning tool, not a double-entry accounting system.

```sh
./worth -db ./portfolio.db summary
./worth -db ./portfolio.db project -years 15
```

## Development and backup

```sh
go test ./...
go vet ./...
go build ./cmd/worth
```

The packages separate domain/projection logic (`pkg/portfolio`), SQLite storage
(`pkg/storage`), public price ingestion (`pkg/market`), and TUI (`pkg/tui`).
The entry point is `cmd/worth`.

Close Worth before copying the database for backup, or use SQLite's online backup
facility. Keep backups private: they contain your account references and balances.
