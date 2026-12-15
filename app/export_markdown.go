package app

import (
	"fmt"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

// renderMarkdown writes the active branch of a conversation as a Markdown
// document a person would want to keep: what was said, which model said it,
// with reasoning folded away and tool calls summarized in one line each.
func renderMarkdown(conv domain.Conversation, branch []domain.Message, modelName func(domain.ModelRef) string, now time.Time) string {
	var b strings.Builder
	title := strings.TrimSpace(conv.Title)
	if title == "" {
		title = "Untitled Chat"
	}
	fmt.Fprintf(&b, "# %s\n\n_Exported from Murmur on %s_\n", title, now.Local().Format("January 2, 2006"))
	if sp := strings.TrimSpace(conv.SystemPrompt); sp != "" {
		b.WriteString("\n> **Instructions:** ")
		b.WriteString(strings.ReplaceAll(sp, "\n", "\n> "))
		b.WriteString("\n")
	}

	for _, msg := range branch {
		var speaker string
		switch msg.Role {
		case domain.RoleUser:
			speaker = "You"
		case domain.RoleAssistant:
			speaker = "Assistant"
			if msg.Model != nil {
				speaker = modelName(*msg.Model)
			}
		default:
			continue
		}
		body := renderParts(msg.Parts)
		if body == "" && msg.ErrorText == "" {
			continue
		}
		if msg.ErrorText != "" {
			if body != "" {
				body += "\n\n"
			}
			body += "> ⚠️ " + msg.ErrorText
		}
		fmt.Fprintf(&b, "\n## %s\n\n%s\n", speaker, body)
	}
	return b.String()
}

func renderParts(parts []domain.Part) string {
	var blocks []string
	var sources []string
	for _, p := range parts {
		switch v := p.(type) {
		case domain.TextPart:
			if t := strings.TrimSpace(v.Text); t != "" {
				blocks = append(blocks, t)
			}
		case domain.ReasoningPart:
			if t := strings.TrimSpace(v.Text); t != "" {
				blocks = append(blocks, "<details>\n<summary>Thinking</summary>\n\n"+t+"\n\n</details>")
			}
		case domain.FilePart:
			blocks = append(blocks, "📎 "+attachmentName(v))
		case domain.ToolPart:
			name := v.Title
			if name == "" {
				name = v.ToolName
			}
			line := "> Used `" + name + "`"
			switch v.State {
			case domain.ToolOutputError:
				line += " (failed)"
			case domain.ToolOutputDenied:
				line += " (denied)"
			}
			blocks = append(blocks, line)
		case domain.ArtifactPart:
			blocks = append(blocks, fmt.Sprintf("> Artifact: **%s** (version %d)", v.Title, v.Version))
		case domain.SourceURLPart:
			label := v.Title
			if label == "" {
				label = v.URL
			}
			sources = append(sources, fmt.Sprintf("- [%s](%s)", escapeLinkText(label), v.URL))
		}
	}
	if len(sources) > 0 {
		blocks = append(blocks, "**Sources**\n\n"+strings.Join(sources, "\n"))
	}
	return strings.Join(blocks, "\n\n")
}

func attachmentName(f domain.FilePart) string {
	if f.Filename != "" {
		return f.Filename
	}
	if u, err := url.Parse(f.URL); err == nil && u.Scheme != "data" {
		if base := path.Base(u.Path); base != "." && base != "/" {
			return base
		}
	}
	return f.MediaType
}

func escapeLinkText(s string) string {
	return strings.NewReplacer("[", `\[`, "]", `\]`).Replace(s)
}

// exportFilename turns a title into a safe default file name.
func exportFilename(title string) string {
	name := strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '-'
		}
		if r < 0x20 {
			return -1
		}
		return r
	}, strings.TrimSpace(title))
	name = strings.Trim(name, ". ")
	if r := []rune(name); len(r) > 80 {
		name = strings.TrimSpace(string(r[:80]))
	}
	if name == "" {
		name = "Chat"
	}
	return name + ".md"
}
