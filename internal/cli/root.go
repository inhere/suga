// Package cli defines the suga command tree; cmd/suga only assembles and runs it.
package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/gookit/goutil/cflag"
	"github.com/gookit/goutil/cflag/capp"
	"github.com/inhere/suga/internal/wiring"
)

// Build carries the binary's version metadata injected by cmd/suga.
type Build struct {
	// Version is the semantic version shown by the root app.
	Version string
	// VersionLine is the full "suga <version> (<commit>)" line printed by
	// `suga version` and --version.
	VersionLine string
}

// New builds the root command with all subcommands registered.
func New(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, build Build) *capp.App {
	var showVersion bool
	wiring.SetBuildVersion(build.Version) // shown by the manifest
	root := capp.NewApp()
	root.Name = "suga"
	root.Desc = "Personal agent with CLI and ACP interfaces"
	root.Version = build.Version
	root.SetOutput(stdout)
	root.BoolVar(&showVersion, "version", false, "show version then exit;false;V")
	root.LongHelp = `<ylw>Options for chat</>:
  --resume, -r <session>              Resume a chat session
  --model, -m <model_id>              Custom a model for the chat

<info>Examples</>:
  suga                                 Start interactive chat
  suga --resume <session>              Resume a chat (chat options work without "chat")
  suga run --prompt "hello"            Run one turn
  suga config get model                Show the effective model and source
  suga models --json                   List configured models offline
  suga session undo <session> --list   List file checkpoints
  suga inspect trace <session> --json  Show the event timeline of a session
  suga inspect timeline <session>      Show the key moments of a session
  suga data gc --older-than 30d        Remove idle sessions (dry run)

<info>ENV for run/chat</>:
  SUGA_MAX_STEPS=number
  SUGA_ADD_DIRS=dirpath1,dirpath2:rw
  // more see suga <ylw>run --help</>
`

	// 绑定 chat/run 的公共参数到 app

	root.AfterFlagParse = func(c *cflag.CFlags) bool {
		if showVersion {
			fmt.Fprintln(c.Output(), build.VersionLine)
			return false
		}
		return true
	}

	root.Add(
		NewPersonalCommand(ctx, "chat", stdin, stdout, stderr),
		NewPersonalCommand(ctx, "run", stdin, stdout, stderr),
		newSendCommand(stdin, stderr),
		newPSCommand(stdout, stderr),
		newSessionCommand(ctx, stdin, stdout, stderr),
		newConfigCommand(stdin, stdout, stderr),
		newModelsCommand(stdout, stderr),
		newAgentCommand(stdout, stderr),
		newInitCommand(stdout, stderr),
		newVersionCommand(stdout, stderr, build),
		newACPCommand(ctx, stdin, stdout, stderr),
		newInspectCommand(ctx, stdout, stderr, build.Version),
		newWebCommand(ctx, stdout, stderr, build),
		newMemoryCommand(ctx, stdout, stderr),
		newDataCommand(ctx, stdin, stdout, stderr, build.Version),
		newDecideCommand(ctx, stdin, stdout, stderr),
	)
	return root
}

// newInspectCommand builds the `inspect` group: the session diagnosis commands
// (trace, stats, export, manifest) that used to sit at the top level. The group
// only holds subcommands, the leaves keep their own flags.
func newInspectCommand(ctx context.Context, stdout, stderr io.Writer, version string) *capp.Cmd {
	inspect := capp.NewCmd("inspect", "Inspect sessions: trace / stats / export / manifest / rules / timeline")
	inspect.SetOutput(stderr)
	inspect.Add(
		newTraceCommand(ctx, stdout, stderr, version),
		newStatsCommand(ctx, stdout, stderr),
		newExportCommand(ctx, stdout, stderr),
		newManifestCommand(ctx, stdout, stderr),
		newInspectRulesCommand(ctx, stdout, stderr),
		newTimelineCommand(ctx, stdout, stderr),
	)
	return inspect
}

// newSessionCommand builds the `session` group: the session commands that used
// to sit at the top level (list, compact, undo). Like the other groups it only
// holds subcommands, so `suga session` alone prints its help; the leaves keep
// their own flags, arguments and output.
func newSessionCommand(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer) *capp.Cmd {
	session := capp.NewCmd("session", "Manage sessions: list / compact / undo / pin")
	session.Aliases = []string{"sess"}
	session.SetOutput(stderr)
	session.Add(
		newSessionListCommand(ctx, stdout, stderr),
		newCompactCommand(ctx, stdout, stderr),
		newUndoCommand(ctx, stdin, stdout, stderr),
		newSessionPinCommand(ctx, stdout, stderr),
		newSessionUnpinCommand(ctx, stdout, stderr),
	)
	return session
}

// newDataCommand builds the `data` group: the data maintenance commands (gc,
// bodies, vacuum, compress-spill, backup, restore) that used to sit at the top
// level or as switches of `gc`, plus the read-only `usage` report.
func newDataCommand(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, version string) *capp.Cmd {
	data := capp.NewCmd("data", "Maintain local data: usage / gc / bodies / vacuum / compress-spill / backup / restore")
	data.SetOutput(stderr)
	data.Add(
		newDataGCCommand(ctx, stdout, stderr),
		newToolBodiesCommand(ctx, stdout, stderr),
		newVacuumCommand(ctx, stdout, stderr),
		newCompressSpillCommand(ctx, stdout, stderr),
		newDataUsageCommand(ctx, stdout, stderr),
		newBackupCommand(ctx, stdout, stderr, version),
		newRestoreCommand(ctx, stdin, stdout, stderr, version),
	)
	return data
}
