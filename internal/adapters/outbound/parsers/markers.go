package parsers

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

type markerSpec struct {
	re   *regexp.Regexp
	kind string
}

var legacyMarkers = []markerSpec{
	{re: regexp.MustCompile(`(?i)\bDO NOT TOUCH\b`), kind: "DO NOT TOUCH"},
	{re: regexp.MustCompile(`(?i)\bNÃO MEXER\b`), kind: "NÃO MEXER"},
	{re: regexp.MustCompile(`(?i)\bNAO MEXER\b`), kind: "NAO MEXER"},
	{re: regexp.MustCompile(`\bWORKAROUND\b`), kind: "WORKAROUND"},
	{re: regexp.MustCompile(`\bLEGACY\b`), kind: "LEGACY"},
	{re: regexp.MustCompile(`\bFIXME\b`), kind: "FIXME"},
	{re: regexp.MustCompile(`\bHACK\b`), kind: "HACK"},
	{re: regexp.MustCompile(`\bXXX\b`), kind: "XXX"},
}

func countLines(content []byte) int {
	if len(content) == 0 {
		return 0
	}
	n := bytes.Count(content, []byte{'\n'}) + 1
	if content[len(content)-1] == '\n' {
		n--
	}
	if n < 1 {
		return 1
	}
	return n
}

func scanCommentForMarkers(line int, text string) []ports.LegacyMarker {
	var out []ports.LegacyMarker
	for _, spec := range legacyMarkers {
		if spec.re.MatchString(text) {
			cleaned := strings.TrimSpace(text)
			if len(cleaned) > 160 {
				cleaned = cleaned[:157] + "..."
			}
			out = append(out, ports.LegacyMarker{
				Line: line,
				Kind: spec.kind,
				Text: cleaned,
			})
			break
		}
	}
	return out
}

func scanLinesForMarkers(content []byte) []ports.LegacyMarker {
	lines := strings.Split(string(content), "\n")
	var markers []ports.LegacyMarker
	for i, line := range lines {
		markers = append(markers, scanCommentForMarkers(i+1, line)...)
	}
	return markers
}
