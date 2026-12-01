package domain

import (
	"fmt"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Card text is restricted Markdown, so every card renders in the same visual
// language on every client and cannot carry markup or scripts. Allowed:
//
//   - paragraphs and line breaks
//   - subheadings ## and ### (the card title is a separate field)
//   - *italic* and **bold**
//   - `inline code` and fenced code blocks
//   - bulleted and numbered lists, nested at most MaxListDepth deep
//   - blockquotes
//   - links to http(s) URLs
//
// Not allowed: raw HTML, images (use an image media item), # and ####+
// headings, indented code blocks, horizontal rules. Tables and footnotes are
// not enabled, so their syntax stays plain text.

// MaxListDepth is how deeply lists may nest.
const MaxListDepth = 2

var markdown = goldmark.New()

// ValidateMarkdown returns an error naming the first construct outside the
// allowlist. Empty text is valid.
func ValidateMarkdown(src string) error {
	source := []byte(src)
	doc := markdown.Parser().Parse(text.NewReader(source))
	var problem error
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if err := checkNode(n, source); err != nil {
			problem = err
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return problem
}

func checkNode(n ast.Node, source []byte) error {
	switch node := n.(type) {
	case *ast.Document, *ast.Paragraph, *ast.TextBlock, *ast.Text, *ast.String,
		*ast.Emphasis, *ast.CodeSpan, *ast.Blockquote, *ast.ListItem:
		return nil
	case *ast.Heading:
		if node.Level != 2 && node.Level != 3 {
			return fmt.Errorf("markdown: only ## and ### headings are allowed, found a level %d heading", node.Level)
		}
		return nil
	case *ast.FencedCodeBlock:
		return nil
	case *ast.List:
		if depth := listDepth(node); depth > MaxListDepth {
			return fmt.Errorf("markdown: lists may nest at most %d deep, found %d", MaxListDepth, depth)
		}
		return nil
	case *ast.Link:
		return checkURL(string(node.Destination))
	case *ast.AutoLink:
		if node.AutoLinkType != ast.AutoLinkURL {
			return fmt.Errorf("markdown: only http(s) links are allowed")
		}
		return checkURL(string(node.URL(source)))
	case *ast.RawHTML, *ast.HTMLBlock:
		return fmt.Errorf("markdown: HTML is not allowed")
	case *ast.Image:
		return fmt.Errorf("markdown: images are not allowed in text; use an image media item")
	case *ast.CodeBlock:
		return fmt.Errorf("markdown: indented code blocks are not allowed; use a fenced code block")
	case *ast.ThematicBreak:
		return fmt.Errorf("markdown: horizontal rules are not allowed")
	default:
		return fmt.Errorf("markdown: %s is not allowed", n.Kind())
	}
}

func listDepth(n ast.Node) int {
	depth := 0
	for p := n; p != nil; p = p.Parent() {
		if p.Kind() == ast.KindList {
			depth++
		}
	}
	return depth
}

func checkURL(u string) error {
	lower := strings.ToLower(strings.TrimSpace(u))
	if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") {
		return fmt.Errorf("markdown: links must be http(s) URLs, found %q", u)
	}
	return nil
}

// MarkdownPlainText returns the text of restricted Markdown without markup,
// one block per line.
func MarkdownPlainText(src string) string {
	source := []byte(src)
	doc := markdown.Parser().Parse(text.NewReader(source))
	var b strings.Builder
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		switch node := n.(type) {
		case *ast.Text:
			if entering {
				b.Write(node.Segment.Value(source))
				if node.SoftLineBreak() || node.HardLineBreak() {
					b.WriteByte(' ')
				}
			}
		case *ast.String:
			if entering {
				b.Write(node.Value)
			}
		case *ast.FencedCodeBlock:
			if entering {
				lines := node.Lines()
				for i := 0; i < lines.Len(); i++ {
					seg := lines.At(i)
					b.Write(seg.Value(source))
				}
			}
		case *ast.Paragraph, *ast.Heading, *ast.TextBlock:
			if !entering {
				b.WriteByte('\n')
			}
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(b.String())
}
