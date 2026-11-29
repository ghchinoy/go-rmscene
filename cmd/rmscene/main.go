// Command rmscene inspects, extracts text from, and renders reMarkable .rm v5/v6 files.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	rmscene "github.com/ghchinoy/go-rmscene"
	"github.com/ghchinoy/go-rmscene/internal/version"
)

func main() {
	if len(os.Args) < 2 {
		usage(os.Stderr)
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "info":
		err = cmdInfo(os.Args[2:])
	case "text":
		err = cmdText(os.Args[2:])
	case "svg":
		err = cmdSVG(os.Args[2:])
	case "json":
		err = cmdJSON(os.Args[2:])
	case "version", "-version", "--version":
		fmt.Println(version.Full())
		return
	case "-h", "--help", "help":
		usage(os.Stdout)
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n\n", os.Args[1])
		usage(os.Stderr)
		os.Exit(2)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func usage(w io.Writer) {
	_, _ = fmt.Fprintln(w, `rmscene — pure-Go reMarkable .rm v6/v5 parser and SVG renderer

Usage:
  rmscene <command> [flags] <file.rm>

Commands:
  info   Print format version, layer, stroke, highlight, and typed-text counts
  text   Extract typed text and PDF highlights
  svg      Render strokes and highlights as standalone SVG
  json     Emit structured JSON summary
  version  Print build version, commit, and platform`)
}

func cmdInfo(args []string) error {
	fs := flag.NewFlagSet("info", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: rmscene info <file.rm>")
	}
	tree, err := rmscene.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	s, err := tree.Summarize()
	if err != nil {
		return err
	}
	fmt.Printf("File:       %s\n", fs.Arg(0))
	fmt.Printf("Format:     .rm v%d\n", s.Version)
	fmt.Printf("Layers:     %d\n", s.Layers)
	fmt.Printf("Strokes:    %d (%d points)\n", s.Lines, s.Points)
	fmt.Printf("Highlights: %d\n", s.Highlights)
	fmt.Printf("Typed text: %v (%d chars)\n", s.HasTypedText, s.TypedTextChars)
	if s.UnreadableCount > 0 {
		fmt.Printf("Unreadable: %d blocks\n", s.UnreadableCount)
	}
	return nil
}

func cmdText(args []string) error {
	fs := flag.NewFlagSet("text", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: rmscene text <file.rm>")
	}
	tree, err := rmscene.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	if tree.RootText != nil {
		txt, err := rmscene.ExtractText(tree.RootText)
		if err != nil {
			return err
		}
		if txt != "" {
			fmt.Println(txt)
		}
	}
	highlights, err := rmscene.ExtractHighlights(tree)
	if err != nil {
		return err
	}
	for _, h := range highlights {
		fmt.Printf("[highlight] %s\n", h.Text)
	}
	return nil
}

func cmdSVG(args []string) error {
	fs := flag.NewFlagSet("svg", flag.ContinueOnError)
	bg := fs.String("bg", "#ffffff", "background fill color (empty for transparent)")
	outPath := fs.String("out", "", "output SVG path (default: stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: rmscene svg [--bg #ffffff] [--out file.svg] <file.rm>")
	}
	tree, err := rmscene.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	if *outPath != "" {
		f, err := os.Create(*outPath)
		if err != nil {
			return err
		}
		renderErr := rmscene.RenderSVG(tree, f, rmscene.SVGOptions{Background: *bg})
		closeErr := f.Close()
		if renderErr != nil {
			return renderErr
		}
		return closeErr
	}
	return rmscene.RenderSVG(tree, os.Stdout, rmscene.SVGOptions{Background: *bg})
}

func cmdJSON(args []string) error {
	fs := flag.NewFlagSet("json", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: rmscene json <file.rm>")
	}
	tree, err := rmscene.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	s, err := tree.Summarize()
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(s)
}
