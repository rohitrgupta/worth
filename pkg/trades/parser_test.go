package trades

import "testing"

const sample = "ZYDUSLIFE\nDate\tQty.\tPrice\tAge (days)\tP&L\n2026-09-04\t5\t1,131.70\t48\t-72.00\n2026-09-03\t10\t1,138.90\t48\t-216.00\n"

func TestSample(t *testing.T) {
	rows, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Symbol != "ZYDUSLIFE" || rows[0].Units != 5 || rows[0].Price != 1131.7 || rows[1].Units != 10 || rows[1].Price != 1138.9 {
		t.Fatalf("%+v", rows)
	}
	rows, err = Parse([]byte("\ufeff" + sample + "\nSILVERBEES\r\nDate Qty. Price Age (days) P&L\r\n2026-09-01 1.5 200.25 10 0\r\n"))
	if err != nil || len(rows) != 3 || rows[2].Symbol != "SILVERBEES" {
		t.Fatalf("%+v %v", rows, err)
	}
}

func TestInvalid(t *testing.T) {
	for _, data := range []string{
		"", "ZYDUSLIFE\n", "ZYDUSLIFE\nDate Qty. Price Age (days) P&L\n",
		"ZYDUSLIFE\nDate Qty Price Age (days) P&L\n2026-01-01 1 2 3 4",
		"ZYDUSLIFE\nDate Qty. Price Age (days) P&L\nbad 1 2 3 4",
		"ZYDUSLIFE\nDate Qty. Price Age (days) P&L\n2026-01-01 -1 2 3 4",
		"ZYDUSLIFE\nDate Qty. Price Age (days) P&L\n2026-01-01 1 NaN 3 4",
		"ZYDUSLIFE\nDate Qty. Price Age (days) P&L\n2026-01-01 1 2 3",
		sample + "EMPTY\n",
	} {
		if _, err := Parse([]byte(data)); err == nil {
			t.Fatalf("accepted %q", data)
		}
	}
}
