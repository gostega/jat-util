package cli

// Tool is one installable thing. Methods maps an install method to the shell
// command that performs it; an empty command means the method can't be
// automated (manual download, App Store) and jat just points at Docs.
//
// Group is the tab it appears under in `jat install`. Needs names other
// tools that must be installed first, on top of what the chosen method
// implies (brew/cask → homebrew, mise → mise, npm → node; see toolDeps).
// Bin is the executable whose presence on PATH means "installed" (default:
// the tool's own name); App is a macOS application bundle name checked in
// /Applications instead. Neither set means jat cannot tell. Check, when set,
// is a command run once Bin is found: the tool counts as installed only if it
// exits 0 — for tools where presence is not enough (macOS ships bash 3.2).
// Starts marks a tool that can be present and still not run, for want of a
// system library: it counts as installed only if `<Bin> --version` works.
type Tool struct {
	Group   string
	Methods map[string]string
	Docs    string
	Needs   []string
	Bin     string
	App     string
	Check   []string
	Starts  bool

	// Only names the profiles a tool can run on, for one whose method exists
	// on more: a curlscript is found everywhere, a Linux app is not.
	Only []string

	// Repo is the GitHub repo the tool is released from. Setting it is what
	// lets `jat update <tool>` update it (see updateApp for what it assumes).
	Repo string

	// Prefer, set only from the user's config, is the method that wins over
	// the profile order; Installer names the user installer behind it.
	Prefer    string
	Installer string
}

// Group names, in the order the tabs appear.
var toolGroups = []string{"Apps", "Package managers", "CLI tools", "Runtimes", "Other"}

// Install method preference per profile: the first method a tool actually has
// wins, so a tool only needs the methods that genuinely exist for it.
var profileOrder = map[string][]string{
	"macos":  {"fnm", "mise", "brew", "cask", "npm", "curlscript", "appstore", "manual"},
	"debian": {"fnm", "mise", "apt", "npm", "curlscript", "manual"},
}

var allMethods = []string{"fnm", "mise", "brew", "cask", "apt", "npm", "curlscript", "appstore", "manual"}

// toolAliases are other names a tool answers to on the command line. They are
// not rows of their own, so menus, lists and --all show each tool once.
var toolAliases = map[string]string{"fly": "flyctl"}

// canonicalTool is the table name for what the user typed. A tool that really
// is called that (the user's own, say) wins over an alias.
func canonicalTool(tbl map[string]Tool, name string) string {
	if _, ok := tbl[name]; ok {
		return name
	}
	if real, ok := toolAliases[name]; ok {
		return real
	}
	return name
}

// nodeLibs is what Node's own builds need that a minimal Debian lacks.
// Anywhere without apt-get, or with the library, it does nothing.
const nodeLibs = `{ ! command -v apt-get >/dev/null || ls /usr/lib/*/libatomic.so.1 >/dev/null 2>&1 || sudo apt-get install -y libatomic1; }`

// needUnzip gets unzip first, for installers that stop without it.
const needUnzip = `{ command -v unzip >/dev/null || ! command -v apt-get >/dev/null || sudo apt-get install -y unzip; } && `

// Seeded from accepted-tools.md.
var tools = map[string]Tool{
	// Apps
	"vscode": {
		Group:   "Apps",
		App:     "Visual Studio Code",
		Methods: map[string]string{"cask": "brew install --cask visual-studio-code", "manual": ""},
		Docs:    "https://code.visualstudio.com/download",
	},
	"docker": {
		Group:   "Apps",
		App:     "Docker",
		Methods: map[string]string{"manual": ""},
		Docs:    "https://www.docker.com/products/docker-desktop/",
	},
	"orbstack": {
		Group:   "Apps",
		App:     "OrbStack",
		Methods: map[string]string{"cask": "brew install --cask orbstack", "manual": ""},
		Docs:    "https://orbstack.dev/download",
	},
	"protonvpn": {
		Group:   "Apps",
		App:     "ProtonVPN",
		Methods: map[string]string{"cask": "brew install --cask protonvpn", "manual": ""},
		Docs:    "https://protonvpn.com/download-macos",
	},
	"iterm2": {
		Group:   "Apps",
		App:     "iTerm", // the cask installs iTerm.app, not iTerm2.app
		Methods: map[string]string{"cask": "brew install --cask iterm2", "manual": ""},
		Docs:    "https://iterm2.com/downloads.html",
	},
	"bitwarden": {
		Group: "Apps",
		// The desktop app. On Debian, the .deb from Bitwarden's GitHub releases,
		// fetched through Bitwarden's own "latest" link: the repo's releases
		// mix desktop, cli and browser tags, so GitHub's /latest is not this
		// app, and the asset names change between releases.
		Bin:   "bash",
		Check: []string{"bash", "-c", "command -v bitwarden >/dev/null || [ -d /Applications/Bitwarden.app ]"},
		Methods: map[string]string{
			"cask":   "brew install --cask bitwarden",
			"apt":    `d=$(mktemp -d) && chmod 755 "$d" && curl -fsSL -o "$d/bitwarden.deb" 'https://vault.bitwarden.com/download/?app=desktop&platform=linux&variant=deb' && sudo apt-get install -y "$d/bitwarden.deb"; rc=$?; rm -rf "$d"; exit $rc`,
			"manual": "",
		},
		Docs: "https://bitwarden.com/download/",
	},
	"discord": {
		Group:   "Apps",
		App:     "Discord",
		Methods: map[string]string{"cask": "brew install --cask discord", "manual": ""},
		Docs:    "https://discord.com/download",
	},
	"1password": {
		Group:   "Apps",
		App:     "1Password",
		Methods: map[string]string{"manual": ""},
		Docs:    "https://1password.com/downloads/mac/",
	},
	"brave": {
		Group:   "Apps",
		App:     "Brave Browser",
		Methods: map[string]string{"manual": ""},
		Docs:    "https://brave.com/download/",
	},
	"ghostty": {
		Group: "Apps",
		// On Debian there is no official package: Ghostty's install docs point
		// at the community ghostty-ubuntu .debs (trixie and forky), whose
		// install.sh picks the .deb for this release and arch and installs it
		// with apt-get. It downloads into the current directory, so it runs in
		// a scratch one that apt's sandbox user can read.
		Bin:   "bash",
		Check: []string{"bash", "-c", "command -v ghostty >/dev/null || [ -d /Applications/Ghostty.app ]"},
		Methods: map[string]string{
			"cask": "brew install --cask ghostty",
			"apt":  `d=$(mktemp -d) && chmod 755 "$d" && cd "$d" && bash -c "$(curl -fsSL https://raw.githubusercontent.com/mkasberg/ghostty-ubuntu/HEAD/install.sh)"; rc=$?; cd / && rm -rf "$d"; exit $rc`,
		},
		Docs: "https://ghostty.org/docs/install/binary",
	},
	"obsidian": {
		Group:   "Apps",
		App:     "Obsidian",
		Methods: map[string]string{"manual": ""},
		Docs:    "https://obsidian.md/download",
	},
	"magnet": {
		Group:   "Apps",
		App:     "Magnet",
		Methods: map[string]string{"appstore": ""},
	},
	"mos": {
		Group:   "Apps",
		App:     "Mos",
		Methods: map[string]string{"cask": "brew install --cask mos", "manual": ""},
		Docs:    "https://github.com/Caldis/Mos",
	},
	"balenaetcher": {
		Group:   "Apps",
		App:     "balenaEtcher",
		Methods: map[string]string{"manual": ""},
		Docs:    "https://etcher.balena.io",
	},
	"logi-options-plus": {
		Group:   "Apps",
		App:     "logioptionsplus",
		Methods: map[string]string{"manual": ""},
		Docs:    "https://www.logitech.com/software/logi-options-plus.html",
	},
	"screen-cam": {
		Group: "Apps",
		// Its own installer: the latest release into ~/.local/bin, checked
		// against the release's checksums, a menu entry, and a restart if it
		// was running. It asks before setting up the virtual camera (sudo),
		// reading the terminal itself, so the pipe does not swallow that.
		Only:    []string{"debian"},
		Starts:  true, // a failed download leaves nothing, and the pipe hides it
		Repo:    "gostega/screen-cam",
		Methods: map[string]string{"curlscript": "curl -fsSL https://raw.githubusercontent.com/gostega/screen-cam/main/install.sh | sh"},
		Docs:    "https://github.com/gostega/screen-cam",
	},
	"claude": {
		Group:   "Apps",
		App:     "Claude",
		Methods: map[string]string{"manual": ""},
		Docs:    "https://claude.ai/download",
	},

	// Package managers & bootstrapping
	"homebrew": {
		Group:   "Package managers",
		Bin:     "brew",
		Methods: map[string]string{"curlscript": `/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"`},
		Docs:    "https://brew.sh",
	},
	"fnm": {
		Group:   "Package managers",
		Methods: map[string]string{"brew": "brew install fnm", "curlscript": needUnzip + "curl -fsSL https://fnm.vercel.app/install | bash"},
		Docs:    "https://github.com/Schniz/fnm",
	},
	"mise": {
		Group:   "Package managers",
		Methods: map[string]string{"brew": "brew install mise", "curlscript": "curl https://mise.run | sh"},
		Docs:    "https://mise.jdx.dev",
	},
	"nvm": {
		Group:   "Package managers",
		Methods: map[string]string{"curlscript": "curl -o- https://raw.githubusercontent.com/nvm-sh/nvm/v0.40.3/install.sh | bash"},
		Docs:    "https://github.com/nvm-sh/nvm",
	},

	// CLI tools
	"tailscale": {
		Group: "CLI tools",
		// The Mac cask installs Tailscale.app and puts nothing on PATH; the
		// Linux script installs a binary. Either one counts as installed.
		Bin:     "bash",
		Check:   []string{"bash", "-c", "command -v tailscale >/dev/null || [ -d /Applications/Tailscale.app ]"},
		Methods: map[string]string{"cask": "brew install --cask tailscale-app", "curlscript": "curl -fsSL https://tailscale.com/install.sh | sh"},
		Docs:    "https://tailscale.com/download",
	},
	"awscli": {
		Group: "CLI tools",
		Bin:   "aws",
		// AWS's own installer, into the home directory so it needs no root.
		Methods: map[string]string{
			"brew":       "brew install awscli",
			"curlscript": needUnzip + `d=$(mktemp -d) && curl -fsSL -o "$d/aws.zip" "https://awscli.amazonaws.com/awscli-exe-linux-$(uname -m).zip" && unzip -q "$d/aws.zip" -d "$d" && "$d/aws/install" --install-dir "$HOME/.local/aws-cli" --bin-dir "$HOME/.local/bin" --update; rc=$?; rm -rf "$d"; exit $rc`,
		},
		Docs: "https://aws.amazon.com/cli/",
	},
	"flyctl": {
		Group:   "CLI tools",
		Methods: map[string]string{"brew": "brew install flyctl", "curlscript": "curl -L https://fly.io/install.sh | sh"},
		Docs:    "https://fly.io/docs/flyctl/install/",
	},
	"gh": {
		Group: "CLI tools",
		// GitHub's own apt repository. Debian's gh package is 2.46, which
		// GitHub says is broken by API changes and advises against.
		Methods: map[string]string{
			"brew": "brew install gh",
			"apt": `k=$(mktemp) && curl -fsSL -o "$k" https://cli.github.com/packages/githubcli-archive-keyring.gpg && sudo install -D -m 0644 "$k" /etc/apt/keyrings/githubcli-archive-keyring.gpg && ` +
				`echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/githubcli-archive-keyring.gpg] https://cli.github.com/packages stable main" | sudo tee /etc/apt/sources.list.d/github-cli.list >/dev/null && ` +
				`sudo apt-get update && sudo apt-get install -y gh; rc=$?; rm -f "$k"; exit $rc`,
		},
		Docs: "https://cli.github.com",
	},
	"bw": {
		Group: "CLI tools",
		// Bitwarden's CLI, which jat vault and migrate use. Off a Mac it is the
		// native binary from the cli-v* GitHub releases, through Bitwarden's
		// "latest" link (x86_64 only: that link has no arm64 variant).
		Methods: map[string]string{
			"brew":       "brew install bitwarden-cli",
			"curlscript": `d=$(mktemp -d) && curl -fsSL -o "$d/bw.zip" "https://vault.bitwarden.com/download/?app=cli&platform=$([ "$(uname -s)" = Darwin ] && echo macos || echo linux)" && unzip -o -q "$d/bw.zip" -d "$d" && mkdir -p "$HOME/.local/bin" && install -m 0755 "$d/bw" "$HOME/.local/bin/bw"; rc=$?; rm -rf "$d"; exit $rc`,
		},
		Docs: "https://bitwarden.com/help/cli/",
	},
	"op": {
		Group:   "CLI tools",
		Methods: map[string]string{"cask": "brew install --cask 1password-cli", "apt": "sudo apt-get install -y 1password-cli"},
		Docs:    "https://developer.1password.com/docs/cli",
	},
	"uv": {
		Group:   "CLI tools",
		Methods: map[string]string{"brew": "brew install uv", "curlscript": "curl -LsSf https://astral.sh/uv/install.sh | sh"},
		Docs:    "https://docs.astral.sh/uv/",
	},
	"yq": {
		Group: "CLI tools",
		// The binary from the project's releases. Debian's yq package is a
		// different program with the same name.
		Methods: map[string]string{
			"brew":       "brew install yq",
			"curlscript": `mkdir -p "$HOME/.local/bin" && curl -fsSL -o "$HOME/.local/bin/yq.new" "https://github.com/mikefarah/yq/releases/latest/download/yq_$(uname -s | tr A-Z a-z)_$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')" && chmod 755 "$HOME/.local/bin/yq.new" && mv "$HOME/.local/bin/yq.new" "$HOME/.local/bin/yq"`,
		},
		Docs: "https://github.com/mikefarah/yq",
	},
	"bash": {
		Group: "CLI tools",
		// /bin/bash on macOS is 3.2 forever (GPLv3); "installed" means the bash
		// you get from PATH is 5 or later, which is what Homebrew's provides.
		Check:   []string{"bash", "-c", "(( BASH_VERSINFO[0] >= 5 ))"},
		Methods: map[string]string{"brew": "brew install bash", "apt": "sudo apt-get install -y bash"},
		Docs:    "https://www.gnu.org/software/bash/",
	},
	"nmap": {
		Group:   "CLI tools",
		Methods: map[string]string{"brew": "brew install nmap", "apt": "sudo apt-get install -y nmap"},
		Docs:    "https://nmap.org",
	},
	"tree": {
		Group:   "CLI tools",
		Methods: map[string]string{"brew": "brew install tree", "apt": "sudo apt-get install -y tree"},
	},
	"gnupg": {
		Group:   "CLI tools",
		Bin:     "gpg",
		Methods: map[string]string{"brew": "brew install gnupg", "apt": "sudo apt-get install -y gnupg"},
		Docs:    "https://gnupg.org",
	},
	"act": {
		Group: "CLI tools",
		Methods: map[string]string{
			"brew":       "brew install act",
			"curlscript": `curl -fsSL https://raw.githubusercontent.com/nektos/act/master/install.sh | bash -s -- -b "$HOME/.local/bin"`,
		},
		Docs: "https://github.com/nektos/act",
	},

	// mise-managed runtimes
	"node": {
		Group:   "Runtimes",
		Starts:  true,
		Methods: map[string]string{"fnm": "fnm install --lts && fnm default lts-latest && " + nodeLibs, "mise": "mise use -g node@lts && " + nodeLibs, "brew": "brew install node"},
		Docs:    "https://nodejs.org",
	},
	"pnpm": {
		Group:   "Runtimes",
		Starts:  true,
		Methods: map[string]string{"mise": "mise use -g pnpm@latest && " + nodeLibs, "npm": "npm install -g pnpm"},
		Docs:    "https://pnpm.io",
	},
	"ruby": {
		Group:   "Runtimes",
		Starts:  true,
		Methods: map[string]string{"mise": "mise use -g ruby@3.4"},
		Docs:    "https://www.ruby-lang.org",
	},

	// Other
	"pulumi": {
		Group:   "Other",
		Methods: map[string]string{"curlscript": "curl -fsSL https://get.pulumi.com | sh"},
		Docs:    "https://www.pulumi.com/docs/install/",
	},
	"backlog.md": {
		Group:   "Other",
		Bin:     "backlog",
		Methods: map[string]string{"npm": "npm install -g backlog.md"},
		Docs:    "https://www.npmjs.com/package/backlog.md",
	},
	"oh-my-bash": {
		Group: "Other",
		// It is a directory, not an executable: installed means its install
		// dir exists ($OSH, which its installer defaults to ~/.oh-my-bash).
		Bin:   "bash",
		Check: []string{"bash", "-c", `[ -d "${OSH:-$HOME/.oh-my-bash}" ]`},
		// "bash" fills $0 for bash -c; --unattended stops the installer
		// exec-ing a new interactive bash, which would hold jat's terminal.
		Methods: map[string]string{"curlscript": `bash -c "$(curl -fsSL https://raw.githubusercontent.com/ohmybash/oh-my-bash/master/tools/install.sh)" bash --unattended`},
		Docs:    "https://github.com/ohmybash/oh-my-bash",
	},
	"mac-like-window-management": {
		Group: "Other",
		// A Cinnamon extension: Alt+Tab between apps, Alt+` straight to the
		// app's next window. Only a Cinnamon desktop can have it, so the
		// cinnamon binary gates it; installed means it is in the enabled list.
		Only:    []string{"debian"},
		Bin:     "cinnamon",
		Check:   []string{"bash", "-c", `gsettings get org.cinnamon enabled-extensions 2>/dev/null | grep -q "'mac-switching@gostega'"`},
		Methods: map[string]string{"curlscript": "curl -fsSL https://raw.githubusercontent.com/gostega/cinnamon-macos/main/install.sh | bash -s -- switching"},
		Docs:    "https://github.com/gostega/cinnamon-macos",
	},
	"mac-like-text-keys": {
		Group: "Other",
		// A Cinnamon extension from the same repo, separate from the
		// switching one so either can be had alone: Alt+Backspace deletes to
		// the start of the line in any app, like Cmd+Backspace.
		Only:    []string{"debian"},
		Bin:     "cinnamon",
		Check:   []string{"bash", "-c", `gsettings get org.cinnamon enabled-extensions 2>/dev/null | grep -q "'mac-text-keys@gostega'"`},
		Methods: map[string]string{"curlscript": "curl -fsSL https://raw.githubusercontent.com/gostega/cinnamon-macos/main/install.sh | bash -s -- text-keys"},
		Docs:    "https://github.com/gostega/cinnamon-macos",
	},
}
