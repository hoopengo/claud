package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/chzyer/readline"
)

const help = `claud – run claude with a temporary env configuration

Usage:
  claud [config] [args...]       Run claude with config
  claud add [name]               Create a new config interactively
  claud edit <name>              Edit config in external editor
  claud view <name>              Print config contents
  claud delete <name>            Delete a config
  claud list [-v] [-q]          List available configs
  claud completion <shell>       Print shell completion script
  claud --help                   Show this message

Configurations are stored as .env files in $CLAUDE_CONFIG_DIR
(default: ~/.config/claud).  Claude binary: $CLAUDE_CMD (default: claude).

Examples:
  claud agentrouter
  claud omniroute -p "Hello"
  claud add work
  claud edit work
  claud list -v
  source <(claud completion bash)
`

var anthropicVars = []string{
	"ANTHROPIC_BASE_URL",
	"ANTHROPIC_AUTH_TOKEN",
	"ANTHROPIC_API_KEY",
	"ANTHROPIC_MODEL",
}

var rl *readline.Instance

func main() {
	args := os.Args[1:]
	if containsHelp(args) {
		fmt.Print(help)
		os.Exit(0)
	}
	if len(args) == 0 {
		runInteractive()
		return
	}

	switch args[0] {
	case "add":
		name := ""
		if len(args) > 1 {
			name = args[1]
		}
		addConfig(name)
	case "edit":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: claud edit <name>")
			fmt.Println("\nAvailable configs:")
			printConfigNames()
			os.Exit(1)
		}
		editConfig(args[1])
	case "view":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: claud view <name>")
			fmt.Println("\nAvailable configs:")
			printConfigNames()
			os.Exit(1)
		}
		viewConfig(args[1])
	case "delete":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: claud delete <name>")
			fmt.Println("\nAvailable configs:")
			printConfigNames()
			os.Exit(1)
		}
		deleteConfig(args[1])
	case "list":
		cmdList(args[1:])
	case "completion":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: claud completion <bash|zsh|fish>")
			os.Exit(1)
		}
		printCompletion(args[1])
	default:
		runClaude(args[0], args[1:])
	}
}

func configDir() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "claud")
}

func configPath(name string) string {
	return filepath.Join(configDir(), name+".env")
}

func loadEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		k, v, ok := parseLine(line)
		if ok {
			os.Setenv(k, v)
		}
	}
	return sc.Err()
}

func parseLine(s string) (key, value string, ok bool) {
	before, after, found := strings.Cut(s, "=")
	if !found {
		return "", "", false
	}
	k := strings.TrimSpace(before)
	v := strings.TrimSpace(after)
	if v == "" {
		return k, v, true
	}
	if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
		v = v[1 : len(v)-1]
	}
	return k, v, true
}

func saveEnv(path string, vars map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	for k, v := range vars {
		fmt.Fprintf(f, "%s=%s\n", k, quote(v))
	}
	return nil
}

func quote(v string) string {
	if strings.ContainsAny(v, " \t#=\"'") {
		return `"` + strings.ReplaceAll(v, `"`, `\"`) + `"`
	}
	return v
}

func runInteractive() {
	configs, err := listConfigs()
	if err != nil || len(configs) == 0 {
		fmt.Fprintln(os.Stderr, "No configurations found. Use 'claud add' to create one.")
		os.Exit(1)
	}
	for {
		fmt.Println("\nAvailable configurations:")
		for i, c := range configs {
			fmt.Printf("  %d) %s\n", i+1, c)
		}
		fmt.Println("  a) add new config")
		fmt.Println("  q) quit")

		choice := prompt("Choose: ")
		choice = strings.ToLower(strings.TrimSpace(choice))
		switch choice {
		case "q":
			os.Exit(0)
		case "a":
			addConfig("")
			configs, _ = listConfigs()
			continue
		}
		var idx int
		if _, err := fmt.Sscanf(choice, "%d", &idx); err != nil || idx < 1 || idx > len(configs) {
			fmt.Println("Invalid choice")
			continue
		}
		runClaude(configs[idx-1], nil)
		return
	}
}

func listConfigs() ([]string, error) {
	dir := configDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if strings.HasSuffix(n, ".env") {
			out = append(out, strings.TrimSuffix(n, ".env"))
		}
	}
	sort.Strings(out)
	return out, nil
}

func loadConfigMap(name string) (map[string]string, error) {
	f, err := os.Open(configPath(name))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	vars := make(map[string]string)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		k, v, ok := parseLine(line)
		if ok {
			vars[k] = v
		}
	}
	return vars, sc.Err()
}

func addConfig(name string) {
	if name == "" {
		name = prompt("Configuration name: ")
		if name == "" {
			fmt.Fprintln(os.Stderr, "Name required")
			os.Exit(1)
		}
	}
	path := configPath(name)
	if _, err := os.Stat(path); err == nil {
		answer := prompt("Config exists. Overwrite? (y/N): ")
		if strings.ToLower(answer) != "y" && strings.ToLower(answer) != "yes" {
			fmt.Println("Aborted.")
			return
		}
	}
	vars := make(map[string]string)
	fmt.Println("Enter values (leave empty to skip):")
	for _, k := range anthropicVars {
		if v := prompt(k + ": "); v != "" {
			vars[k] = v
		}
	}
	fmt.Println("Additional variables (KEY=VALUE, empty to finish):")
	for {
		line := prompt("> ")
		if line == "" {
			break
		}
		k, v, ok := parseLine(line)
		if !ok {
			fmt.Println("Use KEY=VALUE format")
			continue
		}
		vars[k] = v
	}
	if len(vars) == 0 {
		fmt.Fprintln(os.Stderr, "No variables, aborting")
		os.Exit(1)
	}
	if err := saveEnv(path, vars); err != nil {
		fmt.Fprintf(os.Stderr, "Error saving config: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Saved %s\n", path)
}

func runClaude(configName string, args []string) {
	p := configPath(configName)
	if _, err := os.Stat(p); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Config %q not found.\n", configName)
		suggestSimilar(configName)
		os.Exit(1)
	}
	if err := loadEnv(p); err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}
	if os.Getenv("ANTHROPIC_API_KEY") == "" && os.Getenv("ANTHROPIC_AUTH_TOKEN") == "" {
		fmt.Fprintln(os.Stderr, "Warning: Neither ANTHROPIC_API_KEY nor ANTHROPIC_AUTH_TOKEN is set. Claude may not work.")
	}
	cmdName := os.Getenv("CLAUDE_CMD")
	if cmdName == "" {
		cmdName = "claude"
	}
	cmd := exec.Command(cmdName, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if ex, ok := err.(*exec.ExitError); ok {
			os.Exit(ex.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "claude error: %v\n", err)
		os.Exit(1)
	}
}

func editConfig(name string) {
	p := configPath(name)
	if _, err := os.Stat(p); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Config %q does not exist.\n", name)
		suggestSimilar(name)
		os.Exit(1)
	}
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}
	cmd := exec.Command(editor, p)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Editor error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Config %q updated.\n", name)
}

func viewConfig(name string) {
	p := configPath(name)
	data, err := os.ReadFile(p)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Cannot read config %q: %v\n", name, err)
		os.Exit(1)
	}
	fmt.Print(string(data))
}

func deleteConfig(name string) {
	p := configPath(name)
	if _, err := os.Stat(p); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Config %q does not exist.\n", name)
		os.Exit(1)
	}
	confirm := prompt(fmt.Sprintf("Delete config %q? (y/N): ", name))
	if strings.ToLower(confirm) != "y" && strings.ToLower(confirm) != "yes" {
		fmt.Println("Aborted.")
		return
	}
	if err := os.Remove(p); err != nil {
		fmt.Fprintf(os.Stderr, "Error deleting: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Config %q deleted.\n", name)
}

func cmdList(args []string) {
	quiet := false
	verbose := false
	for _, a := range args {
		if a == "-q" {
			quiet = true
		}
		if a == "-v" {
			verbose = true
		}
	}
	configs, err := listConfigs()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error listing configs: %v\n", err)
		os.Exit(1)
	}
	if len(configs) == 0 {
		fmt.Println("No configurations found.")
		return
	}
	if quiet {
		for _, c := range configs {
			fmt.Println(c)
		}
		return
	}
	for _, name := range configs {
		vars, err := loadConfigMap(name)
		if err != nil {
			fmt.Printf("%-20s (error loading)\n", name)
			continue
		}
		model := vars["ANTHROPIC_MODEL"]
		base := vars["ANTHROPIC_BASE_URL"]
		keySet := "no"
		if vars["ANTHROPIC_API_KEY"] != "" || vars["ANTHROPIC_AUTH_TOKEN"] != "" {
			keySet = "yes"
		}
		if verbose {
			fmt.Printf("─── %s ───\n", name)
			for k, v := range vars {
				masked := v
				if strings.Contains(k, "KEY") || strings.Contains(k, "TOKEN") || strings.Contains(k, "SECRET") {
					if len(v) > 8 {
						masked = v[:4] + "..." + v[len(v)-4:]
					} else {
						masked = "***"
					}
				}
				fmt.Printf("  %s=%s\n", k, masked)
			}
			fmt.Println()
		} else {
			fmt.Printf("%-20s  model: %-25s  base: %-40s  auth: %s\n", name, model, base, keySet)
		}
	}
}

func suggestSimilar(name string) {
	configs, err := listConfigs()
	if err != nil || len(configs) == 0 {
		return
	}
	var best string
	bestDist := len(name)
	for _, c := range configs {
		d := levenshtein(name, c)
		if d < bestDist {
			bestDist = d
			best = c
		}
	}
	if best != "" && bestDist <= 3 {
		fmt.Fprintf(os.Stderr, "Did you mean %q?\n", best)
	}
	fmt.Fprintln(os.Stderr, "Available configs:")
	printConfigNames()
}

func levenshtein(a, b string) int {
	la, lb := len(a), len(b)
	d := make([][]int, la+1)
	for i := range d {
		d[i] = make([]int, lb+1)
		d[i][0] = i
	}
	for j := 0; j <= lb; j++ {
		d[0][j] = j
	}
	for i := 1; i <= la; i++ {
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			d[i][j] = min3(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
		}
	}
	return d[la][lb]
}

func min3(a, b, c int) int {
	if a < b {
		if a < c {
			return a
		}
		return c
	}
	if b < c {
		return b
	}
	return c
}

func containsHelp(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

func printConfigNames() {
	configs, _ := listConfigs()
	for _, c := range configs {
		fmt.Println(" ", c)
	}
}

func prompt(text string) string {
	r, err := getReadline()
	if err != nil {
		fmt.Print(text)
		var s string
		fmt.Scanln(&s)
		return s
	}
	r.SetPrompt(text)
	defer r.SetPrompt("")
	line, err := r.Readline()
	if err != nil {
		if err == readline.ErrInterrupt {
			fmt.Println("\nInterrupted")
			os.Exit(1)
		}
		return ""
	}
	return strings.TrimSpace(line)
}

func getReadline() (*readline.Instance, error) {
	if rl != nil {
		return rl, nil
	}
	var err error
	rl, err = readline.New("")
	if err != nil {
		return nil, err
	}
	return rl, nil
}

func printCompletion(shell string) {
	switch shell {
	case "bash":
		fmt.Print(bashCompletion)
	case "zsh":
		fmt.Print(zshCompletion)
	case "fish":
		fmt.Print(fishCompletion)
	default:
		fmt.Fprintf(os.Stderr, "Unknown shell %q. Supported: bash, zsh, fish\n", shell)
		os.Exit(1)
	}
}

const bashCompletion = `# claud bash completion
_claud() {
    local cur prev words cword
    _init_completion || return
    cur="${COMP_WORDS[COMP_CWORD]}"
    prev="${COMP_WORDS[COMP_CWORD-1]}"

    case $prev in
        edit|view|delete)
            COMPREPLY=( $(compgen -W "$(claud list -q 2>/dev/null)" -- "$cur") )
            return
            ;;
    esac

    if [[ $cur == -* ]]; then
        COMPREPLY=( $(compgen -W "--help" -- "$cur") )
        return
    fi

    COMPREPLY=( $(compgen -W "add edit view delete list completion --help" -- "$cur") )

    if [[ ${#COMPREPLY[@]} -eq 0 ]]; then
        COMPREPLY=( $(compgen -W "$(claud list -q 2>/dev/null)" -- "$cur") )
    fi
}
complete -F _claud claud
`

const zshCompletion = `#compdef claud

_claud() {
    local -a commands
    commands=(
        'add:create a new config'
        'edit:edit a config'
        'view:view a config'
        'delete:delete a config'
        'list:list configs'
        'completion:print shell completion'
    )
    _arguments -C \
        '1: :->command' \
        '*::arg:->args'
    case $state in
        command)
            _describe -t commands 'claud command' commands
            local configs
            configs=($(claud list -q 2>/dev/null))
            if (( ${#configs} )); then
                compadd -- $configs
            fi
            ;;
        args)
            case $words[2] in
                edit|view|delete)
                    local configs
                    configs=($(claud list -q 2>/dev/null))
                    if (( ${#configs} )); then
                        compadd -- $configs
                    fi
                    ;;
            esac
            ;;
    esac
}

compdef _claud claud
`

const fishCompletion = `# fish completion for claud
function __claud_configs
    claud list -q 2>/dev/null
end

complete -c claud -f -a '(__claud_configs)'
complete -c claud -f -a 'add' -d 'Create a new config'
complete -c claud -f -a 'edit' -d 'Edit a config' -x -a '(__claud_configs)'
complete -c claud -f -a 'view' -d 'View a config' -x -a '(__claud_configs)'
complete -c claud -f -a 'delete' -d 'Delete a config' -x -a '(__claud_configs)'
complete -c claud -f -a 'list' -d 'List configs'
complete -c claud -f -a 'completion' -d 'Print shell completion'
`
