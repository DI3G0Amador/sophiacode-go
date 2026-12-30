package parsers

import (
	"slices"
	"testing"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

func TestGoParser(t *testing.T) {
	src := `package billing

import (
	"fmt"
	"sophiacode/internal/core/domain"
)

type Calculator interface {
	Calculate(amount int) int
}

type InvoiceService struct{}

// HACK: legado do ERP antigo - NAO MEXER sem validar imposto
func (s *InvoiceService) Process(n int) error {
	if n > 0 {
		for i := 0; i < n; i++ {
			if i%2 == 0 {
				if i > 4 {
					if i > 6 {
						fmt.Println(i)
					}
				}
			}
		}
	}
	return helper()
}

func helper() error {
	_ = domain.NodeKindCode
	return nil
}
`
	p := NewGoParser()
	if !p.Supports("internal/billing/service.go") {
		t.Fatal("expected GoParser to support .go file")
	}

	parsed, err := p.Parse("internal/billing/service.go", []byte(src))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if parsed.Language != "Go" {
		t.Errorf("got language %q, want Go", parsed.Language)
	}
	if !slices.Equal(parsed.Imports, []string{"fmt", "sophiacode/internal/core/domain"}) {
		t.Errorf("unexpected imports: %v", parsed.Imports)
	}
	if parsed.MaxNesting < 5 {
		t.Errorf("expected MaxNesting >= 5, got %d", parsed.MaxNesting)
	}
	if len(parsed.Markers) == 0 {
		t.Fatal("expected legacy marker to be detected")
	}

	var foundMethod, foundIface bool
	for _, sym := range parsed.Symbols {
		if sym.Kind == domain.SymbolKindInterface && sym.Name == "Calculator" && sym.Exported {
			foundIface = true
		}
		if sym.Kind == domain.SymbolKindMethod && sym.Name == "InvoiceService.Process" && sym.Exported {
			foundMethod = true
			if !slices.Contains(sym.Calls, "fmt.Println") || !slices.Contains(sym.Calls, "helper") {
				t.Errorf("expected Calls to include fmt.Println and helper, got %v", sym.Calls)
			}
		}
	}
	if !foundIface || !foundMethod {
		t.Fatalf("missing expected symbols: iface=%v method=%v (symbols=%+v)", foundIface, foundMethod, parsed.Symbols)
	}
}

func TestTypeScriptParser(t *testing.T) {
	src := `import { runInitFlow } from '../core/orchestrator.js';
import 'dotenv/config';
const fs = require('fs/promises');

export interface TaskConfig {
  id: string;
}

export type Mode = 'chat' | 'menu';

// WORKAROUND: keep legacy token parser intact
export async function runTask(name: string): Promise<void> {
  if (name) {
    for (const ch of name) {
      if (ch === '{') {
        console.log("{not-a-block}");
      }
    }
  }
}

export const buildPrompt = (ctx: string) => {
  return ctx.trim();
};

export class Runner {}
`
	p := NewTypeScriptParser()
	if !p.Supports("src/commands/task.ts") {
		t.Fatal("expected TypeScriptParser to support .ts")
	}

	parsed, err := p.Parse("src/commands/task.ts", []byte(src))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if parsed.Language != "TypeScript" {
		t.Errorf("got language %q, want TypeScript", parsed.Language)
	}
	wantImports := []string{"../core/orchestrator.js", "dotenv/config", "fs/promises"}
	for _, imp := range wantImports {
		if !slices.Contains(parsed.Imports, imp) {
			t.Errorf("missing import %q in %v", imp, parsed.Imports)
		}
	}

	wantNames := map[string]domain.SymbolKind{
		"TaskConfig":  domain.SymbolKindInterface,
		"Mode":        domain.SymbolKindType,
		"runTask":     domain.SymbolKindFunc,
		"buildPrompt": domain.SymbolKindFunc,
		"Runner":      domain.SymbolKindClass,
	}
	found := make(map[string]domain.Symbol)
	for _, sym := range parsed.Symbols {
		found[sym.Name] = sym
	}
	for name, kind := range wantNames {
		sym, ok := found[name]
		if !ok {
			t.Errorf("missing symbol %q", name)
			continue
		}
		if sym.Kind != kind || !sym.Exported {
			t.Errorf("symbol %q mismatch: %+v", name, sym)
		}
	}
	if len(parsed.Markers) != 1 || parsed.Markers[0].Kind != "WORKAROUND" {
		t.Errorf("expected WORKAROUND marker, got %+v", parsed.Markers)
	}
}

func TestGenericParser(t *testing.T) {
	p := NewGenericParser()
	parsed, err := p.Parse("migrations/001.sql", []byte("-- FIXME: index pending\nSELECT 1;\n"))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if parsed.Language != "SQL" {
		t.Errorf("got language %q, want SQL", parsed.Language)
	}
	if parsed.Lines != 2 {
		t.Errorf("got %d lines, want 2", parsed.Lines)
	}
	if len(parsed.Markers) != 1 || parsed.Markers[0].Kind != "FIXME" {
		t.Errorf("expected FIXME marker, got %+v", parsed.Markers)
	}
}

func TestTypeScriptParserIgnoresNestedSymbols(t *testing.T) {
	src := `declare module '@tanstack/react-router' {
  interface Register {
    router: unknown;
  }
}

export const BlueprintBackground: React.FC = () => {
  const render = () => {
    return 1;
  };
  return render();
};
`
	p := NewTypeScriptParser()
	parsed, err := p.Parse("src/components/BlueprintBackground.tsx", []byte(src))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(parsed.Symbols) != 1 || parsed.Symbols[0].Name != "BlueprintBackground" {
		t.Fatalf("expected only top-level symbol BlueprintBackground, got %+v", parsed.Symbols)
	}
}

func TestKotlinAndDestructiveMigrationDetection(t *testing.T) {
	p := NewGenericParser()

	ktSrc := "package com.demo.db\nval db = builder.fallbackToDestructiveMigration().build()\n"
	parsedKT, err := p.Parse("app/src/main/java/AppDatabase.kt", []byte(ktSrc))
	if err != nil {
		t.Fatalf("Parse Kotlin failed: %v", err)
	}
	if parsedKT.Language != "Kotlin" {
		t.Errorf("got language %q, want Kotlin", parsedKT.Language)
	}
	if len(parsedKT.Markers) != 1 || parsedKT.Markers[0].Kind != "DESTRUCTIVE_MIGRATION" || parsedKT.Markers[0].Line != 2 {
		t.Fatalf("expected DESTRUCTIVE_MIGRATION marker on line 2, got %+v", parsedKT.Markers)
	}

	sqlSrc := "DROP TABLE users;\n"
	parsedSQL, err := p.Parse("migrations/002_reset.sql", []byte(sqlSrc))
	if err != nil {
		t.Fatalf("Parse SQL failed: %v", err)
	}
	if len(parsedSQL.Markers) != 1 || parsedSQL.Markers[0].Kind != "DESTRUCTIVE_MIGRATION" {
		t.Fatalf("expected DESTRUCTIVE_MIGRATION marker in SQL, got %+v", parsedSQL.Markers)
	}
}

func TestPythonParser(t *testing.T) {
	src := `import os, pkg.utils as utils
from app.core import config
from . import helpers, models
from ..shared.auth import verify

"""
def fake_in_docstring():
    pass
# LEGACY: ignored inside docstring
"""

class InvoiceService:
    def run(self):
        return True

# LEGACY: keep exact rounding behavior
async def process_invoice(items):
    if items:
        for item in items:
            if item:
                while True:
                    try:
                        break
                    except Exception:
                        pass
    query = "DROP TABLE temp_invoices"
    return query

def _internal_helper():
    return None
`
	p := NewPythonParser()
	if !p.Supports("app/billing/service.py") {
		t.Fatal("expected PythonParser to support .py files")
	}
	if p.Supports("app/billing/service.go") {
		t.Fatal("expected PythonParser not to support .go files")
	}

	parsed, err := p.Parse("app/billing/service.py", []byte(src))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if parsed.Language != "Python" {
		t.Errorf("got language %q, want Python", parsed.Language)
	}

	for _, wantImp := range []string{"os", "pkg.utils", "app.core", ".helpers", ".models", "..shared.auth"} {
		if !slices.Contains(parsed.Imports, wantImp) {
			t.Errorf("missing import %q in %v", wantImp, parsed.Imports)
		}
	}

	found := make(map[string]domain.Symbol)
	for _, s := range parsed.Symbols {
		found[s.Name] = s
	}
	if _, ok := found["fake_in_docstring"]; ok {
		t.Errorf("docstring function should be ignored, got symbols: %+v", parsed.Symbols)
	}
	if cls, ok := found["InvoiceService"]; !ok || cls.Kind != domain.SymbolKindClass || !cls.Exported || cls.EndLine <= cls.Line {
		t.Errorf("unexpected InvoiceService symbol: %+v (all=%+v)", cls, parsed.Symbols)
	}
	if fn, ok := found["process_invoice"]; !ok || fn.Kind != domain.SymbolKindFunc || !fn.Exported || fn.EndLine <= fn.Line {
		t.Errorf("unexpected process_invoice symbol: %+v (all=%+v)", fn, parsed.Symbols)
	}
	if priv, ok := found["_internal_helper"]; !ok || priv.Exported {
		t.Errorf("expected _internal_helper to be unexported, got %+v", priv)
	}
	if parsed.MaxNesting < 5 {
		t.Errorf("expected MaxNesting >= 5, got %d", parsed.MaxNesting)
	}

	var hasLegacy, hasDestructive bool
	for _, m := range parsed.Markers {
		if m.Kind == "LEGACY" {
			hasLegacy = true
		}
		if m.Kind == "DESTRUCTIVE_MIGRATION" {
			hasDestructive = true
		}
	}
	if !hasLegacy || !hasDestructive {
		t.Errorf("expected LEGACY and DESTRUCTIVE_MIGRATION markers, got %+v", parsed.Markers)
	}
}

func TestBlueprintParserRustAndPHP(t *testing.T) {
	rustBP := domain.LanguageBlueprint{
		ID:         "rust",
		Name:       "Rust",
		Language:   "Rust",
		Extensions: []string{".rs"},
		ImportPatterns: []string{
			`^\s*use\s+([^;]+);`,
		},
		SymbolRules: []domain.BlueprintSymbolRule{
			{Kind: domain.SymbolKindFunc, Pattern: `^\s*(?:pub\s+)?fn\s+([A-Za-z_][\w]*)`},
			{Kind: domain.SymbolKindType, Pattern: `^\s*(?:pub\s+)?struct\s+([A-Za-z_][\w]*)`},
		},
		DangerPatterns: []domain.BlueprintDangerPattern{
			{Code: "UNSAFE_BLOCK", Pattern: `\bunsafe\s*\{`, Severity: domain.SeverityHigh, Message: "unsafe block"},
			{Code: "UNWRAP_IN_PROD", Pattern: `\.unwrap\s*\(`, Severity: domain.SeverityMedium, Message: "unwrap in prod", IgnoreInTests: true},
		},
	}

	p := NewBlueprintParser([]domain.LanguageBlueprint{rustBP})
	if !p.Supports("src/main.rs") || p.Supports("src/main.go") {
		t.Fatal("unexpected Supports result for BlueprintParser")
	}

	src := `use std::io;

pub struct Server {}

pub fn start() {
    let _x = load().unwrap();
    unsafe { raw_call(); }
}
`
	parsed, err := p.Parse("src/main.rs", []byte(src))
	if err != nil {
		t.Fatalf("Parse rust failed: %v", err)
	}
	if parsed.Language != "Rust" {
		t.Errorf("got language %q, want Rust", parsed.Language)
	}
	if !slices.Equal(parsed.Imports, []string{"std::io"}) {
		t.Errorf("unexpected imports: %v", parsed.Imports)
	}
	if len(parsed.Symbols) != 2 || parsed.Symbols[0].Name != "Server" || parsed.Symbols[1].Name != "start" {
		t.Errorf("unexpected symbols: %+v", parsed.Symbols)
	}
	var gotUnsafe, gotUnwrap bool
	for _, m := range parsed.Markers {
		if m.Kind == "UNSAFE_BLOCK" && m.Severity == domain.SeverityHigh {
			gotUnsafe = true
		}
		if m.Kind == "UNWRAP_IN_PROD" && m.IgnoreInTests {
			gotUnwrap = true
		}
	}
	if !gotUnsafe || !gotUnwrap {
		t.Errorf("expected UNSAFE_BLOCK and UNWRAP_IN_PROD markers, got %+v", parsed.Markers)
	}
}
