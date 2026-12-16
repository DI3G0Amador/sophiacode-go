package fs

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.SpecStore = (*LocalStore)(nil)

type tasksJSONDoc struct {
	Slug      string            `json:"slug"`
	Title     string            `json:"title"`
	Status    domain.SpecStatus `json:"status"`
	Tasks     []domain.SpecTask `json:"tasks"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

// ListSpecs enumerates specs from .agents/specs/active/ and .agents/specs/archive/.
func (s *LocalStore) ListSpecs(rootDir string) ([]domain.SpecBoard, error) {
	var all []domain.SpecBoard
	for _, bucket := range []struct {
		dir    string
		status domain.SpecStatus
	}{
		{dir: "active", status: domain.SpecStatusActive},
		{dir: "archive", status: domain.SpecStatusArchived},
	} {
		bucketPath := filepath.Join(rootDir, ".agents", "specs", bucket.dir)
		entries, err := os.ReadDir(bucketPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("read specs/%s directory: %w", bucket.dir, err)
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			board, err := loadSpecDir(filepath.Join(bucketPath, e.Name()), e.Name(), bucket.status)
			if err != nil {
				return nil, err
			}
			all = append(all, *board)
		}
	}

	sort.Slice(all, func(i, j int) bool {
		if all[i].Status != all[j].Status {
			return all[i].Status == domain.SpecStatusActive
		}
		return all[i].Slug < all[j].Slug
	})
	return all, nil
}

// LoadSpec reads a spec by slug from active/ or archive/.
func (s *LocalStore) LoadSpec(rootDir, slug string) (*domain.SpecBoard, error) {
	cleanSlug, err := validateSpecSlug(slug)
	if err != nil {
		return nil, err
	}

	for _, bucket := range []struct {
		dir    string
		status domain.SpecStatus
	}{
		{dir: "active", status: domain.SpecStatusActive},
		{dir: "archive", status: domain.SpecStatusArchived},
	} {
		specDir := filepath.Join(rootDir, ".agents", "specs", bucket.dir, cleanSlug)
		if _, err := os.Stat(specDir); err == nil {
			return loadSpecDir(specDir, cleanSlug, bucket.status)
		}
	}

	return nil, fmt.Errorf("spec %q: %w", cleanSlug, os.ErrNotExist)
}

// SaveSpec writes spec.md, tasks.json, and tasks.md for a SpecBoard.
func (s *LocalStore) SaveSpec(rootDir string, board *domain.SpecBoard, tasksMarkdown string) error {
	if board == nil {
		return fmt.Errorf("cannot save nil spec")
	}
	cleanSlug, err := validateSpecSlug(board.Slug)
	if err != nil {
		return err
	}

	bucket := "active"
	status := board.Status
	if status == "" {
		status = domain.SpecStatusActive
	}
	if status == domain.SpecStatusArchived {
		bucket = "archive"
	}

	specDir := filepath.Join(rootDir, ".agents", "specs", bucket, cleanSlug)
	if err := os.MkdirAll(specDir, 0o755); err != nil {
		return fmt.Errorf("create spec directory %s: %w", cleanSlug, err)
	}

	if err := os.WriteFile(filepath.Join(specDir, "spec.md"), []byte(board.SpecContent), 0o644); err != nil {
		return fmt.Errorf("write spec.md: %w", err)
	}

	tasksSlice := board.Tasks
	if tasksSlice == nil {
		tasksSlice = []domain.SpecTask{}
	}
	doc := tasksJSONDoc{
		Slug:      cleanSlug,
		Title:     board.Title,
		Status:    status,
		Tasks:     tasksSlice,
		UpdatedAt: board.UpdatedAt,
	}
	payload, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal tasks.json: %w", err)
	}
	payload = append(payload, '\n')
	if err := os.WriteFile(filepath.Join(specDir, "tasks.json"), payload, 0o644); err != nil {
		return fmt.Errorf("write tasks.json: %w", err)
	}

	if err := os.WriteFile(filepath.Join(specDir, "tasks.md"), []byte(tasksMarkdown), 0o644); err != nil {
		return fmt.Errorf("write tasks.md: %w", err)
	}
	return nil
}

// ArchiveSpec moves a spec from .agents/specs/active/<slug> to .agents/specs/archive/<slug>.
func (s *LocalStore) ArchiveSpec(rootDir, slug string) error {
	cleanSlug, err := validateSpecSlug(slug)
	if err != nil {
		return err
	}

	srcDir := filepath.Join(rootDir, ".agents", "specs", "active", cleanSlug)
	if _, err := os.Stat(srcDir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("active spec %q: %w", cleanSlug, os.ErrNotExist)
		}
		return fmt.Errorf("stat active spec %q: %w", cleanSlug, err)
	}

	archiveRoot := filepath.Join(rootDir, ".agents", "specs", "archive")
	if err := os.MkdirAll(archiveRoot, 0o755); err != nil {
		return fmt.Errorf("create archive directory: %w", err)
	}

	dstDir := filepath.Join(archiveRoot, cleanSlug)
	if _, err := os.Stat(dstDir); err == nil {
		if err := os.RemoveAll(dstDir); err != nil {
			return fmt.Errorf("clean previous archived spec %q: %w", cleanSlug, err)
		}
	}

	if err := os.Rename(srcDir, dstDir); err != nil {
		return fmt.Errorf("move spec to archive: %w", err)
	}

	board, err := loadSpecDir(dstDir, cleanSlug, domain.SpecStatusArchived)
	if err != nil {
		return err
	}
	board.Status = domain.SpecStatusArchived
	doc := tasksJSONDoc{
		Slug:      board.Slug,
		Title:     board.Title,
		Status:    domain.SpecStatusArchived,
		Tasks:     board.Tasks,
		UpdatedAt: time.Now().UTC(),
	}
	payload, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal archived tasks.json: %w", err)
	}
	payload = append(payload, '\n')
	if err := os.WriteFile(filepath.Join(dstDir, "tasks.json"), payload, 0o644); err != nil {
		return fmt.Errorf("write archived tasks.json: %w", err)
	}
	return nil
}

func loadSpecDir(specDir, slug string, defaultStatus domain.SpecStatus) (*domain.SpecBoard, error) {
	board := &domain.SpecBoard{
		Slug:   slug,
		Title:  slug,
		Status: defaultStatus,
		Tasks:  []domain.SpecTask{},
	}

	if rawSpec, err := os.ReadFile(filepath.Join(specDir, "spec.md")); err == nil {
		board.SpecContent = string(rawSpec)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read spec.md for %s: %w", slug, err)
	}

	if rawTasks, err := os.ReadFile(filepath.Join(specDir, "tasks.json")); err == nil {
		var doc tasksJSONDoc
		if err := json.Unmarshal(rawTasks, &doc); err != nil {
			return nil, fmt.Errorf("parse tasks.json for %s: %w", slug, err)
		}
		if strings.TrimSpace(doc.Title) != "" {
			board.Title = doc.Title
		}
		if doc.Status != "" {
			board.Status = doc.Status
		}
		if doc.Tasks != nil {
			board.Tasks = doc.Tasks
		}
		board.UpdatedAt = doc.UpdatedAt
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read tasks.json for %s: %w", slug, err)
	}

	return board, nil
}

func validateSpecSlug(slug string) (string, error) {
	trimmed := strings.TrimSpace(slug)
	if !skillSlugRe.MatchString(trimmed) {
		return "", fmt.Errorf("invalid spec slug %q (allowed: letters, digits, '-' and '_')", slug)
	}
	return trimmed, nil
}
