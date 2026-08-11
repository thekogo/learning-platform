#!/usr/bin/env bash
#
# Deploys the two halves: the Go API to Cloud Run, the static export to
# Firebase Hosting. Either half alone, or both.
#
#   ./deploy.sh                 both halves
#   ./deploy.sh backend         API only
#   ./deploy.sh frontend        site only
#   ./deploy.sh --skip-tests    deploy without the gate below
#
# There is no CI in this repository. That makes the test run below the only
# thing standing between a broken commit and production, so it runs by
# default and --skip-tests has to be typed out on purpose.

set -euo pipefail

# The project is named explicitly on every gcloud call rather than read from
# the active configuration. `gcloud config get project` on this machine points
# at an unrelated project, and a deploy that silently lands there is the kind
# of mistake that is easier to prevent than to explain.
readonly GCP_PROJECT="learning-platform-thekogo"
readonly RUN_SERVICE="learning-platform-api"
readonly RUN_REGION="asia-southeast1"   # closest to Supabase; see docs/phase-0-findings.md
readonly FIREBASE_PROJECT="learning-platform-thekogo"

readonly ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

target="all"
run_tests=true

for arg in "$@"; do
  case "$arg" in
    backend|frontend|all) target="$arg" ;;
    --skip-tests)         run_tests=false ;;
    -h|--help)            sed -n '3,13p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "unknown argument: $arg" >&2; exit 2 ;;
  esac
done

say() { printf '\n\033[1m== %s\033[0m\n' "$*"; }

require() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "missing required command: $1" >&2
    exit 1
  }
}

# --- preflight ---------------------------------------------------------------

if [[ "$target" != "frontend" ]]; then require gcloud; require go; fi
if [[ "$target" != "backend"  ]]; then require firebase; require npm; fi

if [[ -n "$(git -C "$ROOT" status --porcelain)" ]]; then
  # Not fatal: deploying a dirty tree is sometimes deliberate. But what is
  # running in production should be findable in the history, so say so.
  echo "warning: working tree is dirty — the deployed build will not match any commit" >&2
fi

say "deploying from $(git -C "$ROOT" rev-parse --short HEAD) ($target)"

# --- tests -------------------------------------------------------------------

if [[ "$run_tests" == true ]]; then
  if [[ "$target" != "frontend" ]]; then
    say "backend tests"
    # The integration suite needs a Postgres. It finds one via TEST_DATABASE_URL
    # or starts a throwaway container, and skips loudly to stderr when it can
    # do neither — watch for that rather than trusting a green summary.
    (cd "$ROOT/backend" && go build ./... && go vet ./... && go test ./...)
  fi
  if [[ "$target" != "backend" ]]; then
    say "frontend tests"
    (cd "$ROOT/frontend" && npx tsc --noEmit && npm run lint && npm test)
  fi
fi

# --- backend -----------------------------------------------------------------

if [[ "$target" != "frontend" ]]; then
  say "backend → Cloud Run"

  # No --set-env-vars here, deliberately. The service already carries its
  # configuration (SUPABASE_URL, DATABASE_URL, CORS_ALLOWED_ORIGINS,
  # SESSION_COOKIE_SAMESITE and the rest), and passing the flag REPLACES the
  # whole set rather than merging into it. Change those in the console, or
  # with `gcloud run services update`, not from here.
  gcloud run deploy "$RUN_SERVICE" \
    --source "$ROOT/backend" \
    --region "$RUN_REGION" \
    --project "$GCP_PROJECT" \
    --quiet

  api_url="$(gcloud run services describe "$RUN_SERVICE" \
    --region "$RUN_REGION" --project "$GCP_PROJECT" \
    --format='value(status.url)')"

  say "health check"
  # `/health`, not `/healthz`: Google's frontend answers /healthz itself and
  # the request never reaches the service. See docs/phase-0-findings.md.
  code="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 30 "${api_url}/health")"
  if [[ "$code" != "200" ]]; then
    echo "health check failed: ${api_url}/health returned $code" >&2
    echo "the revision is live but not healthy — check: gcloud run services logs read $RUN_SERVICE --region $RUN_REGION --project $GCP_PROJECT" >&2
    exit 1
  fi
  echo "${api_url}/health → 200"
fi

# --- frontend ----------------------------------------------------------------

if [[ "$target" != "backend" ]]; then
  say "frontend → Firebase Hosting"

  # NEXT_PUBLIC_* values are baked in at build time, so the build has to happen
  # here and cannot be reused from a run that used different env files.
  (cd "$ROOT/frontend" && npm run build)

  [[ -d "$ROOT/frontend/out" ]] || {
    echo "frontend/out is missing — the export did not run (check output: 'export' in next.config)" >&2
    exit 1
  }

  firebase deploy --only hosting --project "$FIREBASE_PROJECT"

  say "cache check"
  # A deploy that nobody's browser picks up is not a deploy. `cleanUrls` means
  # the address of every page is extensionless, so a rule written against
  # `**/*.html` matches none of them and the site ships with Firebase's default
  # hour of browser caching — which once cost a whole round of "the fix is live
  # but nothing changed". Assert it rather than trust it.
  cc="$(curl -sSI "https://${FIREBASE_PROJECT}.web.app/" | tr -d '\r' | grep -i '^cache-control:' | cut -d' ' -f2-)"
  case "$cc" in
    *no-cache*|*no-store*|*max-age=0*)
      echo "cache-control on / → ${cc}" ;;
    *)
      echo "warning: / is served with 'cache-control: ${cc}'" >&2
      echo "browsers will keep serving the previous build until it expires; check the headers block in firebase.json" >&2 ;;
  esac

  # Static assets are content-hashed, so they should still be cached hard. If
  # this reads no-cache, Firebase resolved the overlapping globs first-match-wins
  # rather than last-match-wins: swap the two entries in firebase.json.
  asset="$(curl -sS "https://${FIREBASE_PROJECT}.web.app/" | grep -oE '/_next/static/chunks/[a-zA-Z0-9_.-]+\.js' | head -1)"
  if [[ -n "$asset" ]]; then
    acc="$(curl -sSI "https://${FIREBASE_PROJECT}.web.app${asset}" | tr -d '\r' | grep -i '^cache-control:' | cut -d' ' -f2-)"
    echo "cache-control on ${asset} → ${acc}"
  fi
fi

say "done"
