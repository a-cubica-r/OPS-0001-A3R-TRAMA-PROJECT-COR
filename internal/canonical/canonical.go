// Package canonical parses the canonical Markdown of commands and subagents and
// renders it for each driver. The frontmatter supports only scalars and the
// one-level maps claude and opencode.
package canonical

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Document is one canonical command or subagent.
type Document struct {
	Name        string
	Description string
	Body        string
	Source      string
	Version     string
	Claude      map[string]string
	OpenCode    map[string]string
}

var errInvalid = errors.New("invalid canonical frontmatter")

// Parse reads a canonical document. The frontmatter must start on the first
// line and close with ---; name and description are required.
func Parse(data []byte) (Document, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return Document{}, errInvalid
	}
	rest := text[len("---\n"):]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return Document{}, errInvalid
	}
	front := rest[:end]
	body := rest[end+len("\n---"):]
	body = strings.TrimPrefix(body, "\n")

	doc := Document{Claude: map[string]string{}, OpenCode: map[string]string{}, Body: body}
	var current map[string]string
	indent := -1
	nestedPrefix := ""
	nestedIndent := -1
	for _, raw := range strings.Split(front, "\n") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if raw[0] == ' ' || raw[0] == '\t' {
			if current == nil {
				return Document{}, errInvalid
			}
			level := 0
			for level < len(raw) && (raw[level] == ' ' || raw[level] == '\t') {
				level++
			}
			if nestedPrefix != "" {
				if nestedIndent < 0 {
					nestedIndent = level
				}
				if level != nestedIndent {
					return Document{}, errInvalid
				}
				key, value, err := splitLine(raw)
				if err != nil || value == "" {
					return Document{}, errInvalid
				}
				current[nestedPrefix+key] = value
				continue
			}
			if indent < 0 {
				indent = level
			}
			if level != indent {
				return Document{}, errInvalid
			}
			key, value, err := splitLine(raw)
			if err != nil {
				return Document{}, errInvalid
			}
			if value == "" {
				nestedPrefix = key + "."
				nestedIndent = -1
				continue
			}
			current[key] = value
			continue
		}
		key, value, err := splitLine(raw)
		if err != nil {
			return Document{}, errInvalid
		}
		indent = -1
		nestedPrefix = ""
		nestedIndent = -1
		switch key {
		case "name":
			doc.Name = value
			current = nil
		case "description":
			doc.Description = value
			current = nil
		case "source":
			doc.Source = value
			current = nil
		case "version":
			doc.Version = value
			current = nil
		case "claude":
			if value != "" {
				return Document{}, errInvalid
			}
			current = doc.Claude
		case "opencode":
			if value != "" {
				return Document{}, errInvalid
			}
			current = doc.OpenCode
		default:
			return Document{}, errInvalid
		}
	}
	if nestedPrefix != "" && nestedIndent < 0 {
		return Document{}, errInvalid
	}
	if doc.Description == "" {
		return Document{}, errInvalid
	}
	return doc, nil
}

// SkillMeta reads only name and description from a SKILL.md frontmatter,
// ignoring other scalar keys that the Agent Skills standard allows.
func SkillMeta(data []byte) (name, description string, err error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return "", "", errInvalid
	}
	rest := text[len("---\n"):]
	end := strings.Index(rest, "\n---\n")
	front := ""
	if end < 0 {
		if !strings.HasSuffix(rest, "\n---") {
			return "", "", errInvalid
		}
		front = strings.TrimSuffix(rest, "\n---")
	} else {
		front = rest[:end]
	}
	for _, raw := range strings.Split(front, "\n") {
		if strings.TrimSpace(raw) == "" || raw[0] == ' ' || raw[0] == '\t' {
			continue
		}
		key, value, splitErr := splitLine(raw)
		if splitErr != nil {
			continue
		}
		switch key {
		case "name":
			name = value
		case "description":
			description = value
		}
	}
	if name == "" || description == "" {
		return "", "", errInvalid
	}
	return name, description, nil
}

// Render returns the document in the agent's format. Subagents get
// "mode: subagent" for OpenCode.
func (d Document) Render(agent string, subagent bool) ([]byte, error) {
	var b strings.Builder
	b.WriteString("---\n")
	switch agent {
	case "claude":
		fmt.Fprintf(&b, "name: %s\n", yamlValue(d.Name))
		fmt.Fprintf(&b, "description: %s\n", yamlValue(d.Description))
		writeMap(&b, d.Claude)
	case "opencode":
		fmt.Fprintf(&b, "description: %s\n", yamlValue(d.Description))
		values := d.OpenCode
		if subagent {
			b.WriteString("mode: subagent\n")
			values = make(map[string]string, len(d.OpenCode))
			for key, value := range d.OpenCode {
				if key != "mode" {
					values[key] = value
				}
			}
		}
		writeMap(&b, values)
	default:
		return nil, fmt.Errorf("unknown agent %q", agent)
	}
	b.WriteString("---\n")
	b.WriteString(d.Body)
	return []byte(b.String()), nil
}

func writeMap(b *strings.Builder, values map[string]string) {
	scalars := make([]string, 0, len(values))
	groups := map[string][]string{}
	for key := range values {
		if idx := strings.IndexByte(key, '.'); idx > 0 {
			group := key[:idx]
			groups[group] = append(groups[group], key[idx+1:])
			continue
		}
		scalars = append(scalars, key)
	}
	sort.Strings(scalars)
	for _, key := range scalars {
		fmt.Fprintf(b, "%s: %s\n", key, yamlValue(values[key]))
	}
	names := make([]string, 0, len(groups))
	for name := range groups {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(b, "%s:\n", name)
		sort.Strings(groups[name])
		for _, key := range groups[name] {
			fmt.Fprintf(b, "  %s: %s\n", key, yamlValue(values[name+"."+key]))
		}
	}
}

func splitLine(line string) (key, value string, err error) {
	line = strings.TrimSpace(line)
	idx := strings.IndexByte(line, ':')
	if idx <= 0 {
		return "", "", errInvalid
	}
	key = strings.TrimSpace(line[:idx])
	value = strings.TrimSpace(line[idx+1:])
	if key == "" || strings.ContainsAny(key, " \t") {
		return "", "", errInvalid
	}
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') ||
			(value[0] == '\'' && value[len(value)-1] == '\'') {
			value = value[1 : len(value)-1]
		}
	}
	return key, value, nil
}

func yamlValue(value string) string {
	if value == "" || strings.ContainsAny(value, ":#") ||
		strings.HasPrefix(value, " ") || strings.HasSuffix(value, " ") {
		return strconv.Quote(value)
	}
	return value
}
