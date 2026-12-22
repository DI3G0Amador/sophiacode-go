package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

func TestTerminalPrompterAskTextAndChoice(t *testing.T) {
	input := strings.NewReader("\nMy ERP\ninvalid\n2\n")
	var out bytes.Buffer
	p := NewTerminalPrompter(input, &out)

	got1, err := p.AskText("Purpose", "Default")
	if err != nil {
		t.Fatalf("AskText empty failed: %v", err)
	}
	if got1 != "Default" {
		t.Errorf("got %q, want %q", got1, "Default")
	}

	got2, err := p.AskText("Purpose", "Default")
	if err != nil {
		t.Fatalf("AskText custom failed: %v", err)
	}
	if got2 != "My ERP" {
		t.Errorf("got %q, want %q", got2, "My ERP")
	}

	choice, err := p.AskChoice("Classification", []string{"Protected", "Debt", "Ignore"}, 0)
	if err != nil {
		t.Fatalf("AskChoice failed: %v", err)
	}
	if choice != 1 {
		t.Errorf("got choice %d, want 1", choice)
	}
	if !strings.Contains(out.String(), "Invalid option") {
		t.Errorf("expected English invalid option prompt, got:\n%s", out.String())
	}

	// EOF fallback returns default cleanly.
	eofText, err := p.AskText("Remaining", "fallback")
	if err != nil || eofText != "fallback" {
		t.Errorf("expected EOF fallback 'fallback', got (%q, %v)", eofText, err)
	}

	// Portuguese mode via SetLang.
	var ptOut bytes.Buffer
	pPT := NewTerminalPrompter(strings.NewReader("bad\n1\n"), &ptOut)
	pPT.SetLang(domain.LangPT)
	choicePT, err := pPT.AskChoice("Classificação", []string{"Protegido", "Dívida"}, 0)
	if err != nil || choicePT != 0 {
		t.Fatalf("PT AskChoice failed: choice=%d err=%v", choicePT, err)
	}
	if !strings.Contains(ptOut.String(), "Opção inválida") {
		t.Errorf("expected Portuguese invalid option prompt, got:\n%s", ptOut.String())
	}
}
