package parsers

import (
	"bytes"
	"regexp"
	"strconv"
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

var dangerPatterns = []markerSpec{
	{re: regexp.MustCompile("fallbackToDestructiveMigration\\s*\\("), kind: "DESTRUCTIVE_MIGRATION"},
	{re: regexp.MustCompile("(?i)\\bDROP\\s+TABLE\\b"), kind: "DESTRUCTIVE_MIGRATION"},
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

func scanCodeDangerPatterns(content []byte) []ports.LegacyMarker {
	lines := strings.Split(string(content), "\n")
	var markers []ports.LegacyMarker
	for i, line := range lines {
		for _, spec := range dangerPatterns {
			if spec.re.MatchString(line) {
				cleaned := strings.TrimSpace(line)
				if len(cleaned) > 160 {
					cleaned = cleaned[:157] + "..."
				}
				markers = append(markers, ports.LegacyMarker{
					Line: i + 1,
					Kind: spec.kind,
					Text: cleaned,
				})
				break
			}
		}
	}
	return markers
}

func mergeMarkersByLine(base, extra []ports.LegacyMarker) []ports.LegacyMarker {
	if len(extra) == 0 {
		return base
	}
	seen := make(map[string]bool, len(base))
	for _, m := range base {
		key := m.Kind + ":" + strconv.Itoa(m.Line)
		seen[key] = true
	}
	out := base
	for _, m := range extra {
		key := m.Kind + ":" + strconv.Itoa(m.Line)
		if !seen[key] {
			seen[key] = true
			out = append(out, m)
		}
	}
	return out
}
