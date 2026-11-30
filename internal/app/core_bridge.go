package app

import (
	"context"
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
	"papierleicht.de/core/model"
	"papierleicht.de/core/service"
	"papierleicht.de/e-rechnung-studio/internal/banking"
)

// The business logic lives in papierleicht.de/core/service; the desktop binds
// those services to its window and adds what only a desktop has.
type (
	InvoiceService    = service.InvoiceService
	MailService       = service.MailService
	ShopService       = service.ShopService
	MigrationService  = service.MigrationService
	AuditExportResult = service.AuditExportResult
	AuditService      = service.AuditService
)

// desktopHost opens files in the system's viewer.
type desktopHost struct{}

func (desktopHost) OpenFile(path string) error {
	app := application.Get()
	if app == nil {
		return errors.New("Dateien kannst du nur in der App öffnen.")
	}
	return app.Browser.OpenFile(path)
}

// bankAdapter offers the FinTS banking to the services.
type bankAdapter struct{ bank *banking.Service }

func (b bankAdapter) Accounts() ([]service.BankAccount, error) {
	o, err := b.bank.Overview()
	if err != nil {
		return nil, err
	}
	out := make([]service.BankAccount, 0, len(o.Accounts))
	for _, a := range o.Accounts {
		acc := service.BankAccount{ID: a.ID, IBAN: a.Data.IBAN, AccountNumber: a.Data.AccountNumber}
		if a.Balance != nil {
			acc.Balance = &service.BankBalance{Amount: a.Balance.Booked.Amount, Currency: a.Balance.Booked.Currency, Date: a.Balance.Booked.Date}
		}
		out = append(out, acc)
	}
	return out, nil
}

func (b bankAdapter) Bookings(accountID string) ([]service.BankBooking, error) {
	rows, err := b.bank.Bookings(accountID)
	if err != nil {
		return nil, err
	}
	out := make([]service.BankBooking, len(rows))
	for i, r := range rows {
		out[i] = service.BankBooking{ID: r.ID, AccountID: r.AccountID, Data: service.BankTransaction(r.Data)}
	}
	return out, nil
}

func (b bankAdapter) RemoveAccount(accountID string) (model.RemovedBankAccount, error) {
	return b.bank.RemoveAccount(accountID)
}

// lifecycle runs background work of a core service with the window: start
// when the app starts, stop before it ends.
type lifecycle struct {
	start func()
	stop  func()
}

//wails:ignore
func (l *lifecycle) ServiceStartup(context.Context, application.ServiceOptions) error {
	l.start()
	return nil
}

//wails:ignore
func (l *lifecycle) ServiceShutdown() error {
	l.stop()
	return nil
}

// auditLifecycle sends receipts for the change log and tells the window
// about every automatic check.
func auditLifecycle(audits *service.AuditService) *lifecycle {
	return &lifecycle{
		start: func() {
			audits.Start(func(h service.AuditHealth) {
				if app := application.Get(); app != nil {
					app.Event.Emit("audit:health", h)
				}
			})
		},
		stop: audits.Stop,
	}
}
