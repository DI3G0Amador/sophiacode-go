package fs

import (
	"testing"
)

func TestLocalStoreHarnessLifecycle(t *testing.T) {
	root := t.TempDir()
	store := NewLocalStore()

	// Missing files return exists=false, err=nil
	if _, exists, err := store.ReadRootFile(root, "CLAUDE.md"); err != nil || exists {
		t.Fatalf("expected missing CLAUDE.md, got exists=%v err=%v", exists, err)
	}
	if _, exists, err := store.ReadMap(root); err != nil || exists {
		t.Fatalf("expected missing MAP.md, got exists=%v err=%v", exists, err)
	}
	if _, exists, err := store.ReadLessons(root); err != nil || exists {
		t.Fatalf("expected missing lessons.md, got exists=%v err=%v", exists, err)
	}

	// Root file write/read + traversal guard
	if err := store.WriteRootFile(root, "CLAUDE.md", "# Custom\n"); err != nil {
		t.Fatalf("WriteRootFile failed: %v", err)
	}
	gotRoot, exists, err := store.ReadRootFile(root, "CLAUDE.md")
	if err != nil || !exists || gotRoot != "# Custom\n" {
		t.Fatalf("ReadRootFile mismatch: got (%q, %v, %v)", gotRoot, exists, err)
	}
	if err := store.WriteRootFile(root, "../escape.md", "bad"); err == nil {
		t.Fatal("expected traversal error on WriteRootFile")
	}

	// Lessons save/read
	if err := store.SaveLessons(root, "# Lessons\n- **[GO]** x -> y\n"); err != nil {
		t.Fatalf("SaveLessons failed: %v", err)
	}
	gotLessons, exists, err := store.ReadLessons(root)
	if err != nil || !exists || gotLessons == "" {
		t.Fatalf("ReadLessons failed: exists=%v err=%v", exists, err)
	}

	// Skills save/list + frontmatter extraction
	emptySkills, err := store.ListSkills(root)
	if err != nil || len(emptySkills) != 0 {
		t.Fatalf("expected empty skills, got (%v, %v)", emptySkills, err)
	}

	skillMD := "---\nname: go-tdd\ndescription: >-\n  Workflow TDD em Go\n  com exit codes.\n---\n\n# Go TDD\n"
	if err := store.SaveSkill(root, "go-tdd", skillMD); err != nil {
		t.Fatalf("SaveSkill failed: %v", err)
	}
	if err := store.SaveSkill(root, "../bad-skill", "x"); err == nil {
		t.Fatal("expected error for invalid skill slug")
	}

	skills, err := store.ListSkills(root)
	if err != nil {
		t.Fatalf("ListSkills failed: %v", err)
	}
	if len(skills) != 1 {
		t.Fatalf("expected 1 skill, got %d", len(skills))
	}
	if skills[0].Name != "go-tdd" || !skills[0].HasSkillMD || skills[0].Description != "Workflow TDD em Go com exit codes." {
		t.Fatalf("unexpected skill info: %+v", skills[0])
	}

	gotSkill, found, err := store.ReadSkill(root, "go-tdd")
	if err != nil || !found || gotSkill != skillMD {
		t.Fatalf("ReadSkill mismatch: found=%v err=%v", found, err)
	}
	deleted, err := store.DeleteSkill(root, "go-tdd")
	if err != nil || !deleted {
		t.Fatalf("DeleteSkill failed: deleted=%v err=%v", deleted, err)
	}
	if _, foundAfter, _ := store.ReadSkill(root, "go-tdd"); foundAfter {
		t.Fatal("expected skill to be deleted")
	}
}
