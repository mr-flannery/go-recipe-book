package db

import (
	"database/sql"
	"fmt"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

const (
	beforeRecipeJobLink = 20261228145642
	recipeJobLink       = 20261229150714

	beforeProposedChangesDrop = 20261229151714
	proposedChangesDrop       = 20261229175734

	beforeProposalLimit = 20261231125835
	proposalLimit       = 20261231145903
)

func newDatabaseAtVersion(t *testing.T, version uint) (*sql.DB, *migrate.Migrate) {
	t.Helper()
	shared := testutil.GetTestDatabase(t)
	if _, err := shared.DB.Exec("DROP DATABASE IF EXISTS migration_test WITH (FORCE)"); err != nil {
		t.Fatalf("failed to drop database: %v", err)
	}
	if _, err := shared.DB.Exec("CREATE DATABASE migration_test"); err != nil {
		t.Fatalf("failed to create database: %v", err)
	}

	database, err := sql.Open("postgres", fmt.Sprintf("host=%s port=%s user=testuser password=testpass dbname=migration_test sslmode=disable", shared.Host, shared.Port))
	if err != nil {
		t.Fatalf("failed to connect: %v", err)
	}
	t.Cleanup(func() { database.Close() })

	driver, err := postgres.WithInstance(database, &postgres.Config{})
	if err != nil {
		t.Fatalf("failed to create migration driver: %v", err)
	}
	migrations, err := migrate.NewWithDatabaseInstance("file://migrations", "postgres", driver)
	if err != nil {
		t.Fatalf("failed to create migrator: %v", err)
	}
	if err := migrations.Migrate(version); err != nil {
		t.Fatalf("failed to migrate to %d: %v", version, err)
	}
	return database, migrations
}

func mustExec(t *testing.T, database *sql.DB, query string) {
	t.Helper()
	if _, err := database.Exec(query); err != nil {
		t.Fatalf("failed to execute %q: %v", query, err)
	}
}

func queryNullInt(t *testing.T, database *sql.DB, query string) int64 {
	t.Helper()
	var value sql.NullInt64
	if err := database.QueryRow(query).Scan(&value); err != nil {
		t.Fatalf("failed to query %q: %v", query, err)
	}
	return value.Int64
}

const seedLinkedJobs = `
	INSERT INTO users (id, username, email, password_hash) VALUES (1, 'u', 'u@example.com', 'h');
	INSERT INTO recipes (id, title, ingredients_md, instructions_md, author_id)
	VALUES (1, 'linked', '', '', 1), (2, 'linked twice', '', '', 1), (3, 'manual', '', '', 1), (4, 'in progress', '', '', 1);
	INSERT INTO extraction_jobs (id, user_id, job_type, status, recipe_id)
	VALUES (10, 1, 'website', 'completed', 1), (11, 1, 'website', 'completed', 2),
	       (12, 1, 'website', 'completed', 2), (13, 1, 'website', 'failed', NULL), (14, 1, 'website', 'processing', NULL)`

func TestRecipeJobLinkMigration_CopiesExistingLinks(t *testing.T) {
	database, migrations := newDatabaseAtVersion(t, beforeRecipeJobLink)
	mustExec(t, database, seedLinkedJobs)

	if err := migrations.Migrate(recipeJobLink); err != nil {
		t.Fatalf("failed to migrate up: %v", err)
	}

	for recipeID, want := range map[int]int64{1: 10, 2: 11, 3: 0, 4: 0} {
		if got := queryNullInt(t, database, fmt.Sprintf("SELECT extraction_job_id FROM recipes WHERE id = %d", recipeID)); got != want {
			t.Errorf("recipe %d: expected job %d, got %d", recipeID, want, got)
		}
	}
}

func TestRecipeJobLinkMigration_LinksRecipeWhenPreviousVersionSetsRecipeID(t *testing.T) {
	database, migrations := newDatabaseAtVersion(t, beforeRecipeJobLink)
	mustExec(t, database, seedLinkedJobs)
	if err := migrations.Migrate(recipeJobLink); err != nil {
		t.Fatalf("failed to migrate up: %v", err)
	}

	mustExec(t, database, "UPDATE extraction_jobs SET recipe_id = 4, updated_at = NOW() WHERE id = 14")

	if got := queryNullInt(t, database, "SELECT extraction_job_id FROM recipes WHERE id = 4"); got != 14 {
		t.Errorf("expected the recipe to be linked to job 14, got %d", got)
	}
}

func TestRecipeJobLinkMigration_KeepsNewLinksWhenRolledBack(t *testing.T) {
	database, migrations := newDatabaseAtVersion(t, recipeJobLink)
	mustExec(t, database, seedLinkedJobs)
	mustExec(t, database, "UPDATE recipes SET extraction_job_id = 14 WHERE id = 4")

	if err := migrations.Migrate(beforeRecipeJobLink); err != nil {
		t.Fatalf("failed to migrate down: %v", err)
	}

	if got := queryNullInt(t, database, "SELECT recipe_id FROM extraction_jobs WHERE id = 14"); got != 4 {
		t.Errorf("expected job 14 to be linked to recipe 4, got %d", got)
	}
}

func TestDropProposedChangesMigration_KeepsTableOnlyWhenItHasData(t *testing.T) {
	for name, tt := range map[string]struct {
		seed      string
		wantExist bool
	}{
		"empty":     {"SELECT 1", false},
		"with data": {"INSERT INTO proposed_changes (title) VALUES ('Pie')", true},
	} {
		t.Run(name, func(t *testing.T) {
			database, migrations := newDatabaseAtVersion(t, beforeProposedChangesDrop)
			mustExec(t, database, tt.seed)

			if err := migrations.Migrate(proposedChangesDrop); err != nil {
				t.Fatalf("failed to migrate up: %v", err)
			}
			if got := queryNullInt(t, database, "SELECT (to_regclass('proposed_changes') IS NOT NULL)::int") == 1; got != tt.wantExist {
				t.Errorf("expected table to exist: %v, got %v", tt.wantExist, got)
			}

			if err := migrations.Migrate(beforeProposedChangesDrop); err != nil {
				t.Fatalf("failed to migrate down: %v", err)
			}
			mustExec(t, database, "SELECT id, status FROM proposed_changes")
		})
	}
}

func TestProposalLimitMigration_KeepsOnlyNewestOpenProposal(t *testing.T) {
	database, migrations := newDatabaseAtVersion(t, beforeProposalLimit)
	mustExec(t, database, `
		INSERT INTO users (id, username, email, password_hash) VALUES (1, 'a', 'a@example.com', 'h'), (2, 'b', 'b@example.com', 'h');
		INSERT INTO recipes (id, title, ingredients_md, instructions_md, author_id) VALUES (1, 'Cake', '', '', 1);
		INSERT INTO recipe_proposals (id, recipe_id, translation, proposer_id, status, base, proposed, image_change, message, answer, created_at)
		SELECT id, 1, translation, proposer_id, status, '{}', '{}', 'kept', '', '', NOW()
		FROM (VALUES (1, NULL, 2, 'open'), (2, NULL, 2, 'open'), (3, 'de', 2, 'open'), (4, NULL, 1, 'open'), (5, NULL, 2, 'rejected')) AS p (id, translation, proposer_id, status)`)

	if err := migrations.Migrate(proposalLimit); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}

	if got := queryNullInt(t, database, "SELECT COUNT(*) FROM recipe_proposals WHERE status = 'open' AND id IN (2, 3, 4)"); got != 3 {
		t.Errorf("expected the newest proposals to stay open, got %d", got)
	}
	if got := queryNullInt(t, database, "SELECT id FROM recipe_proposals WHERE status = 'withdrawn' AND closed_at IS NOT NULL"); got != 1 {
		t.Errorf("expected proposal 1 to be withdrawn, got %d", got)
	}
}
