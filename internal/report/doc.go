package report

import (
	"regexp"
	"strings"
)

// What publishing a Report does to a thread's document, as pure text: tick the
// checkboxes it names (by their text, never by position: the document may have
// changed since the draft) and add one line at the end of its Logbook (a
// `## Logbook` section, made at the end when there is none). Code fences are
// left alone.

var (
	fence       = regexp.MustCompile("^\\s*(```|~~~)")
	openBox     = regexp.MustCompile(`^(\s*[-*+] )\[ \] (.+?)\s*$`)
	headingLine = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
)

// logbookNames are the headings a Logbook goes by.
var logbookNames = map[string]bool{"logbook": true, "bitácora": true, "bitacora": true}

// applyToDoc returns the document with the boxes ticked and the line added,
// which boxes it ticked and which it did not find open.
func applyToDoc(content, line string, ticks []string) (out string, ticked, missing []string) {
	trailing := strings.HasSuffix(content, "\n")
	lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	if content == "" {
		lines = nil
	}
	want := map[string]bool{}
	for _, t := range ticks {
		if t = norm(t); t != "" {
			want[t] = true
		}
	}
	done := map[string]bool{}
	fenced := false
	logbook, logbookLevel := -1, 0
	for i, l := range lines {
		if fence.MatchString(l) {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if m := openBox.FindStringSubmatch(l); m != nil {
			if k := norm(m[2]); want[k] && !done[k] {
				lines[i] = m[1] + "[x] " + m[2]
				done[k] = true
			}
			continue
		}
		if m := headingLine.FindStringSubmatch(l); m != nil && logbook < 0 && logbookNames[strings.ToLower(m[2])] {
			logbook, logbookLevel = i, len(m[1])
		}
	}
	for _, t := range ticks {
		if k := norm(t); k != "" {
			if done[k] {
				ticked = append(ticked, t)
			} else {
				missing = append(missing, t)
			}
		}
	}
	if line = strings.TrimSpace(line); line != "" {
		lines = addToLogbook(lines, logbook, logbookLevel, line)
	}
	out = strings.Join(lines, "\n")
	if len(lines) > 0 && (trailing || line != "") {
		out += "\n"
	}
	return out, ticked, missing
}

// addToLogbook puts the line after the last non-blank line of the Logbook
// section (it ends at the next heading of its level or higher), or appends a
// new section.
func addToLogbook(lines []string, at, level int, line string) []string {
	if at < 0 {
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		return append(lines, "## Logbook", "", line)
	}
	end := len(lines)
	fenced := false
	for i := at + 1; i < len(lines); i++ {
		if fence.MatchString(lines[i]) {
			fenced = !fenced
			continue
		}
		if m := headingLine.FindStringSubmatch(lines[i]); !fenced && m != nil && len(m[1]) <= level {
			end = i
			break
		}
	}
	last := at
	for i := at + 1; i < end; i++ {
		if strings.TrimSpace(lines[i]) != "" {
			last = i
		}
	}
	insert := []string{line}
	if last == at {
		insert = []string{"", line} // a blank line under the heading
	}
	out := append([]string{}, lines[:last+1]...)
	out = append(out, insert...)
	// what followed (the blank lines before the next section, and the rest)
	return append(out, lines[last+1:]...)
}

func norm(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
