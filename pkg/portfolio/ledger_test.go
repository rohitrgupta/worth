package portfolio

import (
	"math"
	"testing"
)

func TestFIFO(t *testing.T) {
	buys := []Purchase{
		{ID: 2, HoldingID: 1, Date: "2026-02-01", Units: 20, Price: 200},
		{ID: 1, HoldingID: 1, Date: "2026-01-01", Units: 10, Price: 100},
	}
	sales := []Sale{{ID: 1, HoldingID: 1, Date: "2026-03-01", Units: 15, Price: 250}}
	got, err := FIFO(buys, sales)
	if err != nil {
		t.Fatal(err)
	}
	if got.Units != 15 || got.Cost != 3000 || got.TotalPurchased != 5000 || got.Realized != 1750 {
		t.Fatalf("%+v", got)
	}
	sales = append(sales, Sale{ID: 2, HoldingID: 1, Date: "2026-04-01", Units: 15, Price: 150})
	got, err = FIFO(buys, sales)
	if err != nil {
		t.Fatal(err)
	}
	if got.Units != 0 || got.Cost != 0 || got.Realized != 1000 {
		t.Fatalf("%+v", got)
	}
	if _, err := FIFO(buys, append(sales, Sale{HoldingID: 1, Date: "2026-05-01", Units: 1, Price: 1})); err == nil {
		t.Fatal("accepted overselling")
	}
	if _, err := FIFO(buys, []Sale{{HoldingID: 1, Date: "2025-01-01", Units: 1, Price: 1}}); err == nil {
		t.Fatal("accepted sale before purchases")
	}
}

func TestFIFOFractionalAndSameDay(t *testing.T) {
	buys := []Purchase{{ID: 1, HoldingID: 1, Date: "2026-01-01", Units: .1, Price: 10}, {ID: 2, HoldingID: 1, Date: "2026-01-01", Units: .2, Price: 20}}
	got, err := FIFO(buys, []Sale{{HoldingID: 1, Date: "2026-01-01", Units: .3, Price: 30}})
	if err != nil || math.Abs(got.Realized-4) > 1e-12 || got.Cost != 0 || got.Units != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}
