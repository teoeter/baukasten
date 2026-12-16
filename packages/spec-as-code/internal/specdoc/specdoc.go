// Package specdoc parses the Markdown spec files that the spec-as-code skill
// writes: a flat front matter block followed by headed sections.
package specdoc

import "strings"

// Heading is one Markdown ATX heading. Line is 1-based.
type Heading struct {
	Level int
	Text  string
	Line  int
}

// Doc is a parsed spec file. Line numbers are 1-based throughout.
type Doc struct {
	// Path is the path the caller supplied, kept for reporting.
	Path string
	// HasFrontMatter reports whether the file opens with a closed "---" block.
	HasFrontMatter bool
	// Meta holds the front matter keys and values.
	Meta map[string]string
	// MetaLine maps each front matter key to the line it appears on.
	MetaLine map[string]int
	Headings []Heading
	Lines    []string
	// fenced marks the lines that belong to a code fence, delimiters included.
	fenced []bool
}

// Parse reads a spec file. It never fails: a file without valid front matter
// yields a Doc with HasFrontMatter false, which a check can report on.
func Parse(path string, src []byte) *Doc {
	doc := &Doc{
		Path:     path,
		Meta:     map[string]string{},
		MetaLine: map[string]int{},
		Lines:    strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n"),
	}
	bodyStart := doc.parseFrontMatter()
	doc.parseHeadings(bodyStart)
	return doc
}

// Section returns the lines below the first heading titled title, up to the
// next heading of the same or a higher level, and the line number of the
// first returned line.
func (d *Doc) Section(title string) (lines []string, start int, ok bool) {
	for i, h := range d.Headings {
		if !strings.EqualFold(h.Text, title) {
			continue
		}
		end := len(d.Lines)
		for _, next := range d.Headings[i+1:] {
			if next.Level <= h.Level {
				end = next.Line - 1
				break
			}
		}
		return d.Lines[h.Line:end], h.Line + 1, true
	}
	return nil, 0, false
}

// Fenced reports whether the 1-based line is inside a code fence or is one of
// its delimiters. Text there is an example, not part of the spec's structure.
func (d *Doc) Fenced(line int) bool {
	return line >= 1 && line <= len(d.fenced) && d.fenced[line-1]
}

// parseFrontMatter fills Meta and returns the index of the first body line.
func (d *Doc) parseFrontMatter() int {
	if len(d.Lines) == 0 || strings.TrimSpace(d.Lines[0]) != "---" {
		return 0
	}
	closing := -1
	for i := 1; i < len(d.Lines); i++ {
		if strings.TrimSpace(d.Lines[i]) == "---" {
			closing = i
			break
		}
	}
	if closing == -1 {
		return 0
	}

	d.HasFrontMatter = true
	for i := 1; i < closing; i++ {
		line := d.Lines[i]
		// The front matter is flat. An indented line belongs to a nested
		// value, so its key is not a key of the file.
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		key, value, found := strings.Cut(line, ":")
		key = strings.TrimSpace(key)
		if !found || key == "" || strings.HasPrefix(key, "#") {
			continue
		}
		d.Meta[key] = scalar(value)
		d.MetaLine[key] = i + 1
	}
	return closing + 1
}

func (d *Doc) parseHeadings(bodyStart int) {
	d.fenced = make([]bool, len(d.Lines))
	inFence := false
	for i := bodyStart; i < len(d.Lines); i++ {
		line := d.Lines[i]
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			d.fenced[i] = true
			inFence = !inFence
			continue
		}
		if inFence {
			d.fenced[i] = true
			continue
		}
		level := 0
		for level < len(line) && line[level] == '#' {
			level++
		}
		if level == 0 || level > 6 || level == len(line) || line[level] != ' ' {
			continue
		}
		d.Headings = append(d.Headings, Heading{Level: level, Text: strings.TrimSpace(line[level:]), Line: i + 1})
	}
}

// scalar reads a front matter value: a quoted string is taken as written, and
// an unquoted one ends where a trailing comment starts.
func scalar(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	if strings.HasPrefix(s, "#") {
		return ""
	}
	if value, _, hasComment := strings.Cut(s, " #"); hasComment {
		return strings.TrimSpace(value)
	}
	return s
}
