package tools

import (
	"context"

	"github.com/orchestra/orchestra/internal/tools/git"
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
// consent, on the reasoning that bash could run the same commands — which
// holds for consent and not for the dry-run preview, where bash is refused and
// these were not. A preview that commits, switches the branch under the user
// or pushes is exactly the side effect BlockExecInDryRun promises will not
// happen. Reads (status, log, diff, a plain branch listing) stay open: a
// preview that cannot look at the repository is useless.

func (r *Runner) GitCommit(ctx context.Context, req GitCommitRequest) (*GitCommitResponse, error) {
	if err := r.execBlockedInDryRun(ctx, "git commit"); err != nil {
		return nil, err
	}
	r.TurnAt(ctx).CommandOnDisk() // the repository's hooks: a formatter before the commit
	return r.gitClient().GitCommit(ctx, req)
}

func (r *Runner) GitBranch(ctx context.Context, req GitBranchRequest) (*GitBranchResponse, error) {
	if req.Create != "" || req.Delete != "" {
		if err := r.execBlockedInDryRun(ctx, "git branch"); err != nil {
			return nil, err
		}
	}
	return r.gitClient().GitBranch(ctx, req)
}

func (r *Runner) GitCheckout(ctx context.Context, req GitCheckoutRequest) (*GitCheckoutResponse, error) {
	if err := r.execBlockedInDryRun(ctx, "git checkout"); err != nil {
		return nil, err
	}
	r.TurnAt(ctx).CommandOnDisk()
	return r.gitClient().GitCheckout(ctx, req)
}

func (r *Runner) GitPush(ctx context.Context, req GitPushRequest) (*GitPushResponse, error) {
	if err := r.execBlockedInDryRun(ctx, "git push"); err != nil {
		return nil, err
	}
	r.TurnAt(ctx).CommandOnDisk() // the repository's hooks
	return r.gitClient().GitPush(ctx, req)
}

func (r *Runner) GitWorktreeList(ctx context.Context, req GitWorktreeListRequest) (*GitWorktreeListResponse, error) {
	return r.gitClient().GitWorktreeList(ctx, req)
}

func (r *Runner) GitWorktreeAdd(ctx context.Context, req GitWorktreeAddRequest) (*GitWorktreeAddResponse, error) {
	if err := r.execBlockedInDryRun(ctx, "git worktree add"); err != nil {
		return nil, err
	}
	return r.gitClient().GitWorktreeAdd(ctx, req)
}

func (r *Runner) GitWorktreeRemove(ctx context.Context, req GitWorktreeRemoveRequest) (*GitWorktreeRemoveResponse, error) {
	if err := r.execBlockedInDryRun(ctx, "git worktree remove"); err != nil {
		return nil, err
	}
	return r.gitClient().GitWorktreeRemove(ctx, req)
}

func (r *Runner) GitWorktreePrune(ctx context.Context, req GitWorktreePruneRequest) (*GitWorktreePruneResponse, error) {
	if err := r.execBlockedInDryRun(ctx, "git worktree prune"); err != nil {
		return nil, err
	}
	return r.gitClient().GitWorktreePrune(ctx, req)
}

func (r *Runner) GHPRList(ctx context.Context, req GHPRListRequest) (*GHPRListResponse, error) {
	return r.gitClient().GHPRList(ctx, req)
}

func (r *Runner) GHPRCreate(ctx context.Context, req GHPRCreateRequest) (*GHPRCreateResponse, error) {
	if err := r.execBlockedInDryRun(ctx, "gh pr create"); err != nil {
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
