package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"worth/pkg/market"
	"worth/pkg/portfolio"
	"worth/pkg/storage"
	"worth/pkg/trades"
	"worth/pkg/tui"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "worth:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out, errOut io.Writer) error {
	flags := flag.NewFlagSet("worth", flag.ContinueOnError)
	flags.SetOutput(errOut)
	dbPath := flags.String("db", "", "SQLite database (default: user config directory/worth/worth.db)")
	flags.Usage = func() {
		fmt.Fprintln(errOut, `Worth - local INR net-worth tracker

Usage:
  worth [-db path]                         Launch TUI
  worth [-db path] summary                 Current totals
  worth [-db path] project [-years 10]      Return-based forecast
  worth [-db path] import file.csv[.zip]    Import NSE/BSE/AMFI prices
  worth [-db path] import-trades -account ID [-kind stock] trades.txt
  worth [-db path] import-tradebook -account ID [-mf-map mapping.csv] tradebook.csv
  worth [-db path] refresh -source amfi
  worth [-db path] refresh -source nse -date YYYY-MM-DD

Global -db must precede the command. No sample data is created.`)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	rest := flags.Args()
	if *dbPath == "" {
		p, err := storage.DefaultPath()
		if err != nil {
			return err
		}
		*dbPath = p
	}
	if *dbPath != ":memory:" {
		resolved, err := filepath.Abs(*dbPath)
		if err != nil {
			return err
		}
		*dbPath = resolved
	}
	store, err := storage.Open(*dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer store.Close()
	if len(rest) == 0 {
		return tui.Run(ctx, store, *dbPath)
	}
	fmt.Fprintln(out, "Database:", *dbPath)
	switch rest[0] {
	case "import-tradebook":
		f := flag.NewFlagSet("import-tradebook", flag.ContinueOnError)
		f.SetOutput(errOut)
		account := f.Int64("account", 0, "destination account ID (required)")
		mappingPath := f.String("mf-map", "", "CSV mapping MF ISINs to AMFI scheme codes")
		if err := f.Parse(rest[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if *account <= 0 || f.NArg() != 1 {
			return errors.New("usage: worth [-db path] import-tradebook -account ID [-mf-map mapping.csv] tradebook.csv")
		}
		var mapping map[string]string
		if *mappingPath != "" {
			data, err := market.ReadFile(*mappingPath)
			if err != nil {
				return fmt.Errorf("read MF mapping: %w", err)
			}
			mapping, err = trades.ParseFundMapping(data)
			if err != nil {
				return fmt.Errorf("parse MF mapping: %w", err)
			}
		}
		data, err := market.ReadFile(f.Arg(0))
		if err != nil {
			return err
		}
		text, err := store.ImportTradebook(ctx, *account, data, mapping)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, text)
		return nil
	case "import-trades":
		f := flag.NewFlagSet("import-trades", flag.ContinueOnError)
		f.SetOutput(errOut)
		account := f.Int64("account", 0, "destination account ID (required)")
		kind := f.String("kind", "stock", "kind for missing holdings: stock, mutual_fund, gold, silver, debt")
		if err := f.Parse(rest[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if *account <= 0 || f.NArg() != 1 {
			return errors.New("usage: worth [-db path] import-trades -account ID [-kind stock] trades.txt")
		}
		data, err := market.ReadFile(f.Arg(0))
		if err != nil {
			return err
		}
		text, err := store.ImportTrades(ctx, *account, portfolio.Kind(*kind), data)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, text)
		return nil
	case "summary":
		if len(rest) != 1 {
			return errors.New("usage: worth [-db path] summary")
		}
		s, err := store.Snapshot(ctx)
		if err != nil {
			return err
		}
		var assets, debt float64
		for _, h := range s.Holdings {
			if h.Value() < 0 {
				debt -= h.Value()
			} else {
				assets += h.Value()
			}
		}
		fmt.Fprintf(out, "Accounts: %d | Holdings: %d\nAssets: %s\nLiabilities: %s\nNet worth: %s\n", len(s.Accounts), len(s.Holdings), portfolio.INR(assets), portfolio.INR(debt), portfolio.INR(assets-debt))
		return nil
	case "project":
		f := flag.NewFlagSet("project", flag.ContinueOnError)
		f.SetOutput(errOut)
		years := f.Int("years", 10, "projection years (1-50)")
		if err := f.Parse(rest[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if f.NArg() != 0 {
			return errors.New("project does not accept positional arguments")
		}
		s, err := store.Snapshot(ctx)
		if err != nil {
			return err
		}
		points, err := portfolio.Project(s.Holdings, *years)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "Scenario only. Contributions and EMI are external flows; no tax, inflation or fees.")
		fmt.Fprintln(out, "Year\tAssets\tLiabilities\tNet worth")
		for _, p := range points {
			fmt.Fprintf(out, "%d\t%s\t%s\t%s\n", p.Year, portfolio.INR(p.Assets), portfolio.INR(p.Liabilities), portfolio.INR(p.NetWorth))
		}
		return nil
	case "import":
		if len(rest) != 2 {
			return errors.New("usage: worth [-db path] import /path/to/file.csv[.zip]")
		}
		data, err := market.ReadFile(rest[1])
		if err != nil {
			return err
		}
		text, err := market.Import(ctx, store, data)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, text)
		return nil
	case "refresh":
		f := flag.NewFlagSet("refresh", flag.ContinueOnError)
		f.SetOutput(errOut)
		source := f.String("source", "amfi", "amfi or nse")
		date := f.String("date", storage.Today(), "NSE trading date YYYY-MM-DD")
		if err := f.Parse(rest[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if f.NArg() != 0 {
			return errors.New("refresh does not accept positional arguments")
		}
		address := market.AMFIURL
		switch *source {
		case "amfi":
		case "nse":
			var err error
			address, err = market.NSEURL(*date)
			if err != nil {
				return err
			}
		default:
			return errors.New("source must be amfi or nse")
		}
		data, err := market.Download(ctx, address)
		if err != nil {
			return err
		}
		text, err := market.Import(ctx, store, data)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, text)
		return nil
	default:
		return fmt.Errorf("unknown command %q; use worth -help", rest[0])
	}
}
