package domain

import (
	"fmt"
	"strings"
)

// AppendPosition is where append_to_milestone inserts content.
const (
	AppendEnd          = "end"
	AppendStart        = "start"
	AppendAfterHeading = "after_heading"
)

// PatchSectionMode is patch_milestone_section's edit mode.
const (
	PatchReplace = "replace"
	PatchAppend  = "append"
	PatchDelete  = "delete"
)

// joinNonEmpty joins two chunks of Markdown with a blank line between them,
// skipping the separator when either side is empty — so appending to an
// empty body, or emptying a body down to nothing, never leaves stray
// leading/trailing blank lines behind.
func joinNonEmpty(a, b string) string {
	a = strings.TrimRight(a, "\n")
	b = strings.TrimLeft(b, "\n")
	switch {
	case a == "":
		return b
	case b == "":
		return a
	default:
		return a + "\n\n" + b
	}
}

// isMarkdownHeading reports whether line is a heading line: one or more `#`
// followed by a space.
func isMarkdownHeading(line string) bool {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	return n > 0 && n < len(line) && line[n] == ' '
}

// findHeadingSection locates heading's line — matched exactly, including its
// leading `#` characters, case-sensitive — and the byte offsets around it:
// headingStart is where the heading line itself begins, contentStart is
// where the line after it begins, and sectionEnd is where the next heading
// begins, or len(body) at EOF. A section's end is the very NEXT heading of
// any level, not only one at the same or a shallower level — so a `##`
// section's "content" stops at its first `###` subheading too, rather than
// swallowing it. Zero or more than one match rejects rather than guessing
// which occurrence was meant — the same "never guess where content goes"
// rule as everything else this ADR adds.
func findHeadingSection(body, heading string) (headingStart, contentStart, sectionEnd int, rej *Rejection) {
	lines := strings.Split(body, "\n")
	offsets := make([]int, len(lines)+1)
	pos := 0
	for i, line := range lines {
		offsets[i] = pos
		pos += len(line) + 1
	}
	offsets[len(lines)] = len(body)

	matchIdx := -1
	matchCount := 0
	for i, line := range lines {
		if line == heading {
			matchCount++
			matchIdx = i
		}
	}
	if matchCount == 0 {
		return 0, 0, 0, reject(RuleHeadingNotFound,
			fmt.Sprintf("No heading in this body matches %q exactly, including the leading `#` characters. Call get_milestone and copy a heading line verbatim — do not guess at the wording or the heading level.", heading),
			map[string]any{"heading": heading})
	}
	if matchCount > 1 {
		return 0, 0, 0, reject(RuleHeadingAmbiguous,
			fmt.Sprintf("%q matches %d headings in this body, so which one is meant is not clear. Make the body's headings unique before addressing one by text.", heading, matchCount),
			map[string]any{"heading": heading, "match_count": matchCount})
	}

	headingStart = offsets[matchIdx]
	contentStart = offsets[matchIdx+1]
	sectionEnd = len(body)
	for i := matchIdx + 1; i < len(lines); i++ {
		if isMarkdownHeading(lines[i]) {
			sectionEnd = offsets[i]
			break
		}
	}
	return headingStart, contentStart, sectionEnd, nil
}

// AppendToBody computes the new body for append_to_milestone. It does not
// enforce MaxMilestoneBodyBytes — the caller checks the result, the same way
// UpdateMilestone already does for a directly-submitted body.
//
// after_heading is matched with the same exact-string, reject-on-ambiguity
// rule patch_milestone_section's heading uses (see findHeadingSection) —
// applied here too, even though the requirement that prompted this only
// stated the rule for patch_milestone_section, because guessing which
// heading was meant is the same failure mode either way.
func AppendToBody(body, content, position, afterHeading string) (string, *Rejection) {
	switch position {
	case AppendEnd:
		return joinNonEmpty(body, content), nil
	case AppendStart:
		return joinNonEmpty(content, body), nil
	case AppendAfterHeading:
		if strings.TrimSpace(afterHeading) == "" {
			return "", reject(RuleAppendPositionInvalid,
				"position is \"after_heading\" but after_heading is empty. Give the exact heading line to insert after, copied from get_milestone.",
				map[string]any{"position": position})
		}
		_, _, sectionEnd, rej := findHeadingSection(body, afterHeading)
		if rej != nil {
			return "", rej
		}
		before := body[:sectionEnd]
		after := body[sectionEnd:]
		return joinNonEmpty(joinNonEmpty(before, content), after), nil
	default:
		return "", reject(RuleAppendPositionInvalid,
			fmt.Sprintf("position is %q; it must be \"end\", \"start\", or \"after_heading\".", position),
			map[string]any{"position": position})
	}
}

// PatchSection rewrites the section addressed by heading (an exact,
// case-sensitive match against a full heading line — see findHeadingSection).
// replace keeps the heading line and replaces everything under it up to the
// next heading with newContent; append keeps the heading and its existing
// content and adds newContent at the end of the section; delete removes the
// heading line and its whole section.
func PatchSection(body, heading, newContent, mode string) (string, *Rejection) {
	headingStart, contentStart, sectionEnd, rej := findHeadingSection(body, heading)
	if rej != nil {
		return "", rej
	}
	after := body[sectionEnd:]

	switch mode {
	case PatchReplace:
		before := body[:contentStart]
		return joinNonEmpty(joinNonEmpty(before, newContent), after), nil
	case PatchAppend:
		before := body[:sectionEnd]
		return joinNonEmpty(joinNonEmpty(before, newContent), after), nil
	case PatchDelete:
		before := body[:headingStart]
		return joinNonEmpty(before, after), nil
	default:
		return "", reject(RulePatchModeInvalid,
			fmt.Sprintf("mode is %q; it must be \"replace\", \"append\", or \"delete\".", mode),
			map[string]any{"mode": mode})
	}
}
