package execpolicy

import "strings"

// What each program does: the data RiskOf reads.

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

// plainChange and plainSend carry one risk whatever their arguments are.
var plainChange = map[string]map[string]bool{
	whyDelete: set(`rm rmdir unlink shred srm rimraf trash trash-put del erase deltree rd remove-item ri
		remove-itemproperty rp clear-content clc set-content out-file clear-recyclebin truncate dd wipefs mkfs fdisk
		diskpart sdelete`),
	whyInstall: set(`uvx pipx msiexec dpkg rpm install-module install-package install-script uninstall-module
		uninstall-package corepack`),
	whyNetwork: set("aria2c start-bitstransfer bitsadmin certutil"),
	whySystem: set(`reg regedit schtasks crontab systemctl service sc bcdedit shutdown reboot halt poweroff
		restart-computer stop-computer launchctl netsh setx`),
	whyCode: set("iex invoke-expression icm invoke-command"),
}

var plainSend = set(`scp sftp ssh ftp tftp lftp telnet nc ncat netcat socat mail mailx sendmail mutt msmtp swaks
	send-mailmessage kubectl oc aws gcloud az gsutil s3cmd rclone pulumi vercel netlify heroku fly flyctl wrangler
	firebase surge gh-pages ansible ansible-playbook serverless eas semantic-release`)

// tool is a program whose first word says what it does.
type tool struct {
	why    string // of its RiskChange
	send   map[string]bool
	change map[string]bool
	quiet  map[string]bool
	group  map[string]bool // the next word is the one that counts
	other  Risk            // a word in none of the lists
	bare   Risk            // no word at all
}

var packageManager = tool{
	why: whyInstall, other: RiskChange, send: set("push publish"),
	quiet: set(`list ls show info status outdated which help version run run-script exec build test check current env
		activate validate`),
}

// localTool: a project's own tool started by npx that has no table here.
var localTool = tool{why: whyInstall, send: set("publish upload push release deploy"), change: set("install add update upgrade")}

var publisher = tool{why: whyInstall, send: set("publish upload push release deploy"), group: set("pub")}

var tools = map[string]tool{
	"git": {
		why: "rewrites history, discards work or uses the network", other: RiskChange,
		send: set("push send-email send-pack http-push imap-send p4"),
		change: set(`clean rebase filter-branch filter-repo rm gc prune repack update-ref replace fetch pull clone
			ls-remote credential maintenance read-tree checkout-index fast-import`),
		quiet: set(`add am annotate apply archive bisect blame branch bundle cat-file check-attr check-ignore
			check-ref-format checkout cherry cherry-pick commit commit-graph config count-objects describe diff diff-files
			diff-index diff-tree difftool fast-export format-patch for-each-ref fsck grep hash-object help init lfs log
			ls-files ls-tree merge merge-base merge-file merge-tree mergetool mktree mv name-rev notes patch-id range-diff
			reflog remote rerere reset restore rev-list rev-parse revert shortlog show show-branch show-ref
			sparse-checkout stash status stripspace submodule subtree svn switch symbolic-ref tag update-index var
			verify-commit verify-pack verify-tag version whatchanged worktree write-tree`),
	},
	"gh": {
		why: whyNetwork, other: RiskSend,
		send: set(`create comment merge close reopen edit review ready delete upload fork sync rerun cancel enable disable
			set add remove transfer`),
		change: set(`list view status diff checks watch download clone checkout search browse login logout refresh token
			setup-git`),
		quiet: set("api completion help version"),
		group: set(`pr issue repo release workflow run gist label secret variable cache project ruleset codespace
			extension ssh-key gpg-key org auth alias config`),
	},
	"npm": {
		why: whyInstall, other: RiskChange,
		send: set("publish unpublish deprecate dist-tag dist-tags owner access team token org star unstar hook"),
		change: set(`install i in ins add ci clean-install install-test it uninstall un remove rm r unlink update up upgrade
			dedupe prune link ln exec x create init rebuild audit cache set login logout view info outdated`),
		quiet: set(`run run-script test t tst start stop restart ls list ll la help root prefix bin explain why pack fund
			query completion version config`),
	},
	"pnpm": {
		why: whyInstall, send: set("publish deploy"),
		change: set(`install i add remove rm uninstall un update up upgrade dlx create import link unlink prune fetch store
			dedupe env self-update rebuild patch-commit`),
	},
	"yarn": {
		why: whyInstall, bare: RiskChange, send: set("publish"), group: set("npm global"),
		change: set("install add remove up upgrade upgrade-interactive dlx create import link unlink dedupe set cache autoclean"),
	},
	"bun": {
		why: whyInstall, send: set("publish"),
		change: set("install i add a remove rm update x create c link unlink upgrade pm patch"),
	},
	"deno": {
		why: "installs, downloads or runs code given in the line", send: set("publish deploy"),
		change: set("install i add remove uninstall upgrade eval cache"),
	},
	"pip":    {why: whyInstall, change: set("install uninstall download wheel cache")},
	"uv":     {why: whyInstall, send: set("publish"), change: set("add remove install uninstall sync lock python self cache tool"), group: set("pip")},
	"poetry": {why: whyInstall, send: set("publish"), change: set("install add remove update lock self cache sync")},
	"pipenv": {why: whyInstall, change: set("install uninstall update upgrade sync lock clean")},
	"cargo": {
		why: whyInstall, send: set("publish yank owner"),
		change: set("install uninstall add remove rm update fetch clean login vendor binstall"),
	},
	"go": {why: whyInstall, change: set("get install")},
	"dotnet": {
		why: whyInstall, send: set("push"), group: set("nuget"),
		change: set("add remove restore tool workload clean delete"),
	},
	"bundle": {why: whyInstall, bare: RiskChange, change: set("install update add remove clean lock cache")},
	"docker": {
		why: "downloads, runs or deletes containers and images", send: set("push"),
		change: set(`run create rm rmi remove prune pull kill stop down up load import cp commit update swarm service stack
			secret disconnect restart login`),
		group: set("container image volume network system builder buildx compose manifest plugin"),
	},
	"terraform": {
		why: whyNetwork, other: RiskSend, change: set("init get plan refresh"),
		quiet: set("fmt validate version output show graph providers"),
	},
	"helm": {
		why: whyNetwork, other: RiskSend, change: set("pull fetch repo dependency search list status get"),
		quiet: set("template lint version create show"),
	},
	"svn": {why: whyNetwork, send: set("commit ci import"), change: set("update up checkout co switch revert delete rm")},
	"hg":  {why: whyNetwork, send: set("push email"), change: set("pull clone strip purge update revert")},

	"playwright": {why: whyInstall, change: set("install install-deps uninstall")},
	"cypress":    {why: whyInstall, change: set("install cache")},
	"nx":         {why: whyInstall, send: set("release publish deploy"), change: set("add migrate")},

	"twine": publisher, "vsce": publisher, "ovsx": publisher, "lerna": publisher, "changeset": publisher,
	"goreleaser": publisher, "hatch": publisher, "flit": publisher, "dart": publisher, "flutter": publisher,
	"jsr": publisher,
	"sls": publisher, // or PowerShell's Select-String
}

func init() {
	for name := range set(`apt apt-get aptitude yum dnf pacman apk zypper snap flatpak brew port choco scoop winget
		rustup conda mamba gem composer nuget nvm volta asdf pyenv`) {
		tools[name] = packageManager
	}
	tools["podman"], tools["nerdctl"], tools["tofu"] = tools["docker"], tools["docker"], tools["terraform"]
}

// special programs are read by their options, in program.
var special = set(`curl wget invoke-webrequest iwr invoke-restmethod irm http https xh rsync find gfind fd fdfind tee
	awk gawk mawk mvn mvnw gradle gradlew robocopy powershell pwsh format`)
