package payroll

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"slices"

	"github.com/shopspring/decimal"
)

// The T4 return as the CRA's XML schema 1-27-1 wants it (T619 transmitter
// record, slips, summary), for tax year 2026 and the 2027 filing season.
// Field lengths are those of the CRA's specification, shorter than the
// schema's own. Empty optional elements must be left out.

type xmlSubmission struct {
	XMLName xml.Name `xml:"Submission"`
	XSI     string   `xml:"xmlns:xsi,attr"`
	T619    xmlT619  `xml:"T619"`
	Return  struct {
		T4 struct {
			Slips   []xmlT4Slip  `xml:"T4Slip"`
			Summary xmlT4Summary `xml:"T4Summary"`
		} `xml:"T4"`
	} `xml:"Return"`
}

type xmlT619 struct {
	Account   string `xml:"TransmitterAccountNumber>bn15"`
	Reference string `xml:"sbmt_ref_id"`
	Summaries int    `xml:"summ_cnt"`
	Language  string `xml:"lang_cd"`
	Name      string `xml:"TransmitterName>l1_nm"`
	Country   string `xml:"TransmitterCountryCode"`
	Contact   struct {
		Name  string `xml:"cntc_nm"`
		Area  string `xml:"cntc_area_cd"`
		Phone string `xml:"cntc_phn_nbr"`
		Ext   string `xml:"cntc_extn_nbr,omitempty"`
		Email string `xml:"cntc_email_area"`
	} `xml:"CNTC"`
}

type xmlAddress struct {
	Line1    string `xml:"addr_l1_txt,omitempty"`
	Line2    string `xml:"addr_l2_txt,omitempty"`
	City     string `xml:"cty_nm,omitempty"`
	Province string `xml:"prov_cd,omitempty"`
	Country  string `xml:"cntry_cd,omitempty"`
	Postal   string `xml:"pstl_cd,omitempty"`
}

type xmlT4Slip struct {
	Surname    string      `xml:"EMPE_NM>snm"`
	GivenName  string      `xml:"EMPE_NM>gvn_nm,omitempty"`
	Address    *xmlAddress `xml:"EMPE_ADDR"`
	SIN        string      `xml:"sin"`
	EmployeeNo string      `xml:"empe_nbr,omitempty"`
	Account    string      `xml:"bn"`
	RPPNumber  string      `xml:"rpp_dpsp_rgst_nbr,omitempty"`
	CPPExempt  int         `xml:"cpp_qpp_xmpt_cd"`
	EIExempt   int         `xml:"ei_xmpt_cd"`
	Action     string      `xml:"rpt_tcd"`
	Province   string      `xml:"empt_prov_cd"`
	Dental     int         `xml:"empr_dntl_ben_rpt_cd"`
	Amounts    struct {
		Income      string `xml:"empt_incamt,omitempty"`
		CPP         string `xml:"cpp_cntrb_amt,omitempty"`
		CPP2        string `xml:"cppe_cntrb_amt,omitempty"`
		EI          string `xml:"empe_eip_amt,omitempty"`
		RPP         string `xml:"rpp_cntrb_amt,omitempty"`
		Tax         string `xml:"itx_ddct_amt,omitempty"`
		Insurable   string `xml:"ei_insu_ern_amt"`
		Pensionable string `xml:"cpp_qpp_ern_amt"`
		UnionDues   string `xml:"unn_dues_amt,omitempty"`
		Donations   string `xml:"chrty_dons_amt,omitempty"`
		PensionAdj  string `xml:"padj_amt,omitempty"`
	} `xml:"T4_AMT"`
	Other *xmlOther `xml:"OTH_INFO"`
}

type xmlOther struct {
	Items []xmlAmount
}

type xmlAmount struct {
	XMLName xml.Name
	Amount  string `xml:",chardata"`
}

type xmlT4Summary struct {
	Account string     `xml:"bn"`
	Name    string     `xml:"EMPR_NM>l1_nm"`
	Name2   string     `xml:"EMPR_NM>l2_nm,omitempty"`
	Address xmlAddress `xml:"EMPR_ADDR"`
	Contact struct {
		Name  string `xml:"cntc_nm"`
		Area  string `xml:"cntc_area_cd"`
		Phone string `xml:"cntc_phn_nbr"`
		Ext   string `xml:"cntc_extn_nbr,omitempty"`
	} `xml:"CNTC"`
	Year   int    `xml:"tx_yr"`
	Slips  int    `xml:"slp_cnt"`
	Action string `xml:"rpt_tcd"`
	Note   string `xml:"fileramendmentnote,omitempty"`
	Totals struct {
		Income       string `xml:"tot_empt_incamt"`
		CPP          string `xml:"tot_empe_cpp_amt"`
		CPP2         string `xml:"tot_empe_cppe_amt"`
		EI           string `xml:"tot_empe_eip_amt"`
		RPP          string `xml:"tot_rpp_cntrb_amt"`
		Tax          string `xml:"tot_itx_ddct_amt"`
		PensionAdj   string `xml:"tot_padj_amt"`
		EmployerCPP  string `xml:"tot_empr_cpp_amt"`
		EmployerCPP2 string `xml:"tot_empr_cppe_amt"`
		EmployerEI   string `xml:"tot_empr_eip_amt"`
	} `xml:"T4_TAMT"`
}

func amount(v decimal.Decimal) string { return v.StringFixed(2) }

// optional leaves a zero amount out.
func optional(v decimal.Decimal) string {
	if v.IsZero() {
		return ""
	}
	return amount(v)
}

// usStates are the state codes the CRA's address type accepts; any other
// foreign region is left out.
var usStates = []string{"AL", "AK", "AZ", "AR", "CA", "CO", "CT", "DE", "DC", "FL", "GA", "HI", "ID", "IL",
	"IN", "IA", "KS", "KY", "LA", "ME", "MD", "MA", "MI", "MN", "MS", "MO", "MT", "NE", "NV", "NH", "NJ",
	"NM", "NY", "NC", "ND", "OH", "OK", "OR", "PA", "RI", "SC", "SD", "TN", "TX", "UT", "VT", "VA", "WA",
	"WV", "WI", "WY"}

func t4Address(line, city, region, postal string) *xmlAddress {
	if line == "" && city == "" && region == "" && postal == "" {
		return nil
	}
	a := &xmlAddress{Line1: line, City: clip(city, 28)}
	if len([]rune(line)) > 30 {
		// Break at a space, if there is one.
		r := []rune(line)
		cut := 30
		for i := 30; i > 0; i-- {
			if r[i] == ' ' {
				cut = i
				break
			}
		}
		a.Line1, a.Line2 = clip(string(r[:cut]), 30), clip(string(r[cut:]), 30)
	}
	switch {
	case slices.Contains(CanadianRegions, region):
		a.Province, a.Country, a.Postal = region, "CAN", clip(compact(postal), 10)
	case slices.Contains(usStates, region):
		a.Province, a.Country, a.Postal = region, "USA", clip(compact(postal), 10)
	}
	return a
}

func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}

// t4XML writes a T4 file; sins goes with f.slips.
func t4XML(f T4Filing, sins []string) ([]byte, error) {
	e := f.employer
	area, phone, contact := "", "", e.ContactFirst+" "+e.ContactLast
	if len(e.ContactPhone) == 10 {
		area, phone = e.ContactPhone[:3], e.ContactPhone[3:6]+"-"+e.ContactPhone[6:]
	}
	x := xmlSubmission{XSI: "http://www.w3.org/2001/XMLSchema-instance", T619: xmlT619{
		Account: e.PayrollAccount, Reference: fmt.Sprintf("T4%02d%04d", f.year%100, f.seq%10000),
		Summaries: 1, Language: "E", Name: clip(e.LegalName, 35), Country: "CAN"}}
	c := &x.T619.Contact
	c.Name, c.Area, c.Phone, c.Ext, c.Email = clip(contact, 35), area, phone, e.ContactExt, e.ContactEmail

	for i, fs := range f.slips {
		d := fs.data
		s := xmlT4Slip{Surname: clip(d.LastName, 20), GivenName: clip(d.FirstName, 12),
			Address: t4Address(d.AddressLine, d.City, d.Region, d.PostalCode), SIN: sins[i],
			Account: e.PayrollAccount, RPPNumber: d.RPPNumber, CPPExempt: flag(d.CPPExempt),
			EIExempt: flag(d.EIExempt), Action: fs.action, Province: d.Province, Dental: d.DentalCode}
		if s.SIN == "" {
			s.SIN = "000000000"
		}
		if latin(d.EmployeeNo) {
			s.EmployeeNo = clip(d.EmployeeNo, 20)
		}
		a := &s.Amounts
		a.Income, a.CPP, a.CPP2, a.EI = optional(d.Income), optional(d.CPP), optional(d.CPP2), optional(d.EI)
		a.RPP, a.Tax = optional(d.RPP), optional(d.Tax)
		a.Insurable, a.Pensionable = amount(d.Insurable), amount(d.Pensionable)
		a.UnionDues, a.Donations, a.PensionAdj = optional(d.UnionDues), optional(d.Donations), optional(d.PensionAdj)
		for _, o := range d.Other {
			j := slices.IndexFunc(t4Codes, func(c struct{ code, element string }) bool { return c.code == o.Code })
			if j < 0 {
				return nil, fmt.Errorf("payroll: no T4 element for code %s", o.Code)
			}
			if s.Other == nil {
				s.Other = &xmlOther{}
			}
			s.Other.Items = append(s.Other.Items,
				xmlAmount{XMLName: xml.Name{Local: t4Codes[j].element}, Amount: amount(o.Amount)})
		}
		x.Return.T4.Slips = append(x.Return.T4.Slips, s)
	}

	sum := &x.Return.T4.Summary
	name := []rune(e.LegalName)
	sum.Account, sum.Name, sum.Year, sum.Slips = e.PayrollAccount, clip(e.LegalName, 30), f.year, len(f.slips)
	if len(name) > 30 {
		sum.Name2 = clip(string(name[30:]), 30)
	}
	sum.Address = *t4Address(e.AddressLine, e.City, e.Region, e.PostalCode)
	sum.Contact.Name, sum.Contact.Area, sum.Contact.Phone, sum.Contact.Ext = clip(contact, 22), area, phone, e.ContactExt
	if sum.Action = "O"; f.Kind == kindAmended {
		sum.Action, sum.Note = "A", f.Note
	}
	t := f.Totals
	sum.Totals.Income, sum.Totals.CPP, sum.Totals.CPP2 = amount(t.Income), amount(t.CPP), amount(t.CPP2)
	sum.Totals.EI, sum.Totals.RPP, sum.Totals.Tax = amount(t.EI), amount(t.RPP), amount(t.Tax)
	sum.Totals.PensionAdj, sum.Totals.EmployerCPP = amount(t.PensionAdj), amount(t.EmployerCPP)
	sum.Totals.EmployerCPP2, sum.Totals.EmployerEI = amount(t.EmployerC2), amount(t.EmployerEI)
	return encodeXML(x)
}

func encodeXML(v any) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(xml.Header)
	enc := xml.NewEncoder(&b)
	enc.Indent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("payroll: write xml: %w", err)
	}
	b.WriteByte('\n')
	return b.Bytes(), nil
}
