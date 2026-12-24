package intake

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	maxPages = 60
	// A page with fewer letters and digits than this is a picture.
	scanLetters = 80
)

// Tools are the poppler programs that read PDF files; empty names are looked
// up on the path.
type Tools struct{ PDFToText, PDFToPPM string }

func (t Tools) find(program, fallback string) (string, error) {
	if program == "" {
		program = fallback
	}
	p, err := exec.LookPath(program)
	if err != nil {
		return "", refuse("no_pdf_tools", "this server cannot read PDF files: poppler-utils is not installed")
	}
	return p, nil
}

// inFolder runs fn with the PDF in a folder of its own.
func inFolder(pdf []byte, fn func(dir, file string) error) error {
	dir, err := os.MkdirTemp("", "citus-intake-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	file := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(file, pdf, 0o600); err != nil {
		return err
	}
	return fn(dir, file)
}

func runTool(ctx context.Context, program string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, program, args...)
	var out, errs bytes.Buffer
	c.Stdout, c.Stderr = &out, &errs
	if err := c.Run(); err != nil {
		if strings.Contains(strings.ToLower(errs.String()), "password") {
			return nil, refuse("pdf_locked", "the PDF is protected by a password")
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, refuse("unreadable", "the PDF cannot be read: "+clean(errs.String(), 200))
		}
		return nil, err
	}
	return out.Bytes(), nil
}

// pdfText returns the text of each page, laid out as on the page.
func (t Tools) pdfText(ctx context.Context, pdf []byte) (pages []string, err error) {
	program, err := t.find(t.PDFToText, "pdftotext")
	if err != nil {
		return nil, err
	}
	err = inFolder(pdf, func(_, file string) error {
		out, err := runTool(ctx, program, "-layout", "-enc", "UTF-8", file, "-")
		if err != nil {
			return err
		}
		pages = strings.Split(strings.TrimSuffix(string(out), "\f"), "\f")
		return nil
	})
	if err == nil && len(pages) > maxPages {
		return nil, refuse("too_long", "the PDF has more than "+strconv.Itoa(maxPages)+" pages")
	}
	return pages, err
}

// isScan reports whether the pages are pictures: most have no text to speak of.
func isScan(pages []string) bool {
	n := 0
	for _, p := range pages {
		letters := 0
		for _, r := range p {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				letters++
			}
		}
		if letters < scanLetters {
			n++
		}
	}
	return n*2 > len(pages)
}

// pdfImages draws the pages as JPEG pictures.
func (t Tools) pdfImages(ctx context.Context, pdf []byte) (pages [][]byte, err error) {
	program, err := t.find(t.PDFToPPM, "pdftoppm")
	if err != nil {
		return nil, err
	}
	err = inFolder(pdf, func(dir, file string) error {
		if _, err := runTool(ctx, program, "-r", "150", "-jpeg", "-l", strconv.Itoa(maxPages), file, filepath.Join(dir, "page")); err != nil {
			return err
		}
		names, err := filepath.Glob(filepath.Join(dir, "page*.jpg"))
		if err != nil {
			return err
		}
		slices.Sort(names) // numbered with leading zeros
		for _, n := range names {
			b, err := os.ReadFile(n)
			if err != nil {
				return err
			}
			pages = append(pages, b)
		}
		return nil
	})
	if err == nil && len(pages) == 0 {
		return nil, refuse("unreadable", "the PDF has no pages")
	}
	return pages, err
}
