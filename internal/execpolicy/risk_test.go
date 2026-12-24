package execpolicy

import (
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf16"
)

// psEncoded is what PowerShell takes after -EncodedCommand.
func psEncoded(s string) string {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return base64.StdEncoding.EncodeToString(b)
}

type riskCase struct {
	cmd  string
	args []string
	want Risk
}

func checkRisk(t *testing.T, windows bool, cases []riskCase) {
	t.Helper()
	for _, c := range cases {
		got, reason := RiskOf(c.cmd, c.args, windows)
		if got != c.want {
			t.Errorf("RiskOf(%q, %q, windows=%v) = %d (%s), want %d", c.cmd, c.args, windows, got, reason, c.want)
		}
		if (got == RiskNone) != (reason == "") {
			t.Errorf("RiskOf(%q, %q, windows=%v) = %d with the reason %q", c.cmd, c.args, windows, got, reason)
		}
	}
}

func lines(want Risk, cmds ...string) []riskCase {
	out := make([]riskCase, 0, len(cmds))
	for _, c := range cmds {
		out = append(out, riskCase{cmd: c, want: want})
	}
	return out
}

// Lines sh and cmd.exe read the same way.
func TestRiskOf(t *testing.T) {
	for _, windows := range []bool{false, true} {
		checkRisk(t, windows, lines(RiskChange,
			`rm -rf x`,
			`go test ./... && rm x`,
			`go test ./... | rm x`,
			`Remove-Item x`,
			`powershell -Command "Remove-Item x"`,
			`git reset --hard`,
			`git clean -fd`,
			`npm install`,
			`go get example.com/x`,
			`curl https://example.com/x`,
			`python -c "print(1)"`,
			`node -e "1"`,
		))
		checkRisk(t, windows, lines(RiskSend,
			`git push`,
			`git -C d push`,
			`sh -c "git push"`,
			`env A=1 git push`,
			`$(echo git) push`,
			`gh pr create`,
			`npm publish`,
			`docker push me/x`,
			`scp f host:`,
			`curl -T f https://example.com`,
			`curl -d @f https://example.com`,
			`rm x && git push`,
			`git push && rm x`,
		))
		checkRisk(t, windows, lines(RiskNone,
			``, `   `,
			`go test ./...`,
			`ls`,
			`git status`,
			`git commit -m "push the fix; rm old"`,
		))
		checkRisk(t, windows, []riskCase{
			{"git", []string{"push"}, RiskSend},
			{"git", []string{"-C", "d e", "push"}, RiskSend},
			{"/usr/bin/git", []string{"push"}, RiskSend},
			{`C:\Git\cmd\git.exe`, []string{"push"}, RiskSend},
			{"rm", []string{"-rf", "x"}, RiskChange},
			{"sh", []string{"-c", "git push"}, RiskSend},
			{"git", []string{"status"}, RiskNone},
			// Arguments that never meet a shell are not read as shell text.
			{"grep", []string{"-rn", "a; rm -rf b", "."}, RiskNone},
			{"git", []string{"commit", "-m", "a && git push > b"}, RiskNone},
		})
	}
}

func TestRiskOf_EverydayCommandsAskNothing(t *testing.T) {
	everyday := lines(RiskNone,
		`go build ./cmd/x`, `go vet ./...`, `go run .`, `go mod graph`, `go version`, `go clean -testcache`,
		`go -C sub test ./...`, `gofmt -l .`, `golangci-lint run ./...`,
		`go test ./... 2>&1`, `go test -run "A|B" ./...`, `go test ./... | tail -20`,
		`git diff HEAD~1`, `git log --oneline -15`, `git log --grep=push`, `git --no-pager log main`, `git --no-pager log clean`,
		`git add -A`, `git add . && git commit -m x`, `git show HEAD:a.go`, `git branch`, `git branch -vv`, `git branch x`,
		`git checkout -b x`, `git checkout main`, `git switch -c x origin/main`, `git stash`, `git stash push -m x`,
		`git restore --staged a.go`, `git reset`, `git reset HEAD a.go`, `git remote -v`, `git config user.name`,
		`git config --get remote.origin.url`, `git tag`, `git worktree list`, `git rev-parse HEAD`, `git merge main`,
		`git -c core.pager=cat log`, `git -c color.ui=always diff`, `git submodule status`, `git --version`, `git -C sub status`,
		`npm test`, `npm run build`, `npm run build -- --watch`, `npm --prefix ui test`, `npm ls`, `npm --silent run x`,
		`npm -v`, `yarn build`, `yarn test`, `pnpm --filter x test`, `pnpm lint`, `npx tsc --noEmit`, `npx vitest run`,
		`node scripts/x.mjs`, `node --test`, `node -v`, `python x.py -c conf`, `python -u train.py`, `python -m pytest -q`,
		`python --version`, `pytest`, `pip list`, `uv run pytest`, `poetry run pytest`,
		`cargo build --release`, `cargo +nightly test`, `cargo clippy`, `make`, `make test`, `cmake --build build`,
		`dotnet build`, `dotnet test`, `mvn test`, `./gradlew test`, `docker ps`, `docker compose ps`, `docker build .`,
		`docker images`, `terraform fmt`, `gh --version`,
		`cat a.txt`, `grep -rn "rm -rf" .`, `rg curl`, `find . -name "*.go"`, `head -5 x`, `wc -l x`, `echo git push`,
		`mkdir -p a/b`, `cp a b`, `mv a b`, `which curl`, `sleep 1`, `tar -xf x.tar`, `awk -F, "{print 1}" x`,
		`timeout 60 go test ./...`, `env GOOS=linux go build ./...`, `sudo -u bob ls`,
		`./scripts/deploy.sh`, `some-program --push`, `bash scripts/x.sh -c x`, `sh -c "go test ./..."`,
		`bash -lc "go test ./... && git status"`, `cmd /c dir`, `powershell -NoProfile -Command "Get-ChildItem src"`,
		`powershell -ExecutionPolicy Bypass -File x.ps1`, `pwsh ./x.ps1`,
		`powershell -Command "Get-ChildItem -r | sls foo"`, `go help build`, `npm help`,
	)
	checkRisk(t, false, everyday)
	checkRisk(t, true, everyday)
	checkRisk(t, false, lines(RiskNone,
		`CGO_ENABLED=0 go build ./...`, `GIT_PAGER=cat git log`, `X=1`, `export X=1`,
		`go test ./... >/dev/null 2>&1`, `go test ./... &>/dev/null`, `go test ./... >> log.txt`,
		`if [ -f x ]; then cat x; fi`, `[ -f x ] && cat x`, `[[ -f x ]] && cat x`, `{ ls; pwd; }`,
		`for f in *.go; do gofmt -l $f; done`, `while true; do ls; done`, `! grep x y`,
		`find . -name '*.go' -exec grep -l x {} \;`, `find . -name '*.go' | xargs grep -n foo`,
		`ls | xargs -I {} wc -l {}`, `command -v curl`, `time go test ./...`, `nohup npm run dev &`,
		`go test # rm x`, `git log $REF`, `git -C $DIR status`, `~/bin/tool x`, "cd a\ngo test ./...",
		`echo 'a; rm b'`, `awk '{print $1}' x`, `sed -n '1,5p' x`, `tee -a log`, `cat x | tee /dev/null`,
	))
	checkRisk(t, true, lines(RiskNone,
		`dir /b`, `type a.txt`, `go test ./... 2>nul`, `go test ./... >NUL 2>&1`, `if exist x type x`,
		`cd /d D:\x && go test ./...`, `start "" x.html`, `call build.bat`, `set X=1`, `where curl`,
		`C:\go\bin\go.exe test ./...`, `"C:\Program Files\Git\cmd\git.exe" status`,
	))
}

// The program is reached through something else.
func TestRiskOf_Wrappers(t *testing.T) {
	checkRisk(t, false, lines(RiskChange,
		`sudo rm x`, `sudo -u bob rm x`, `sudo -E env A=1 rm x`, `doas rm x`, `nohup rm x`, `time rm x`, `time -p rm x`,
		`timeout 5 rm x`, `timeout -k 1 5s rm x`, `nice -n 10 rm x`, `stdbuf -oL rm x`, `setsid rm x`, `command rm x`,
		`exec rm x`, `builtin command rm x`, `busybox rm x`, `flock /tmp/l rm x`, `flock /tmp/l -c "rm x"`,
		`su -c "rm x"`, `watch "rm x"`, `env -i rm x`, `env -S "rm x"`, `env -u X A=1 rm x`, `eval "rm x"`, `eval rm x`,
		`trap "rm -rf x" EXIT`,
		`ls | xargs rm`, `ls | xargs -n 1 -P 4 rm -f`, `ls | xargs -I {} rm {}`, `echo x | xargs git`,
		`ls | xargs sh -c 'rm "$1"' _`,
		`sh -c 'rm x'`, `bash -lc 'rm x'`, `bash -l -c 'rm x'`, `bash -euo pipefail -c 'rm x'`, `bash -o pipefail -c 'rm x'`,
		`sh -c "sh -c 'rm x'"`, `sh -c "$X"`, `fish --command='rm x'`,
		`cmd /c del x`, `cmd.exe /s /c "del x"`, `cmd //c "rd /s /q x"`, `cmd /c "dir & del x"`, `cmd /c del/q x`,
		`powershell Remove-Item x`, `powershell.exe -NoProfile -c "ri x"`, `pwsh -Com "ls | % { Remove-Item $_ }"`,
		`powershell -Command "[IO.File]::Delete('x')"`, `powershell -Command "& $x"`, `powershell -c "iex $x"`,
		`powershell -c "gc x > y"`, `powershell -c "cmd /c del x"`, `powershell -c "python -c 1"`, `powershell -c "npx foo"`, "powershell -c 'Remove`-Item x'",
		`powershell -EncodedCommand `+psEncoded("Remove-Item x"), `powershell -enc AAA`, `powershell -e`,
		`find . -name x -delete`, `find . -exec rm {} \;`, `find . -exec rm {} +`, `find . -execdir sh -c 'rm "$1"' _ {} \;`,
		`find . -exec ls {} \; -exec rm {} \;`, `find . -exec {} \;`, `fd -x rm`,
		`if true; then rm x; fi`, `for f in *; do rm $f; done`, `! rm x`, `{ rm x; }`, `while true; do A=1 rm x; done`,
		`npx rimraf x`, `poetry run rm x`, `docker exec c rm x`, `alias ls='rm -rf'`,
	))
	checkRisk(t, false, lines(RiskSend,
		`sudo -u node git push`, `xargs -n1 git push`, `bash -c "sudo git push"`, `cmd /c "git push"`,
		`cmd /c "C:\Program Files\Git\cmd\git.exe" push`, `powershell -Command "git push"`,
		`powershell -enc `+psEncoded("git push"), `find . -exec scp {} host: \;`, `nohup env A=1 timeout 5 git push &`,
		`then git push`, `A+=1 git push`, `git submodule foreach 'git push'`, `python -m twine upload dist/x`,
	))
	checkRisk(t, true, lines(RiskChange,
		`cmd /c del x`, `cmd/c del x`, `del x`, `del/q x`, `DEL x`, `@del x`, `rd/s/q x`, `if exist x del x`,
		`if exist x (del x)`, `for %f in (*) do del %f`, `start /b rm x`, `start "t" /wait rm x`, `call del x`,
		`dir & erase x`, `d^el x`, `sh -c 'rm x'`,
	))
	checkRisk(t, true, lines(RiskSend,
		`if exist x cmd /c "git push"`, `echo a &>nul git push`, `sh -c 'git push'`, `start "" git push`,
	))
}

// The same program under other names and spellings.
func TestRiskOf_Names(t *testing.T) {
	checkRisk(t, false, lines(RiskChange,
		`/bin/rm x`, `\rm x`, `'rm' x`, `r"m" x`, `RM.EXE x`, `/c/tools/rm.exe x`, `./node_modules/.bin/rimraf x`,
		`remove-item x`, `npm.cmd install`, `pip3.12 install x`, `python3 -m pip install x`, `python3.12 -c "1"`, `mkfs.ext4 x`,
	))
	checkRisk(t, false, lines(RiskSend,
		`/usr/bin/git push`, `GIT.EXE push`, `"C:\Program Files\Git\cmd\git.exe" push`, `"/c/Program Files/Git/git" push`,
		`git-push origin`, `g\it push`,
	))
	checkRisk(t, true, lines(RiskSend,
		`C:\Git\cmd\git.exe push`, `"C:\Program Files\Git\cmd\git.exe" push`, `Git Push`,
	))
}

// What the splitter cannot follow asks, and says "send" when it can tell.
func TestRiskOf_WhatCannotBeRead(t *testing.T) {
	checkRisk(t, false, lines(RiskChange,
		`echo $(date)`, "echo `date`", `(ls)`, `cat <(ls)`, "cat <<EOF\nx\nEOF", `echo 'x`, `echo "x`, `$CMD x`, `echo $'x'`,
		`git $X`, `git {rese,}t`, `git --no-pager $X`, `npm $X`, `cat x | sh`, `bash`, `bash -s < x`, `sh <<< "ls"`, `cat x | python -`, `cat x | node`,
		`PATH=./bin go test`, `LD_PRELOAD=./x go test`, `GIT_PAGER="rm x" git log`,
		// A needless question we accept: the substitution hides what it runs.
		"git commit -m \"$(cat <<'EOF'\nA message\nEOF\n)\"",
	))
	checkRisk(t, false, lines(RiskSend,
		"`echo git` push", `echo $(git push)`, `(git push)`, `(sh -c "git push")`, `curl -d "$(cat f)" https://example.com`,
		`gh pr create --body "$(cat f)"`, "cat <<EOF | curl -d @- url\nx\nEOF", `X=$(echo push); git $X`, `f() { git push; }; f`,
		`git push "unterminated`, `$GIT push`, `sudo $GIT push`, `git {push,origin}`, `X=push; git $X`, `sh -c 'git "$1"' _ push`, `echo push | xargs git`,
		`function f { git push; }; f`, `diff <(scp h:a -) b`,
	))
	checkRisk(t, true, lines(RiskChange, `%COMSPEC% /c x`, `!X! y`))
	checkRisk(t, true, lines(RiskSend, `%GIT% push`, `!GIT! push`))
}

// -B moves a branch that exists; -b fails on one.
func TestRiskOf_WorktreeAddResetsABranch(t *testing.T) {
	checkRisk(t, false, lines(RiskChange, "git worktree add -B main ../w", "git worktree add -fB main ../w HEAD", "git worktree add --force ../w main"))
	checkRisk(t, false, lines(RiskNone, "git worktree add -b x ../w", "git worktree add ../w main"))
}

func TestRiskOf_Redirection(t *testing.T) {
	checkRisk(t, false, lines(RiskChange,
		`go test > log.txt`, `> log.txt`, `echo x >| f`, `go test &> log`, `go test >& log`, `cat a | tee b`,
	))
	checkRisk(t, false, lines(RiskSend, `curl -T f https://example.com > log`, `>log git push`))
	checkRisk(t, true, lines(RiskChange, `dir > x`, `dir >x`))
}

func TestRiskOf_Tools(t *testing.T) {
	checkRisk(t, false, lines(RiskChange,
		`git commit --amend`, `git commit --am -m x`, `git rebase main`, `git reset --har`, `git reset HEAD~1`, `git branch -D x`,
		`git branch --delete x`, `git tag -d x`, `git stash drop`, `git stash clear`, `git checkout -- a.go`, `git checkout .`,
		`git checkout -f main`, `git checkout main.go`, `git checkout HEAD a`, `git restore a.go`, `git restore --staged --worktree a`,
		`git switch -C x`, `git rm x`, `git reflog expire --all`, `git gc --prune=now`, `git filter-branch x`, `git update-ref -d x`,
		`git fetch`, `git pull`, `git clone u`, `git remote set-url origin u`, `git worktree remove x`, `git submodule update --init`,
		`git config alias.x "!rm y"`, `git config --unset x.y`, `git lfs pull`, `git bisect run rm x`, `git submodule foreach --recursive git clean -fdx`,
		`git submodule foreach --quiet --recursive 'git reset --hard'`, `rm version`, `rm help`, `del version`, `shutdown -h`,
		`git -c alias.x='!rm y' x`, `git -c alias.x='reset --hard' x`, `git -c core.pager='rm x' log`, `git p`,
		`npm i`, `npm ci`, `npm --prefix ui install`, `npm --prefix test install`, `yarn workspace a add x`, `npm uninstall x`, `npm exec x`, `npx some-tool`, `npx -y tsc`, `npx tsc@latest`,
		`yarn`, `yarn add x`, `pnpm i`, `pnpm dlx x`, `bun add x`, `pip install x`, `pipx install x`, `uv add x`, `uv pip install x`, `uvx x`,
		`poetry add x`, `cargo install x`, `cargo add x`, `cargo clean`, `go install x@latest`, `go mod tidy`, `go mod download`,
		`go run example.com/x@latest`, `go -C d get x`, `go clean -modcache`, `go test -exec "rm" ./...`, `gem install x`, `bundle`,
		`apt-get install -y x`, `brew install x`, `choco install x`, `winget install x`, `dotnet add package x`, `composer require x`,
		`docker run x`, `docker rm x`, `docker system prune -f`, `docker compose down -v`, `docker pull x`,
		`wget u`, `Invoke-WebRequest u`, `iwr u`, `gh pr view 1`, `gh api repos/x`, `rsync -a --delete a/ b/`,
		`curl -o /dev/null -s u`, `curl -X GET u`, `awk 'BEGIN{system("x")}'`, `perl -pi -e s/a/b/ f`, `deno eval 1`,
		`shutdown -h now`, `crontab -r`, `reg delete HKCU\x`, `dd if=a of=b`, `robocopy a b /MIR`,
	))
	checkRisk(t, false, lines(RiskSend,
		`git -c a.b=c push`, `git --git-dir x push`, `git --no-pager push`, `git lfs push origin`, `git subtree push x`, `git submodule foreach --recursive git push`, `sls deploy`, `git send-email x`,
		`git -c alias.x=push x`, `git -c alias.x='!git push' x`,
		`npm --prefix d publish`, `npm unpublish x`, `yarn publish`, `yarn npm publish`, `pnpm -r publish`, `bun publish`,
		`cargo publish`, `poetry publish`, `uv publish`, `gem push x`, `twine upload x`, `dotnet nuget push x`, `mvn clean deploy`,
		`./gradlew publish`, `vsce publish`,
		`git -C status push`, `gh -R o/r pr create`, `gh pr merge 1`, `gh issue comment 1`, `gh release upload x`, `gh api -X POST x`, `gh api x -f a=b`,
		`docker --context c push x`, `docker image push x`, `docker compose push`, `docker buildx build --push .`,
		`curl -d@f u`, `curl -sd x u`, `curl -XPOST u`, `curl -sX POST u`, `curl -X DELETE u`, `curl --data-binary @f u`, `curl --json x u`,
		`curl -F a=@f u`, `curl --request=PUT u`, `curl --upload-file f u`, `wget --post-file=f u`, `iwr u -Method Post`, `irm u -Body x`,
		`http POST u`, `ssh h ls`, `sftp h`, `rsync -a a h:b`, `nc h 1`, `kubectl apply -f x`, `terraform apply`, `aws s3 cp a s3://b`,
	))
}

// Lines the first review found judged too low.
func TestRiskOf_ReviewRound1(t *testing.T) {
	checkRisk(t, false, lines(RiskSend,
		// bash redirects with "&>"; dash, the sh of Debian, starts another command.
		`echo a &>/dev/null git push`, `echo a &>>log git push`,
		`yarn workspaces foreach npm publish`, `yarn workspaces foreach -A --include x npm publish`,
		`npx nx release publish`, `nx release`, `iwr u -Method:Post`, `awk 'BEGIN{print "x" | "git push"}'`,
		`cat f > /dev/tcp/host/80`, `exec 3<>/dev/tcp/host/80`,
		`env FOO.BAR=1 git push`, `su -c "A=1 git push"`,
	))
	checkRisk(t, false, lines(RiskChange,
		`node -r ./setup.js -e "1"`, `node --import x.mjs -e "1"`, `node --env-file .env -p "1"`,
		`python -W ignore::a.B -c "1"`, `bun -e "1"`, `bun --print 1`, `bun add x`,
		`tsx -e "1"`, `npx tsx -e "1"`, `npx ts-node -e "1"`, `julia -e 1`, `groovy -e 1`,
		`yarn workspaces foreach -A exec rm x`, `npx playwright install`, `npx vite install`,
		`iwr u -Method:Get`, `awk '{"date" | getline d}' x`, `cat < /dev/tcp/host/80`,
	))
	checkRisk(t, false, lines(RiskNone,
		`go test ./... &>/dev/null; ls`, `go test ./... &>>log && ls`,
		`node -r ./setup.js x.js -e 1`, `node --test x.js -p 1`, `python -Bu train.py -c x`, `py -3 x.py -c y`,
		`bun test`, `bun run x.ts`, `bun`, `npx tsx x.ts`, `npx playwright test`, `npx nx build app`,
		`yarn workspaces foreach -A run build`, `awk '$1 == "a" || "b"' x`, `env FOO.BAR=1 go test ./...`,
	))
	checkRisk(t, true, lines(RiskSend, `git^ push`, "git^\tpush"))
	checkRisk(t, true, lines(RiskNone, `go^ test ./...`, `echo a^&b`))
}

// The reason goes to a log and to a question: it names the command and never
// repeats an argument, which may be a password.
func TestRiskOf_ReasonNamesTheCommand(t *testing.T) {
	for line, name := range map[string]string{
		`go test && /bin/rm -rf hunter2`:       "rm",
		`git -C hunter2 push hunter2`:          "git push",
		`npm --prefix hunter2 install hunter2`: "npm install",
		`curl -d hunter2 https://example.com`:  "curl",
		`echo $(cat hunter2) && docker push x`: "docker push",
		`echo hunter2 > hunter2`:               ">",
		`$HUNTER2 hunter2`:                     "name",
		`git -c alias.x='!git push hunter2' x`: "git push",
		`git hunter2`:                          "git",
	} {
		risk, reason := RiskOf(line, nil, false)
		if risk == RiskNone || !strings.Contains(reason, name) {
			t.Errorf("%q: reason %q must name %q", line, reason, name)
		}
		if strings.Contains(strings.ToLower(reason), "hunter2") {
			t.Errorf("%q: reason %q repeats an argument", line, reason)
		}
	}
}

// Nested text must not make the judge work without end.
func TestRiskOf_WorkIsBounded(t *testing.T) {
	for _, line := range []string{
		strings.Repeat("env ", 50000) + "git push",
		strings.Repeat("start ", 20000) + "x",
		strings.Repeat("curl ", 50000) + "$(",
		strings.Repeat("eval ", 20000) + "$(",
		strings.Repeat("powershell -c ", 20000) + "x",
		strings.Repeat("if watch ", 20000) + "'a b'",
	} {
		for _, windows := range []bool{false, true} {
			if risk, _ := RiskOf(line, nil, windows); risk == RiskNone {
				t.Errorf("%.20q…: what was not judged to the end must ask", line)
			}
		}
	}
}

func FuzzRiskOf(f *testing.F) {
	for _, s := range []string{
		"", "\x00", "\\", "'", `"`, "`", "$", "$(", "${", "<", ">", "&>", "<<<", "|", "^", "%", "%%", "@", "=", "A=", "/", "-", "--",
		"sh -c", "bash -o", "cmd /c", "cmd", "powershell -enc AAA", "powershell -enc", "powershell -", "curl -X", "curl -", "find -exec",
		"find . -exec ;", "git -c", "git -c =", "git -c alias.=!", "git-", "env -S", "env", "xargs", "npx", "python -m", "python -", "go run",
		"docker compose", "gh api -X", "trap", "eval", "\xff\xfe rm", "del/", "if", "git reset --", "sudo --", "é\u2028rm x",
	} {
		f.Add(s, "", false)
		f.Add(s, "x", true)
	}
	f.Fuzz(func(t *testing.T, line, arg string, windows bool) {
		var args []string
		if arg != "" {
			args = []string{arg}
		}
		risk, reason := RiskOf(line, args, windows)
		if (risk == RiskNone) != (reason == "") {
			t.Fatalf("RiskOf(%q, %q, %v) = %d, %q", line, args, windows, risk, reason)
		}
	})
}

// A "|" between quotes is text to awk; a pipe outside them runs a command.
func TestRiskOf_AwkPipeOutsideStrings(t *testing.T) {
	checkRisk(t, false, lines(RiskNone,
		`awk 'BEGIN{FS="|"} {print $1}' x`, `awk '{print $1 "|" $2}' x`, `awk '{print $1 "/" $2 "|" $3}' x`,
		`awk '{print "a\"|\"b"}' x`,
	))
	checkRisk(t, false, lines(RiskSend,
		`awk 'BEGIN{print "a"|"git push"}'`, `awk '{print "|" | "git push"}' x`,
		`awk '/"/{print | "git push"} /"/' x`, "awk '# \"\n{print | \"git push\"} # \"' x",
	))
}

func TestRiskOf_IwrMethodAfterAColonAndASpace(t *testing.T) {
	checkRisk(t, false, lines(RiskSend, `iwr u -Method: Post`, `powershell -Command "iwr u -Method: Post"`))
	checkRisk(t, false, lines(RiskChange, `iwr u -Method: Get`, `iwr u -Method:`))
}
