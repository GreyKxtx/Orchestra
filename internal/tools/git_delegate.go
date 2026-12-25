package tools

import (
	"context"
	"encoding/json"

	"github.com/orchestra/orchestra/internal/tools/git"
	"github.com/orchestra/orchestra/internal/toolspec"
	"github.com/orchestra/orchestra/protocol"
)

func (r *Runner) gitClient() *git.Client {
	if r == nil {
		return nil
	}
	return git.NewClient(r.workspaceRoot)
}

func (r *Runner) GitStatus(ctx context.Context, req GitStatusRequest) (*GitStatusResponse, error) {
	return r.gitClient().GitStatus(ctx, req)
}

func (r *Runner) GitLog(ctx context.Context, req GitLogRequest) (*GitLogResponse, error) {
	return r.gitClient().GitLog(ctx, req)
}

func (r *Runner) GitDiff(ctx context.Context, req GitDiffRequest) (*GitDiffResponse, error) {
	return r.gitClient().GitDiff(ctx, req)
}

// The tools below rewrite git state or publish it. They are gated on exec
// consent, on the reasoning that bash could run the same commands — which holds
// for consent and not for a preview: bash has a copy of the workspace to run in
// there (exec.shadow), and these have the user's repository alone. So a preview
// refuses them whether bash has its copy or not. Reads (status, log, diff, a
// plain branch listing) stay open: a preview that cannot look at the repository
// is useless.

// repoBlockedInPreview refuses, in a preview, a tool that changes the
// repository.
func (r *Runner) repoBlockedInPreview(ctx context.Context, tool string) error {
	if !r.RepoChangesRefusedIn(ctx) {
		return nil
	}
	// Read by the model. Commands may well run in this turn, so it speaks of
	// the repository, and of what to say to the user.
	return protocol.NewError(protocol.ExecFailed,
		tool+" did not run: it changes the real repository, and this turn is a dry-run preview, which does not (apply is off). "+
			"Do not try it again or another way in this turn. Finish the rest, and tell the user that this was not done and needs a turn with changes applied",
		map[string]any{"tool": tool})
}

// RepoChangesRefusedIn reports whether the turn behind ctx refuses every tool
// that changes the repository. The agent leaves those out of such a turn.
func (r *Runner) RepoChangesRefusedIn(ctx context.Context) bool {
	return r != nil && r.TurnAt(ctx).RepoChangesRefused()
}

// RepoToolRefusal is the refusal a call of the named tool would get for
// changing the repository in a preview, nil for a call that may go on. It lets
// the agent refuse before the user is asked about a call that cannot run.
func (r *Runner) RepoToolRefusal(ctx context.Context, name string, input json.RawMessage) error {
	if spec, ok := toolspec.Lookup(name); !ok || spec.Group != toolspec.GroupRepoMutating {
		return nil
	}
	if name == "git.branch" {
		var req GitBranchRequest
		_ = json.Unmarshal(input, &req)
		if !changesBranches(req) {
			return nil
		}
	}
	return r.repoBlockedInPreview(ctx, name)
}

func changesBranches(req GitBranchRequest) bool { return req.Create != "" || req.Delete != "" }

func (r *Runner) GitCommit(ctx context.Context, req GitCommitRequest) (*GitCommitResponse, error) {
	if err := r.repoBlockedInPreview(ctx, "git.commit"); err != nil {
		return nil, err
	}
	r.TurnAt(ctx).CommandOnDisk() // the repository's hooks: a formatter before the commit
	return r.gitClient().GitCommit(ctx, req)
}

func (r *Runner) GitBranch(ctx context.Context, req GitBranchRequest) (*GitBranchResponse, error) {
	if changesBranches(req) {
		if err := r.repoBlockedInPreview(ctx, "git.branch"); err != nil {
			return nil, err
		}
	}
	return r.gitClient().GitBranch(ctx, req)
}

func (r *Runner) GitCheckout(ctx context.Context, req GitCheckoutRequest) (*GitCheckoutResponse, error) {
	if err := r.repoBlockedInPreview(ctx, "git.checkout"); err != nil {
		return nil, err
	}
	r.TurnAt(ctx).CommandOnDisk()
	return r.gitClient().GitCheckout(ctx, req)
}

func (r *Runner) GitPush(ctx context.Context, req GitPushRequest) (*GitPushResponse, error) {
	if err := r.repoBlockedInPreview(ctx, "git.push"); err != nil {
		return nil, err
	}
	r.TurnAt(ctx).CommandOnDisk() // the repository's hooks
	return r.gitClient().GitPush(ctx, req)
}

func (r *Runner) GitWorktreeList(ctx context.Context, req GitWorktreeListRequest) (*GitWorktreeListResponse, error) {
	return r.gitClient().GitWorktreeList(ctx, req)
}

func (r *Runner) GitWorktreeAdd(ctx context.Context, req GitWorktreeAddRequest) (*GitWorktreeAddResponse, error) {
	if err := r.repoBlockedInPreview(ctx, "git.worktree.add"); err != nil {
		return nil, err
	}
	return r.gitClient().GitWorktreeAdd(ctx, req)
}

func (r *Runner) GitWorktreeRemove(ctx context.Context, req GitWorktreeRemoveRequest) (*GitWorktreeRemoveResponse, error) {
	if err := r.repoBlockedInPreview(ctx, "git.worktree.remove"); err != nil {
		return nil, err
	}
	return r.gitClient().GitWorktreeRemove(ctx, req)
}

func (r *Runner) GitWorktreePrune(ctx context.Context, req GitWorktreePruneRequest) (*GitWorktreePruneResponse, error) {
	if err := r.repoBlockedInPreview(ctx, "git.worktree.prune"); err != nil {
		return nil, err
	}
	return r.gitClient().GitWorktreePrune(ctx, req)
}

func (r *Runner) GHPRList(ctx context.Context, req GHPRListRequest) (*GHPRListResponse, error) {
	return r.gitClient().GHPRList(ctx, req)
}

func (r *Runner) GHPRCreate(ctx context.Context, req GHPRCreateRequest) (*GHPRCreateResponse, error) {
	if err := r.repoBlockedInPreview(ctx, "gh.pr.create"); err != nil {
		return nil, err
	}
	return r.gitClient().GHPRCreate(ctx, req)
}

func (r *Runner) GHPRView(ctx context.Context, req GHPRViewRequest) (*GHPRViewResponse, error) {
	return r.gitClient().GHPRView(ctx, req)
}

func (r *Runner) GHIssueList(ctx context.Context, req GHIssueListRequest) (*GHIssueListResponse, error) {
	return r.gitClient().GHIssueList(ctx, req)
}

func (r *Runner) GHIssueView(ctx context.Context, req GHIssueViewRequest) (*GHIssueViewResponse, error) {
	return r.gitClient().GHIssueView(ctx, req)
}
