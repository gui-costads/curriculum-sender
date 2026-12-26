//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// fillAsTestOwner saves one row in every table that belongs to an Owner.
func fillAsTestOwner(t *testing.T, db *pgxpool.Pool) (job.Posting, resume.Version, tailoring.TailoredResume) {
	t.Helper()
	ctx := asTestOwner()
	p, v := savedParents(t, db)
	u := usage.Usage{Model: "claude-haiku-5-5", InputTokens: 1, OutputTokens: 1, CostMicroUSD: 1, CostKnown: true}
	tr := sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000041", p, v, savedAt)
	letter, err := tailoring.RestoreCoverLetter("6f1c3e1a-0000-4000-8000-000000000042", string(tr.ID()),
		[]tailoring.Paragraph{{Text: "Dear Acme,"}}, savedAt, u)
	if err != nil {
		t.Fatal(err)
	}
	terms, err := tailoring.NewIgnoredTerms([]string{"Acme"})
	if err != nil {
		t.Fatal(err)
	}
	usages := NewUsageRepository(db)
	for name, err := range map[string]error{
		"tailored":  NewTailoredResumeRepository(db).Save(ctx, tr),
		"terms":     NewIgnoredTermsRepository(db).Save(ctx, terms),
		"import":    usages.SaveImport(ctx, u, savedAt),
		"chat":      usages.SaveChat(ctx, u, savedAt),
		"questions": usages.SaveQuestions(ctx, u, savedAt),
	} {
		if err != nil {
			t.Fatalf("saving %s: %v", name, err)
		}
	}
	if err := NewCoverLetterRepository(db).Save(ctx, letter); err != nil {
		t.Fatalf("saving letter: %v", err)
	}
	return p, v, tr
}

func TestIsolation_AnotherOwnerSeesNothing(t *testing.T) {
	db := newTestDB(t)
	p, v, tr := fillAsTestOwner(t, db)
	ctx := asOtherOwner()

	if _, err := NewResumeRepository(db).Latest(ctx); !errors.Is(err, resume.ErrNotFound) {
		t.Errorf("Latest: error = %v, want ErrNotFound", err)
	}
	if _, err := NewResumeRepository(db).ByNumber(ctx, v.Number()); !errors.Is(err, resume.ErrVersionNotFound) {
		t.Errorf("ByNumber: error = %v, want ErrVersionNotFound", err)
	}
	if _, err := NewJobRepository(db).FindByID(ctx, p.ID()); !errors.Is(err, job.ErrNotFound) {
		t.Errorf("FindByID: error = %v, want ErrNotFound", err)
	}
	if _, err := NewJobRepository(db).FindByURL(ctx, p.URL()); !errors.Is(err, job.ErrNotFound) {
		t.Errorf("FindByURL: error = %v, want ErrNotFound", err)
	}
	if got, err := NewJobRepository(db).List(ctx); err != nil || len(got) != 0 {
		t.Errorf("List = %v, %v; want none", got, err)
	}
	if got, err := NewTailoredResumeRepository(db).ListByPosting(ctx, p.ID()); err != nil || len(got) != 0 {
		t.Errorf("ListByPosting = %v, %v; want none", got, err)
	}
	if got, err := NewCoverLetterRepository(db).LatestByTailoredResumes(ctx, []tailoring.ID{tr.ID()}); err != nil || len(got) != 0 {
		t.Errorf("LatestByTailoredResumes = %v, %v; want none", got, err)
	}
	if got, err := NewIgnoredTermsRepository(db).Get(ctx); err != nil || len(got.Terms()) != 0 {
		t.Errorf("ignored terms = %v, %v; want none", got.Terms(), err)
	}
	if got, err := NewUsageRepository(db).MonthlyTotals(ctx); err != nil || len(got) != 0 {
		t.Errorf("MonthlyTotals = %v, %v; want none", got, err)
	}
}

// Each Owner has their own version 1 and their own posting for the same link.
func TestIsolation_SameLinkAndVersionNumber(t *testing.T) {
	db := newTestDB(t)
	p, v := savedParents(t, db)
	ctx := asOtherOwner()

	if err := NewResumeRepository(db).Save(ctx, v); err != nil {
		t.Errorf("saving version 1 of another Owner: %v", err)
	}
	again := samplePosting(t, p.URL().String())
	if err := NewJobRepository(db).Save(ctx, again); err != nil {
		t.Errorf("saving the same link for another Owner: %v", err)
	}
	if got, err := NewJobRepository(db).FindByURL(ctx, p.URL()); err != nil || got.ID() != again.ID() {
		t.Errorf("FindByURL = %v, %v; want the Owner's own posting", got.ID(), err)
	}
}

// Foreign keys include the Owner: PostgreSQL checks them ignoring row-level
// security, so a key on the ID alone would accept someone else's posting.
func TestIsolation_CannotReferenceAnotherOwnersRows(t *testing.T) {
	db := newTestDB(t)
	p, v, tr := fillAsTestOwner(t, db)
	ctx := asOtherOwner()
	if err := NewResumeRepository(db).Save(ctx, v); err != nil {
		t.Fatal(err)
	}

	if err := NewTailoredResumeRepository(db).Save(ctx, sampleTailored(t, "6f1c3e1a-0000-4000-8000-000000000051", p, v, savedAt)); err == nil {
		t.Error("saved a tailored resume for another Owner's posting")
	}
	letter, _ := tailoring.RestoreCoverLetter("6f1c3e1a-0000-4000-8000-000000000052", string(tr.ID()),
		[]tailoring.Paragraph{{Text: "Hi"}}, savedAt, usage.Usage{})
	if err := NewCoverLetterRepository(db).Save(ctx, letter); err == nil {
		t.Error("saved a letter for another Owner's tailored resume")
	}
}

// Replacing the list deletes the old one: only the Owner's own.
func TestIsolation_SavingTermsKeepsAnotherOwnersList(t *testing.T) {
	db := newTestDB(t)
	fillAsTestOwner(t, db)
	repo := NewIgnoredTermsRepository(db)
	if err := repo.Save(asOtherOwner(), tailoring.IgnoredTerms{}); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.Get(asTestOwner()); err != nil || len(got.Terms()) != 1 {
		t.Errorf("terms = %v, %v; want the list untouched", got.Terms(), err)
	}
}

func TestIsolation_WithoutOwnerEveryRepositoryRefuses(t *testing.T) {
	db := newTestDB(t)
	p, v, tr := fillAsTestOwner(t, db)
	ctx := context.Background()
	u := usage.Usage{Model: "m"}
	letters, usages := NewCoverLetterRepository(db), NewUsageRepository(db)

	calls := map[string]func() error{
		"resume latest":   func() error { _, err := NewResumeRepository(db).Latest(ctx); return err },
		"resume number":   func() error { _, err := NewResumeRepository(db).ByNumber(ctx, 1); return err },
		"resume save":     func() error { return NewResumeRepository(db).Save(ctx, v) },
		"job by id":       func() error { _, err := NewJobRepository(db).FindByID(ctx, p.ID()); return err },
		"job by url":      func() error { _, err := NewJobRepository(db).FindByURL(ctx, p.URL()); return err },
		"job list":        func() error { _, err := NewJobRepository(db).List(ctx); return err },
		"job save":        func() error { return NewJobRepository(db).Save(ctx, p) },
		"tailored list":   func() error { _, err := NewTailoredResumeRepository(db).ListByPosting(ctx, p.ID()); return err },
		"tailored save":   func() error { return NewTailoredResumeRepository(db).Save(ctx, tr) },
		"letters":         func() error { _, err := letters.LatestByTailoredResumes(ctx, []tailoring.ID{tr.ID()}); return err },
		"letter save":     func() error { return letters.Save(ctx, tailoring.CoverLetter{}) },
		"terms":           func() error { _, err := NewIgnoredTermsRepository(db).Get(ctx); return err },
		"terms save":      func() error { return NewIgnoredTermsRepository(db).Save(ctx, tailoring.IgnoredTerms{}) },
		"usage import":    func() error { return usages.SaveImport(ctx, u, savedAt) },
		"usage chat":      func() error { return usages.SaveChat(ctx, u, savedAt) },
		"usage questions": func() error { return usages.SaveQuestions(ctx, u, savedAt) },
		"usage monthly":   func() error { _, err := usages.MonthlyTotals(ctx); return err },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, owner.ErrMissing) {
			t.Errorf("%s: error = %v, want owner.ErrMissing", name, err)
		}
	}
}

// openTables have no row-level security on purpose: they are read before
// anyone is identified. They hold no resume, job or anything made from them.
const openTables = `('owners', 'accounts', 'invitations', 'sessions', 'security_events', 'schema_migrations')`

// ownerTables lists the tables with an owner_id, straight from the catalog:
// a table added later is covered by the tests below without editing them.
func ownerTables(t *testing.T, db *pgxpool.Pool) []string {
	t.Helper()
	rows, err := db.Query(context.Background(), `SELECT table_name::text FROM information_schema.columns
		WHERE table_schema = current_schema() AND column_name = 'owner_id'
		  AND table_name NOT IN `+openTables+` ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(tables) != 8 {
		t.Fatalf("tables with owner_id = %v, %v; want 8", tables, err)
	}
	return tables
}

// The second barrier: a query that forgets to filter by Owner. The database
// itself must hide the rows (row-level security).
func TestRowLevelSecurity_HidesRowsFromUnfilteredQueries(t *testing.T) {
	db := newTestDB(t)
	fillAsTestOwner(t, db)
	count := func(table, ownerID string) (n int) {
		t.Helper()
		err := pgx.BeginFunc(context.Background(), db, func(tx pgx.Tx) error {
			if ownerID != "" {
				if _, err := tx.Exec(context.Background(), `SELECT set_config('app.owner_id', $1, true)`, ownerID); err != nil {
					return err
				}
			}
			return tx.QueryRow(context.Background(), `SELECT count(*) FROM `+table).Scan(&n)
		})
		if err != nil {
			t.Fatalf("counting %s: %v", table, err)
		}
		return n
	}
	for _, table := range ownerTables(t, db) {
		if got := count(table, string(testOwner)); got != 1 {
			t.Errorf("%s: the Owner sees %d rows, want 1", table, got)
		}
		if got := count(table, string(otherOwner)); got != 0 {
			t.Errorf("%s: another Owner sees %d rows, want 0", table, got)
		}
		if got := count(table, ""); got != 0 {
			t.Errorf("%s: with no Owner set, %d rows are visible, want 0", table, got)
		}
	}
}

func TestRowLevelSecurity_RefusesWritingForAnotherOwner(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.owner_id', $1, true)`, string(otherOwner)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO coverage_ignored_terms (owner_id, term) VALUES ($1, 'x')`, string(testOwner))
		return err
	})
	if err == nil {
		t.Error("inserted a row that belongs to another Owner")
	}
}

// Every table belongs to an Owner, except the ones listed here on purpose.
func TestEveryTableHasAnOwner(t *testing.T) {
	db := newTestDB(t)
	rows, err := db.Query(context.Background(), `SELECT relname::text FROM pg_class
		WHERE relnamespace = current_schema()::regnamespace AND relkind = 'r'
		  AND relname NOT IN `+openTables+`
		  AND NOT (relrowsecurity AND relforcerowsecurity)`)
	if err != nil {
		t.Fatal(err)
	}
	if open, err := pgx.CollectRows(rows, pgx.RowTo[string]); err != nil || len(open) != 0 {
		t.Errorf("tables without forced row-level security: %v, %v", open, err)
	}
}

// The setting must not survive in a pooled connection for the next request.
func TestOwnerDoesNotLeakThroughThePool(t *testing.T) {
	db := newTestDB(t)
	fillAsTestOwner(t, db)
	conn, err := db.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	var n int
	if err := conn.QueryRow(context.Background(), `SELECT count(*) FROM job_postings`).Scan(&n); err != nil || n != 0 {
		t.Errorf("a reused connection sees %d postings, %v; want 0", n, err)
	}
}

func TestCheckRole(t *testing.T) {
	if err := CheckRole(context.Background(), newTestDB(t)); err != nil {
		t.Errorf("CheckRole: %v", err)
	}
}

func TestRoleProblem(t *testing.T) {
	if roleProblem("app", false, false) != nil {
		t.Error("an ordinary role must be accepted")
	}
	if roleProblem("postgres", true, false) == nil || roleProblem("app", false, true) == nil {
		t.Error("a role that ignores row-level security must be refused")
	}
}

func TestOwnerRepository_Sole(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	repo := NewOwnerRepository(db)

	// Two Owners and no login: nothing says which one is asking.
	if _, err := repo.Sole(ctx, time.Now()); !errors.Is(err, ErrSeveralOwners) {
		t.Errorf("two Owners: error = %v, want ErrSeveralOwners", err)
	}
	if _, err := db.Exec(ctx, `TRUNCATE owners CASCADE`); err != nil {
		t.Fatal(err)
	}
	first, err := repo.Sole(ctx, time.Now())
	if err != nil {
		t.Fatalf("empty installation: %v", err)
	}
	if again, err := repo.Sole(ctx, time.Now()); err != nil || again != first {
		t.Errorf("second call = %v, %v; want the same Owner %v", again, err, first)
	}
}
