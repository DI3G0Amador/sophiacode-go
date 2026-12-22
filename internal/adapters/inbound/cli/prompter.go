package cli

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.Prompter = (*TerminalPrompter)(nil)

// TerminalPrompter prompts the user on a reader/writer pair using a single buffered scanner.
type TerminalPrompter struct {
	scanner *bufio.Scanner
	out     io.Writer
	lang    domain.Lang
}

// NewTerminalPrompter constructs a TerminalPrompter.
func NewTerminalPrompter(in io.Reader, out io.Writer) *TerminalPrompter {
	return &TerminalPrompter{
		scanner: bufio.NewScanner(in),
		out:     out,
		lang:    domain.LangEN,
	}
}

// SetLang configures the prompt language (English default, Portuguese when "pt").
func (p *TerminalPrompter) SetLang(lang domain.Lang) {
	p.lang = domain.NormalizeLang(string(lang))
}

// AskText displays a prompt with an optional default value and reads one line of input.
func (p *TerminalPrompter) AskText(prompt, defaultValue string) (string, error) {
	if strings.TrimSpace(defaultValue) != "" {
		fmt.Fprintf(p.out, "\n? %s [%s]: ", prompt, defaultValue)
	} else {
		fmt.Fprintf(p.out, "\n? %s: ", prompt)
	}

	if !p.scanner.Scan() {
		if err := p.scanner.Err(); err != nil {
			return "", err
		}
		// EOF: return default gracefully so piped runs never crash.
		return defaultValue, nil
	}

	line := strings.TrimSpace(p.scanner.Text())
	if line == "" {
		return defaultValue, nil
	}
	return line, nil
}

// AskChoice displays numbered options and returns the 0-based selected index.
func (p *TerminalPrompter) AskChoice(prompt string, options []string, defaultIdx int) (int, error) {
	if len(options) == 0 {
		return 0, fmt.Errorf("AskChoice requires at least one option")
	}
	if defaultIdx < 0 || defaultIdx >= len(options) {
		defaultIdx = 0
	}

	fmt.Fprintf(p.out, "\n? %s\n", prompt)
	for i, opt := range options {
		marker := " "
		if i == defaultIdx {
			marker = "*"
		}
		fmt.Fprintf(p.out, "  %s %d) %s\n", marker, i+1, opt)
	}

	for {
		if p.lang.IsPT() {
			fmt.Fprintf(p.out, "Escolha [1-%d, padrão %d]: ", len(options), defaultIdx+1)
		} else {
			fmt.Fprintf(p.out, "Choice [1-%d, default %d]: ", len(options), defaultIdx+1)
		}
		if !p.scanner.Scan() {
			if err := p.scanner.Err(); err != nil {
				return 0, err
			}
			return defaultIdx, nil
		}

		raw := strings.TrimSpace(p.scanner.Text())
		if raw == "" {
			return defaultIdx, nil
		}

		n, err := strconv.Atoi(raw)
		if err == nil && n >= 1 && n <= len(options) {
			return n - 1, nil
		}
		if p.lang.IsPT() {
			fmt.Fprintf(p.out, "Opção inválida %q. Digite um número entre 1 e %d.\n", raw, len(options))
		} else {
			fmt.Fprintf(p.out, "Invalid option %q. Enter a number between 1 and %d.\n", raw, len(options))
		}
	}
}
