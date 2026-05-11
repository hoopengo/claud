# claud*

**Temporary environment switcher for Claude CLI.**  
Run `claude` with different API configurations without polluting your shell environment.

`claud` stores configuration profiles as `.env` files and loads them **only for the duration of the session**. Once you exit `claude`, your original environment is untouched.

## Features

- 🔀 **Multiple profiles** – keep settings for different endpoints (agentrouter, omniroute, etc.)
- 🛡️ **Shell isolation** – variables are set only for the child `claude` process
- 📋 **User friendly** – interactive menus, fuzzy suggestions, and readline input (arrow keys, history, Ctrl+A/E)
- ✏️ **Edit, view, delete** profiles directly from the CLI
- 🔒 **Secret masking** – tokens and keys are partially hidden in listings
- 🐚 **Shell completion** – built‑in support for bash, zsh, and fish
- 🧩 **Zero external dependencies** (except the `readline` library)

## Installation

### Via Go

```bash
go install github.com/hoopengo/claud@latest
```

Make sure `$GOPATH/bin` (usually `~/go/bin`) is in your `PATH`.

### Manual build

```bash
git clone https://github.com/hoopengo/claud.git
cd claud
CGO_ENABLED=1 go build -o claud .
# or on macOS ≥ 26: go build -ldflags '-linkmode=external' -o claud .
sudo cp claud /usr/local/bin/
```

## Quick start

1. **Add a profile**
   ```bash
   claud add agentrouter
   ```
   You'll be prompted for `ANTHROPIC_BASE_URL`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_API_KEY`, `ANTHROPIC_MODEL`.  
   Press Enter to skip a variable, or add extra ones in `KEY=VALUE` format.

2. **Run claude with that profile**
   ```bash
   claud agentrouter
   ```

3. **List all profiles**
   ```bash
   claud list
   claud list -v   # verbose: show all keys (secrets masked)
   ```

## Usage

```
claud [config] [args...]       Run claude with config
claud add [name]               Create a new config interactively
claud edit <name>              Edit config in external editor
claud view <name>              Print config contents
claud delete <name>            Delete a config
claud list [-v] [-q]          List available configs
claud completion <shell>       Print shell completion script
claud --help                   Show help
```

### Examples

```bash
claud my-project -p "Hello, world"
claud add work
claud edit work
claud view agentrouter
claud delete old-config
claud list -q
source <(claud completion bash)
```

## Configuration directory

Profiles are stored as `.env` files in `~/.config/claud/` by default.  
Override with the `CLAUDE_CONFIG_DIR` environment variable.

Each file is a simple `KEY=VALUE` pair per line. Quotes are optional (but used automatically for values containing spaces or special characters).

## Environment variables

| Variable | Description |
|----------|-------------|
| `CLAUDE_CONFIG_DIR` | Directory where `.env` profiles are stored (default: `~/.config/claud`) |
| `CLAUDE_CMD` | Command to invoke Claude (default: `claude`) |
| `EDITOR` | Editor to use with `claud edit` (default: `vi`) |

## Shell completion

Add real‑time tab completion for `claud` commands and config names.

### bash

```bash
source <(claud completion bash)
```

To make it permanent, add that line to `~/.bashrc`.

### zsh

```bash
source <(claud completion zsh)
```

Add it to `~/.zshrc` for permanent effect.

### fish

```bash
claud completion fish | source
```

## Why another tool?

- You have several Anthropic accounts (personal, work, client projects)
- You use different proxy servers or endpoints
- You want to **never** accidentally leak tokens into your shell history

`claud` solves this cleanly – one command, one config, temporary environment.

## License

MIT – do whatever you want, just keep the copyright notice.