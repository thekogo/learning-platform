package web_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// put mirrors authHarness.post/get for the one verb this suite otherwise has
// no helper for.
func (h authHarness) put(t *testing.T, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec
}

// TestPutMilestoneRequiresExpectedRevision confirms Editor Mode always
// revision-checks: unlike the Agent tools, where expected_revision is
// optional, a request that omits it must be refused before it ever reaches
// the service (ADR-0006, api-contract.md).
//
// The service is nil here, as in the rest of this suite's auth-only tests:
// the request is rejected by the handler's own decoding, so it is never
// invoked.
func TestPutMilestoneRequiresExpectedRevision(t *testing.T) {
	t.Parallel()

	h := newAuthHarness(t)
	signup := h.post(t, "/api/auth/signup", goodCredentials)
	cookie := sessionCookie(t, signup)

	// A well-formed body missing only expected_revision.
	body := `{"title": "New title", "body": "New body.", "references": [{"url": "https://example.com", "title": "Example"}]}`
	path := "/api/roadmaps/11111111-1111-1111-1111-111111111111/milestones/22222222-2222-2222-2222-222222222222"
	rec := h.put(t, path, body, cookie)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "bad_request") {
		t.Errorf("expected code bad_request, got %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "expected_revision") {
		t.Errorf("the error should name the missing field, got %s", rec.Body.String())
	}
}

// TestPutMilestoneRejectsMalformedBody confirms an unparseable body is a
// 400, not a panic on a nil service.
func TestPutMilestoneRejectsMalformedBody(t *testing.T) {
	t.Parallel()

	h := newAuthHarness(t)
	signup := h.post(t, "/api/auth/signup", goodCredentials)
	cookie := sessionCookie(t, signup)

	path := "/api/roadmaps/11111111-1111-1111-1111-111111111111/milestones/22222222-2222-2222-2222-222222222222"
	rec := h.put(t, path, "{not json", cookie)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestPutMilestoneRequiresAUUIDPath confirms path validation runs before the
// body is even looked at.
func TestPutMilestoneRequiresAUUIDPath(t *testing.T) {
	t.Parallel()

	h := newAuthHarness(t)
	signup := h.post(t, "/api/auth/signup", goodCredentials)
	cookie := sessionCookie(t, signup)

	rec := h.put(t, "/api/roadmaps/not-a-uuid/milestones/22222222-2222-2222-2222-222222222222", "{}", cookie)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

// TestPutMilestoneRequiresASession confirms Editor Mode's write sits behind
// the same session middleware as every other web route.
func TestPutMilestoneRequiresASession(t *testing.T) {
	t.Parallel()

	h := newAuthHarness(t)
	path := "/api/roadmaps/11111111-1111-1111-1111-111111111111/milestones/22222222-2222-2222-2222-222222222222"
	rec := h.put(t, path, `{"expected_revision": 1}`)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401: %s", rec.Code, rec.Body.String())
	}
}
