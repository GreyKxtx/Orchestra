package tools

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck"
)

// ProjectCheckRequest is the input of project_check.
type ProjectCheckRequest struct {
	Criterion string `json:"criterion,omitempty"`
	Limit     int    `json:"limit,omitempty"`
}

// ProjectCheck gives the model the problems the person sees under "Project
// state": the same check, cut down to what is worth its context.
func (r *Runner) ProjectCheck(ctx context.Context, req ProjectCheckRequest) (*projectcheck.Brief, error) {
	criterion := strings.TrimSpace(req.Criterion)
	if criterion != "" && !slices.Contains(projectcheck.Criteria(), criterion) {
		return nil, fmt.Errorf("project_check: unknown criterion %q, use one of: %s", criterion, strings.Join(projectcheck.Criteria(), ", "))
	}
	var rep *projectcheck.Report
	ok, err := r.WithGraph(func(g *ckg.Orchestrator) (err error) {
		rep, err = projectcheck.Run(ctx, projectcheck.Options{Graph: g, Root: r.workspaceRoot, Rules: r.Architecture()})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("project_check: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("project_check: the project has no code graph")
	}
	return projectcheck.BriefOf(rep, criterion, req.Limit), nil
}

// SetArchitecture replaces the rules about the project's structure. A turn that
// runs is judged by the new ones from its next call on: a boundary a person has
// drawn holds from then, whatever else the turn keeps of the older settings.
func (r *Runner) SetArchitecture(rules arch.Rules) {
	if r != nil {
		r.architecture.Store(&rules)
	}
}

// Architecture are the rules in effect now. They are not to be changed.
func (r *Runner) Architecture() arch.Rules { return *r.architecture.Load() }
