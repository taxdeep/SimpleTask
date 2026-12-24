package intake

import (
	"strings"
	"testing"
)

func show(st statement) string {
	var b strings.Builder
	for _, l := range st.Lines {
		b.WriteString(l.Date + " " + l.Amount.Decimal().StringFixed(2) + " " + l.Description)
		if l.ChequeNo != "" {
			b.WriteString(" #" + l.ChequeNo)
		}
		b.WriteString("\n")
	}
	if st.Opening != nil {
		b.WriteString("open " + st.Opening.String() + "\n")
	}
	if st.Closing != nil {
		b.WriteString("close " + st.Closing.String() + "\n")
	}
	return b.String()
}

func want(t *testing.T, got, want string) {
	t.Helper()
	if strings.TrimSpace(got) != strings.TrimSpace(want) {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestCSVBanks(t *testing.T) {
	for _, c := range []struct {
		name, file string
		card       bool
		want       string
	}{
		{"RBC", "\"Account Type\",\"Account Number\",\"Transaction Date\",\"Cheque Number\",\"Description 1\",\"Description 2\",\"CAD$\",\"USD$\"\n" +
			"Chequing,01234-1234567,11/2/2026,,\"MONTHLY FEE\",,-6.00,,\n" +
			"Chequing,01234-1234567,11/13/2026,102,\"CHEQUE\",,-1200.50,,\n", false,
			"2026-11-02 -6.00 MONTHLY FEE\n2026-11-13 -1200.50 CHEQUE #102"},
		{"TD without a header", "11/03/2026,TIM HORTONS #1234,4.50,,1995.50\n11/04/2026,E-TRANSFER ABC,,100.00,2095.50\n", false,
			"2026-11-03 -4.50 TIM HORTONS #1234\n2026-11-04 100.00 E-TRANSFER ABC\nopen 2000\nclose 2095.5"},
		{"TD, only money out: the balance tells", "11/03/2026,A SHOP,4.50,,1995.50\n11/04/2026,B SHOP,10.00,,1985.50\n", false,
			"2026-11-03 -4.50 A SHOP\n2026-11-04 -10.00 B SHOP\nopen 2000\nclose 1985.5"},
		{"CIBC card", "2026-11-20,\"SHELL C01234 VANCOUVER, BC\",55.10,,4500********1234\n2026-11-18,PAYMENT THANK YOU,,300.00,4500********1234\n", true,
			"2026-11-18 300.00 PAYMENT THANK YOU\n2026-11-20 -55.10 SHELL C01234 VANCOUVER, BC"},
		{"BMO", "Following data is valid as of 20261201\n\nFirst Bank Card,Transaction Type,Date Posted, Transaction Amount,Description\n'5001234',DEBIT,20261105,-45.0,[PR]COSTCO\n'5001234',CREDIT,20261106,200.0,[DN]PAY\n", false,
			"2026-11-05 -45.00 [PR]COSTCO\n2026-11-06 200.00 [DN]PAY"},
		{"a card that writes purchases positive", "Date,Description,Amount\n05 Nov 2026,UBER,25.00\n06 Nov 2026,ADOBE,30.00\n07 Nov 2026,PAYMENT RECEIVED,-55.00\n", true,
			"2026-11-05 -25.00 UBER\n2026-11-06 -30.00 ADOBE\n2026-11-07 55.00 PAYMENT RECEIVED"},
		{"newest first, day before month", "Date;Libellé;Débit;Crédit;Solde\n25/11/2026;LOYER;1 200,00;;800,00\n03/11/2026;VENTE;;500,00;2 000,00\n", false,
			"2026-11-03 500.00 VENTE\n2026-11-25 -1200.00 LOYER\nopen 1500\nclose 800"},
	} {
		t.Run(c.name, func(t *testing.T) {
			l, _, ok, err := detectLayout([]byte(c.file))
			if err != nil || !ok {
				t.Fatalf("layout %+v ok=%v err=%v", l, ok, err)
			}
			st, _, err := parseCSV([]byte(c.file), l, c.card, true)
			if err != nil {
				t.Fatal(err)
			}
			want(t, show(st), c.want)
		})
	}
	if _, _, ok, _ := detectLayout([]byte("a,b,c\n1,2,3\n")); ok {
		t.Fatal("columns were made up for a file that has none")
	}
}

func TestOFX(t *testing.T) {
	sgml := "OFXHEADER:100\nDATA:OFXSGML\n\n<OFX><SIGNONMSGSRSV1><SONRS><FI><ORG>RBC</FI></SONRS></SIGNONMSGSRSV1><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>CAD\n" +
		"<BANKACCTFROM><BANKID>003<ACCTID>012341234567</BANKACCTFROM><BANKTRANLIST>\n" +
		"<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>20261103120000[-5:EST]<TRNAMT>-12.50<FITID>9001<NAME>TIM &amp; CO<MEMO>COFFEE</STMTTRN>\n" +
		"<STMTTRN><TRNTYPE>CHECK<DTPOSTED>20261104<TRNAMT>-80.00<FITID>9002<CHECKNUM>00000077<NAME>CHEQUE</STMTTRN>\n" +
		"</BANKTRANLIST><LEDGERBAL><BALAMT>907.50<DTASOF>20261130</LEDGERBAL></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>"
	st, err := parseOFX([]byte(sgml))
	if err != nil {
		t.Fatal(err)
	}
	want(t, show(st), "2026-11-03 -12.50 TIM & CO COFFEE\n2026-11-04 -80.00 CHEQUE #00000077\nclose 907.5")
	if st.Hint != "4567" || st.Currency != "CAD" || st.Bank != "RBC" || *st.Card || st.Lines[0].FITID != "9001" {
		t.Fatalf("%+v", st)
	}
	if _, err := parseOFX([]byte("<OFX><STMTTRN><DTPOSTED>2026<TRNAMT>x</STMTTRN></OFX>")); err == nil {
		t.Fatal("a broken transaction was read")
	}
}

func TestAmounts(t *testing.T) {
	for in, out := range map[string]string{
		"1,234.56": "1234.56", "$1,234.56": "1234.56", "(12.00)": "-12", "12.00-": "-12", "-$5": "-5", "1 234,56": "1234.56",
		"12.00 CR": "12", "−3.10": "-3.1", "0.00": "0", "1,234": "1234", "": "", "abc": "", "12.3.4": "", "9999999999": "",
	} {
		m, ok := parseAmount(in)
		if got := m.String(); (out == "") == ok || ok && got != out {
			t.Errorf("%q: got %s %v, want %s", in, got, ok, out)
		}
	}
}

func TestMask(t *testing.T) {
	for in, out := range map[string]string{
		"Account 01234-1234567 Nov 2026":             "Account ****4567 Nov 2026",
		"4500 1234 5678 9012 due 2026-11-30":         "****9012 due 2026-11-30",
		"20261130 1234567.89 2,345,678.90":           "20261130 1234567.89 2,345,678.90",
		"Nov 03 TIM HORTONS #1234   4.50   1,995.50": "Nov 03 TIM HORTONS #1234   4.50   1,995.50",
		"call 604-555-1234, ref 998877665":           "call ****1234, ref ****7665",
		"2026-11-30 1,234.56 2026-12-01 99.00":       "2026-11-30 1,234.56 2026-12-01 99.00",
	} {
		if got := mask(in); got != out {
			t.Errorf("%q\n got %q\nwant %q", in, got, out)
		}
	}
}

func TestMerchant(t *testing.T) {
	for in, out := range map[string]string{
		"POS PURCHASE TIM HORTONS #1234 VANCOUVER": "TIM HORTONS",
		"SQ *BLUE BOTTLE":                          "BLUE BOTTLE",
		"Visa Debit purchase - 4821 AMZN Mktp CA":  "AMZN MKTP CA",
		"INTERAC E-TRANSFER SENT 1234":             "",
		"CHEQUE 102":                               "",
		"BC HYDRO":                                 "BC HYDRO",
		"7-ELEVEN STORE 33211":                     "7 ELEVEN STORE",
		"12345":                                    "",
	} {
		if got := merchant(in); got != out {
			t.Errorf("%q: got %q, want %q", in, got, out)
		}
	}
}
