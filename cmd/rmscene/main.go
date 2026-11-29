// Command rmscene inspects, extracts text from, and renders reMarkable .rm v5/v6 files.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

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
	case "markdown", "md":
		err = cmdMarkdown(os.Args[2:])
	case "from-markdown", "from-md":
		err = cmdFromMarkdown(os.Args[2:])
	case "svg":
		err = cmdSVG(os.Args[2:])
	case "json":
		err = cmdJSON(os.Args[2:])
	case "blocks":
		err = cmdBlocks(os.Args[2:])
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
  info           Print format version, layer, stroke, highlight, image, and typed-text counts
  text           Extract typed text and PDF highlights
  markdown       Export typed text and PDF highlights as Markdown
  from-markdown  Convert Markdown into an editable .rm v6 typed-text file
  svg            Render strokes, highlights, and images as standalone SVG
  json           Emit structured JSON summary
  blocks         Dump raw .rm v6 top-level blocks (add --data for details)
  version        Print build version, commit, and platform`)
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
	if s.Images > 0 {
		fmt.Printf("Images:     %d\n", s.Images)
	}
	fmt.Printf("Typed text: %v (%d chars)\n", s.HasTypedText, s.TypedTextChars)
	if s.UnreadableCount > 0 {
		fmt.Printf("Unreadable: %d blocks\n", s.UnreadableCount)
	}
	return nil
}

func cmdMarkdown(args []string) error {
	fs := flag.NewFlagSet("markdown", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: rmscene markdown <file.rm>")
	}
	tree, err := rmscene.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	var doc *rmscene.TextDocument
	if tree.RootText != nil {
		doc, err = rmscene.ParseTextDocument(tree.RootText)
		if err != nil {
			return err
		}
	}
	highlights, err := rmscene.ExtractHighlights(tree)
	if err != nil {
		return err
	}
	md := rmscene.FormatMarkdown(doc, highlights)
	if md != "" {
		fmt.Print(md)
	}
	return nil
}

func cmdFromMarkdown(args []string) error {
	fs := flag.NewFlagSet("from-markdown", flag.ContinueOnError)
	outPath := fs.String("out", "", "output .rm path (default: stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return fmt.Errorf("usage: rmscene from-markdown [--out page.rm] [file.md]")
	}
	var raw []byte
	var err error
	if fs.NArg() == 0 || fs.Arg(0) == "-" {
		raw, err = io.ReadAll(os.Stdin)
	} else {
		raw, err = os.ReadFile(fs.Arg(0))
	}
	if err != nil {
		return err
	}
	if *outPath != "" {
		f, err := os.Create(*outPath)
		if err != nil {
			return err
		}
		writeErr := rmscene.MarkdownToRM(string(raw), f)
		closeErr := f.Close()
		if writeErr != nil {
			return writeErr
		}
		return closeErr
	}
	return rmscene.MarkdownToRM(string(raw), os.Stdout)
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
	imagesDir := fs.String("images-dir", "", "directory containing PNG image assets (default: sibling <page> directory if present)")
	embedImages := fs.Bool("embed-images", false, "embed referenced PNG images as base64 data URIs")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: rmscene svg [--bg #ffffff] [--out file.svg] [--images-dir dir] [--embed-images] <file.rm>")
	}
	inPath := fs.Arg(0)
	tree, err := rmscene.ReadFile(inPath)
	if err != nil {
		return err
	}
	imgDir := *imagesDir
	if imgDir == "" {
		candidate := strings.TrimSuffix(inPath, filepath.Ext(inPath))
		if info, statErr := os.Stat(candidate); statErr == nil && info.IsDir() {
			imgDir = candidate
		}
	}
	opts := rmscene.SVGOptions{
		Background:  *bg,
		ImagesDir:   imgDir,
		EmbedImages: *embedImages,
	}
	if *outPath != "" {
		f, err := os.Create(*outPath)
		if err != nil {
			return err
		}
		renderErr := rmscene.RenderSVG(tree, f, opts)
		closeErr := f.Close()
		if renderErr != nil {
			return renderErr
		}
		return closeErr
	}
	return rmscene.RenderSVG(tree, os.Stdout, opts)
}

func cmdBlocks(args []string) error {
	fs := flag.NewFlagSet("blocks", flag.ContinueOnError)
	showData := fs.Bool("data", false, "include decoded block fields in output")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: rmscene blocks [--data] <file.rm>")
	}
	raw, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	blocks, err := rmscene.ReadBlocks(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	for i, blk := range blocks {
		if *showData {
			fmt.Printf("[%03d] type=0x%02X %T %+v\n", i, blk.BlockType(), blk, blk)
		} else {
			fmt.Printf("[%03d] type=0x%02X %T\n", i, blk.BlockType(), blk)
		}
	}
	return nil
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
