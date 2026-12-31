package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

const selectProposals = `
	SELECT p.id, p.recipe_id, COALESCE(p.translation, ''), p.proposer_id, p.status, p.base, p.proposed, p.image_change, p.message, p.answer, p.created_at, p.closed_at, u.username
	FROM recipe_proposals p JOIN recipes r ON r.id = p.recipe_id JOIN users u ON u.id = p.proposer_id`

func scanProposal(row scanner) (recipes.Proposal, error) {
	var p recipes.Proposal
	err := row.Scan(&p.ID, &p.RecipeID, &p.Translation, &p.ProposerID, &p.Status, asJSON(&p.Base), asJSON(&p.Proposed), &p.ImageChange, &p.Message, &p.Answer, &p.CreatedAt, &p.ClosedAt, &p.ProposerName)
	return p, notFoundOr(err)
}

func (r *RecipeRepository) InsertProposal(ctx context.Context, p recipes.Proposal, image []byte) (int, error) {
	id, err := scanValue[int](r.QueryRowContext(ctx, `
		INSERT INTO recipe_proposals (recipe_id, translation, proposer_id, status, base, proposed, image_change, image, message, answer, created_at, closed_at)
		VALUES ($1, NULLIF($2, ''), $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT DO NOTHING RETURNING id`,
		p.RecipeID, p.Translation, p.ProposerID, p.Status, asJSON(&p.Base), asJSON(&p.Proposed), p.ImageChange, image, p.Message, p.Answer, p.CreatedAt, p.ClosedAt))
	if errors.Is(err, sql.ErrNoRows) {
		return 0, recipes.ErrAlreadyProposed
	}
	return id, err
}

func (r *RecipeRepository) GetProposal(ctx context.Context, proposalID int) (recipes.Proposal, error) {
	return scanProposal(r.QueryRowContext(ctx, selectProposals+" WHERE p.id = $1", proposalID))
}

func (r *RecipeRepository) GetProposalImage(ctx context.Context, proposalID int) ([]byte, error) {
	image, err := scanValue[[]byte](r.QueryRowContext(ctx, "SELECT image FROM recipe_proposals WHERE id = $1 AND octet_length(image) > 0", proposalID))
	return image, notFoundOr(err)
}

func (r *RecipeRepository) CloseOpenProposal(ctx context.Context, p recipes.Proposal) (bool, error) {
	count, err := r.execCounting(ctx, "UPDATE recipe_proposals SET status = $2, answer = $3, closed_at = $4 WHERE id = $1 AND status = $5",
		p.ID, p.Status, p.Answer, p.ClosedAt, recipes.ProposalOpen)
	return count > 0, err
}

func (b *queryBuilder) addMatchingProposals(filter recipes.ProposalFilter) {
	b.WriteString(" FROM recipe_proposals p JOIN recipes r ON r.id = p.recipe_id JOIN users u ON u.id = p.proposer_id WHERE 1=1")
	if filter.AuthorID > 0 {
		b.add(" AND (r.author_id = ?", filter.AuthorID)
		if filter.IncludeOrphaned {
			b.WriteString(" OR r.author_id IS NULL")
		}
		b.WriteString(")")
	}
	if filter.ProposerID > 0 {
		b.add(" AND p.proposer_id = ?", filter.ProposerID)
	}
	if filter.RecipeID > 0 {
		b.add(" AND p.recipe_id = ?", filter.RecipeID)
	}
	if filter.OnlyOpen {
		b.add(" AND p.status = ?", recipes.ProposalOpen)
	}
}

func (r *RecipeRepository) ListProposals(ctx context.Context, filter recipes.ProposalFilter, limit, offset int) ([]recipes.ProposalListItem, error) {
	var b queryBuilder
	b.WriteString("SELECT p.id, p.recipe_id, r.title, COALESCE(p.translation, ''), p.proposer_id, u.username, p.status, p.created_at")
	b.addMatchingProposals(filter)
	b.add(" ORDER BY p.status = ? DESC, p.created_at DESC, p.id DESC", recipes.ProposalOpen)
	b.add(" LIMIT ?", limit)
	b.add(" OFFSET ?", offset)
	return queryAll(ctx, r, "proposals", func(row scanner) (recipes.ProposalListItem, error) {
		var item recipes.ProposalListItem
		err := row.Scan(&item.ID, &item.RecipeID, &item.RecipeTitle, &item.Translation, &item.ProposerID, &item.ProposerName, &item.Status, &item.CreatedAt)
		return item, err
	}, b.String(), b.args...)
}

func (r *RecipeRepository) CountProposals(ctx context.Context, filter recipes.ProposalFilter) (int, error) {
	var b queryBuilder
	b.WriteString("SELECT COUNT(*)")
	b.addMatchingProposals(filter)
	return scanValue[int](r.QueryRowContext(ctx, b.String(), b.args...))
}

func (r *RecipeRepository) GetProposalsInvolving(ctx context.Context, userID int) ([]recipes.Proposal, error) {
	return queryAll(ctx, r, "proposals", scanProposal,
		selectProposals+" WHERE p.proposer_id = $1 OR (r.author_id = $1 AND p.answer <> '') ORDER BY p.id", userID)
}
