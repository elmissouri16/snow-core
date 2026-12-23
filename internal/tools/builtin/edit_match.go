package builtin

import (
	"fmt"
	"regexp"
	"strings"
)

const maxEditHintLines = 40

var readNumberPrefix = regexp.MustCompile(`^[ \t]*[0-9]+\t`)

// relaxedMatch is used when oldStr is not in content as written. It returns the
// text actually in the file and the replacement adjusted to it, when the only
// differences are trailing whitespace, line endings, or line numbers copied
// from read, and exactly one place matches.
func relaxedMatch(content, oldStr, newStr string) (string, string, bool) {
	if stripped, ok := stripReadNumbers(oldStr); ok {
		oldStr = stripped
		if replacement, ok := stripReadNumbers(newStr); ok {
			newStr = replacement
		}
		if strings.Count(content, oldStr) == 1 {
			return oldStr, newStr, true
		}
	}
	lines := strings.SplitAfter(content, "\n")
	want, trailingNewline := splitWanted(oldStr)
	found := findLines(lines, want, func(s string) string { return strings.TrimRight(s, " \t\r\n") })
	if len(found) != 1 {
		return "", "", false
	}
	actual := strings.Join(lines[found[0]:found[0]+len(want)], "")
	if !trailingNewline {
		actual = strings.TrimSuffix(strings.TrimSuffix(actual, "\n"), "\r")
	}
	if strings.Contains(actual, "\r\n") {
		newStr = strings.ReplaceAll(strings.ReplaceAll(newStr, "\r\n", "\n"), "\n", "\r\n")
	}
	if strings.Count(content, actual) != 1 {
		return "", "", false
	}
	return actual, newStr, true
}

// editHint shows the lines of content that look like oldStr, so the next
// attempt can copy them exactly.
func editHint(content, oldStr string) string {
	if stripped, ok := stripReadNumbers(oldStr); ok {
		oldStr = stripped
	}
	lines := strings.SplitAfter(content, "\n")
	want, _ := splitWanted(oldStr)
	first, count := -1, len(want)
	if found := findLines(lines, want, strings.TrimSpace); len(found) > 0 {
		first = found[0]
	} else {
		for _, line := range want {
			anchor := strings.TrimSpace(line)
			if len(anchor) < 4 {
				continue
			}
			if found := findLines(lines, []string{anchor}, strings.TrimSpace); len(found) > 0 {
				first, count = max(found[0]-2, 0), 6
				break
			}
		}
	}
	if first < 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("\nThe closest lines in the file are:")
	for i := first; i < min(first+min(count, maxEditHintLines), len(lines)); i++ {
		fmt.Fprintf(&out, "\n%d\t%s", i+1, truncateRunes(strings.TrimRight(lines[i], "\r\n"), 200))
	}
	return out.String()
}

func splitWanted(s string) (lines []string, trailingNewline bool) {
	trailingNewline = strings.HasSuffix(s, "\n")
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n"), trailingNewline
}

func findLines(lines, want []string, normal func(string) string) []int {
	var found []int
next:
	for i := 0; i+len(want) <= len(lines); i++ {
		for j, line := range want {
			if normal(lines[i+j]) != normal(line) {
				continue next
			}
		}
		found = append(found, i)
	}
	return found
}

// stripReadNumbers removes read's "number, tab" prefix when every line has one.
func stripReadNumbers(s string) (string, bool) {
	lines := strings.SplitAfter(s, "\n")
	for i, line := range lines {
		if line == "" && i == len(lines)-1 {
			continue
		}
		prefix := readNumberPrefix.FindString(line)
		if prefix == "" {
			return s, false
		}
		lines[i] = line[len(prefix):]
	}
	return strings.Join(lines, ""), true
}
