package store

import (
	"context"
	"path/filepath"
	"testing"

	agent "github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/agents"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/agents/conceptdesigner"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/conceptevaluator"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/database"
)

func TestConceptEvaluationPersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "studio.db")
	db, err := database.New(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	created, err := New(db).CreateConceptEvaluation(ctx,
		agent.Task{ID: "external-task", Objective: "Puzzle", Constraints: []string{"Short sessions"}},
		conceptdesigner.GameConcept{Title: "Garden"},
		"generator-model",
		conceptevaluator.Evaluation{Model: "evaluator-model", Decision: "revision_required", Average: 6.75, RevisionGuidance: []string{"Clarify progression"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = database.New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	got, err := New(db).GetConceptEvaluation(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != created.ID || got.Task.ID != "external-task" || got.Task.Constraints[0] != "Short sessions" || got.Concept.Title != "Garden" ||
		got.ConceptModel != "generator-model" || got.Evaluation.Model != "evaluator-model" || got.Evaluation.Decision != "revision_required" ||
		got.Evaluation.Average != 6.75 || got.Evaluation.RevisionGuidance[0] != "Clarify progression" || got.CreatedAt.IsZero() {
		t.Fatalf("unexpected persisted evaluation: %+v", got)
	}
}
