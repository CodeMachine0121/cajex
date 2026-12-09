package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os/signal"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

const mcpUsage = "usage: cajex mcp [--home <folder>]\n"

// nopWriteCloser lets the process's output be handed to the MCP transport without closing it.
type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// runMcp runs the agent bridge: an MCP tool server on stdin and stdout that acts as the agent holding the Agent
// Token, until the agent closes stdin or the program is asked to stop. It returns the exit code.
func runMcp(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex mcp", flag.ContinueOnError)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	positionals, err := parseInterspersed(flags, args)
	if err != nil || len(positionals) != 0 {
		_, _ = io.WriteString(stderr, mcpUsage)
		return 2
	}
	session := newOrchestratorSession(*chosenHome)
	if session.token == "" {
		_, _ = fmt.Fprintf(stderr, "cajex mcp: %s is not set\n", agent.EnvironmentToken)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	transport := &mcp.IOTransport{Reader: io.NopCloser(stdin), Writer: nopWriteCloser{stdout}}
	err = orchestrator.NewToolServer(session.client, session.token, version).Run(ctx, transport)
	if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, io.EOF) {
		_, _ = fmt.Fprintf(stderr, "cajex mcp: %v\n", err)
		return 1
	}
	return 0
}
