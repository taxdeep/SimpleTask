package calc

import (
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// Rate books transcribed from the CRA T4127 editions on canada.ca:
//
//   - 122nd edition, effective 2026-01-01 (T4127-JAN), including the PEI
//     Table 8.1 correction CRA published in May 2026;
//   - 123rd edition, effective 2026-07-01 (T4127-JUL): BC and PEI rates and
//     NL / BC personal amounts changed (prorated Option 1 figures);
//   - 124th edition, effective 2027-01-01 (T4127-JAN).
//
// Never edit a figure from memory: copy it from the published tables (or the
// CSV files CRA publishes alongside each edition) and cite the edition.

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// ds parses a space-separated list of decimals.
func ds(s string) []decimal.Decimal {
	f := strings.Fields(s)
	out := make([]decimal.Decimal, len(f))
	for i, v := range f {
		out[i] = d(v)
	}
	return out
}

func br(thresholds, rates, constants string) Brackets {
	return Brackets{Thresholds: ds(thresholds), Rates: ds(rates), Constants: ds(constants)}
}

func day(y int, m time.Month, dd int) time.Time { return time.Date(y, m, dd, 0, 0, 0, 0, time.UTC) }

var jan2026 = Book{
	Edition:   "T4127-JAN-2026 (122nd)",
	Effective: day(2026, time.January, 1),
	Federal: br("0 58523 117045 181440 258482",
		"0.14 0.205 0.26 0.29 0.33",
		"0 3804 10241 15685 26024"),
	CEA:   d("1501"),
	BPAF:  PhaseOut{Full: d("16452"), Reduced: d("14829"), Lower: d("181440"), Upper: d("258482")},
	BPAMB: PhaseOut{Full: d("15780"), Reduced: d("0"), Lower: d("200000"), Upper: d("400000")},
	Provinces: map[string]Province{
		"AB": {br("0 61200 154259 185111 246813 370220", "0.08 0.10 0.12 0.13 0.14 0.15", "0 1224 4309 6160 8628 12331"), d("22769")},
		"BC": {br("0 50363 100728 115648 140430 190405 265545", "0.0506 0.0770 0.1050 0.1229 0.1470 0.1680 0.2050", "0 1330 4150 6220 9604 13603 23428"), d("13216")},
		"MB": {br("0 47000 100000", "0.1080 0.1275 0.1740", "0 917 5567"), d("0")},
		"NB": {br("0 52333 104666 193861", "0.0940 0.1400 0.1600 0.1950", "0 2407 4501 11286"), d("13664")},
		"NL": {br("0 44678 89354 159528 223340 285319 570638 1141275", "0.0870 0.1450 0.1580 0.1780 0.1980 0.2080 0.2130 0.2180", "0 2591 3753 6943 11410 14263 17117 22823"), d("11188")},
		"NS": {br("0 30995 61991 97417 157124", "0.0879 0.1495 0.1667 0.1750 0.2100", "0 1909 2976 3784 9283"), d("11932")},
		"NT": {br("0 53003 106009 172346", "0.0590 0.0860 0.1220 0.1405", "0 1431 5247 8436"), d("18198")},
		"NU": {br("0 55801 111602 181439", "0.0400 0.0700 0.0900 0.1150", "0 1674 3906 8442"), d("19659")},
		"ON": {br("0 53891 107785 150000 220000", "0.0505 0.0915 0.1116 0.1216 0.1316", "0 2210 4376 5876 8076"), d("12989")},
		"PE": {br("0 33928 65820 106890 142520", "0.0950 0.1347 0.1660 0.1762 0.1900", "0 1347 3407 4497 6464"), d("15000")},
		"SK": {br("0 54532 155805", "0.1050 0.1250 0.1450", "0 1091 4207"), d("20381")},
		"YT": {br("0 58523 117045 181440 500000", "0.0640 0.0900 0.1090 0.1280 0.1500", "0 1522 3745 7193 18193"), d("0")},
	},
	CPP: CPP{
		YMPE: d("74600"), YAMPE: d("85000"), BasicExemption: d("3500"),
		TotalRate: d("0.0595"), BaseRate: d("0.0495"), FirstAdditional: d("0.0100"), SecondRate: d("0.0400"),
		MaxTotal: d("4230.45"), MaxBase: d("3519.45"), MaxSecond: d("416.00"),
	},
	EI:                  EI{MaxInsurable: d("68900"), Rate: d("0.0163"), MaxPremium: d("1123.07"), EmployerFactor: d("1.4")},
	AlbertaK5PThreshold: d("4896"),
	Ontario:             OntarioRules{SurtaxLower: d("5818"), SurtaxUpper: d("7446"), ReductionBasic: d("300"), ReductionPerDependant: d("554")},
	BC:                  BCRules{Max: d("575"), Threshold: d("25570"), Rate: d("0.0356"), Cutoff: d("41722")},
}

// jul2026 differs from jan2026 only in BC (rates, KP, tax reduction), PEI (a
// new top bracket) and the NL basic amount — all prorated Option 1 figures.
var jul2026 = func() Book {
	b := jan2026
	b.Edition = "T4127-JUL-2026 (123rd)"
	b.Effective = day(2026, time.July, 1)
	b.Provinces = make(map[string]Province, len(jan2026.Provinces))
	for k, v := range jan2026.Provinces {
		b.Provinces[k] = v
	}
	b.Provinces["BC"] = Province{br("0 50363 100728 115648 140430 190405 265545", "0.0614 0.0770 0.1050 0.1229 0.1470 0.1680 0.2050", "0 786 3606 5676 9061 13059 22884"), d("13216")}
	b.Provinces["PE"] = Province{br("0 33928 65820 106890 142520 200000", "0.0950 0.1347 0.1660 0.1762 0.1900 0.2100", "0 1347 3407 4497 6464 10464"), d("15000")}
	b.Provinces["NL"] = Province{jan2026.Provinces["NL"].Brackets, d("15000")}
	b.BC = BCRules{Max: d("805"), Threshold: d("25570"), Rate: d("0.0356"), Cutoff: d("44952")}
	return b
}()

var jan2027 = Book{
	Edition:   "T4127-JAN-2027 (124th)",
	Effective: day(2027, time.January, 1),
	Federal: br("0 60044 120088 186157 265203",
		"0.14 0.205 0.26 0.29 0.33",
		"0 3903 10508 16092 26701"),
	CEA:   d("1540"),
	BPAF:  PhaseOut{Full: d("16879"), Reduced: d("15214"), Lower: d("186157"), Upper: d("265203")},
	BPAMB: PhaseOut{Full: d("15780"), Reduced: d("0"), Lower: d("200000"), Upper: d("400000")},
	Provinces: map[string]Province{
		"AB": {br("0 62424 157344 188813 251750 377625", "0.08 0.10 0.12 0.13 0.14 0.15", "0 1248 4395 6283 8801 12577"), d("23225")},
		"BC": {br("0 50363 100728 115648 140430 190405 265545", "0.0560 0.0770 0.1050 0.1229 0.1470 0.1680 0.2050", "0 1058 3878 5948 9332 13331 23156"), d("13216")},
		"MB": {br("0 47000 100000", "0.1080 0.1275 0.1740", "0 917 5567"), d("0")},
		"NB": {br("0 53693 107388 198902", "0.0940 0.1400 0.1600 0.1950", "0 2470 4618 11579"), d("14019")},
		"NL": {br("0 46152 92303 164792 230710 294734 589469 1178938", "0.0870 0.1450 0.1580 0.1780 0.1980 0.2080 0.2130 0.2180", "0 2677 3877 7173 11787 14734 17681 23576"), d("15495")},
		"NS": {br("0 32080 64160 100827 162624", "0.0879 0.1495 0.1667 0.1750 0.2100", "0 1976 3080 3917 9608"), d("12350")},
		"NT": {br("0 54381 108765 176827", "0.0590 0.0860 0.1220 0.1405", "0 1468 5384 8655"), d("18672")},
		"NU": {br("0 57252 114503 186156", "0.0400 0.0700 0.0900 0.1150", "0 1718 4008 8662"), d("20170")},
		"ON": {br("0 55023 110049 150000 220000", "0.0505 0.0915 0.1116 0.1216 0.1316", "0 2256 4468 5968 8168"), d("13261")},
		"PE": {br("0 33928 65820 106890 142520 200000", "0.0950 0.1347 0.1660 0.1762 0.1900 0.2000", "0 1347 3407 4497 6464 8464"), d("15000")},
		"SK": {br("0 55950 159856", "0.1050 0.1250 0.1450", "0 1119 4316"), d("21411")},
		"YT": {br("0 60044 120088 186157 500000", "0.0640 0.0900 0.1090 0.1280 0.1500", "0 1561 3843 7380 18380"), d("0")},
	},
	CPP: CPP{
		YMPE: d("76700"), YAMPE: d("87400"), BasicExemption: d("3500"),
		TotalRate: d("0.0575"), BaseRate: d("0.0475"), FirstAdditional: d("0.0100"), SecondRate: d("0.0400"),
		MaxTotal: d("4209.00"), MaxBase: d("3477.00"), MaxSecond: d("428.00"),
	},
	EI:                  EI{MaxInsurable: d("70800"), Rate: d("0.0164"), MaxPremium: d("1161.12"), EmployerFactor: d("1.4")},
	AlbertaK5PThreshold: d("4993.92"),
	Ontario:             OntarioRules{SurtaxLower: d("5940"), SurtaxUpper: d("7603"), ReductionBasic: d("306"), ReductionPerDependant: d("566")},
	BC:                  BCRules{Max: d("690"), Threshold: d("25570"), Rate: d("0.0356"), Cutoff: d("44952")},
}
