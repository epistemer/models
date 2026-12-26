package migrate_test

import (
	"bytes"
	"fmt"
	"os"
	"syscall"
	"testing"
	"unsafe"

	"github.com/epistemer/models/migrate"
)

// An empty line typed at a terminal is a yes.
func TestAskSkippedAtATerminal(t *testing.T) {
	ptmx, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip(err)
	}
	defer ptmx.Close()
	var unlock, n int32
	for req, arg := range map[uintptr]*int32{syscall.TIOCSPTLCK: &unlock, syscall.TIOCGPTN: &n} {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, ptmx.Fd(), req, uintptr(unsafe.Pointer(arg))); errno != 0 {
			t.Skip(errno)
		}
	}
	tty, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip(err)
	}
	defer tty.Close()
	_, m := behind(t)
	if _, err := ptmx.WriteString("\n"); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := m.Up(t.Context(), migrate.AskSkipped(tty, &out)); err != nil {
		t.Fatal(err)
	}
	if out.String() != question+prompt {
		t.Errorf("asked %q", &out)
	}
	wantHistory(t, m, late...)
}
