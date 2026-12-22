package summarize

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/ledongthuc/pdf"
)

const maxPDFPages = 500

func extractPDF(data []byte) (string, int, error) {
	if len(data) == 0 {
		return "", 0, errors.New("PDF file is empty")
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return "", 0, errors.New("file is not a valid PDF")
	}

	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", 0, fmt.Errorf("cannot read PDF: %w", err)
	}

	pageCount := reader.NumPage()
	if pageCount == 0 {
		return "", 0, errors.New("PDF has no pages")
	}
	if pageCount > maxPDFPages {
		return "", 0, fmt.Errorf("PDF has %d pages, the limit is %d", pageCount, maxPDFPages)
	}

	var builder strings.Builder
	for i := 1; i <= pageCount; i++ {
		page := reader.Page(i)
		text, err := page.GetPlainText(nil)
		if err != nil {
			return "", 0, fmt.Errorf("cannot read page %d: %w", i, err)
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if builder.Len() > 0 {
			builder.WriteString("\n\n")
		}
		fmt.Fprintf(&builder, "--- Page %d ---\n%s", i, text)
	}

	full := strings.TrimSpace(builder.String())
	if full == "" {
		return "", 0, errors.New("no text found in PDF; scanned PDFs are not supported")
	}

	return full, pageCount, nil
}
