package parsers

import (
	"path"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.LanguageParser = (*GenericParser)(nil)

var extensionLanguageMap = map[string]string{
	".py":     "Python",
	".json":   "JSON",
	".yaml":   "YAML",
	".yml":    "YAML",
	".toml":   "TOML",
	".md":     "Markdown",
	".sql":    "SQL",
	".sh":     "Shell",
	".ps1":    "PowerShell",
	".html":   "HTML",
	".css":    "CSS",
	".scss":   "SCSS",
	".mod":    "GoMod",
	".sum":    "GoSum",
	".rs":     "Rust",
	".java":   "Java",
	".kt":     "Kotlin",
	".kts":    "Kotlin",
	".gradle": "Gradle",
	".xml":    "XML",
	".cs":     "C#",
}

// GenericParser provides baseline line counts and legacy marker detection for other text files.
type GenericParser struct{}

// NewGenericParser constructs a GenericParser.
func NewGenericParser() *GenericParser {
	return &GenericParser{}
}

// Supports acts as a fallback for any file path.
func (p *GenericParser) Supports(_ string) bool {
	return true
}

// Language returns a generic fallback label.
func (p *GenericParser) Language() string {
	return "Text"
}

// Parse counts lines and scans for legacy markers.
func (p *GenericParser) Parse(relPath string, content []byte) (ports.ParsedFile, error) {
	ext := strings.ToLower(path.Ext(relPath))
	lang := extensionLanguageMap[ext]
	if lang == "" {
		base := strings.ToLower(path.Base(relPath))
		switch base {
		case "dockerfile":
			lang = "Docker"
		case "makefile":
			lang = "Makefile"
		default:
			lang = "Text"
		}
	}

	markers := mergeMarkersByLine(scanLinesForMarkers(content), scanCodeDangerPatterns(content))
	return ports.ParsedFile{
		Language: lang,
		Lines:    countLines(content),
		Markers:  markers,
	}, nil
}
