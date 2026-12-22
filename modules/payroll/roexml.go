package payroll

import (
	"encoding/xml"
	"slices"
)

// The payroll extract of ROE Web: PayrollExtractXmlV2.xsd, FileVersion W-2.0
// (Service Canada, user requirements, appendix D). Elements are in the order
// the schema fixes.

type xmlROEHeader struct {
	XMLName xml.Name `xml:"ROEHEADER"`
	Version string   `xml:"FileVersion,attr"`
	Vendor  string   `xml:"SoftwareVendor,attr"`
	Product string   `xml:"ProductName,attr"`
	ROE     xmlROE   `xml:"ROE"`
}

type xmlROE struct {
	Language   string `xml:"PrintingLanguage,attr"`
	Issue      string `xml:"Issue,attr"`
	Amends     string `xml:"B2,omitempty"`
	PayrollRef string `xml:"B3,omitempty"`
	Account    string `xml:"B5"`
	PeriodType string `xml:"B6"`
	SIN        string `xml:"B8"`
	Employee   struct {
		First   string `xml:"FN"`
		Last    string `xml:"LN"`
		Street  string `xml:"A1"`
		City    string `xml:"A2"`
		Region  string `xml:"A3,omitempty"`
		PostalC string `xml:"PC"`
	} `xml:"B9"`
	FirstDay   string `xml:"B10"`
	LastDay    string `xml:"B11"`
	PeriodEnd  string `xml:"B12"`
	Occupation string `xml:"B13,omitempty"`
	Recall     struct {
		Code string `xml:"CD"`
		Date string `xml:"DT,omitempty"`
	} `xml:"B14"`
	Hours   int         `xml:"B15A"`
	Periods []xmlROEPay `xml:"B15C>PP"`
	Contact struct {
		Reason string `xml:"CD"`
		First  string `xml:"FN"`
		Last   string `xml:"LN"`
		Area   string `xml:"AC"`
		Phone  string `xml:"TEL"`
		Ext    string `xml:"EXT,omitempty"`
	} `xml:"B16"`
	Vacation *xmlROEMoney   `xml:"B17A>VP"`
	Holidays *xmlROEHoliday `xml:"B17B"`
	Other    *xmlROEOther   `xml:"B17C"`
	Comments string         `xml:"B18,omitempty"`
	Speaks   string         `xml:"B20"`
}

type xmlROEPay struct {
	Number int    `xml:"nbr,attr"`
	Amount string `xml:"AMT"`
}

type xmlROEMoney struct {
	Number int    `xml:"nbr,attr"`
	Code   string `xml:"CD,omitempty"`
	Date   string `xml:"DT,omitempty"`
	Start  string `xml:"SDT,omitempty"`
	End    string `xml:"EDT,omitempty"`
	Amount string `xml:"AMT,omitempty"`
}

type xmlROEHoliday struct {
	Items []xmlROEMoney `xml:"SH"`
}

type xmlROEOther struct {
	Items []xmlROEMoney `xml:"OM"`
}

// roeXML writes one record as a draft: ROE Web shows it for review, and the
// employer submits it there.
func roeXML(x ROE, e Employee, f FilingDetails, sin string) ([]byte, error) {
	r := xmlROE{Language: "E", Issue: "D", Speaks: "E", Amends: x.Amends, PayrollRef: clip(x.EmployeeNo, 26),
		Account: f.PayrollAccount, PeriodType: x.PeriodType, SIN: sin, FirstDay: x.FirstDay, LastDay: x.LastDay,
		PeriodEnd: x.PeriodEnd, Occupation: clip(x.Occupation, 40), Hours: x.TotalHours, Comments: x.Comments}
	if !latin(r.PayrollRef) {
		r.PayrollRef = ""
	}
	r.Employee.First, r.Employee.Last = clip(e.FirstName, 20), clip(e.LastName, 28)
	r.Employee.Street, r.Employee.City = clip(e.AddressLine, 35), clip(e.City, 35)
	r.Employee.Region, r.Employee.PostalC = clip(e.AddressRegion, 35), clip(compact(e.PostalCode), 10)
	if slices.Contains(CanadianRegions, e.AddressRegion) {
		r.Employee.Region += " CANADA"
	}
	r.Recall.Code, r.Recall.Date = x.Recall, x.RecallDate
	for i, p := range x.Periods {
		r.Periods = append(r.Periods, xmlROEPay{Number: i + 1, Amount: amount(p.Amount)})
	}
	r.Contact.Reason, r.Contact.First, r.Contact.Last = x.Reason, clip(f.ContactFirst, 20), clip(f.ContactLast, 28)
	r.Contact.Area, r.Contact.Phone, r.Contact.Ext = f.ContactPhone[:3], f.ContactPhone[3:], f.ContactExt
	if x.VacationCode != "" {
		r.Vacation = &xmlROEMoney{Number: 1, Code: x.VacationCode, Start: x.VacationStart, End: x.VacationEnd,
			Amount: optional(x.VacationAmount)}
	}
	money := func(as []ROEAmount) (out []xmlROEMoney) {
		for i, a := range as {
			out = append(out, xmlROEMoney{Number: i + 1, Code: a.Code, Start: a.Start, End: a.End, Amount: amount(a.Amount)})
		}
		return out
	}
	if len(x.Holidays) > 0 {
		h := money(x.Holidays)
		for i := range h {
			h[i].Date, h[i].Start = h[i].Start, ""
		}
		r.Holidays = &xmlROEHoliday{Items: h}
	}
	if len(x.Other) > 0 {
		r.Other = &xmlROEOther{Items: money(x.Other)}
	}
	return encodeXML(xmlROEHeader{Version: "W-2.0", Vendor: "Citus", Product: "Citus", ROE: r})
}
