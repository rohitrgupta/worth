package trades

import (
	"strings"
	"testing"
)

const tradebookHeader = "symbol,isin,trade_date,exchange,segment,series,trade_type,auction,quantity,price,trade_id,order_id,order_execution_time\n"

func TestTradebookParsing(t *testing.T) {
	mapping, err := ParseFundMapping([]byte("isin,amfi\nINF000000001,123456\n"))
	if err != nil {
		t.Fatal(err)
	}
	data := tradebookHeader +
		"TEST,INE000000001,2026-01-02,NSE,EQ,EQ,sell,false,1,120,2,2,2026-01-02T15:00:00\n" +
		"\"Fund, Growth\",INF000000001,2026-01-01,BSE,MF,,buy,false,1.5,100,1,1,2026-01-01T00:00:00\n"
	rows, err := ParseTradebook([]byte(data), mapping)
	if err != nil || len(rows) != 2 || rows[0].Symbol != "AMFI:123456" || rows[0].Name != "Fund, Growth" || rows[1].Symbol != "NSE:TEST" || !rows[1].Sale {
		t.Fatalf("%+v %v", rows, err)
	}
	for _, invalid := range []string{
		strings.Replace(data, "INF000000001", "INF000000002", 1),
		strings.Replace(data, "NSE,EQ,EQ", "BSE,EQ,EQ", 1),
		strings.Replace(data, "sell,false", "sell,true", 1),
		strings.Replace(data, "1,120,2", "1,NaN,2", 1),
		strings.Replace(data, "2026-01-02T15:00:00", "2026-01-01T15:00:00", 1),
		tradebookHeader,
	} {
		if _, err := ParseTradebook([]byte(invalid), mapping); err == nil {
			t.Fatalf("accepted invalid tradebook %q", invalid)
		}
	}
	for _, invalid := range []string{"isin,amfi\nX,12\nX,13\n", "isin,amfi\nX,ABC\n", "isin,wrong\nX,1\n"} {
		if _, err := ParseFundMapping([]byte(invalid)); err == nil {
			t.Fatalf("accepted mapping %q", invalid)
		}
	}
}
