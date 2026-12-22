package summarize

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/permanaa/sinau-api/internal/ai"
	"github.com/permanaa/sinau-api/internal/auth"
	"github.com/permanaa/sinau-api/internal/store"
	"github.com/permanaa/sinau-api/internal/transport/response"
)

const (
	maxBodyBytes = 25 << 20
	maxPDFBytes  = 20 << 20
)

type summarizeRequest struct {
	File     []byte
	FileName string
}

type summarizeResponse struct {
	ID        int64           `json:"id"`
	Cached    bool            `json:"cached"`
	Provider  string          `json:"provider"`
	Title     string          `json:"title"`
	FileName  string          `json:"file_name"`
	PageCount int             `json:"page_count"`
	Summary   json.RawMessage `json:"summary"`
	Warnings  []string        `json:"warnings,omitempty"`
}

func (s *Summarize) Handle(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("access_token")
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	claims, err := auth.ParseToken(s.cfg.JWTSecret, cookie.Value)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "Invalid token")
		return
	}

	if s.ai == nil || !s.ai.Enabled() {
		response.Error(w, http.StatusServiceUnavailable, "AI provider is not configured")
		return
	}

	user, err := s.stores.Users.FindByGoogleID(r.Context(), claims.GoogleID)
	if err != nil {
		if errors.Is(err, store.ErrUserNotFound) {
			response.Error(w, http.StatusUnauthorized, "User not found")
			return
		}
		log.Printf("summarize: find user failed: %v", err)
		response.Error(w, http.StatusInternalServerError, "Failed to load user")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	req, err := parseSummarizeRequest(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.File) > maxPDFBytes {
		response.Error(w, http.StatusBadRequest, fmt.Sprintf("PDF must be at most %d MB", maxPDFBytes>>20))
		return
	}

	text, pageCount, err := extractPDF(req.File)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	fileName := sanitizeFileName(req.FileName)

	hashBytes := sha256.Sum256(req.File)
	fileHash := hex.EncodeToString(hashBytes[:])

	existing, err := s.stores.Summaries.FindByUserAndHash(r.Context(), user.ID, fileHash)
	if err == nil {
		response.JSON(w, http.StatusOK, summarizeResponse{
			ID:        existing.ID,
			Cached:    true,
			Provider:  existing.Provider,
			Title:     existing.Title,
			FileName:  existing.FileName,
			PageCount: existing.PageCount,
			Summary:   json.RawMessage(existing.Content),
		})
		return
	}
	if !errors.Is(err, store.ErrSummaryNotFound) {
		log.Printf("summarize: lookup summary failed: %v", err)
		response.Error(w, http.StatusInternalServerError, "Failed to load saved summary")
		return
	}

	chunks := splitText(text, maxChunkChars)
	calls := len(chunks)
	if calls > 1 {
		calls++
	}

	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(calls)*(ai.ProviderTimeout+5*time.Second)+5*time.Second)
	defer cancel()

	result, err := s.summarize(ctx, chunks)
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, context.DeadlineExceeded) {
			status = http.StatusGatewayTimeout
		}
		log.Printf("summarize: AI failed: %v", err)
		response.Error(w, status, "Failed to summarize PDF: "+err.Error())
		return
	}

	title := extractTitle(result.JSON)

	created, err := s.stores.Summaries.Create(r.Context(), &store.Summary{
		UserID:    user.ID,
		Title:     title,
		FileName:  fileName,
		PageCount: pageCount,
		FileHash:  fileHash,
		Provider:  result.Provider,
		Content:   result.JSON,
	})
	if err != nil {
		log.Printf("summarize: save failed: %v", err)
		response.Error(w, http.StatusInternalServerError, "Failed to save summary")
		return
	}

	if _, err := s.stores.Summaries.TrimForUser(r.Context(), user.ID, summarizeRetention); err != nil {
		log.Printf("summarize: trim failed for user %d: %v", user.ID, err)
	}

	response.JSON(w, http.StatusOK, summarizeResponse{
		ID:        created.ID,
		Cached:    false,
		Provider:  created.Provider,
		Title:     created.Title,
		FileName:  created.FileName,
		PageCount: created.PageCount,
		Summary:   json.RawMessage(created.Content),
	})
}

func (s *Summarize) summarize(ctx context.Context, chunks []string) (ai.Result, error) {
	if len(chunks) == 1 {
		return s.generate(ctx, studySummaryPrompt, chunks[0])
	}

	parts := make([]json.RawMessage, 0, len(chunks))
	for i, chunk := range chunks {
		result, err := s.generate(ctx, studySummaryPrompt, chunk)
		if err != nil {
			return ai.Result{}, fmt.Errorf("part %d/%d: %w", i+1, len(chunks), err)
		}
		parts = append(parts, result.JSON)
	}

	body, err := json.Marshal(map[string]any{"parts": parts})
	if err != nil {
		return ai.Result{}, fmt.Errorf("encode parts: %w", err)
	}
	return s.generate(ctx, studyMergePrompt, string(body))
}

func (s *Summarize) generate(ctx context.Context, prompt, text string) (ai.Result, error) {
	schema := json.RawMessage(studySummarySchema)
	result, err := s.ai.Generate(ctx, ai.Input{
		Prompt: prompt,
		Text:   text,
		Schema: schema,
	})
	if err != nil {
		return ai.Result{}, err
	}
	if err := ai.Validate(schema, result.JSON); err != nil {
		return ai.Result{}, fmt.Errorf("AI returned JSON that does not match the schema: %w", err)
	}
	return result, nil
}

func parseSummarizeRequest(r *http.Request) (*summarizeRequest, error) {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType == "multipart/form-data" {
		return parseMultipartRequest(r)
	}

	var body struct {
		File     string `json:"file"`
		FileName string `json:"file_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return nil, errors.New("Invalid request body")
	}

	raw := strings.TrimSpace(body.File)
	if raw == "" {
		return nil, errors.New("file is required")
	}
	if strings.HasPrefix(raw, "data:") {
		if i := strings.IndexByte(raw, ','); i > 0 {
			raw = raw[i+1:]
		}
	}
	raw = strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', ' ', '\t':
			return -1
		}
		return r
	}, raw)

	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(raw)
		if err != nil {
			return nil, errors.New("file must be valid base64")
		}
	}

	return &summarizeRequest{File: data, FileName: body.FileName}, nil
}

func parseMultipartRequest(r *http.Request) (*summarizeRequest, error) {
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		return nil, errors.New("Invalid multipart request body")
	}

	req := &summarizeRequest{FileName: r.FormValue("file_name")}

	for _, field := range []string{"file", "pdf"} {
		file, header, err := r.FormFile(field)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(file, maxPDFBytes+1))
		file.Close()
		if err != nil {
			return nil, errors.New("Failed to read uploaded file")
		}
		if len(data) > maxPDFBytes {
			return nil, fmt.Errorf("PDF must be at most %d MB", maxPDFBytes>>20)
		}
		if req.FileName == "" && header != nil {
			req.FileName = header.Filename
		}
		req.File = data
		break
	}

	if len(req.File) == 0 {
		return nil, errors.New("file is required")
	}

	return req, nil
}

func sanitizeFileName(name string) string {
	name = strings.TrimSpace(filepath.Base(strings.ReplaceAll(name, "\\", "/")))
	if name == "" || name == "." || name == "/" {
		return "document.pdf"
	}
	return name
}

func extractTitle(data json.RawMessage) string {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return ""
	}
	title, _ := root["title"].(string)
	return strings.TrimSpace(title)
}

func splitText(text string, max int) []string {
	if len(text) <= max {
		return []string{text}
	}

	var chunks []string
	rest := text
	for len(rest) > 0 {
		if len(rest) <= max {
			chunks = append(chunks, rest)
			break
		}

		cut := strings.LastIndex(rest[:max], "\n")
		if cut <= 0 {
			cut = max
		}
		chunk := strings.TrimSpace(rest[:cut])
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
		rest = strings.TrimLeft(rest[cut:], "\n")
	}

	return chunks
}
