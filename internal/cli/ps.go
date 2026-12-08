package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/gookit/goutil/cflag/capp"
	appconfig "github.com/inhere/suga/internal/config"
	personalprocess "github.com/inhere/suga/internal/personal/process"
)

func newPSCommand(stdout, stderr io.Writer) *capp.Cmd {
	var psJSON bool
	ps := capp.NewCmd("ps", "List local Suga chat processes", func(c *capp.Cmd) error {
		if len(c.RemainArgs()) != 0 {
			return fmt.Errorf("suga ps does not accept arguments")
		}
		root, err := localProcessRoot()
		if err != nil {
			return err
		}
		scan, err := personalprocess.ScanDir(root)
		if err != nil {
			return err
		}
		records := scan.Records
		// A listing never fails over one bad record, but it says what it could
		// not read: dropping the file silently hides a session that may be
		// running (issue suga-t0kp).
		if len(scan.Unreadable) > 0 {
			tr := cliTranslator()
			for _, name := range scan.Unreadable {
				fmt.Fprintln(stderr, cliText(tr, "cli.ps.unreadable_record", map[string]any{"record": name}))
			}
		}
		if psJSON {
			return json.NewEncoder(stdout).Encode(records)
		}
		for _, record := range records {
			fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\t%d\t%s\n", record.SessionID, record.Name, record.CWD, record.State, record.PID, record.StartedAt.Format(time.RFC3339))
		}
		return nil
	})
	ps.SetOutput(stderr)
	ps.BoolVar(&psJSON, "json", false, "write machine-readable JSON")
	return ps
}

func localProcessRoot() (string, error) {
	home, err := appconfig.ResolveSugaHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "run"), nil
}
