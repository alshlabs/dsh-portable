# DeepSeek Harness (Portable)

The most reliable way to install the DeepSeek Harness (`dsh`).

- Self contained Node.js and pnpm (no conflicts with global node / node version managers / corepack)
- Single binary
- Only official `@deepseek-ai` packages (plus Node.js and pnpm)

## How This Works and Why

This is a single native executable that wraps and manages the Node.js process that runs `dsh`.

On first run, it downloads a dedicated Node.js LTS release and installs `@deepseek-ai/dsh` and `pnpm` from npm into it. It installs to the `$DSH_PORTABLE_HOME` env var, which defaults to `<exe_directory>/dsh_home`. You can change this directory if you want.

`dsh` uses pnpm to install profile plugins (`dsh plugin ...`). The bundled pnpm is used, and its package store, cache and state are kept in `dsh_home` too, as is npm's cache.

Your user config (profiles, credentials) remains under `$HOME/.dsh` (or `$DSH_HOME`), everything else is unchanged.

To uninstall, you simply delete `dsh_home`. Note that the next time you run `dsh`, it will recreate the `dsh_home` directory.

Setup output goes to stderr, so the first start is safe even when an editor launches `dsh acp` and reads its stdout.

### Portable commands

```bash
dsh portable version       # show this launcher's version, the installed dsh version and the latest on npm
dsh portable update        # if npm has a newer dsh, reinstall the latest Node.js LTS, dsh and pnpm
dsh portable update --force  # reinstall even if dsh is up to date (e.g. to pick up a new Node.js LTS)
dsh portable node ...      # run the bundled node
dsh portable npm ...       # run the bundled npm
dsh portable pnpm ...      # run the bundled pnpm
```

Everything else is passed to `dsh` itself (`dsh web`, `dsh acp`, `dsh headless "task"`, `dsh plugin ...`).

### But why?

You normally install `dsh` with `npm install -g`. The issue is, your `node` version may be managed by `n`/`nvm`/`fnm`.

- If you change your `node` versions, `dsh` might disappear.
- `dsh` needs a working `pnpm` on your `PATH`, which a broken corepack or version manager setup can take away.
- You might end up with multiple installations of `dsh` in different global `node_modules`.
- You might have other dependencies rattling around in that global installs directory.
- You might have multiple users sharing the same `dsh` install (common with AI automation frameworks where user permissions matter).

This gives `dsh` its own, dedicated `node` and `pnpm` and keeps everything nice and deterministic.

# Install

You just download the executable and run it. I normally do so under `$HOME/.local/dsh` and create a symlink to `$HOME/.local/bin/dsh`.

```bash
# Linux and MacOS: run the line for your platform, then add the folder to your PATH

# Linux AMD64
mkdir -p "$HOME/.local/dsh" && \
curl -L --url https://github.com/alshlabs/deepseek-harness-portable/releases/latest/download/dsh-linux-amd64.tar.gz | tar -xvzf - -C "$HOME/.local/dsh"

# Linux ARM64
mkdir -p "$HOME/.local/dsh" && \
curl -L --url https://github.com/alshlabs/deepseek-harness-portable/releases/latest/download/dsh-linux-arm64.tar.gz | tar -xvzf - -C "$HOME/.local/dsh"

# MacOS ARM64 (Apple Silicon)
mkdir -p "$HOME/.local/dsh" && \
curl -L --url https://github.com/alshlabs/deepseek-harness-portable/releases/latest/download/dsh-macos-arm64.tar.gz | tar -xvzf - -C "$HOME/.local/dsh"

# MacOS AMD64 (Intel)
mkdir -p "$HOME/.local/dsh" && \
curl -L --url https://github.com/alshlabs/deepseek-harness-portable/releases/latest/download/dsh-macos-amd64.tar.gz | tar -xvzf - -C "$HOME/.local/dsh"

# Add it to your PATH (add this line to your ~/.bashrc or ~/.zshrc to keep it in new terminals)
export PATH="$HOME/.local/dsh:$PATH"

# Or add it via symlink to your local bins (you might need to add it to your PATH)
ln -s "$HOME/.local/dsh/dsh" "$HOME/.local/bin/dsh"

# Run it
dsh web

# Upgrade it
dsh portable update
```

# Install (Windows)

```powershell
# Windows (modern windows comes with "curl" and "tar")
$dir = "$HOME\.local\dsh"
New-Item -ItemType Directory -Force $dir | Out-Null

# Windows AMD64
curl.exe -L -o "$env:TEMP\dsh.tar.gz" https://github.com/alshlabs/deepseek-harness-portable/releases/latest/download/dsh-windows-amd64.tar.gz

# Windows ARM64
curl.exe -L -o "$env:TEMP\dsh.tar.gz" https://github.com/alshlabs/deepseek-harness-portable/releases/latest/download/dsh-windows-arm64.tar.gz

tar -xvzf "$env:TEMP\dsh.tar.gz" -C $dir
Remove-Item "$env:TEMP\dsh.tar.gz"

# Add it to your PATH (for this terminal, and for new terminals)
$env:Path += ";$dir"
$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (";$userPath;" -notlike "*;$dir;*") { [Environment]::SetEnvironmentVariable("Path", "$userPath;$dir", "User") }

# Run it
dsh web

# Upgrade it
dsh portable update
```

# Uninstall

Everything is installed in `$HOME/.local/dsh` (other than user config).

Uninstalling requires simply deleting the folder, and removing it from your `PATH`.

```bash
# Linux and MacOS
rm -rf "$HOME/.local/dsh"

# Windows (PowerShell)
Remove-Item -Recurse -Force "$HOME\.local\dsh"
```

# Install (Multi-User)

You may have multiple users on your system and want them to have access to the same `dsh` instance.


```bash
# Linux AMD64
sudo mkdir -p "/usr/local/dsh" && \
curl -L --url https://github.com/alshlabs/deepseek-harness-portable/releases/latest/download/dsh-linux-amd64.tar.gz | sudo tar -xvzf - -C "/usr/local/dsh" && \
sudo ln -sf "/usr/local/dsh/dsh" "/usr/local/bin/dsh"

# Linux ARM64
sudo mkdir -p "/usr/local/dsh" && \
curl -L --url https://github.com/alshlabs/deepseek-harness-portable/releases/latest/download/dsh-linux-arm64.tar.gz | sudo tar -xvzf - -C "/usr/local/dsh" && \
sudo ln -sf "/usr/local/dsh/dsh" "/usr/local/bin/dsh"

# MacOS ARM64 (Apple Silicon)
sudo mkdir -p "/usr/local/bin" && \
sudo mkdir -p "/usr/local/dsh" && \
curl -L --url https://github.com/alshlabs/deepseek-harness-portable/releases/latest/download/dsh-macos-arm64.tar.gz | sudo tar -xvzf - -C "/usr/local/dsh" && \
sudo ln -sf "/usr/local/dsh/dsh" "/usr/local/bin/dsh"

# MacOS AMD64 (Intel)
sudo mkdir -p "/usr/local/bin" && \
sudo mkdir -p "/usr/local/dsh" && \
curl -L --url https://github.com/alshlabs/deepseek-harness-portable/releases/latest/download/dsh-macos-amd64.tar.gz | sudo tar -xvzf - -C "/usr/local/dsh" && \
sudo ln -sf "/usr/local/dsh/dsh" "/usr/local/bin/dsh"

# Set up Node.js, dsh and pnpm in /usr/local/dsh/dsh_home (the first start must run as root, as users can't write there)
sudo dsh --version

# Run it (any user)
dsh web

# Upgrade it (as root)
sudo dsh portable update
```
