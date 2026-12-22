package execpolicy

import (
	"strings"
	"testing"
)

func TestScrubEnv(t *testing.T) {
	env := []string{
		"PATH=/usr/bin", "HOME=/home/u", "GOFLAGS=-mod=mod", "MAX_TOKENS=4096", "SSH_AUTH_SOCK=/s",
		"NPM_TOKEN=npm", "GITHUB_TOKEN=g", "GH_TOKEN=g", "CI_JOB_TOKEN=c", "TOKEN=t", "API_KEY=k", "PASSWORD=p",
		"OPENAI_API_KEY=sk-1", "ANTHROPIC_API_KEY=sk-2", "ORCH_API_KEY=k",
		"AWS_SECRET_ACCESS_KEY=a", "DB_PASSWORD=p", "MY_CLIENT_SECRET=c", "ORCH_MCP_TOKEN=t",
	}
	got := strings.Join(ScrubEnv(env, []string{"OPENAI_API_KEY", "NPM_TOKEN"}), "\n")
	for _, keep := range []string{"PATH=", "HOME=", "GOFLAGS=", "MAX_TOKENS=", "SSH_AUTH_SOCK=", "NPM_TOKEN=", "OPENAI_API_KEY="} {
		if !strings.Contains("\n"+got, "\n"+keep) {
			t.Errorf("%s must be kept:\n%s", keep, got)
		}
	}
	for _, drop := range []string{"ANTHROPIC_API_KEY", "ORCH_API_KEY", "AWS_SECRET_ACCESS_KEY", "DB_PASSWORD", "MY_CLIENT_SECRET", "ORCH_MCP_TOKEN",
		"GITHUB_TOKEN", "GH_TOKEN", "CI_JOB_TOKEN", "TOKEN", "API_KEY", "PASSWORD"} {
		if strings.Contains("\n"+got, "\n"+drop+"=") {
			t.Errorf("%s must be removed:\n%s", drop, got)
		}
	}
}
