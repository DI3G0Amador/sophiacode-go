package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestTerminalPrompterAskTextAndChoice(t *testing.T) {
	input := strings.NewReader("\nMeu ERP\ninvalid\n2\n")
	var out bytes.Buffer
	p := NewTerminalPrompter(input, &out)

	got1, err := p.AskText("Propósito", "Padrao")
	if err != nil {
		t.Fatalf("AskText empty failed: %v", err)
	}
	if got1 != "Padrao" {
		t.Errorf("got %q, want %q", got1, "Padrao")
	}

	got2, err := p.AskText("Propósito", "Padrao")
	if err != nil {
		t.Fatalf("AskText custom failed: %v", err)
	}
	if got2 != "Meu ERP" {
		t.Errorf("got %q, want %q", got2, "Meu ERP")
	}

	choice, err := p.AskChoice("Classificação", []string{"Protegido", "Dívida", "Ignorar"}, 0)
	if err != nil {
		t.Fatalf("AskChoice failed: %v", err)
	}
	if choice != 1 {
		t.Errorf("got choice %d, want 1", choice)
	}
	if !strings.Contains(out.String(), "Opção inválida") {
		t.Errorf("expected invalid option prompt, got:\n%s", out.String())
	}

	// EOF fallback returns default cleanly.
	eofText, err := p.AskText("Restante", "fallback")
	if err != nil || eofText != "fallback" {
		t.Errorf("expected EOF fallback 'fallback', got (%q, %v)", eofText, err)
	}
}
