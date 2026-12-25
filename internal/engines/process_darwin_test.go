package engines

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"localai/internal/llm"
)

func TestLeftoverIsFoundAndNothingElse(t *testing.T) {
	self, _ := os.Executable()
	app, s := otherApp(t, filepath.Join(t.TempDir(), "good"))
	t.Cleanup(func() { stopLeftovers(self) })

	stopLeftovers(self)
	if !answers(s.Addr) {
		t.Fatal("the engine of a living app was stopped")
	}
	// The app is held still so that it cannot clean up, then both it and the supervisor die at once.
	for _, x := range []struct {
		pid int
		sig syscall.Signal
	}{{app.Process.Pid, syscall.SIGSTOP}, {s.Supervisor, syscall.SIGKILL}, {app.Process.Pid, syscall.SIGKILL}} {
		if err := syscall.Kill(x.pid, x.sig); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, "the engine is on its own", func() bool { return len(leftovers(self)) == 1 })
	if stopLeftovers(filepath.Join(filepath.Dir(self), "other", filepath.Base(self))); !answers(s.Addr) {
		t.Fatal("a program from another folder was stopped")
	}
	if stopLeftovers(self); answers(s.Addr) {
		t.Fatal("the leftover still runs")
	}
}

func TestLostSupervisor(t *testing.T) {
	b := newBench(t, "good", "good")
	m, release := b.use(t, llm.Chat)
	defer release()
	first := b.started(t, "good")[0]
	run := b.engines[0].run
	if err := syscall.Kill(first.Supervisor, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	<-run.p.done
	if answers(first.Addr) {
		t.Fatal("the engine outlived its supervisor")
	}
	if _, err := m.Generate(t.Context(), say("a"), nil); err != nil {
		t.Fatal(err)
	}
}
