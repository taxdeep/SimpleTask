package engine

import (
	currencyapi "simpletask/accounting/internal/engine/currency/api"
	glapi "simpletask/accounting/internal/engine/gl/api"
)

// glAccess adapts the concrete gl poster/accounts/periods/reports into engineapi.GLAccess.
type glAccess struct {
	poster   glapi.Poster
	accounts glapi.Accounts
	periods  glapi.Periods
	reports  glapi.ReportQuery
}

func (g glAccess) Poster() glapi.Poster     { return g.poster }
func (g glAccess) Accounts() glapi.Accounts { return g.accounts }
func (g glAccess) Periods() glapi.Periods   { return g.periods }
func (g glAccess) Reports() glapi.ReportQuery { return g.reports }

// currencyAccess adapts the concrete currency rates into engineapi.CurrencyAccess.
type currencyAccess struct {
	rates currencyapi.Rates
}

func (c currencyAccess) Rates() currencyapi.Rates { return c.rates }