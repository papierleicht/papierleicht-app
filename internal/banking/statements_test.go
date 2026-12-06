package banking

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	fints "github.com/BergerAPI/go-fints"
)

// statementFake adds the electronic statements to the balance fake.
type statementFake struct {
	balanceFake
	list      []fints.StatementInfo
	listErr   error
	docs      map[int][]fints.ElectronicStatement
	needsTAN  bool
	requested []fints.StatementRequest
}

func (f *statementFake) StatementList(ctx context.Context, _ fints.Account) ([]fints.StatementInfo, error) {
	if f.needsTAN {
		if _, err := f.cfg.TANHandler(ctx, fints.TANChallenge{Challenge: "Kontoauszüge freigeben"}); err != nil {
			return nil, err
		}
	}
	return f.list, f.listErr
}

func (f *statementFake) Statement(_ context.Context, _ fints.Account, r fints.StatementRequest) ([]fints.ElectronicStatement, error) {
	f.requested = append(f.requested, r)
	return f.docs[r.Number], nil
}

// archiveFake records what the bank fetch files.
type archiveFake struct {
	filed map[string]string
	err   error
	// due says a statement is due, so a second TAN may be asked.
	due bool
}

func (a *archiveFake) StatementDue(string) (bool, error) { return a.due, nil }

func (a *archiveFake) HasFetchedBankStatement(iban string, year, number int) (bool, error) {
	_, ok := a.filed[fmt.Sprintf("%s %d/%d", iban, year, number)]
	return ok, nil
}

func (a *archiveFake) FileFetchedBankStatement(iban, from, to string, year, number int, data []byte) (bool, error) {
	if a.err != nil {
		return false, a.err
	}
	a.filed[fmt.Sprintf("%s %d/%d", iban, year, number)] = from + ".." + to + " " + string(data)
	return true, nil
}

func statementSync(t *testing.T, client *statementFake, archive *archiveFake) Operation {
	t.Helper()
	return statementSyncAnswering(t, client, archive, nil)
}

// statementSyncAnswering runs a fetch; answer is called with the first
// challenge and must submit, cancel or fail the test.
func statementSyncAnswering(t *testing.T, client *statementFake, archive *archiveFake, answer func(*Service, Operation)) Operation {
	t.Helper()
	s, _ := testService(t)
	a := testAccount(t, s)
	s.SetStatementArchive(archive)
	s.factory = func(c fints.Config) (readClient, error) {
		client.cfg = c
		client.transactions = []fints.Transaction{{BookingDate: "2026-10-01", Amount: 1000, Currency: "EUR", Description: "Zahlung"}}
		return client, nil
	}
	op, err := s.Sync(a.ID, "pin", "2026-10-01", "2026-10-31")
	if err != nil {
		t.Fatal(err)
	}
	if answer != nil {
		deadline := time.Now().Add(2 * time.Second)
		for {
			r, _ := s.Status(op.ID)
			if r.Challenge != nil {
				answer(s, r)
				break
			}
			if r.Status == "done" || r.Status == "error" || time.Now().After(deadline) {
				t.Fatalf("no challenge: %+v", r)
			}
			time.Sleep(time.Millisecond)
		}
	}
	return awaitTerminal(t, s, op.ID)
}

func monthPDF(number int) []fints.ElectronicStatement {
	return []fints.ElectronicStatement{{Format: fints.StatementFormatPDF, PeriodStart: fmt.Sprintf("2026-%02d-01", number), PeriodEnd: fmt.Sprintf("2026-%02d-28", number), Data: []byte(fmt.Sprintf("%%PDF-1.4 Auszug %d", number))}}
}

func TestSyncFilesNewStatementPDFs(t *testing.T) {
	client := &statementFake{
		list: []fints.StatementInfo{{Number: 9, Year: 2026, Available: true}, {Number: 10, Year: 2026, Available: true}, {Number: 11, Year: 2026, Available: false}},
		docs: map[int][]fints.ElectronicStatement{9: monthPDF(9), 10: monthPDF(10)},
	}
	archive := &archiveFake{filed: map[string]string{"DE02120300000000202051 2026/9": "schon da"}}
	r := statementSync(t, client, archive)
	if r.Status != "done" || r.Added != 1 || !strings.Contains(r.Message, "1 Kontoauszug abgelegt") {
		t.Fatalf("%+v", r)
	}
	if len(client.requested) != 1 || client.requested[0].Number != 10 || client.requested[0].Format != fints.StatementFormatPDF {
		t.Fatalf("requested %+v, want only the new number 10 as PDF", client.requested)
	}
	if got := archive.filed["DE02120300000000202051 2026/10"]; got != "2026-10-01..2026-10-28 %PDF-1.4 Auszug 10" {
		t.Fatalf("filed %q", got)
	}
}

func TestStatementsAskNoSecondTANUnlessDue(t *testing.T) {
	client := &statementFake{needsTAN: true, list: []fints.StatementInfo{{Number: 1, Year: 2026, Available: true}}}
	archive := &archiveFake{filed: map[string]string{}}
	r := statementSync(t, client, archive)
	if r.Status != "done" || r.Added != 1 || r.Challenge != nil || strings.Contains(r.Message, "Kontoausz") {
		t.Fatalf("without a due statement a TAN must be skipped silently: %+v", r)
	}
	if len(archive.filed) != 0 || len(client.requested) != 0 {
		t.Fatal("statements fetched although the bank required approval")
	}
}

func TestDueStatementsAskForTheirTAN(t *testing.T) {
	client := &statementFake{needsTAN: true, list: []fints.StatementInfo{{Number: 11, Year: 2026, Available: true}}, docs: map[int][]fints.ElectronicStatement{11: monthPDF(11)}}
	archive := &archiveFake{filed: map[string]string{}, due: true}
	r := statementSyncAnswering(t, client, archive, func(s *Service, op Operation) {
		if op.Status != "tan" || op.Challenge.Purpose != ChallengeStatements || !strings.Contains(op.Message, "Umsätze sind gespeichert") {
			t.Errorf("challenge not marked as the statements' one: %+v", op)
		}
		if err := s.SubmitTAN(op.ID, op.Challenge.ID, "123456"); err != nil {
			t.Fatal(err)
		}
	})
	if r.Status != "done" || r.Added != 1 || !strings.Contains(r.Message, "1 Kontoauszug abgelegt") {
		t.Fatalf("%+v", r)
	}
	if len(archive.filed) != 1 {
		t.Fatalf("filed %v", archive.filed)
	}
}

func TestSkippingTheStatementTANKeepsTheBookings(t *testing.T) {
	client := &statementFake{needsTAN: true, list: []fints.StatementInfo{{Number: 11, Year: 2026, Available: true}}}
	archive := &archiveFake{filed: map[string]string{}, due: true}
	r := statementSyncAnswering(t, client, archive, func(s *Service, op Operation) {
		if err := s.Cancel(op.ID); err != nil {
			t.Fatal(err)
		}
	})
	if r.Status != "done" || r.Added != 1 || !strings.Contains(r.Message, "übersprungen") {
		t.Fatalf("skipping the statements must end the fetch as done: %+v", r)
	}
	if len(archive.filed) != 0 {
		t.Fatalf("filed %v", archive.filed)
	}
}

func TestStatementFailuresKeepTheBookings(t *testing.T) {
	client := &statementFake{listErr: errors.New("HKKAU not supported")}
	r := statementSync(t, client, &archiveFake{filed: map[string]string{}})
	if r.Status != "done" || r.Added != 1 || strings.Contains(r.Message, "Kontoausz") {
		t.Fatalf("a bank without statements must stay silent and keep the bookings: %+v", r)
	}
	client = &statementFake{list: []fints.StatementInfo{{Number: 1, Year: 2026, Available: true}}, docs: map[int][]fints.ElectronicStatement{1: monthPDF(1)}}
	r = statementSync(t, client, &archiveFake{filed: map[string]string{}, err: errors.New("disk full")})
	if r.Status != "done" || r.Added != 1 || !strings.Contains(r.Message, "konnten nicht abgelegt werden") {
		t.Fatalf("%+v", r)
	}
}

func TestStatementsSkipWhatIsNoPDF(t *testing.T) {
	client := &statementFake{
		list: []fints.StatementInfo{{Number: 3, CreatedDate: "2026-03-31", Available: true}},
		docs: map[int][]fints.ElectronicStatement{3: {{Format: fints.StatementFormatMT940, PeriodStart: "2026-03-01", PeriodEnd: "2026-03-31", Data: []byte(":20:STARTUMS")}}},
	}
	archive := &archiveFake{filed: map[string]string{}}
	r := statementSync(t, client, archive)
	if r.Status != "done" || len(archive.filed) != 0 || strings.Contains(r.Message, "abgelegt") {
		t.Fatalf("non-PDF statement filed: %+v %v", r, archive.filed)
	}
	if len(client.requested) != 1 || client.requested[0].Year != 2026 {
		t.Fatalf("the year must come from the creation date when the list has none: %+v", client.requested)
	}
}
