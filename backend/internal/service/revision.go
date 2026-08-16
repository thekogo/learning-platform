package service

import (
	"fmt"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
)

// checkRevisionConflict turns a store-reported revision mismatch into the
// error an Agent should act on (ADR-0005). It is never a domain.Rejection —
// a stale revision is a timing collision between two well-formed calls, not
// a content-shape bug, so it is not written to validation_rejections.
//
// forked distinguishes the case ADR-0005 calls out specially: a revision
// that was valid against the pinned original is meaningless against the
// Fork the write just landed on, and the fix (re-fetch under the new
// roadmap_id) is different from the ordinary "someone else edited it" case.
func checkRevisionConflict(kind, id string, expected *int, currentOnMismatch int, forked bool) error {
	if forked {
		return apierr.Conflict(fmt.Sprintf(
			"This Roadmap was just forked; your expected_revision %d applies to the old, pinned copy, not the new Fork. "+
				"The %s %s in the Fork starts at revision 1. Call get_milestone again and retry with its current revision.",
			*expected, kind, id))
	}
	return apierr.Conflict(fmt.Sprintf(
		"expected_revision %d does not match; %s %s is now at revision %d. Someone changed it since you last read it — "+
			"call get_milestone (or get_quiz) again and retry with the fresh revision, or omit expected_revision to overwrite unconditionally.",
		*expected, kind, id, currentOnMismatch))
}
