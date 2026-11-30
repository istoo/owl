package cli

// owl goroutines and owl heap ask the running owl for a dump through the
// gateway on this computer and write it to a file. They differ only in
// what they ask for (a goroutine dump, a heap profile), the default
// file's name and the numbers printed beside it.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/istoo/owl/internal/gateway"
)

// dumpCmd writes the dump fetch asks the gateway at this computer for to
// args' file, else to prefix<date>-<time>suffix in this folder, and never
// over a file that is there. name is the command's word in what it says;
// summary prints the process's numbers that came with the dump.
func dumpCmd[T any](args []string, name, prefix, suffix string, fetch func(base string) ([]byte, T, error), summary func(T) string) error {
	file := ""
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "-") && a != "-":
			return fmt.Errorf("unknown flag %s: nothing was written (owl %s [<file>])", a, name)
		case a == "-" || strings.TrimSpace(a) == "":
			return fmt.Errorf("%q is not a file name: nothing was written (owl %s [<file>])", a, name)
		case file != "":
			return fmt.Errorf("owl %s takes one file: nothing was written (owl %s [<file>])", name, name)
		default:
			file = a
		}
	}
	if file == "" {
		file = prefix + time.Now().Format("20060102-150405") + suffix
	}
	data, stats, err := fetch(gateway.ClientURL())
	if err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s is there already: name another file (owl %s <file>)", file, name)
		}
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(file)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(file)
		return err
	}
	if abs, err := filepath.Abs(file); err == nil {
		file = abs
	}
	fmt.Printf("%s %s (%s)\n", green.Render("saved"), file, bytesSize(uint64(len(data))))
	fmt.Print(summary(stats))
	fmt.Println(muted.Render("Send the file and these lines with the report."))
	return nil
}
