package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"cups-printer/job"
	"cups-printer/printer"
	"cups-printer/transport"

	drivers "cups-drivers"
)

// Set at build time: -ldflags "-X main.version=v1.0.0"
var version = "dev"

// Exit codes. Callers may send the job again only after exitNotSent: with any other failure
// (exitMaybeSent, a crash, a kill) the paper may have come out.
const (
	exitOK        = 0
	exitNotSent   = 1
	exitMaybeSent = 3
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	// The flag package exits with 2, the same as a Go crash; bad flags are exitNotSent instead.
	flags := flag.NewFlagSet(filepath.Base(os.Args[0]), flag.ContinueOnError)
	flags.Usage = func() { printUsage(flags) }

	templatePath := flags.String("template", "-", "XML template path, or - for stdin")
	model := flags.String("model", "generic", "printer model: "+strings.Join(drivers.List(), ", "))
	dest := flags.String("dest", "", "printer id (name, IP, path); protocol is auto-detected")
	beep := flags.Int("beep", 0, "beep times (0 = off)")
	drawer := flags.Bool("drawer", false, "open cash drawer")
	drawerPin := flags.Int("drawer-pin", 0, "drawer pin: 0 or 1")
	cut := flags.Bool("cut", true, "cut paper after print")
	partialCut := flags.Bool("partial-cut", false, "use partial cut when cutting")
	feed := flags.Int("feed", 3, "feed lines before cut")
	paper := flags.Int("paper", 80, "paper roll width in mm: 58 or 80")
	assets := flags.String("assets", "", "assets base path for relative image src")
	var timeout time.Duration
	flags.Func("timeout", "time `limit` for the whole print, such as 20s (empty or 0 = default limits)", func(v string) (err error) {
		timeout, err = parseTimeout(v)
		return err
	})
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitNotSent
	}

	if len(args) == 0 {
		flags.Usage()
		return exitOK
	}

	// The flag package stops at the first argument that is not a flag and ignores the rest.
	if flags.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "error:", leftover(flags, args))
		return exitNotSent
	}

	if strings.TrimSpace(*dest) == "" {
		fmt.Fprintln(os.Stderr, "error: -dest is required")
		fmt.Fprintln(os.Stderr)
		flags.Usage()
		return exitNotSent
	}

	xml, err := readTemplate(*templatePath)
	if err != nil {
		return fail(err)
	}

	ctx := context.Background()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	err = printer.Print(ctx, job.Job{
		XML:        xml,
		Model:      *model,
		Dest:       *dest,
		Beep:       *beep,
		Drawer:     *drawer,
		DrawerPin:  *drawerPin,
		Cut:        *cut,
		PartialCut: *partialCut,
		Feed:       *feed,
		Assets:     *assets,
		DPI:        203,
		PaperMm:    *paper,
		Warn:       func(msg string) { fmt.Fprintln(os.Stderr, "warning:", msg) },
	})
	if err != nil {
		return fail(err)
	}
	return exitOK
}

// parseTimeout reads the -timeout value; 0 means no limit besides the default ones.
func parseTimeout(value string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil {
		return 0, errors.New("use a number with a unit, such as 20s or 1m30s")
	}
	if d < 0 {
		return 0, errors.New("must not be negative")
	}
	return d, nil
}

// leftover describes the arguments that flags did not parse. The usual cause is a boolean flag
// with its value after a space, so the message shows the right way to write it.
func leftover(flags *flag.FlagSet, args []string) error {
	extra := flags.Arg(0)
	name, value := "cut", "false"
	if at := len(args) - flags.NArg() - 1; at >= 0 && strings.HasPrefix(args[at], "-") {
		prev := strings.TrimLeft(args[at], "-")
		if f := flags.Lookup(prev); f != nil && isBool(f) {
			name = prev
			if _, err := strconv.ParseBool(extra); err == nil {
				value = extra
			}
		}
	}
	return fmt.Errorf("unexpected argument %q; true/false flags take their value after =, as in -%s=%s", extra, name, value)
}

func isBool(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

func printUsage(flags *flag.FlagSet) {
	name := filepath.Base(os.Args[0])
	fmt.Fprintf(os.Stderr, "cups-print %s\n\n", version)
	fmt.Fprintf(os.Stderr, "How to use:\n")
	fmt.Fprintf(os.Stderr, "  %s \\\n", name)
	fmt.Fprintf(os.Stderr, "    -template receipt.xml \\\n")
	fmt.Fprintf(os.Stderr, "    -model generic \\\n")
	fmt.Fprintf(os.Stderr, "    -dest 192.168.10.12 \\\n")
	fmt.Fprintf(os.Stderr, "    -assets ./assets \\\n")
	fmt.Fprintf(os.Stderr, "    -beep 1 \\\n")
	fmt.Fprintf(os.Stderr, "    -drawer\n")
	fmt.Fprintln(os.Stderr)
	fmt.Fprintf(os.Stderr, "  cat receipt.xml | %s -template - -dest MinhaImpressora\n", name)
	fmt.Fprintln(os.Stderr)
	fmt.Fprintf(os.Stderr, "Destination auto-detect:\n")
	fmt.Fprintf(os.Stderr, "  TM20                 → CUPS queue\n")
	fmt.Fprintf(os.Stderr, "  192.168.0.10         → TCP :9100\n")
	fmt.Fprintf(os.Stderr, "  192.168.0.10:9100    → TCP\n")
	fmt.Fprintf(os.Stderr, "  /dev/usb/lp0         → file/device\n")
	fmt.Fprintf(os.Stderr, "  stdout               → stdout\n")
	fmt.Fprintf(os.Stderr, "  Windows printers (COM3, \\\\PC\\Name) are not supported; use the network address.\n")
	fmt.Fprintln(os.Stderr)
	fmt.Fprintf(os.Stderr, "Flags:\n")
	flags.PrintDefaults()
	fmt.Fprintf(os.Stderr, "  True/false flags take their value after =, as in -cut=false.\n")
	fmt.Fprintln(os.Stderr)
	fmt.Fprintf(os.Stderr, "Exit codes:\n")
	fmt.Fprintf(os.Stderr, "  0      printed (accepted by the printer or by the print queue)\n")
	fmt.Fprintf(os.Stderr, "  1      nothing was sent; safe to try again\n")
	fmt.Fprintf(os.Stderr, "  other  the printer may have received the job; do not send it again\n")
}

func readTemplate(path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(path)
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, err)
	if transport.MaybeSent(err) {
		return exitMaybeSent
	}
	return exitNotSent
}
