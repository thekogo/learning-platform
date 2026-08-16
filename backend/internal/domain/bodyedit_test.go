package domain

import "testing"

func TestAppendToBody(t *testing.T) {
	t.Parallel()

	body := "## Intro\nfirst\n## Details\nsecond\n### Nested\nthird"

	cases := []struct {
		name         string
		position     string
		afterHeading string
		want         string
		wantRule     string
	}{
		{name: "end", position: AppendEnd, want: body + "\n\nNEW"},
		{name: "start", position: AppendStart, want: "NEW\n\n" + body},
		{
			name: "after_heading inserts before the next heading", position: AppendAfterHeading,
			afterHeading: "## Intro",
			want:         "## Intro\nfirst\n\nNEW\n\n## Details\nsecond\n### Nested\nthird",
		},
		{
			name: "after_heading at the last section inserts at EOF", position: AppendAfterHeading,
			afterHeading: "### Nested",
			want:         body + "\n\nNEW",
		},
		{
			name: "after_heading stops at the very next heading, nested or not", position: AppendAfterHeading,
			afterHeading: "## Details",
			want:         "## Intro\nfirst\n## Details\nsecond\n\nNEW\n\n### Nested\nthird",
		},
		{name: "missing heading rejects", position: AppendAfterHeading, afterHeading: "## Nope", wantRule: RuleHeadingNotFound},
		{name: "empty after_heading rejects", position: AppendAfterHeading, afterHeading: "", wantRule: RuleAppendPositionInvalid},
		{name: "unknown position rejects", position: "middle", wantRule: RuleAppendPositionInvalid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := AppendToBody(body, "NEW", c.position, c.afterHeading)
			if c.wantRule != "" {
				if err == nil {
					t.Fatalf("want rejection %s, got success: %q", c.wantRule, got)
				}
				if err.Rule != c.wantRule {
					t.Errorf("rule = %s, want %s", err.Rule, c.wantRule)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected rejection: %v", err)
			}
			if got != c.want {
				t.Errorf("got:\n%q\nwant:\n%q", got, c.want)
			}
		})
	}
}

func TestAppendToBodyRejectsAmbiguousHeading(t *testing.T) {
	t.Parallel()
	body := "## Same\nfirst\n## Same\nsecond"
	_, err := AppendToBody(body, "NEW", AppendAfterHeading, "## Same")
	if err == nil || err.Rule != RuleHeadingAmbiguous {
		t.Fatalf("want %s, got %v", RuleHeadingAmbiguous, err)
	}
}

func TestPatchSection(t *testing.T) {
	t.Parallel()

	body := "## Intro\nfirst\n## Details\nsecond\n### Nested\nthird"

	cases := []struct {
		name     string
		heading  string
		mode     string
		want     string
		wantRule string
	}{
		{
			name: "replace keeps the heading, drops old content", heading: "## Details", mode: PatchReplace,
			want: "## Intro\nfirst\n## Details\n\nNEW\n\n### Nested\nthird",
		},
		{
			name: "append keeps existing content and adds after it", heading: "## Details", mode: PatchAppend,
			want: "## Intro\nfirst\n## Details\nsecond\n\nNEW\n\n### Nested\nthird",
		},
		{
			name: "delete removes the heading and its section", heading: "## Details", mode: PatchDelete,
			want: "## Intro\nfirst\n\n### Nested\nthird",
		},
		{
			name: "replace on the last section reaches EOF cleanly", heading: "### Nested", mode: PatchReplace,
			want: "## Intro\nfirst\n## Details\nsecond\n### Nested\n\nNEW",
		},
		{
			name: "delete on the first heading leaves no leading blank", heading: "## Intro", mode: PatchDelete,
			want: "## Details\nsecond\n### Nested\nthird",
		},
		{name: "missing heading rejects", heading: "## Nope", mode: PatchReplace, wantRule: RuleHeadingNotFound},
		{name: "unknown mode rejects", heading: "## Intro", mode: "overwrite", wantRule: RulePatchModeInvalid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := PatchSection(body, c.heading, "NEW", c.mode)
			if c.wantRule != "" {
				if err == nil {
					t.Fatalf("want rejection %s, got success: %q", c.wantRule, got)
				}
				if err.Rule != c.wantRule {
					t.Errorf("rule = %s, want %s", err.Rule, c.wantRule)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected rejection: %v", err)
			}
			if got != c.want {
				t.Errorf("got:\n%q\nwant:\n%q", got, c.want)
			}
		})
	}
}

func TestPatchSectionRejectsAmbiguousHeading(t *testing.T) {
	t.Parallel()
	body := "## Same\nfirst\n## Same\nsecond"
	_, err := PatchSection(body, "## Same", "NEW", PatchReplace)
	if err == nil || err.Rule != RuleHeadingAmbiguous {
		t.Fatalf("want %s, got %v", RuleHeadingAmbiguous, err)
	}
}

// TestPatchSectionDeleteLastSectionLeavesNothingDangling covers deleting the
// only remaining section down to an empty body.
func TestPatchSectionDeleteLastSectionLeavesNothingDangling(t *testing.T) {
	t.Parallel()
	got, err := PatchSection("## Only\ncontent", "## Only", "", PatchDelete)
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("deleting the only section should leave an empty body, got %q", got)
	}
}
