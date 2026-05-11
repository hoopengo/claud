package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const help = `claud – run claude with a temporary env configuration

Usage:
  claud [config] [args...]   run claude with config's environment
  claud add [name]           add or update a configuration interactively
  claud --help               show this message

Configurations are stored as .env files in $CLAUDE_CONFIG_DIR
(default: ~/.config/claud). The claude binary is read from $CLAUDE_CMD
(default: claude).

Examples:
  claud agentrouter
  claud omniroute -p "Hello world"
  claud add
  claud add work
`

func main() {
	args := os.Args[1:]
	if containsHelp(args) {
		fmt.Print(help)
		return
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
	default:
		runClaude(args[0], args[1:])
	}
}

// --------------- config paths ---------------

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

// --------------- env file I/O ---------------

// loadEnv sets environment variables from a .env file.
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
	// strip optional quotes
	if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
		v = v[1 : len(v)-1]
	}
	return k, v, true
}

// saveEnv writes a .env file with the given map.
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

// quote adds quotes if the value contains spaces or special chars.
func quote(v string) string {
	if strings.ContainsAny(v, " \t#=\"'") {
		return `"` + strings.ReplaceAll(v, `"`, `\"`) + `"`
	}
	return v
}

// --------------- interactive selection ---------------

func runInteractive() {
	configs, err := listConfigs()
	if err != nil || len(configs) == 0 {
		fmt.Fprintln(os.Stderr, "No configurations found. Use 'claud add' to create one.")
		os.Exit(1)
	}
	fmt.Println("Available configurations:")
	for i, c := range configs {
		fmt.Printf("%d) %s\n", i+1, c)
	}
	for {
		choice := prompt("Select number (or q to quit): ")
		if strings.ToLower(choice) == "q" {
			os.Exit(0)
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
	return out, nil
}

// --------------- running claude ---------------

func runClaude(configName string, args []string) {
	p := configPath(configName)
	if _, err := os.Stat(p); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Config %q not found (%s)\n", configName, p)
		os.Exit(1)
	}
	if err := loadEnv(p); err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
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

// --------------- interactive add ---------------

var anthropicVars = []string{
	"ANTHROPIC_BASE_URL",
	"ANTHROPIC_AUTH_TOKEN",
	"ANTHROPIC_API_KEY",
	"ANTHROPIC_MODEL",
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

// --------------- helpers ---------------

func prompt(text string) string {
	fmt.Print(text)
	reader := bufio.NewReader(os.Stdin)
	s, _ := reader.ReadString('\n')
	return strings.TrimSpace(s)
}

func containsHelp(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}