package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/N1N4U/AIDE/internal/codespace"
	"github.com/N1N4U/AIDE/internal/contextgit"
	"github.com/N1N4U/AIDE/internal/lean"
	"github.com/N1N4U/AIDE/internal/mcp"
	"github.com/N1N4U/AIDE/internal/rules"
)

var version = "0.1.0-dev"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "version", "-v", "--version":
		fmt.Println("aide", version)
	case "init":
		err = cmdInit(args)
	case "relocate":
		err = cmdRelocate(args)
	case "list":
		err = cmdList()
	case "status":
		err = cmdStatus(args)
	case "checkpoint":
		err = cmdCheckpoint(args)
	case "index":
		err = cmdIndex(args)
	case "snapshot":
		err = cmdSnapshot(args)
	case "rules":
		err = cmdRules(args)
	case "node":
		err = cmdNode(args)
	case "mcp":
		err = cmdMCP(args)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`AIDE — Agentic IDE Context Git & MCP Engine (Phase 1)

Commands:
  init       [-dir .] [-name NAME]        Initialize a relocatable codespace
  relocate   [-dir .]                     Re-register a moved codespace by UUID
  list                                    List registered codespaces
  status     [-dir .]                     Show drift, nodes, and rules summary
  index      [-dir .]                     Auto-index Context Git graph nodes & edges
  checkpoint [-dir .] [-m MSG] [-verify a,b]  Record a Context Git checkpoint
  snapshot   [-dir .] [-stage STAGE]      Build .ai/snapshot.md and index.toon
  rules      [-dir .]                     Print effective merged rules
  node       add|get|list ...             Manage Context Graph nodes
  mcp        [-dir .]                     Run MCP server over stdio
  version                                 Print version
`)
}

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	dir := fs.String("dir", ".", "codespace directory")
	name := fs.String("name", "", "codespace display name")
	if err := fs.Parse(args); err != nil {
		return err
	}
	reg, err := codespace.OpenRegistry("")
	if err != nil {
		return err
	}
	defer reg.Close()
	meta, err := codespace.Init(*dir, *name, reg)
	if err != nil {
		return err
	}
	// Match desktop InitCodespace: baseline checkpoint, auto-index, snapshot, and default thread.
	if _, statErr := os.Stat(*dir + "/.ai/checkpoints/files.json"); os.IsNotExist(statErr) {
		if _, err := contextgit.Checkpoint(*dir, "initial baseline", nil); err != nil {
			return fmt.Errorf("initial baseline checkpoint failed: %w", err)
		}
	}
	nodes, err := contextgit.ListNodes(*dir)
	if err != nil {
		return fmt.Errorf("list nodes failed: %w", err)
	}
	if len(nodes) == 0 {
		if _, err := contextgit.AutoIndex(*dir); err != nil {
			return fmt.Errorf("auto-index failed: %w", err)
		}
		nodes, err = contextgit.ListNodes(*dir)
		if err != nil {
			return fmt.Errorf("list nodes failed: %w", err)
		}
		if _, err := lean.WriteIndexAndNodes(*dir, nodes); err != nil {
			return fmt.Errorf("write index.toon failed: %w", err)
		}
	}
	if _, statErr := os.Stat(*dir + "/.ai/snapshot.md"); os.IsNotExist(statErr) {
		eff, err := rules.Load(*dir)
		if err != nil {
			return fmt.Errorf("load rules failed: %w", err)
		}
		if _, err := lean.BuildSnapshot(*dir, meta, eff.Body, "", nodes); err != nil {
			return fmt.Errorf("build snapshot failed: %w", err)
		}
	}
	if threads, err := contextgit.ListThreads(*dir); err == nil && len(threads) == 0 {
		if _, err := contextgit.CreateThread(*dir, "default", "New Thread", nil); err != nil {
			return fmt.Errorf("create default thread failed: %w", err)
		}
	}
	return printJSON(meta)
}

func cmdIndex(args []string) error {
	fs := flag.NewFlagSet("index", flag.ContinueOnError)
	dir := fs.String("dir", ".", "codespace directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rep, err := contextgit.AutoIndex(*dir)
	if err != nil {
		return err
	}
	nodes, _ := contextgit.ListNodes(*dir)
	_, _ = lean.WriteIndexAndNodes(*dir, nodes)
	if meta, merr := codespace.ReadMeta(*dir); merr == nil {
		eff, _ := rules.Load(*dir)
		_, _ = lean.BuildSnapshot(*dir, meta, eff.Body, "", nodes)
	}
	return printJSON(rep)
}

func cmdRelocate(args []string) error {
	fs := flag.NewFlagSet("relocate", flag.ContinueOnError)
	dir := fs.String("dir", ".", "new codespace directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	reg, err := codespace.OpenRegistry("")
	if err != nil {
		return err
	}
	defer reg.Close()
	meta, err := codespace.Relocate(*dir, reg)
	if err != nil {
		return err
	}
	return printJSON(meta)
}

func cmdList() error {
	reg, err := codespace.OpenRegistry("")
	if err != nil {
		return err
	}
	defer reg.Close()
	entries, err := reg.List()
	if err != nil {
		return err
	}
	return printJSON(entries)
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	dir := fs.String("dir", ".", "codespace directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	meta, err := codespace.ReadMeta(*dir)
	if err != nil {
		return err
	}
	_ = codespace.EnsureAgentsStub(*dir, meta.Name)
	drift, err := contextgit.DetectDrift(*dir)
	if err != nil {
		return err
	}
	nodes, err := contextgit.ListNodes(*dir)
	if err != nil {
		return err
	}
	eff, err := rules.Load(*dir)
	if err != nil {
		return err
	}
	return printJSON(map[string]any{
		"codespace": meta,
		"drift":     drift,
		"nodes":     len(nodes),
		"index":     lean.EncodeIndexTOON(nodes),
		"workflow":  eff.Workflow,
		"strict":    eff.Strict,
	})
}

func cmdCheckpoint(args []string) error {
	fs := flag.NewFlagSet("checkpoint", flag.ContinueOnError)
	dir := fs.String("dir", ".", "codespace directory")
	msg := fs.String("m", "", "checkpoint message")
	verify := fs.String("verify", "", "comma-separated node IDs to mark fresh")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var verified []string
	if strings.TrimSpace(*verify) != "" {
		for _, part := range strings.Split(*verify, ",") {
			if s := strings.TrimSpace(part); s != "" {
				verified = append(verified, s)
			}
		}
	}
	cp, err := contextgit.Checkpoint(*dir, *msg, verified)
	if err != nil {
		return err
	}
	nodes, _ := contextgit.ListNodes(*dir)
	_, _ = lean.WriteIndexAndNodes(*dir, nodes)
	if meta, merr := codespace.ReadMeta(*dir); merr == nil {
		eff, _ := rules.Load(*dir)
		_, _ = lean.BuildSnapshot(*dir, meta, eff.Body, "", nodes)
	}
	return printJSON(cp)
}

func cmdSnapshot(args []string) error {
	fs := flag.NewFlagSet("snapshot", flag.ContinueOnError)
	dir := fs.String("dir", ".", "codespace directory")
	stage := fs.String("stage", "", "active workflow stage")
	if err := fs.Parse(args); err != nil {
		return err
	}
	meta, err := codespace.ReadMeta(*dir)
	if err != nil {
		return err
	}
	_ = codespace.EnsureAgentsStub(*dir, meta.Name)
	nodes, err := contextgit.ListNodes(*dir)
	if err != nil {
		return err
	}
	eff, err := rules.Load(*dir)
	if err != nil {
		return err
	}
	snap, err := lean.BuildSnapshot(*dir, meta, eff.Body, *stage, nodes)
	if err != nil {
		return err
	}
	fmt.Print(snap)
	return nil
}

func cmdRules(args []string) error {
	fs := flag.NewFlagSet("rules", flag.ContinueOnError)
	dir := fs.String("dir", ".", "codespace directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	eff, err := rules.Load(*dir)
	if err != nil {
		return err
	}
	return printJSON(eff)
}

func cmdNode(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: aide node add|get|list ...")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		fs := flag.NewFlagSet("node list", flag.ContinueOnError)
		dir := fs.String("dir", ".", "codespace directory")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		nodes, err := contextgit.ListNodes(*dir)
		if err != nil {
			return err
		}
		fmt.Print(lean.EncodeIndexTOON(nodes))
		return nil
	case "get":
		fs := flag.NewFlagSet("node get", flag.ContinueOnError)
		dir := fs.String("dir", ".", "codespace directory")
		id := fs.String("id", "", "node id")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		n, err := contextgit.GetNode(*dir, *id)
		if err != nil {
			return err
		}
		return printJSON(n)
	case "add":
		fs := flag.NewFlagSet("node add", flag.ContinueOnError)
		dir := fs.String("dir", ".", "codespace directory")
		id := fs.String("id", "", "node id")
		files := fs.String("files", "", "comma-separated relative paths")
		deps := fs.String("deps", "", "comma-separated dependent node IDs")
		body := fs.String("body", "", "concise markdown summary")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		var fileList, depList []string
		for _, s := range strings.Split(*files, ",") {
			if t := strings.TrimSpace(s); t != "" {
				fileList = append(fileList, t)
			}
		}
		for _, s := range strings.Split(*deps, ",") {
			if t := strings.TrimSpace(s); t != "" {
				depList = append(depList, t)
			}
		}
		n := contextgit.Node{
			NodeFrontmatter: contextgit.NodeFrontmatter{
				ID:             *id,
				Status:         contextgit.NodeFresh,
				VerifiedGitSHA: contextgit.GitHEAD(*dir),
				Files:          fileList,
				EdgesOut:       depList,
			},
			Body: *body,
		}
		if err := contextgit.SaveNode(*dir, n); err != nil {
			return err
		}
		nodes, _ := contextgit.ListNodes(*dir)
		_, _ = lean.WriteIndexAndNodes(*dir, nodes)
		return printJSON(n)
	default:
		return fmt.Errorf("unknown node subcommand: %s", sub)
	}
}

func cmdMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	dir := fs.String("dir", ".", "codespace directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	srv := mcp.NewServer(*dir, version)
	return srv.Serve(os.Stdin, os.Stdout)
}

func printJSON(v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}
