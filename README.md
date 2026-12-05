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
2. Select an asset category and press `n`. The editor shows
   available account IDs. Enter a holding, its quantity, current unit price,
   valuation date, expected annual return, and optional monthly contribution.
3. Select **Price updates** to import market prices or download published NAVs.
4. On **Land** or **Unlisted stocks**, edit a holding's price or calculate it
   using its annual appreciation rate.

**All holdings** is a read-only account summary: each account's net holding
value, its percentage of total net worth, and a **TOTAL** value row. Loans
reduce the account value. Percentages use signed net worth, so asset accounts
can exceed 100% when offset by debt; all percentages are `N/A` when total net
worth is zero. Manage individual holdings and trades in the asset categories,
and account details in **Accounts**.

| Key | Action |
| --- | --- |
| `Tab` / `Shift+Tab` | Switch sidebar / content focus |
| `Up` / `Down`, `k` / `j` | Navigate pages or records in the focused panel |
| `Enter` | Focus content |
| `PgUp` / `PgDn`, `Home` / `End` | Scroll content |
| `n` | New account / holding; on Price updates, download NSE for a date |
| `e` | Edit selected account / holding |
| `c` | On Land / Unlisted stocks: calculate the selected price using its annual rate |
| `d` | Delete selected record, with `y` / `n` confirmation |
| `h` | Show selected holding's latest 100 unit-price valuations |
| `p` | Open purchases for selected stock, mutual fund, gold, silver or debt ETF |
| `s` | Record a sale for the selected investment |
| `v` | Toggle purchases / sales inside the trade ledger |
| `t` | Show the selected investment's combined, read-only trade history |
| `i` | In Accounts: import trade TXT into the selected account; on Indian stocks, Mutual funds, Gold ETFs, Silver ETFs or Debt: import trade TXT of that kind; in Price updates: import prices |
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
| `gold` | Gold ETF units and market price per unit | Expected annual return | New investment |
| `silver` | Silver ETF units and market price per unit | Expected annual return | New investment |
| `debt` | Debt / liquid / bond ETF units and market price per unit | Expected annual return | New investment |
| `home_loan` | **1** and positive outstanding balance | Loan interest | EMI |
| `land` | **1** and total estimated value, or area and price per unit | Expected appreciation | Additional investment |
| `unlisted_stock` | Shares and manually valued price per share | Expected appreciation | Additional investment |
| `cash` | **1** and current bank / cash balance | Expected interest, or zero | Savings contribution |
| `other` | Units and manual value | Expected annual return | Additional investment |

All amounts are INR. Loans are stored as positive balances and subtracted from
net worth. Annual rates are percentages, not decimals: enter `12` for 12%.
Use ungrouped numeric input, for example `125000.50`, not `1,25,000.50`.
Manual valuations require an explicit `YYYY-MM-DD` date.

### Land and unlisted-stock price updates

Select a holding on **Land** or **Unlisted stocks**. Press `e` to edit its unit
price and valuation date, or `c` to calculate its unit price at a new date.
Calculation compounds the current unit price at the holding's annual rate:
`price * (1 + rate / 100) ^ (elapsed days / 365)`. Monthly flows are not
included. The calculation date must be later than the current valuation date.
Each update affects only the selected holding, even if identifiers match, and
is recorded in its valuation history. Units are unchanged.

### Gold and silver ETFs

Use the **Gold ETFs** and **Silver ETFs** panels, or choose `gold` / `silver`
in a holding editor. These categories track ETFs, not physical metal. Enter
an exchange identifier such as `GOLDBEES` / `NSE:GOLDBEES`,
`SILVERBEES` / `NSE:SILVERBEES`, or an explicit BSE security code.
NSE EQ and BSE bhavcopy prices update these holdings just like stocks;
there is no need to import a separate metal-price report. Cached stock prices
also apply when saving metal ETF holdings. Existing stock ETF holdings can be
reclassified as gold or silver by editing their kind without losing purchases.

### Debt ETFs

The **Debt** panel (kind `debt`) works the same way for exchange-traded debt
instruments such as `LIQUIDBEES`, Bharat Bond ETFs or other bond ETFs. They use
NSE/BSE bhavcopy prices, support purchases, FIFO sales and trade TXT imports,
and appear as a separate **Debt** line in the All holdings account totals.
Existing stock ETF holdings can be reclassified as `debt` without losing purchases.
Debt mutual funds priced by AMFI NAV should stay under `mutual_fund`.

### Purchase records and gain/loss

Select an investment and press `p` to open its **Purchases** screen:
`n` adds a purchase; `e` edits the selected purchase; `d` deletes it after
confirmation. Each purchase stores its date, units, and price **per unit**.
Save with `Ctrl+S`; `Esc` returns to holdings.

**After the first purchase, purchased units minus sold units replace the manually entered
holding quantity. Enter all purchases for the holding, including earlier buys.**
Further buys increase its units automatically; editing or deleting a purchase
recalculates units and FIFO cost atomically. Manual quantity edits are blocked when
purchases exist. The last purchase cannot be deleted: edit it, or delete the
holding. Deleting a holding also deletes its purchases and sales.

* Invested cost = cost of the **remaining unsold FIFO lots**.
* Average purchase price = remaining invested cost / remaining units.
  Before any sales, this is the weighted average of all purchases.
* Unrealized gain/loss = current holding value - invested cost.
* Gain/loss % = unrealized gain/loss / invested cost * 100.

The main holdings table shows **Units**, **Avg Buy**, **Latest**, **Invested**,
**Value** and **Gain %** (signed, so negative means loss), in that order. Latest
is the current recorded **per-unit** market price. Invested is the remaining
cost basis, not the market value or all-time purchase spend. Wider terminals
show the valuation date on the same row; narrower terminals show it on a
second row.
Total historical purchase spend and realized FIFO gains appear in the details.
Existing holdings retain their balances and show `N/A` until purchases are
recorded: the app never invents purchase prices from current market values.
Loans, land, cash and other assets show `N/A` for gain.

Market-price imports never change trade records or invested cost.
Changing the account or instrument of a holding with purchases is blocked to
avoid applying purchase costs to the wrong investment.

### Selling investments (FIFO)

Select a stock, mutual fund, gold, silver or debt ETF and press **`s`**. Enter
the sale date, quantity and **per-unit sale price**, then `Ctrl+S` to save.
Record all historical purchases first: manually entered holding quantities
have no purchase cost and cannot supply FIFO sale lots.

In the ledger, `v` switches between purchases and sales; `n`, `e`, and `d`
add, edit or delete the selected type of record. Deletions require confirmation.
Every change recalculates the complete dated ledger in one transaction.
Overselling, selling before sufficient purchases, or editing/deleting a buy
so that an existing sale becomes invalid is rejected without changing data.

Press **`t`** on a selected investment to view its **trade history**: every buy
and sale in FIFO order (same-day buys before sales), with amount, units held
after each trade, and the realized FIFO gain/loss of each sale. The view is
read-only; press `p` to switch to the editable ledger or `Esc` to return.

Sales consume the oldest available purchase lots first, ordered by purchase
date and record ID. On the same date, all buys precede all sales, and sale IDs
break ties. Remaining units and invested cost decrease accordingly. Realized
gain/loss is sale proceeds minus the cost of the FIFO lots consumed.
For example, buy 10 units at 100 and 20 at 200, then sell 15 at 250:
15 units remain, invested cost is 3,000, average remaining buy is 200, and
realized gain is 1,750.

Selling all units leaves a closed zero-unit holding, retaining trades and
realized gains. Unrealized gain % and average buy become `N/A`; invested cost
is zero. A new buy reopens the position. Projections use remaining balances;
configured future contributions still apply until you set them to zero.

**Sale proceeds do not automatically credit a cash account.** Update your
cash holding separately to keep total net worth accurate. This ledger does
not include brokerage/fees, taxes, splits or other corporate actions and does
not annualize returns (no XIRR).

Existing databases are upgraded automatically to support zero-unit closed
positions while preserving holdings, valuations, purchases and price history.
Back up the database before upgrading.

### Import broker purchase lots from TXT

In **Accounts**, select the destination account and press **`i`**. Enter the
TXT path and the kind for newly created holdings (`stock`, `mutual_fund`, `gold`,
`silver` or `debt`), then `Ctrl+S`. Pressing **`i`** on an investment panel
(for example **Debt**) presets that kind and uses the selected holding's account
(or the first account when the panel is empty). Or use:

```sh
./worth -db ./portfolio.db import-trades -account 1 trades.txt
# For a file of new gold ETF holdings:
./worth -db ./portfolio.db import-trades -account 1 -kind gold trades.txt
# For debt ETFs such as LIQUIDBEES:
./worth -db ./portfolio.db import-trades -account 1 -kind debt trades.txt
```

The supported format matches the supplied sample (tabs or whitespace):

```text
ZYDUSLIFE
Date    Qty.    Price       Age (days)    P&L
2026-09-04    5     1,131.70    48    -72.00
2026-09-03    10    1,138.90    48    -216.00
```

Multiple ticker/header/row blocks can appear in one file. Bare stock/ETF
tickers default to NSE; for mutual funds use AMFI scheme codes with
`-kind mutual_fund`. Date is `YYYY-MM-DD`; fractional quantities and comma-grouped
prices are supported. **These rows are purchases only**: the sample does not
contain sale directions. Age and P&L are ignored; app valuations determine gains.
Enter sales using the sale editor.

Import bhavcopy/NAV prices first when creating new holdings. Missing holdings
are created in the selected account using their latest cached market price/date,
with zero expected return and monthly flow (edit those assumptions afterwards).
If no market price exists, the import fails explicitly rather than using the
purchase price as today's value. Existing matching holdings keep their kind,
valuation, notes and forecast settings. Multiple matching holdings in one account
are ambiguous and cause an error.

Existing purchases are matched by instrument, account, date, quantity and unit
price; repeats are skipped. Identical lots repeated within a file preserve their
count, so reimporting the same file is idempotent. Without broker trade IDs,
separate genuine identical trades in different files cannot be distinguished
from duplicates: add these manually if needed. Imports **append missing lots**,
not replace or correct existing rows; edit corrections in the purchase ledger.

The entire file is imported atomically. Invalid rows or FIFO-invalid results
roll back new holdings and purchases. All imported purchase quantities count
toward the holding's total units (less recorded sales); an open-lots snapshot
must not be mixed with an already complete historical ledger.

### Import broker tradebook CSV

Import NSE EQ or MF tradebooks containing buys and sells:

```sh
./worth -db ./portfolio.db import-tradebook -account 1 tradebook-EQ.csv
./worth -db ./portfolio.db import NAVAll.txt
./worth -db ./portfolio.db import-tradebook -account 1 tradebook-MF.csv
```

Loading AMFI NAVAll.txt (including via refresh or the TUI) saves its ISIN-to-AMFI
scheme mappings for MF tradebooks. Both growth/payout and reinvestment ISINs
are recorded, including for schemes whose NAV is unavailable. Reimport NAVAll
to populate mappings for an existing database; older price imports did not
store ISINs. Mappings are retained across imports, and an ISIN with multiple
scheme codes is considered ambiguous rather than chosen automatically.

For missing or ambiguous ISINs, optionally supply `-mf-map funds.csv` with the
exact AMFI scheme code used for the holding. Explicit entries override saved
mappings; other ISINs continue to use saved mappings:

```csv
isin,amfi
INF000000001,123456
```

Import matching bhavcopy/NAV prices first or create the holdings manually.
New holdings use the latest cached price, not the trade price. EQ trades match
NSE tickers; MF trades match mapped AMFI codes. BSE equity trades, non-EQ
series and auction trades are rejected because their identifiers are not
interchangeable with NSE prices. Existing stock, gold, silver and debt ETF
holdings matching the same stock identifier retain their category.

The entire file is atomic. Sales require earlier purchase lots; a partial
tradebook can fail if it omits them. Imports retain broker trade IDs per
account, exchange and segment, making reimports idempotent and keeping distinct
trades even when their amounts match. Changed trade details are rejected.
Potential matches to ledger entries without trade IDs are rejected for manual
resolution instead of silently duplicating or discarding a trade. Deleting a
ledger entry also removes its imported ID; editing one causes an error on
reimport until reconciled. The ledger uses FIFO, with same-day purchases before
sales; same-day purchases from one import are ordered by execution time, while
existing records keep their insertion order. Brokerage, taxes and corporate
actions are not included. An earlier same-day purchase cannot be imported
after a later tradebook purchase for the same holding.

## EOD prices

This is **not a live trading terminal**. Values come from dated EOD reports,
published NAVs, or manual estimates. Each holding displays its own date.
Expected returns are independent assumptions,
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
gold,NSE:GOLDBEES,118.13,2026-10-21
silver,NSE:SILVERBEES,195.06,2026-10-21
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
* No inflation, tax, fees, corporate actions, sales ledger, currency
  conversion, or historical net-worth reconstruction is modeled. Valuation
  history records **unit prices**, not historical quantities or loan payments.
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
