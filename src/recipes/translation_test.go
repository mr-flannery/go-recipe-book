package recipes_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

func englishRecipe() recipes.Recipe {
	return recipes.Recipe{ID: 7, AuthorID: authorID, Title: "Cake", IngredientsMD: "- flour", InstructionsMD: "Bake the dough"}
}

func germanTranslation(of recipes.Recipe) recipes.Translation {
	return recipes.Translation{
		RecipeID: of.ID, Language: domain.German, SourceFingerprint: of.Texts().Fingerprint(),
		Texts: recipes.Texts{Title: "Kuchen", IngredientsMD: "- Mehl", InstructionsMD: "Den Teig backen"},
	}
}

func outdated(translation recipes.Translation) recipes.Translation {
	translation.SourceFingerprint = "earlier texts"
	return translation
}

func edited(translation recipes.Translation) recipes.Translation {
	translation.IsEdited = true
	return translation
}

// translationRepo holds one recipe in memory.
type translationRepo struct {
	*fakes.RecipeRepository
	recipe       recipes.Recipe
	translations map[domain.Language]recipes.Translation
	jobs         map[domain.Language]recipes.TranslationJob
}

func newTranslationRepo(recipe recipes.Recipe, translations ...recipes.Translation) *translationRepo {
	r := &translationRepo{recipe: recipe, translations: map[domain.Language]recipes.Translation{}, jobs: map[domain.Language]recipes.TranslationJob{}}
	for _, translation := range translations {
		r.translations[translation.Language] = translation
	}
	r.RecipeRepository = &fakes.RecipeRepository{
		GetRecipeFunc:    func(context.Context, int) (recipes.Recipe, error) { return r.recipe, nil },
		UpdateRecipeFunc: func(_ context.Context, recipe recipes.Recipe) error { r.recipe = recipe; return nil },
		SetRecipeLanguageFunc: func(_ context.Context, _ int, language domain.Language) error {
			r.recipe.Language = language
			return nil
		},
		GetTranslationsFunc: func(context.Context, int) ([]recipes.Translation, error) {
			var all []recipes.Translation
			for _, translation := range r.translations {
				all = append(all, translation)
			}
			return all, nil
		},
		SaveTranslationFunc: func(_ context.Context, translation recipes.Translation) error {
			r.translations[translation.Language] = translation
			return nil
		},
		DeleteTranslationFunc: func(_ context.Context, _ int, language domain.Language) error {
			delete(r.translations, language)
			return nil
		},
		GetTranslationJobsFunc: func(context.Context, int) ([]recipes.TranslationJob, error) {
			var all []recipes.TranslationJob
			for _, job := range r.jobs {
				all = append(all, job)
			}
			return all, nil
		},
		SaveTranslationJobFunc: func(_ context.Context, job recipes.TranslationJob) error {
			r.jobs[job.Language] = job
			return nil
		},
		UpdateClaimedTranslationJobFunc: func(_ context.Context, _, job recipes.TranslationJob) (bool, error) {
			r.jobs[job.Language] = job
			return true, nil
		},
		DeleteUnfinishedTranslationJobFunc: func(_ context.Context, _ int, language domain.Language) error {
			if r.jobs[language].IsUnfinished() || r.jobs[language].IsFailed() {
				delete(r.jobs, language)
			}
			return nil
		},
	}
	return r
}

func (r *translationRepo) service() *recipes.Service {
	return newService(r.RecipeRepository, fakeImages{})
}

func germanJob(status recipes.TranslationJobStatus) recipes.TranslationJob {
	return recipes.TranslationJob{RecipeID: 7, Language: domain.German, Status: status, AttemptCount: 1, UpdatedAt: now}
}

func TestView_ShowsTranslationOnlyWhenItExistsInRequestedLanguage(t *testing.T) {
	recipe := englishRecipe()
	tests := map[string]struct {
		translations []recipes.Translation
		requested    domain.Language
		title        string
		shown        domain.Language
		isOutdated   bool
	}{
		"translated":              {[]recipes.Translation{germanTranslation(recipe)}, domain.German, "Kuchen", domain.German, false},
		"outdated":                {[]recipes.Translation{outdated(germanTranslation(recipe))}, domain.German, "Kuchen", domain.German, true},
		"not translated":          {nil, domain.German, "Cake", domain.English, false},
		"original":                {[]recipes.Translation{germanTranslation(recipe)}, domain.English, "Cake", domain.English, false},
		"unsupported is original": {[]recipes.Translation{germanTranslation(recipe)}, recipes.OtherLanguage, "Cake", domain.English, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			view, err := newTranslationRepo(recipe, tt.translations...).service().View(context.Background(), visitor, 7, tt.requested)
			if err != nil {
				t.Fatal(err)
			}
			if view.Recipe.Title != tt.title || view.Translation.ShownLanguage() != tt.shown || view.Translation.IsOutdated != tt.isOutdated {
				t.Errorf("unexpected view: %q, %+v", view.Recipe.Title, view.Translation)
			}
		})
	}
}

func TestView_ShowsOriginalWhenTranslationsCannotBeLoaded(t *testing.T) {
	repo := newTranslationRepo(englishRecipe())
	repo.GetTranslationsFunc = func(context.Context, int) ([]recipes.Translation, error) { return nil, errRepo }

	view, err := repo.service().View(context.Background(), visitor, 7, domain.German)
	if err != nil || view.Recipe.Title != "Cake" {
		t.Errorf("expected the original, got %q, %v", view.Recipe.Title, err)
	}
}

func TestRequestTranslation_CreatesJobOnlyWhenThereIsSomethingToTranslate(t *testing.T) {
	recipe := englishRecipe()
	tests := map[string]struct {
		translations []recipes.Translation
		job          *recipes.TranslationJob
		language     domain.Language
		want         bool
	}{
		"missing":             {nil, nil, domain.German, true},
		"outdated":            {[]recipes.Translation{outdated(germanTranslation(recipe))}, nil, domain.German, true},
		"failed":              {nil, new(germanJob(recipes.TranslationJobFailed)), domain.German, true},
		"completed, outdated": {[]recipes.Translation{outdated(germanTranslation(recipe))}, new(germanJob(recipes.TranslationJobCompleted)), domain.German, true},
		"current":             {[]recipes.Translation{germanTranslation(recipe)}, nil, domain.German, false},
		"in progress":         {nil, new(germanJob(recipes.TranslationJobProcessing)), domain.German, false},
		"outdated and edited": {[]recipes.Translation{edited(outdated(germanTranslation(recipe)))}, nil, domain.German, false},
		"original language":   {nil, nil, domain.English, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			repo := newTranslationRepo(recipe, tt.translations...)
			if tt.job != nil {
				repo.jobs[domain.German] = *tt.job
			}
			saved := false
			repo.SaveTranslationJobFunc = func(_ context.Context, job recipes.TranslationJob) error {
				saved = true
				if job.Status != recipes.TranslationJobPending || job.AttemptCount != 0 || job.Language != tt.language || job.RequestedBy != other.UserID || !job.CreatedAt.Equal(now) {
					t.Errorf("unexpected job %+v", job)
				}
				return nil
			}
			if _, err := repo.service().RequestTranslation(context.Background(), other, 7, tt.language); err != nil {
				t.Fatal(err)
			}
			if saved != tt.want {
				t.Errorf("expected job: %v, got %v", tt.want, saved)
			}
		})
	}
}

func TestRequestTranslation_RejectsVisitorsAndUnknownLanguages(t *testing.T) {
	service := newTranslationRepo(englishRecipe()).service()
	if _, err := service.RequestTranslation(context.Background(), visitor, 7, domain.German); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("expected ErrForbidden, got %v", err)
	}
	if _, err := service.RequestTranslation(context.Background(), other, 7, "fr"); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("expected ErrInvalid, got %v", err)
	}
}

func TestUpdate_RequestsNewTranslationWhenTextsChange(t *testing.T) {
	recipe := englishRecipe()
	changed := recipes.Draft{Title: "Cake", IngredientsMD: "- 2 cups flour", InstructionsMD: "Bake the dough"}
	sameTexts := recipes.Draft{Title: "Cake", IngredientsMD: "- flour", InstructionsMD: "Bake the dough", PrepTime: 5}
	tests := map[string]struct {
		translations []recipes.Translation
		job          *recipes.TranslationJob
		draft        recipes.Draft
		want         bool
	}{
		"translated":             {[]recipes.Translation{germanTranslation(recipe)}, nil, changed, true},
		"in progress":            {nil, new(germanJob(recipes.TranslationJobProcessing)), changed, true},
		"edited translation":     {[]recipes.Translation{edited(germanTranslation(recipe))}, nil, changed, false},
		"never translated":       {nil, nil, changed, false},
		"only a record is left":  {nil, new(germanJob(recipes.TranslationJobCompleted)), changed, false},
		"only the times changed": {[]recipes.Translation{germanTranslation(recipe)}, nil, sameTexts, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			repo := newTranslationRepo(recipe, tt.translations...)
			if tt.job != nil {
				repo.jobs[domain.German] = *tt.job
			}
			if err := repo.service().Update(context.Background(), author, 7, tt.draft); err != nil {
				t.Fatal(err)
			}
			if got := repo.jobs[domain.German].Status == recipes.TranslationJobPending; got != tt.want {
				t.Errorf("expected new job: %v, got %+v", tt.want, repo.jobs)
			}
			if len(repo.translations) != len(tt.translations) {
				t.Error("the existing translation should stay until the new one is ready")
			}
		})
	}
}

func TestUpdate_DropsTranslationWhenItIsNowInTheOriginalLanguage(t *testing.T) {
	recipe := englishRecipe()
	repo := newTranslationRepo(recipe, germanTranslation(recipe))
	draft := recipes.Draft{Title: "Kuchen", IngredientsMD: "- Mehl", InstructionsMD: "Den Teig backen", Language: domain.German}
	if err := repo.service().Update(context.Background(), author, 7, draft); err != nil {
		t.Fatal(err)
	}
	if len(repo.translations) != 0 || len(repo.jobs) != 0 {
		t.Errorf("expected no translation, got %v, %v", repo.translations, repo.jobs)
	}
}

func TestUpdateTranslation_KeepsItFromBeingReplaced(t *testing.T) {
	recipe := englishRecipe()
	repo := newTranslationRepo(recipe, outdated(germanTranslation(recipe)))
	repo.jobs[domain.German] = germanJob(recipes.TranslationJobProcessing)

	err := repo.service().UpdateTranslation(context.Background(), author, 7, domain.German,
		recipes.Draft{Title: " Torte ", IngredientsMD: "- Mehl", InstructionsMD: "Backen"})
	if err != nil {
		t.Fatal(err)
	}
	got := repo.translations[domain.German]
	if got.Title != "Torte" || !got.IsEdited || got.SourceFingerprint != recipe.Texts().Fingerprint() {
		t.Errorf("unexpected translation %+v", got)
	}
	if len(repo.jobs) != 0 {
		t.Error("the running translation should be canceled")
	}
}

func TestUpdateTranslation_RejectsOthersMissingTranslationsAndEmptyTexts(t *testing.T) {
	recipe := englishRecipe()
	service := newTranslationRepo(recipe, germanTranslation(recipe)).service()
	ctx := context.Background()
	if err := service.UpdateTranslation(ctx, other, 7, domain.German, validDraft()); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("expected ErrForbidden, got %v", err)
	}
	if err := service.UpdateTranslation(ctx, author, 7, domain.English, validDraft()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
	if err := service.UpdateTranslation(ctx, author, 7, domain.German, recipes.Draft{Title: "Kuchen"}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("expected ErrInvalid, got %v", err)
	}
}

func TestFingerprint_IgnoresLineEndings(t *testing.T) {
	unix, windows := recipes.Texts{InstructionsMD: "a\nb"}, recipes.Texts{InstructionsMD: "a\r\nb"}
	if unix.Fingerprint() != windows.Fingerprint() {
		t.Error("line endings should not matter")
	}
	if (recipes.Texts{Title: "a"}).Fingerprint() == (recipes.Texts{Description: "a"}).Fingerprint() {
		t.Error("the same text in another field should matter")
	}
}

type fakeTranslator struct {
	texts  recipes.Texts
	source domain.Language
	err    error
}

func (f fakeTranslator) Translate(context.Context, recipes.TranslationRequest) (recipes.TranslationAnswer, error) {
	return recipes.TranslationAnswer{Texts: f.texts, Source: f.source, Model: "fake"}, f.err
}

func processWithResult(repo *translationRepo, claimed recipes.TranslationJob, translator recipes.Translator) (recipes.TranslationResult, error) {
	return recipes.NewTranslationProcessor(repo, translator, func() time.Time { return now }).Process(context.Background(), claimed)
}

func process(repo *translationRepo, claimed recipes.TranslationJob, translator recipes.Translator) (recipes.TranslationJob, error) {
	result, err := processWithResult(repo, claimed, translator)
	return result.Job, err
}

func TestProcess_SavesTranslationAndKeepsJobAsRecord(t *testing.T) {
	recipe := englishRecipe()
	repo := newTranslationRepo(recipe)
	claimed := germanJob(recipes.TranslationJobProcessing)
	claimed.ErrorMessage = "earlier attempt failed"
	job, err := process(repo, claimed, fakeTranslator{texts: germanTranslation(recipe).Texts, source: domain.English})
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != recipes.TranslationJobCompleted || job.ErrorMessage != "" || repo.jobs[domain.German] != job {
		t.Errorf("expected a completed job, got %+v, stored %+v", job, repo.jobs)
	}
	got := repo.translations[domain.German]
	if got.Title != "Kuchen" || got.IsEdited || got.SourceFingerprint != recipe.Texts().Fingerprint() {
		t.Errorf("unexpected translation %+v", got)
	}
}

func TestProcess_DiscardsResultWhenJobWasReplacedMeanwhile(t *testing.T) {
	recipe := englishRecipe()
	repo := newTranslationRepo(recipe)
	repo.UpdateClaimedTranslationJobFunc = func(context.Context, recipes.TranslationJob, recipes.TranslationJob) (bool, error) { return false, nil }
	job, err := process(repo, germanJob(recipes.TranslationJobProcessing), fakeTranslator{texts: germanTranslation(recipe).Texts})
	if err != nil {
		t.Fatal(err)
	}
	if len(repo.translations) != 0 || !job.IsProcessing() {
		t.Error("the result should be discarded")
	}
}

func TestProcess_CorrectsLanguageWhenRecipeAlreadyWasInIt(t *testing.T) {
	recipe := recipes.Recipe{ID: 7, Title: "Spätzle", IngredientsMD: "- Spätzle", InstructionsMD: "Fertig"}
	repo := newTranslationRepo(recipe)
	if _, err := process(repo, germanJob(recipes.TranslationJobProcessing), fakeTranslator{texts: recipe.Texts(), source: domain.German}); err != nil {
		t.Fatal(err)
	}
	if repo.recipe.Language != domain.German || len(repo.translations) != 0 {
		t.Errorf("expected a German original, got %q, %v", repo.recipe.Language, repo.translations)
	}
}

func TestProcess_RetriesWithDelaysUntilItGivesUp(t *testing.T) {
	want := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 0}
	var got []time.Duration
	for attempt := 1; attempt <= len(want); attempt++ {
		repo := newTranslationRepo(englishRecipe())
		job := germanJob(recipes.TranslationJobProcessing)
		job.AttemptCount = attempt

		if _, err := process(repo, job, fakeTranslator{err: errRepo}); !errors.Is(err, errRepo) {
			t.Fatalf("expected the cause, got %v", err)
		}
		updated := repo.jobs[domain.German]
		if updated.IsFailed() != (attempt == len(want)) || !strings.Contains(updated.ErrorMessage, errRepo.Error()) {
			t.Errorf("attempt %d: unexpected job %+v", attempt, updated)
		}
		var delay time.Duration
		if updated.RetryAfter != nil {
			delay = updated.RetryAfter.Sub(now)
		}
		got = append(got, delay)
	}
	if !slices.Equal(got, want) {
		t.Errorf("expected delays %v, got %v", want, got)
	}
}

func TestProcess_FailsWhenTextIsMissing(t *testing.T) {
	repo := newTranslationRepo(englishRecipe())
	if _, err := process(repo, germanJob(recipes.TranslationJobProcessing), fakeTranslator{texts: recipes.Texts{Title: "Kuchen"}}); err == nil {
		t.Error("expected an error")
	}
	if len(repo.translations) != 0 {
		t.Error("an incomplete translation should not be saved")
	}
}

func TestProcess_StoresErrorThatTheDatabaseAccepts(t *testing.T) {
	repo := newTranslationRepo(englishRecipe())
	cause := errors.New("bad\x00 response \xff" + strings.Repeat("ä", 1000))
	if _, err := process(repo, germanJob(recipes.TranslationJobProcessing), fakeTranslator{err: cause}); !errors.Is(err, cause) {
		t.Fatalf("expected the cause, got %v", err)
	}
	message := repo.jobs[domain.German].ErrorMessage
	if !utf8.ValidString(message) || strings.Contains(message, "\x00") || utf8.RuneCountInString(message) != 500 {
		t.Errorf("unexpected message %q", message)
	}
}

func TestTranslationJob_TellsWhyItHasNotStarted(t *testing.T) {
	soon, justNow, longAgo := now.Add(time.Minute), now.Add(-time.Second), now.Add(-time.Hour)
	tests := map[string]struct {
		job                recipes.TranslationJob
		isWaiting, isDelay bool
	}{
		"just requested":    {recipes.TranslationJob{Status: recipes.TranslationJobPending, UpdatedAt: justNow}, false, false},
		"nobody starts it":  {recipes.TranslationJob{Status: recipes.TranslationJobPending, UpdatedAt: longAgo}, false, true},
		"waits for retry":   {recipes.TranslationJob{Status: recipes.TranslationJobPending, UpdatedAt: longAgo, RetryAfter: &soon}, true, false},
		"retry is due":      {recipes.TranslationJob{Status: recipes.TranslationJobPending, UpdatedAt: longAgo, RetryAfter: &justNow}, false, false},
		"retry is overdue":  {recipes.TranslationJob{Status: recipes.TranslationJobPending, UpdatedAt: longAgo, RetryAfter: &longAgo}, false, true},
		"running":           {recipes.TranslationJob{Status: recipes.TranslationJobProcessing, UpdatedAt: longAgo}, false, false},
		"completed earlier": {recipes.TranslationJob{Status: recipes.TranslationJobCompleted, UpdatedAt: longAgo}, false, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if tt.job.IsWaitingForRetry(now) != tt.isWaiting || tt.job.IsDelayed(now) != tt.isDelay {
				t.Errorf("got waiting %v, delayed %v", tt.job.IsWaitingForRetry(now), tt.job.IsDelayed(now))
			}
		})
	}
}

func TestListTranslationJobs_IsOnlyForAdmins(t *testing.T) {
	repo := newTranslationRepo(englishRecipe())
	var limit, offset int
	repo.ListTranslationJobsFunc = func(_ context.Context, l, o int) ([]recipes.TranslationJobListItem, error) {
		limit, offset = l, o
		return []recipes.TranslationJobListItem{{}}, nil
	}
	repo.CountTranslationJobsFunc = func(context.Context) (int, error) { return 51, nil }
	page, err := repo.service().ListTranslationJobs(context.Background(), domain.Actor{UserID: 1, IsAdmin: true}, 2, 50)
	if err != nil || page.Total != 51 || len(page.Jobs) != 1 || limit != 50 || offset != 50 {
		t.Errorf("unexpected page %+v with limit %d and offset %d, %v", page, limit, offset, err)
	}
	if _, err := repo.service().ListTranslationJobs(context.Background(), author, 1, 50); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("expected ErrForbidden, got %v", err)
	}
}

// scriptedTranslator gives its answers one after another. An empty one is an error.
type scriptedTranslator struct {
	answers  []recipes.Texts
	requests []recipes.TranslationRequest
}

func (s *scriptedTranslator) Translate(_ context.Context, request recipes.TranslationRequest) (recipes.TranslationAnswer, error) {
	texts := s.answers[len(s.requests)]
	s.requests = append(s.requests, request)
	if texts == (recipes.Texts{}) {
		return recipes.TranslationAnswer{Model: "scripted"}, errRepo
	}
	return recipes.TranslationAnswer{Texts: texts, Source: domain.English, Model: "scripted"}, nil
}

func TestProcess_CorrectsMistakesOnce(t *testing.T) {
	original := recipes.Recipe{ID: 7, Title: "Cake", IngredientsMD: "- 2 cups flour\n- 3 eggs", InstructionsMD: "Bake for 20 minutes"}
	good := recipes.Texts{Title: "Kuchen", IngredientsMD: "- 2 Tassen Mehl\n- 3 Eier", InstructionsMD: "20 Minuten backen"}
	with := func(ingredients string) recipes.Texts {
		texts := good
		texts.IngredientsMD = ingredients
		return texts
	}
	oneMistake, twoMistakes := with("- 2 Tassen Mehl\n- Eier"), with("- Mehl\n- Eier")
	correctedElsewhere := good
	correctedElsewhere.InstructionsMD = "Verschlimmbessert, 20 Minuten"

	for name, test := range map[string]struct {
		answers  []recipes.Texts
		want     recipes.Texts
		mistakes int
	}{
		"nothing to correct":              {[]recipes.Texts{good}, good, 0},
		"corrected":                       {[]recipes.Texts{twoMistakes, good}, good, 0},
		"partly corrected":                {[]recipes.Texts{twoMistakes, oneMistake}, oneMistake, 1},
		"made worse":                      {[]recipes.Texts{oneMistake, twoMistakes}, oneMistake, 1},
		"translator insists":              {[]recipes.Texts{oneMistake, oneMistake}, oneMistake, 1},
		"correction fails":                {[]recipes.Texts{oneMistake, {}}, oneMistake, 1},
		"correction changes correct part": {[]recipes.Texts{oneMistake, correctedElsewhere}, good, 0},
		"lost text is restored":           {[]recipes.Texts{with(""), good}, good, 0},
	} {
		t.Run(name, func(t *testing.T) {
			repo := newTranslationRepo(original)
			var recorded []recipes.TranslationTry
			repo.InsertTranslationTryFunc = func(_ context.Context, try recipes.TranslationTry) error {
				recorded = append(recorded, try)
				return nil
			}
			translator := &scriptedTranslator{answers: test.answers}
			result, err := processWithResult(repo, germanJob(recipes.TranslationJobProcessing), translator)
			if err != nil {
				t.Fatal(err)
			}
			got := repo.translations[domain.German]
			if got.Texts != test.want || len(got.Mistakes) != test.mistakes || len(result.Mistakes) != test.mistakes {
				t.Errorf("unexpected translation %+v", got)
			}
			if len(translator.requests) != len(test.answers) || len(recorded) != len(test.answers) {
				t.Fatalf("expected %d requests and records, got %d and %d", len(test.answers), len(translator.requests), len(recorded))
			}
			for _, part := range recipes.TextParts {
				used := 0
				for _, try := range recorded {
					if try.IsUsed(part) {
						used++
					}
				}
				if used != 1 {
					t.Errorf("%s should come from one try, but comes from %d", part, used)
				}
			}
			for i, try := range recorded {
				if try.Translated != test.answers[i] || try.IsCorrection != (i == 1) || (try.ErrorMessage != "") != (try.Translated == recipes.Texts{}) {
					t.Errorf("unexpected record %+v", try)
				}
			}
			if len(translator.requests) == 2 && (*translator.requests[1].Previous != test.answers[0] || len(translator.requests[1].Mistakes) == 0) {
				t.Errorf("the correction should know the answer and its mistakes, got %+v", translator.requests[1])
			}
		})
	}
}

func TestProcess_RecordsTriesWithoutUsedPartsWhenNothingIsSaved(t *testing.T) {
	for name, prepare := range map[string]func(*translationRepo) recipes.Translator{
		"failed": func(*translationRepo) recipes.Translator { return fakeTranslator{err: errRepo} },
		"discarded": func(repo *translationRepo) recipes.Translator {
			repo.UpdateClaimedTranslationJobFunc = func(context.Context, recipes.TranslationJob, recipes.TranslationJob) (bool, error) { return false, nil }
			return fakeTranslator{texts: germanTranslation(englishRecipe()).Texts}
		},
	} {
		repo := newTranslationRepo(englishRecipe())
		var recorded []recipes.TranslationTry
		repo.InsertTranslationTryFunc = func(_ context.Context, try recipes.TranslationTry) error {
			recorded = append(recorded, try)
			return nil
		}
		_, _ = process(repo, germanJob(recipes.TranslationJobProcessing), prepare(repo))
		if len(recorded) != 1 || len(recorded[0].UsedParts) != 0 {
			t.Errorf("%s: unexpected record %+v", name, recorded)
		}
	}
}

func TestCompareWithOriginal_ShowsMistakesAndWhatWasReplaced(t *testing.T) {
	first := recipes.TranslationTry{Translated: recipes.Texts{IngredientsMD: "- Mehl\n- Eier"}}
	correction := recipes.TranslationTry{
		Original:   recipes.Texts{IngredientsMD: "- 2 cups flour\n\n- 3 eggs"},
		Translated: recipes.Texts{IngredientsMD: "- 2 Tassen Mehl\n- Eier"},
		Mistakes:   recipes.TranslationMistakes{{Part: recipes.IngredientsPart, Line: 2, Missing: []string{"3"}}},
	}
	parts := correction.CompareWithOriginal(&first)
	if len(parts) != 1 || len(parts[0].Lines) != 2 {
		t.Fatalf("unexpected parts %+v", parts)
	}
	flour, eggs := parts[0].Lines[0], parts[0].Lines[1]
	if flour.Before != "- Mehl" || flour.Mistake != nil || eggs.Before != "" || eggs.Mistake == nil || eggs.Original != "- 3 eggs" {
		t.Errorf("unexpected lines %+v", parts[0].Lines)
	}
}

func TestGetTranslationHistory_IsOnlyForAdmins(t *testing.T) {
	service := newTranslationRepo(englishRecipe()).service()
	if _, err := service.GetTranslationHistory(context.Background(), domain.Actor{UserID: 1}, 7, domain.German); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("expected ErrForbidden, got %v", err)
	}
	if _, err := service.GetTranslationHistory(context.Background(), domain.Actor{UserID: 1, IsAdmin: true}, 7, domain.German); err != nil {
		t.Error(err)
	}
}
