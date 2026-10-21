package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLI(t *testing.T) {
	db := filepath.Join(t.TempDir(), "worth.db")
	for _, tc := range []struct {
		args     []string
		contains string
		fails    bool
	}{
		{[]string{"-help"}, "Usage:", false},
		{[]string{"-db", db, "summary"}, "Net worth: INR 0.00", false},
		{[]string{"-db", db, "project", "-years", "2"}, "2\tINR 0.00", false},
		{[]string{"-db", db, "project", "-years", "0"}, "", true},
		{[]string{"-db", db, "refresh", "-source", "unknown"}, "", true},
		{[]string{"-db", db, "refresh", "-source", "nse", "-date", "bad"}, "", true},
		{[]string{"-db", db, "import"}, "", true},
		{[]string{"-db", db, "unknown"}, "", true},
	} {
		var out bytes.Buffer
		err := run(context.Background(), tc.args, &out, &out)
		if (err != nil) != tc.fails {
			t.Fatalf("%v: %v", tc.args, err)
		}
		if !strings.Contains(out.String(), tc.contains) {
			t.Fatalf("%v: %s", tc.args, out.String())
		}
	}
}

func TestImportCLI(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "prices.csv")
	if err := os.WriteFile(file, []byte("kind,symbol,price,date\nstock,NSE:TEST,123.5,2026-10-19\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := run(context.Background(), []string{"-db", filepath.Join(dir, "worth.db"), "import", file}, &out, &out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Stored 1 prices; updated 0 holdings") {
		t.Fatal(out.String())
	}
	if !strings.Contains(out.String(), "Database: "+filepath.Join(dir, "worth.db")) || !strings.Contains(out.String(), "This database has no holdings") {
		t.Fatal("missing database diagnostics:", out.String())
	}
}
