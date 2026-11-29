package rmscene

import (
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	// DefaultPageWidth is the standard reMarkable 2 screen width in pixels.
	DefaultPageWidth = 1404.0
	// DefaultPageHeight is the standard reMarkable 2 screen height in pixels.
	DefaultPageHeight = 1872.0
)

// SVGOptions configures SVG rendering.
type SVGOptions struct {
	// Background sets an optional background fill (e.g. "#ffffff"). Empty means transparent.
	Background string
	// Width and Height override the default 1404x1872 canvas dimensions when > 0.
	Width  float64
	Height float64
	// ImagesDir is the directory containing PNG assets referenced by 0x0E/0x0F image blocks.
	ImagesDir string
	// EmbedImages base64-encodes referenced PNGs as data URIs when ImagesDir contains them.
	EmbedImages bool
}

// RenderSVG writes a standalone SVG representation of tree's visible strokes and highlights.
func RenderSVG(tree *SceneTree, w io.Writer, opts SVGOptions) error {
	width := opts.Width
	if width <= 0 {
		width = DefaultPageWidth
	}
	height := opts.Height
	if height <= 0 {
		height = DefaultPageHeight
	}
	if tree.SceneInfo != nil && tree.SceneInfo.PaperSize != nil {
		ps := *tree.SceneInfo.PaperSize
		if ps[0] > 0 && opts.Width <= 0 {
			width = float64(ps[0])
		}
		if ps[1] > 0 && opts.Height <= 0 {
			height = float64(ps[1])
		}
	}

	// In .rm v6, x=0 is the horizontal center of the page (x in [-width/2, +width/2]).
	// In .rm v5, x=0 is the left edge (x in [0, width]).
	xOffset := 0.0
	if tree.Version >= 6 {
		xOffset = width / 2.0
	}

	// Expand viewBox height if infinite-scroll strokes or images extend past default height.
	maxY := height
	_ = tree.Walk(func(item SceneItem) error {
		switch v := item.(type) {
		case *Line:
			for _, pt := range v.Points {
				if float64(pt.Y)+20 > maxY {
					maxY = float64(pt.Y) + 20
				}
			}
		case *Image:
			if rect, ok := v.BoundingRect(); ok && rect.Y+rect.H+20 > maxY {
				maxY = rect.Y + rect.H + 20
			}
		}
		return nil
	})
	height = maxY

	if _, err := fmt.Fprintf(w,
		`<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.1f %.1f">`+"\n",
		width, height, width, height,
	); err != nil {
		return err
	}

	if opts.Background != "" {
		if _, err := fmt.Fprintf(w, `  <rect width="100%%" height="100%%" fill="%s"/>`+"\n", opts.Background); err != nil {
			return err
		}
	}

	if err := renderGroupSVG(tree.Root, w, xOffset, opts); err != nil {
		return err
	}

	_, err := fmt.Fprintln(w, `</svg>`)
	return err
}

func renderGroupSVG(g *Group, w io.Writer, xOffset float64, opts SVGOptions) error {
	if !g.Visible.Value {
		return nil
	}
	vals, err := g.Children.Values()
	if err != nil {
		return err
	}
	for _, child := range vals {
		switch v := child.(type) {
		case *Group:
			if err := renderGroupSVG(v, w, xOffset, opts); err != nil {
				return err
			}
		case *GlyphRange:
			if err := renderGlyphSVG(v, w, xOffset); err != nil {
				return err
			}
		case *Image:
			if err := renderImageSVG(v, w, xOffset, opts); err != nil {
				return err
			}
		case *Line:
			if err := renderLineSVG(v, w, xOffset); err != nil {
				return err
			}
		}
	}
	return nil
}

func renderImageSVG(img *Image, w io.Writer, xOffset float64, opts SVGOptions) error {
	rect, ok := img.BoundingRect()
	if !ok {
		return nil
	}
	href := img.Filename
	if href == "" {
		return nil
	}
	if opts.ImagesDir != "" {
		fullPath := filepath.Join(opts.ImagesDir, img.Filename)
		if opts.EmbedImages {
			if data, err := os.ReadFile(fullPath); err == nil {
				href = "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
			} else {
				href = fullPath
			}
		} else {
			href = fullPath
		}
	}
	_, err := fmt.Fprintf(w,
		`  <image x="%.2f" y="%.2f" width="%.2f" height="%.2f" href="%s"/>`+"\n",
		rect.X+xOffset, rect.Y, rect.W, rect.H, html.EscapeString(href),
	)
	return err
}

func renderGlyphSVG(gr *GlyphRange, w io.Writer, xOffset float64) error {
	fill, opacity := colorToSVG(gr.Color, gr.ColorRGBA, true)
	for _, r := range gr.Rectangles {
		if _, err := fmt.Fprintf(w,
			`  <rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="%s" fill-opacity="%.2f"/>`+"\n",
			r.X+xOffset, r.Y, r.W, r.H, fill, opacity,
		); err != nil {
			return err
		}
	}
	return nil
}

func renderLineSVG(line *Line, w io.Writer, xOffset float64) error {
	if line.Tool.IsEraser() || len(line.Points) == 0 {
		return nil
	}

	strokeColor, opacity := colorToSVG(line.Color, line.ColorRGBA, line.Tool.IsHighlighter())
	// For legacy shader strokes without explicit ColorRGBA, apply a subtle translucent fade.
	// When ColorRGBA is present (v6), its alpha channel already encodes shader opacity.
	if line.Tool == PenShader && line.ColorRGBA == nil {
		opacity = 0.30
	}
	strokeWidth := estimateStrokeWidth(line)

	var d strings.Builder
	for i, pt := range line.Points {
		x := float64(pt.X) + xOffset
		y := float64(pt.Y)
		op := "L"
		if i == 0 {
			op = "M"
		}
		fmt.Fprintf(&d, "%s%.2f %.2f", op, x, y)
	}
	if len(line.Points) == 1 {
		pt := line.Points[0]
		fmt.Fprintf(&d, "L%.2f %.2f", float64(pt.X)+xOffset+0.1, float64(pt.Y)+0.1)
	}

	_, err := fmt.Fprintf(w,
		`  <path d="%s" fill="none" stroke="%s" stroke-width="%.2f" stroke-opacity="%.2f" stroke-linecap="round" stroke-linejoin="round"/>`+"\n",
		d.String(), strokeColor, strokeWidth, opacity,
	)
	return err
}

func estimateStrokeWidth(line *Line) float64 {
	if line.Tool.IsHighlighter() {
		return 30.0
	}
	if len(line.Points) > 0 {
		var sum float64
		for _, p := range line.Points {
			sum += float64(p.Width) / 4.0
		}
		avg := sum / float64(len(line.Points))
		if avg > 0.4 && avg < 40 {
			return avg
		}
	}
	if line.ThicknessScale > 0 {
		return line.ThicknessScale * 1.5
	}
	return 2.0
}

func colorToSVG(c PenColor, rgba *RGBA, isHighlighter bool) (string, float64) {
	if rgba != nil {
		op := float64(rgba.A) / 255.0
		if isHighlighter && op > 0.45 {
			op = 0.35
		}
		return fmt.Sprintf("#%02x%02x%02x", rgba.R, rgba.G, rgba.B), op
	}
	op := 1.0
	if isHighlighter {
		op = 0.35
	}
	switch c {
	case PenColorBlack:
		return "#000000", op
	case PenColorGray, PenColorGrayOverlap:
		return "#7f7f7f", op
	case PenColorWhite:
		return "#ffffff", op
	case PenColorYellow, PenColorYellow2, PenColorHighlight:
		if isHighlighter {
			return "#ffeb3b", op
		}
		return "#f5c400", op
	case PenColorGreen, PenColorGreen2:
		return "#2e7d32", op
	case PenColorPink, PenColorMagenta:
		return "#d81b60", op
	case PenColorBlue:
		return "#1565c0", op
	case PenColorRed:
		return "#c62828", op
	case PenColorCyan:
		return "#00acc1", op
	default:
		return "#000000", op
	}
}
