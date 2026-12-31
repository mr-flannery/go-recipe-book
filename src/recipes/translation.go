package recipes

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// Texts are the parts of a recipe that are translated.
type Texts struct {
	Title          string
	Description    string
	IngredientsMD  string
	InstructionsMD string
}

func (r Recipe) Texts() Texts {
	return Texts{Title: r.Title, Description: r.Description, IngredientsMD: r.IngredientsMD, InstructionsMD: r.InstructionsMD}
}

func (r Recipe) withTexts(texts Texts) Recipe {
	r.Title = texts.Title
	r.Description = texts.Description
	r.IngredientsMD = texts.IngredientsMD
	r.InstructionsMD = texts.InstructionsMD
	return r
}

// Fingerprint differs between different texts. It ignores line endings, because browsers change
// them when a form is saved.
func (t Texts) Fingerprint() string {
	joined := strings.Join([]string{t.Title, t.Description, t.IngredientsMD, t.InstructionsMD}, "\x00")
	sum := sha256.Sum256([]byte(strings.ReplaceAll(joined, "\r\n", "\n")))
	return hex.EncodeToString(sum[:])
}

var errIncompleteTranslation = errors.New("translation lacks some of the texts")

// checkTranslation makes sure that no text got lost and that the quantities are the same.
func (t Texts) checkTranslation(translated Texts) error {
	isLost := func(original, translated string) bool {
		return strings.TrimSpace(original) != "" && strings.TrimSpace(translated) == ""
	}
	if isLost(t.Title, translated.Title) || isLost(t.Description, translated.Description) ||
		isLost(t.IngredientsMD, translated.IngredientsMD) || isLost(t.InstructionsMD, translated.InstructionsMD) {
		return errIncompleteTranslation
	}
	for _, part := range []struct{ name, original, translated string }{
		{"title", t.Title, translated.Title},
		{"description", t.Description, translated.Description},
		{"ingredients", t.IngredientsMD, translated.IngredientsMD},
		{"instructions", t.InstructionsMD, translated.InstructionsMD},
	} {
		if err := checkNumbers(part.original, part.translated); err != nil {
			return fmt.Errorf("%s: %w", part.name, err)
		}
	}
	return nil
}

type Translation struct {
	RecipeID int
	Language domain.Language
	Texts
	// SourceFingerprint is the one of the original texts that the translation belongs to.
	SourceFingerprint string
	// IsEdited is true if the author has changed the translation. It is never replaced automatically.
	IsEdited  bool
	UpdatedAt time.Time
}

func (t Translation) isOutdated(original Recipe) bool {
	return t.SourceFingerprint != original.Texts().Fingerprint()
}

type TranslationJobStatus string

const (
	TranslationJobPending    TranslationJobStatus = "pending"
	TranslationJobProcessing TranslationJobStatus = "processing"
	TranslationJobCompleted  TranslationJobStatus = "completed"
	TranslationJobFailed     TranslationJobStatus = "failed"
)

const (
	translationTimeout = 5 * time.Minute
	// Must be longer than translationTimeout, or a running job would be started again.
	staleTranslationThreshold = translationTimeout + time.Minute
	// A due job that hasn't been started for this long is worth mentioning to the user.
	translationDelayThreshold = time.Minute

	maxTranslationErrorLength = 500
)

// There is one attempt more than there are delays.
var translationRetryDelays = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}

// TranslationJob is the latest one for its recipe and language.
type TranslationJob struct {
	RecipeID int
	Language domain.Language
	Status   TranslationJobStatus
	// AttemptCount includes the current attempt.
	AttemptCount int
	RetryAfter   *time.Time
	// RequestedBy is 0 if a change of the recipe started the job, or if the user was deleted.
	RequestedBy int
	// ErrorMessage is that of the last attempt. It is technical, so only admins get to see it.
	ErrorMessage string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// TranslationJobListItem adds what admins need to recognize a job.
type TranslationJobListItem struct {
	TranslationJob
	RecipeTitle string
	// Username is empty if RequestedBy is 0.
	Username string
}

func newTranslationJob(recipeID int, language domain.Language, requestedBy int, now time.Time) TranslationJob {
	return TranslationJob{RecipeID: recipeID, Language: language, Status: TranslationJobPending, RequestedBy: requestedBy, CreatedAt: now, UpdatedAt: now}
}

func (j TranslationJob) IsFailed() bool     { return j.Status == TranslationJobFailed }
func (j TranslationJob) IsProcessing() bool { return j.Status == TranslationJobProcessing }
func (j TranslationJob) IsUnfinished() bool {
	return j.Status == TranslationJobPending || j.IsProcessing()
}

func (j TranslationJob) IsWaitingForRetry(now time.Time) bool {
	return j.Status == TranslationJobPending && j.RetryAfter != nil && j.RetryAfter.After(now)
}

// IsDelayed is true if other jobs take long or if no worker is running.
func (j TranslationJob) IsDelayed(now time.Time) bool {
	dueSince := j.UpdatedAt
	if j.RetryAfter != nil {
		dueSince = *j.RetryAfter
	}
	return j.Status == TranslationJobPending && now.Sub(dueSince) > translationDelayThreshold
}

func (j TranslationJob) afterSuccess(now time.Time) TranslationJob {
	j.Status = TranslationJobCompleted
	j.ErrorMessage = ""
	j.UpdatedAt = now
	return j
}

func (j TranslationJob) afterFailedAttempt(cause error, now time.Time) TranslationJob {
	j.ErrorMessage = storableError(cause)
	j.UpdatedAt = now
	j.RetryAfter = nil
	if j.AttemptCount > len(translationRetryDelays) {
		j.Status = TranslationJobFailed
		return j
	}
	retryAfter := now.Add(translationRetryDelays[max(j.AttemptCount-1, 0)])
	j.Status = TranslationJobPending
	j.RetryAfter = &retryAfter
	return j
}

// storableError removes what the database would reject, because an error can contain the response
// of another service.
func storableError(err error) string {
	message := []rune(strings.ReplaceAll(strings.ToValidUTF8(err.Error(), ""), "\x00", ""))
	return string(message[:min(len(message), maxTranslationErrorLength)])
}

// TranslationState says whether a recipe is available in a language.
type TranslationState struct {
	RecipeID int
	// Language is the requested one, or that of the original.
	Language         domain.Language
	OriginalLanguage domain.Language
	// Translation is nil if there is none into Language.
	Translation *Translation
	IsOutdated  bool
	// Job is the latest one, or nil if there never was one.
	Job *TranslationJob
}

func newTranslationState(recipe Recipe, translations []Translation, jobs []TranslationJob, language domain.Language) TranslationState {
	state := TranslationState{RecipeID: recipe.ID, Language: language, OriginalLanguage: recipe.OriginalLanguage()}
	if !language.IsSupported() {
		state.Language = state.OriginalLanguage
	}
	if state.IsOriginal() {
		return state
	}
	if i := slices.IndexFunc(translations, func(t Translation) bool { return t.Language == language }); i >= 0 {
		state.Translation = &translations[i]
		state.IsOutdated = translations[i].isOutdated(recipe)
	}
	if i := slices.IndexFunc(jobs, func(j TranslationJob) bool { return j.Language == language }); i >= 0 {
		state.Job = &jobs[i]
	}
	return state
}

func (s TranslationState) IsOriginal() bool   { return s.Language == s.OriginalLanguage }
func (s TranslationState) IsAvailable() bool  { return s.Translation != nil }
func (s TranslationState) IsInProgress() bool { return s.Job != nil && s.Job.IsUnfinished() }
func (s TranslationState) HasFailed() bool    { return s.Job != nil && s.Job.IsFailed() }

// IsCurrent reports whether there is nothing left to translate.
func (s TranslationState) IsCurrent() bool {
	return s.IsOriginal() || s.IsAvailable() && !s.IsOutdated
}

func (s TranslationState) CanBeRequested() bool {
	return !s.IsCurrent() && !s.IsInProgress() && !(s.IsAvailable() && s.Translation.IsEdited)
}

// ShownLanguage is the one that the texts are in, or empty if it is not known.
func (s TranslationState) ShownLanguage() domain.Language {
	if s.IsAvailable() {
		return s.Language
	}
	if s.OriginalLanguage == OtherLanguage {
		return ""
	}
	return s.OriginalLanguage
}
