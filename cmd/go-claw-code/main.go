package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/CandGo/Go-Claw-Code/internal/api"
	"github.com/CandGo/Go-Claw-Code/internal/auth"
	"github.com/CandGo/Go-Claw-Code/internal/commands"
	"github.com/CandGo/Go-Claw-Code/internal/config"
	"github.com/CandGo/Go-Claw-Code/internal/runtime"
	"github.com/CandGo/Go-Claw-Code/internal/tools"
	"github.com/CandGo/Go-Claw-Code/internal/tui"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "go-claw-code:", err)
		os.Exit(1)
	}
}

// Neither the TUI nor one-shot mode can synchronously ask for escalation.
// Keep the runtime's permission checks active and deny such requests.
type denyEscalation struct{}

func (denyEscalation) Decide(*runtime.PermissionRequest) runtime.PermissionPromptDecision {
	return runtime.DecisionDeny
}

func run(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("go-claw-code", flag.ContinueOnError)
	flags.SetOutput(out)
	flags.Usage = func() {
		fmt.Fprintln(out, "Usage: go-claw-code [options] [prompt]\nWithout a prompt, start the interactive terminal UI.")
		flags.PrintDefaults()
	}
	version := flags.Bool("version", false, "print version and exit")
	model := flags.String("model", "", "override the configured model")
	mode := flags.String("permission-mode", os.Getenv("CLAW_PERMISSION_MODE"), "read-only (default), workspace-write or danger-full-access")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *version {
		fmt.Fprintln(out, commands.Version)
		return nil
	}
	switch *mode {
	case "":
		*mode = "read-only"
	case "read-only", "workspace-write", "danger-full-access":
	default:
		return fmt.Errorf("invalid permission mode %q", *mode)
	}
	interactive := flags.NArg() == 0
	if interactive && !auth.IsTerminal() {
		return errors.New("interactive mode requires a terminal; pass a prompt as an argument")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	key, token, err := auth.ResolveAuthWithOAuth()
	if interactive && err != nil {
		if _, err := auth.RunSetupWizard(commands.Version); err != nil {
			return err
		}
		key, token, err = auth.ResolveAuthWithOAuth()
	}
	if err != nil {
		return err
	}
	baseURL := api.BaseURL()
	defaultModel := cfg.Model
	// Only use a saved endpoint with its own key, not an unrelated environment key.
	if os.Getenv("CLAW_API_KEY") == "" && os.Getenv("CLAW_AUTH_TOKEN") == "" && key != "" {
		saved, err := auth.LoadCredentials()
		if err != nil {
			return err
		}
		if saved != nil && saved.APIKey == key {
			if saved.BaseURL != "" && os.Getenv("CLAW_BASE_URL") == "" {
				baseURL = saved.BaseURL
			}
			if saved.Model != "" && os.Getenv("ANTHROPIC_MODEL") == "" {
				defaultModel = saved.Model
			}
		}
	}
	if *model == "" {
		*model = os.Getenv("CLAW_MODEL")
	}
	if *model == "" {
		*model = defaultModel
	}
	name := api.ResolveModelAlias(*model)
	provider := api.NewProvider(name, &api.AuthSource{APIKey: key, BearerToken: token}, baseURL)
	rt := runtime.NewConversationRuntime(provider, tools.NewToolRegistry(), name)
	rt.SetPermissionMode(*mode)
	rt.SetPermissionPrompter(denyEscalation{})
	if interactive {
		commands.SetRuntimeControl(commands.NewRuntimeControlAdapter(rt))
		commands.SetSessionAccessor(rt)
		commands.SetUsageTracker(rt.Usage())
		_, err := tea.NewProgram(tui.NewModel(rt), tea.WithOutput(out)).Run()
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	outputs, _, err := rt.RunTurn(ctx, strings.Join(flags.Args(), " "))
	for _, item := range outputs {
		if item.Type == "text" && item.Text != "" {
			if _, writeErr := fmt.Fprintln(out, item.Text); writeErr != nil {
				return writeErr
			}
		}
	}
	return err
}
