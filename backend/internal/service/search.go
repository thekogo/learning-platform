package service

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

const ToolSearchContent = "search_content"

// SearchHit is one Milestone whose title or body matched a search_content
// query — the authoring Agent's projection of store.SearchHit, with a short
// snippet around the match rather than the whole body.
type SearchHit struct {
	RoadmapID   string `json:"roadmap_id"`
	MilestoneID string `json:"milestone_id"`
	Title       string `json:"title"`
	Snippet     string `json:"snippet"`
}

const snippetRadius = 80

// SearchContent searches Milestone titles and bodies across every Roadmap
// this Learner can read — owned and pinned — or one named roadmapID. Plain
// substring matching (store.SearchOwnedMilestones/SearchPinnedMilestones use
// ILIKE), never ranked by relevance, and never across Learners.
func (s *Service) SearchContent(ctx context.Context, learnerID string, roadmapID *string, query string) ([]SearchHit, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, apierr.BadRequest("query is empty. Give at least one word to search for.")
	}

	if roadmapID != nil {
		access, err := s.resolveAccess(ctx, learnerID, *roadmapID)
		if err != nil {
			return nil, notFound(err, roadmapMissing(*roadmapID))
		}
		var hits []store.SearchHit
		if access.owned {
			hits, err = s.store.SearchOwnedMilestones(ctx, learnerID, roadmapID, query)
		} else {
			hits, err = s.store.SearchPinnedMilestones(ctx, learnerID, roadmapID, query)
		}
		if err != nil {
			return nil, err
		}
		return searchHitViews(hits, query), nil
	}

	owned, err := s.store.SearchOwnedMilestones(ctx, learnerID, nil, query)
	if err != nil {
		return nil, err
	}
	pinned, err := s.store.SearchPinnedMilestones(ctx, learnerID, nil, query)
	if err != nil {
		return nil, err
	}
	return searchHitViews(append(owned, pinned...), query), nil
}

func searchHitViews(hits []store.SearchHit, query string) []SearchHit {
	out := make([]SearchHit, 0, len(hits))
	for _, h := range hits {
		out = append(out, SearchHit{
			RoadmapID: h.RoadmapID, MilestoneID: h.MilestoneID, Title: h.Title,
			Snippet: snippet(h.Body, query),
		})
	}
	return out
}

// snippet returns a short window of text around the first case-insensitive
// match of query in body, so an Agent can tell why a Milestone matched
// without reading its whole body — or the start of the body, unchanged, when
// the match was in the title instead. Byte-slicing text at fixed offsets
// risks splitting a multi-byte UTF-8 rune, so each boundary is nudged to the
// nearest rune start before slicing.
func snippet(body, query string) string {
	idx := strings.Index(strings.ToLower(body), strings.ToLower(query))
	if idx < 0 {
		if len(body) <= 2*snippetRadius {
			return body
		}
		end := 2 * snippetRadius
		for end < len(body) && !utf8.RuneStart(body[end]) {
			end++
		}
		return body[:end] + "…"
	}

	start := idx - snippetRadius
	if start < 0 {
		start = 0
	}
	for start > 0 && !utf8.RuneStart(body[start]) {
		start--
	}
	end := idx + len(query) + snippetRadius
	if end > len(body) {
		end = len(body)
	}
	for end < len(body) && !utf8.RuneStart(body[end]) {
		end++
	}

	out := body[start:end]
	if start > 0 {
		out = "…" + out
	}
	if end < len(body) {
		out += "…"
	}
	return out
}
