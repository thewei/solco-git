package aicommit

import "strings"

// Draft is a proposed commit message.
type Draft struct {
	Subject string
	Body    string
}

// ParseDraft reads a model's reply as a message: code fences and wrapping
// quotes are dropped, the first line is the subject and what follows the first
// blank line the body.
func ParseDraft(reply string) (Draft, error) {
	text := strings.TrimSpace(strings.ReplaceAll(reply, "\r\n", "\n"))
	if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(text, "```")
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			text = text[i+1:] // the fence's language tag
		}
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), "```"))
	}
	for _, q := range []string{`"`, `'`, "`"} {
		if len(text) > 1 && strings.HasPrefix(text, q) && strings.HasSuffix(text, q) && strings.Count(text, q) == 2 {
			text = strings.TrimSpace(text[1 : len(text)-1])
		}
	}
	subject, rest, _ := strings.Cut(text, "\n")
	subject = strings.TrimSpace(subject)
	if i := strings.IndexAny(strings.ToLower(subject), ":"); i > 0 && i < 18 {
		switch strings.ToLower(strings.TrimSpace(subject[:i])) {
		case "subject", "commit message", "message", "title":
			subject = strings.TrimSpace(subject[i+1:])
		}
	}
	if subject == "" {
		return Draft{}, ErrEmptyDraft
	}
	return Draft{Subject: subject, Body: strings.TrimSpace(rest)}, nil
}
