package migrate

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// UpOption changes what Up does on a database that never ran one of the files
// up to its version: AskSkipped or RunSkipped. The last one given counts.
type UpOption func(*upOptions)

type upOptions struct {
	// late tells whether to run the files that never ran, which names has, on a
	// database that is at a later one. With a no, why ends the sentence that
	// tells of them.
	late func(ctx context.Context, names []string, at string) (yes bool, why string, err error)
}

// RunSkipped has Up run the files that never ran, the oldest first, before
// the new ones, without asking. Such a file was written before the newer ones
// that the database has: it can fail on them, or undo a part of them.
//
// A file that fails stops Up: neither the others nor the new ones run. The
// database stays at its version and still counts the file as skipped, so the
// next Up meets it again.
func RunSkipped() UpOption {
	return func(o *upOptions) {
		o.late = func(context.Context, []string, string) (bool, string, error) { return true, "", nil }
	}
}

// AskSkipped has Up name the files that never ran on out, and ask on in
// whether to run them now, as RunSkipped does. An empty line is a yes. On a
// no, nothing runs and Up returns ErrSkipped.
//
//	m.Up(ctx, migrate.AskSkipped(os.Stdin, os.Stdout))
//
// Where nobody can answer, it is a no: an in that is a file and no terminal,
// as a server's that starts by itself, is not asked, and an in that ends isn't
// an empty line. Other runners wait while the question is open. A ctx that
// ends stops the wait, though not the read that in is in.
func AskSkipped(in io.Reader, out io.Writer) UpOption {
	return func(o *upOptions) {
		o.late = func(ctx context.Context, names []string, at string) (bool, string, error) {
			if !answers(in) {
				return false, ", and there is no terminal to ask whether to run it", nil
			}
			question := "Run it now? [Y/n] "
			if len(names) == 1 {
				fmt.Fprintf(out, "Migration %s never ran on this database, which is already at %s.\n", names[0], at)
			} else {
				question = "Run them now, the oldest first? [Y/n] "
				fmt.Fprintf(out, "%d migrations never ran on this database, which is already at %s:\n  %s\n", len(names), at, strings.Join(names, "\n  "))
			}
			yes, err := ask(ctx, in, out, question)
			return yes, "", err
		}
	}
}

// answers reports whether somebody may be at in: a file has to be a terminal,
// or at least a device, and /dev/null ends at once.
func answers(in io.Reader) bool {
	f, ok := in.(*os.File)
	if !ok {
		return in != nil
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// ask asks until it is told yes or no, three times at most.
func ask(ctx context.Context, in io.Reader, out io.Writer, question string) (bool, error) {
	type answer struct {
		line string
		err  error
	}
	lines := bufio.NewReader(in)
	for range 3 {
		if _, err := fmt.Fprint(out, question); err != nil {
			return false, fmt.Errorf("migrate: asking whether to run a skipped migration: %w", err)
		}
		got := make(chan answer, 1)
		go func() {
			line, err := lines.ReadString('\n')
			got <- answer{line, err}
		}()
		var a answer
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case a = <-got:
		}
		if a.err != nil && !errors.Is(a.err, io.EOF) {
			return false, fmt.Errorf("migrate: asking whether to run a skipped migration: %w", a.err)
		}
		switch strings.ToLower(strings.TrimSpace(a.line)) {
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		case "":
			return a.err == nil, nil
		}
		if a.err != nil {
			return false, nil
		}
	}
	return false, nil
}
