package provider

import (
	"fmt"
	"unicode/utf8"

	"github.com/wonderg/kubemask/pkg/kubemask"
)

const compactIntro = "Explain this fictional Kubernetes Service/Pod mismatch. Each labels row is [key, selector value, Pod value]. null means absent. Initially zero matches. As a control, use selector values as Pod labels for one match. Keep aliases verbatim. Brief plain text, no commands or connectivity claims.\n"

// Prompt is the exact user text before any provider-specific wrapping.
type Prompt struct {
	text string
	full string
}

func fullPrompt(x kubemask.Example) Prompt {
	full := prompt + x.Explanation() + "\nFirst snapshot:\n" + x.Mismatch + "\nControl snapshot:\n" + x.Control
	return Prompt{text: full, full: full}
}

// BuildPrompt constructs only fictional comparison prompts.
func BuildPrompt(x kubemask.Example, compact bool) (Prompt, error) {
	p := fullPrompt(x)
	if compact {
		rows, err := x.Compact()
		if err != nil {
			return Prompt{}, err
		}
		p.text = compactIntro + rows + "\n"
	}
	return p, nil
}

// Text returns the shareable prompt without HTTP or CLI metadata.
func (p Prompt) Text() string { return p.text }

// Estimate is a model-independent heuristic. It accounts separately for
// punctuation and short numeric runs in randomized aliases.
func Estimate(text string) int {
	// Scan without allocating an index per character of an untrusted reply.
	n := 0
	for len(text) > 0 {
		i := 1
		switch c := text[0]; {
		case c == ' ':
			for i < len(text) && text[i] == ' ' {
				i++
			}
			n += (i + 6) / 8
		case c >= '0' && c <= '9':
			for i < len(text) && text[i] >= '0' && text[i] <= '9' {
				i++
			}
			n += (i + 2) / 3
		case letter(c):
			for i < len(text) && letter(text[i]) {
				i++
			}
			n += (i + 3) / 4
		default:
			_, i = utf8.DecodeRuneInString(text)
			n++
		}
		text = text[i:]
	}
	return n
}

func letter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// Stats compares both encodings of the same example, never two random IDs.
func (p Prompt) Stats() string {
	est := Estimate(p.text)
	summary := fmt.Sprintf("Prompt  %d bytes, estimated input=%d tokens", len(p.text), est)
	if p.text != p.full {
		full := Estimate(p.full)
		summary += fmt.Sprintf(" (full %d bytes, ~%d tokens, saved %d bytes and ~%d tokens)", len(p.full), full, len(p.full)-len(p.text), full-est)
	}
	return summary
}
