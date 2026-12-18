package blog

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"gorm.io/gorm"
)

var (
	fenceOpening        = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	rawImageTag         = regexp.MustCompile(`(?i)<img[\s/>]`)
	referenceDefinition = regexp.MustCompile(`^ {0,3}\[((?:[^\]\\]|\\.)+)\]:[ \t]*(?:<([^>\n]*)>|(\S+))`)
	labelWhitespace     = regexp.MustCompile(`\s+`)
)

// markdownImageDestinations lists every image destination in Markdown, outside
// code, and whether raw HTML <img> tags appear. It over-approximates on purpose:
// nested and malformed images are still reported so nothing slips through.
func markdownImageDestinations(markdown string) ([]string, bool) {
	text := stripCodeSpans(stripFencedCode(markdown))
	definitions := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		if match := referenceDefinition.FindStringSubmatch(line); match != nil {
			label := normalizeLabel(match[1])
			if _, exists := definitions[label]; !exists {
				definitions[label] = unescapeMarkdown(match[2] + match[3])
			}
		}
	}
	var destinations []string
	for i := 0; i+1 < len(text); i++ {
		if text[i] != '!' || text[i+1] != '[' || escaped(text, i) {
			continue
		}
		end := closingBracket(text, i+1)
		if end < 0 {
			continue
		}
		alt := text[i+2 : end]
		next := end + 1
		switch {
		case next < len(text) && text[next] == '(':
			if destination := inlineDestination(text, next+1); destination != "" {
				destinations = append(destinations, unescapeMarkdown(destination))
			}
		case next < len(text) && text[next] == '[':
			label := alt
			if close := strings.IndexByte(text[next:], ']'); close > 1 {
				label = text[next+1 : next+close]
			}
			if destination, ok := definitions[normalizeLabel(label)]; ok {
				destinations = append(destinations, destination)
			}
		default:
			if destination, ok := definitions[normalizeLabel(alt)]; ok {
				destinations = append(destinations, destination)
			}
		}
	}
	return destinations, rawImageTag.MatchString(text)
}

// validateMarkdownImages only accepts body images that are existing media
// library uploads referenced by their relative library path. The error names
// the first rejected image so the author can find it in a long body.
func validateMarkdownImages(db *gorm.DB, label, markdown string) error {
	destinations, rawHTML := markdownImageDestinations(markdown)
	if rawHTML {
		return invalid(label + "不支持 HTML 图片标签，请用工具栏从媒体库插入图片")
	}
	checked := map[string]bool{}
	var external, missing []string
	for _, destination := range destinations {
		if checked[destination] {
			continue
		}
		checked[destination] = true
		if !relativeMediaPath(destination) {
			external = append(external, destination)
			continue
		}
		err := validateMedia(db, destination)
		if decoded, decodeErr := url.PathUnescape(destination); IsValidationError(err) && decodeErr == nil && decoded != destination {
			err = validateMedia(db, decoded)
		}
		if IsValidationError(err) {
			missing = append(missing, destination)
		} else if err != nil {
			return err
		}
	}
	total := len(external) + len(missing)
	if total == 0 {
		return nil
	}
	suffix := ""
	if total > 1 {
		suffix = fmt.Sprintf("（共 %d 张不符合）", total)
	}
	if len(external) > 0 {
		return invalid(fmt.Sprintf("%s只能插入媒体库中的图片，请先上传到媒体库再用工具栏插入：%s%s", label, quoteImage(external[0]), suffix))
	}
	return invalid(fmt.Sprintf("%s的图片不在媒体库中（可能已删除，或不是通过上传加入媒体库）：%s%s", label, quoteImage(missing[0]), suffix))
}

func quoteImage(destination string) string {
	runes := []rune(destination)
	if len(runes) > 120 {
		destination = string(runes[:117]) + "..."
	}
	return "「" + destination + "」"
}

func relativeMediaPath(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && !parsed.IsAbs() && parsed.Host == "" && value != "" &&
		!strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "\\")
}

func stripFencedCode(markdown string) string {
	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	fence := ""
	for i, line := range lines {
		if fence != "" {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == "" {
				fence = ""
			}
			lines[i] = ""
			continue
		}
		if match := fenceOpening.FindStringSubmatch(line); match != nil {
			fence = match[1]
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}

func stripCodeSpans(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); {
		if text[i] != '`' || escaped(text, i) {
			out.WriteByte(text[i])
			i++
			continue
		}
		run := i
		for run < len(text) && text[run] == '`' {
			run++
		}
		delimiter := text[i:run]
		closing := -1
		for search := run; search < len(text); {
			index := strings.Index(text[search:], delimiter)
			if index < 0 {
				break
			}
			at := search + index
			after := at + len(delimiter)
			if after < len(text) && text[after] == '`' {
				for after < len(text) && text[after] == '`' {
					after++
				}
				search = after
				continue
			}
			closing = at
			break
		}
		if closing < 0 {
			out.WriteString(delimiter)
			i = run
			continue
		}
		out.WriteString(strings.Repeat(" ", closing+len(delimiter)-i))
		i = closing + len(delimiter)
	}
	return out.String()
}

func escaped(text string, index int) bool {
	count := 0
	for i := index - 1; i >= 0 && text[i] == '\\'; i-- {
		count++
	}
	return count%2 == 1
}

func closingBracket(text string, open int) int {
	depth := 0
	for i := open; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func inlineDestination(text string, start int) string {
	i := start
	for i < len(text) && strings.ContainsRune(" \t\n", rune(text[i])) {
		i++
	}
	if i < len(text) && text[i] == '<' {
		if end := strings.IndexAny(text[i+1:], ">\n"); end >= 0 && text[i+1+end] == '>' {
			return text[i+1 : i+1+end]
		}
		return ""
	}
	begin, depth := i, 0
	for ; i < len(text); i++ {
		c := text[i]
		if c == '\\' && i+1 < len(text) {
			i++
			continue
		}
		if c == ' ' || c == '\t' || c == '\n' {
			break
		}
		if c == '(' {
			depth++
		}
		if c == ')' {
			if depth == 0 {
				break
			}
			depth--
		}
	}
	return text[begin:i]
}

func unescapeMarkdown(value string) string {
	var out strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] == '\\' && i+1 < len(value) && strings.ContainsRune("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", rune(value[i+1])) {
			i++
		}
		out.WriteByte(value[i])
	}
	return out.String()
}

func normalizeLabel(label string) string {
	return strings.ToLower(labelWhitespace.ReplaceAllString(strings.TrimSpace(label), " "))
}
