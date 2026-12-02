//go:build linux

package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nullco/lazyrun/internal/model"
	"github.com/nullco/lazyrun/internal/transport"
	"golang.org/x/sys/unix"
)

func smokeProject(t *testing.T) *integration {
	t.Helper()
	const example = "../../examples/smoke"
	config, err := os.ReadFile(filepath.Join(example, "lazyrun.yml"))
	if err != nil {
		t.Fatal(err)
	}
	f := newIntegration(t, string(config))
	for _, name := range []string{"server.sh", "task.sh"} {
		data, err := os.ReadFile(filepath.Join(example, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(f.root, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, item := range f.state().Commands {
		if item.Run.ID != "" {
			t.Fatal("opening the project started a command", item)
		}
	}
	return f
}

func smokeServerReady(t *testing.T, f *integration, run model.Run) {
	t.Helper()
	parent := fmt.Sprintf("server ready:%d\n", run.Identity.PID)
	eventuallyIntegration(t, func() bool {
		logs := f.logs("server", run)
		return strings.Contains(logs, parent) && strings.Contains(logs, "child ready\n")
	})
}

func smokeGroupStopped(t *testing.T, run model.Run) {
	t.Helper()
	if err := unix.Kill(-run.Identity.PGID, 0); !errors.Is(err, unix.ESRCH) {
		t.Fatalf("old process group %d has not disappeared: %v", run.Identity.PGID, err)
	}
}

func smokeServerFinished(t *testing.T, f *integration, run model.Run) {
	t.Helper()
	final := f.finished("server", run)
	if !final.StopRequested || final.Outcome == nil || final.Outcome.Kind != model.Success {
		t.Fatalf("server did not stop gracefully: %+v", final)
	}
	smokeGroupStopped(t, run)
	logs := f.logs("server", run)
	for _, line := range []string{"server got SIGTERM\n", "child stopped\n", "server stopped\n"} {
		if !strings.Contains(logs, line) {
			t.Fatalf("missing shutdown log %q in %q", line, logs)
		}
	}
}

func TestSmokeServerReconnectRestartAndStop(t *testing.T) {
	f := smokeProject(t)
	run := f.start("server", os.Environ())
	smokeServerReady(t, f, run)

	f.connection.Close()
	f.connection = nil
	if !sameProcess(run.Identity) {
		t.Fatal("server exited on client disconnect")
	}
	f.connection = f.connect(f.root)
	if current := findRun(f.state(), "server"); current.ID != run.ID || current.Identity != run.Identity {
		t.Fatalf("reconnect replaced the server: %+v", current)
	}

	next, err := f.connection.Client.Restart(t.Context(), "server", os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	f.remember(next)
	if next.ID == run.ID {
		t.Fatal("restart did not replace the server")
	}
	smokeGroupStopped(t, run)
	smokeServerReady(t, f, next)
	if _, err := f.connection.Client.Stop(t.Context(), "server"); err != nil {
		t.Fatal(err)
	}
	smokeServerFinished(t, f, next)
}

func TestSmokeServerRestartTimeout(t *testing.T) {
	f := smokeProject(t)
	hold := filepath.Join(f.root, "hold-shutdown")
	if err := os.WriteFile(hold, nil, 0600); err != nil {
		t.Fatal(err)
	}
	run := f.start("server", os.Environ())
	smokeServerReady(t, f, run)

	blocked, err := f.connection.Client.Restart(t.Context(), "server", os.Environ())
	if !remoteCode(err, transport.CodeRestartBlocked) || blocked.ID != run.ID || !sameProcess(run.Identity) {
		t.Fatalf("restart did not leave the original server running: %+v (%v)", blocked, err)
	}
	if _, err := f.connection.Client.Start(t.Context(), "server", os.Environ()); !remoteCode(err, transport.CodeAlreadyRunning) {
		t.Fatalf("start should reject an overlapping server: %v", err)
	}
	if err := os.Remove(hold); err != nil {
		t.Fatal(err)
	}
	smokeServerFinished(t, f, run)
}

func TestSmokeTasks(t *testing.T) {
	f := smokeProject(t)
	for _, test := range []struct {
		alias string
		kind  model.OutcomeKind
		code  int
	}{{"success", model.Success, 0}, {"failure", model.NonzeroExit, 7}} {
		run := f.start(test.alias, os.Environ())
		final := f.finished(test.alias, run)
		if got := final.Outcome; got == nil || got.Kind != test.kind || got.ExitCode == nil || *got.ExitCode != test.code {
			t.Fatalf("%s: expected %s (exit %d), got %+v", test.alias, test.kind, test.code, got)
		}
		if logs := f.logs(test.alias, run); !strings.Contains(logs, "task stdout\n") || !strings.Contains(logs, "task stderr\n") {
			t.Fatalf("%s: missing task output: %q", test.alias, logs)
		}
	}
}
