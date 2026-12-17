package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	agent "github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/agents"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/agents/conceptdesigner"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/conceptevaluator"
)

type ConceptEvaluation struct {
	ID           string                      `json:"id"`
	Task         agent.Task                  `json:"task"`
	Concept      conceptdesigner.GameConcept `json:"concept"`
	ConceptModel string                      `json:"concept_model"`
	Evaluation   conceptevaluator.Evaluation `json:"evaluation"`
	CreatedAt    time.Time                   `json:"created_at"`
}

func (s *Store) CreateConceptEvaluation(ctx context.Context, task agent.Task, concept conceptdesigner.GameConcept, conceptModel string, evaluation conceptevaluator.Evaluation) (*ConceptEvaluation, error) {
	id, err := newID()
	if err != nil {
		return nil, err
	}
	taskJSON, err := json.Marshal(task)
	if err != nil {
		return nil, fmt.Errorf("encode evaluation task: %w", err)
	}
	conceptJSON, err := json.Marshal(concept)
	if err != nil {
		return nil, fmt.Errorf("encode evaluated concept: %w", err)
	}
	evaluationJSON, err := json.Marshal(evaluation)
	if err != nil {
		return nil, fmt.Errorf("encode concept evaluation: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO concept_evaluations (id, task_json, concept_json, concept_model, evaluation_json)
		VALUES (?, ?, ?, ?, ?)
	`, id, string(taskJSON), string(conceptJSON), conceptModel, string(evaluationJSON))
	if err != nil {
		return nil, fmt.Errorf("create concept evaluation: %w", err)
	}
	return s.GetConceptEvaluation(ctx, id)
}

func (s *Store) GetConceptEvaluation(ctx context.Context, id string) (*ConceptEvaluation, error) {
	var record ConceptEvaluation
	var taskJSON, conceptJSON, evaluationJSON string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, task_json, concept_json, concept_model, evaluation_json, created_at
		FROM concept_evaluations WHERE id = ?
	`, id).Scan(&record.ID, &taskJSON, &conceptJSON, &record.ConceptModel, &evaluationJSON, &record.CreatedAt)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(taskJSON), &record.Task); err != nil {
		return nil, fmt.Errorf("decode evaluation task: %w", err)
	}
	if err := json.Unmarshal([]byte(conceptJSON), &record.Concept); err != nil {
		return nil, fmt.Errorf("decode evaluated concept: %w", err)
	}
	if err := json.Unmarshal([]byte(evaluationJSON), &record.Evaluation); err != nil {
		return nil, fmt.Errorf("decode concept evaluation: %w", err)
	}
	return &record, nil
}
