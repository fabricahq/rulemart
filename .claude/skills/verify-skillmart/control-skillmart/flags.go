package main

import (
	"bytes"
	"flag"
	"fmt"
	"strings"
)

// newFlags returns the flag set of the command path, such as "browser click", which parseFlags reads.
func newFlags(path string) *flag.FlagSet {
	fs := flag.NewFlagSet(path, flag.ContinueOnError)
	fs.SetOutput(new(bytes.Buffer))
	return fs
}

// parseFlags parses args into fs. It returns a helpRequest, with the command's summary, example, and flags, when args
// ask for help, and a usageError naming the bad flag and the command's help otherwise. Flags may come before or after
// positional arguments; positional ones are returned in order.
func parseFlags(fs *flag.FlagSet, args []string, summary, example string) ([]string, error) {
	if wantsHelp(args) {
		return nil, &helpRequest{text: usage(fs, summary, example)}
	}
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, &usageError{msg: fmt.Sprintf("%s: %v", fs.Name(), err), hint: "run control-skillmart " + fs.Name() + " --help"}
		}
		args = fs.Args()
		if len(args) == 0 {
			return positional, nil
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
}

// usage is the help text of the command fs names.
func usage(fs *flag.FlagSet, summary, example string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "control-skillmart %s: %s\n\nExample:\n  %s\n", fs.Name(), summary, example)
	var flags bytes.Buffer
	fs.SetOutput(&flags)
	fs.PrintDefaults()
	fs.SetOutput(new(bytes.Buffer))
	if flags.Len() > 0 {
		b.WriteString("\nFlags:\n")
		b.Write(flags.Bytes())
	}
	return b.String()
}
