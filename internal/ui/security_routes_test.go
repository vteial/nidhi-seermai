package ui_test

import (
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
)

// secRoute is one id-taking route of ui.go, aimed at account A's real ids.
type secRoute struct {
	method string
	path   string
	form   url.Values
	// want is the exact status asserted for user B.
	want int
	// headers adds request headers (for example HX-Request).
	headers map[string]string
}

// secIDRoutes lists every route in ui.go that takes an id of A's data, with a
// body that would succeed for A (so a missing account check would show up as a
// changed or created record). Forms use B's own category and project where a
// value is needed, so the only foreign thing in each request is the path id.
func (e *secEnv) secIDRoutes() []secRoute {
	notFound := http.StatusNotFound
	post, get := http.MethodPost, http.MethodGet
	expForm := func() url.Values {
		return url.Values{
			"amount": {"1.00"}, "category_id": {e.catB}, "occurred_on": {"2026-12-09"},
			"payment_method": {"cash"}, "note": {"ZZSEC-B-tamper"}, "tags": {"ZZSEC-B-tag"},
		}
	}
	billForm := func() url.Values {
		return url.Values{
			"name": {"ZZSEC-B-tamper"}, "amount": {"1.00"}, "category_id": {e.catB},
			"cycle": {"monthly"}, "due_date": {"2026-12-20"}, "tags": {"ZZSEC-B-tag"},
		}
	}
	payForm := func(due string) url.Values {
		return url.Values{
			"amount": {"1.00"}, "category_id": {e.catB}, "occurred_on": {"2026-12-09"},
			"due": {due}, "tags": {"ZZSEC-B-tag"},
		}
	}
	projForm := func() url.Values {
		return url.Values{"name": {"ZZSEC-B-tamper"}, "budget": {"1"}}
	}
	htmx := map[string]string{"HX-Request": "true"}

	var rs []secRoute
	add := func(method, path string, form url.Values, want int, h map[string]string) {
		rs = append(rs, secRoute{method: method, path: path, form: form, want: want, headers: h})
	}

	// expenses
	for _, id := range []string{e.entryA, e.entryTrashA} {
		add(get, "/expenses/"+id, nil, notFound, nil)
		add(get, "/expenses/"+id+"/edit", nil, notFound, nil)
		add(get, "/expenses/"+id+"/receipt", nil, notFound, nil)
		add(get, "/expenses/"+id+"/receipt/view", nil, notFound, nil)
		add(http.MethodPut, "/expenses/"+id, expForm(), notFound, nil)
		add(post, "/expenses/"+id, expForm(), notFound, nil)
		add(http.MethodDelete, "/expenses/"+id, nil, notFound, nil)
		add(post, "/expenses/"+id+"/delete", nil, notFound, nil)
		add(post, "/expenses/"+id+"/restore", nil, notFound, nil)
		add(post, "/trash/"+id+"/purge", nil, notFound, nil)
	}
	add(get, "/expenses/"+e.receiptEntryA+"/receipt", nil, notFound, htmx)
	add(get, "/expenses/"+e.payEntryA, nil, notFound, nil)
	add(post, "/expenses/"+e.payEntryA+"/delete", nil, notFound, nil)

	// saved filters
	add(post, "/filters/"+e.filterA+"/delete", nil, notFound, nil)
	add(get, "/filters/"+e.filterA+"/apply", nil, notFound, nil)

	// tags
	add(get, "/tags/"+e.tag1A+"/rename", nil, notFound, nil)
	add(post, "/tags/"+e.tag1A, url.Values{"name": {"ZZSEC-B-tamper"}}, notFound, nil)
	add(post, "/tags/"+e.tag1A+"/delete", nil, notFound, nil)

	// categories
	add(get, "/categories/"+e.catBudgetedA+"/rename", nil, notFound, nil)
	add(post, "/categories/"+e.catBudgetedA, url.Values{"name": {"ZZSEC-B-tamper"}}, notFound, nil)
	add(post, "/categories/"+e.catBudgetedA, url.Values{"name": {secCatBudgeted}, "budget": {"1"}}, notFound, nil)
	add(post, "/categories/"+e.catBudgetedA+"/archive", nil, notFound, nil)
	add(post, "/categories/"+e.catArchivedA+"/restore", nil, notFound, nil)

	// projects
	add(get, "/projects/"+e.projA, nil, notFound, nil)
	add(get, "/projects/"+e.projA+"/edit", nil, notFound, nil)
	add(post, "/projects/"+e.projA, projForm(), notFound, nil)
	add(post, "/projects/"+e.projA+"/close", nil, notFound, nil)
	add(post, "/projects/"+e.projClosedA+"/reopen", nil, notFound, nil)
	add(post, "/projects/"+e.projA+"/delete", nil, notFound, nil)

	// bills
	add(get, "/bills/"+e.billA, nil, notFound, nil)
	add(get, "/bills/"+e.billA+"/edit", nil, notFound, nil)
	add(get, "/bills/"+e.billA+"/pay", nil, notFound, nil)
	add(post, "/bills/"+e.billA, billForm(), notFound, nil)
	add(post, "/bills/"+e.billA+"/pause", nil, notFound, nil)
	add(post, "/bills/"+e.billA+"/resume", nil, notFound, nil)
	add(post, "/bills/"+e.billA+"/delete", nil, notFound, nil)
	add(post, "/bills/"+e.billA+"/restore", nil, notFound, nil)
	add(post, "/bills/"+e.billA+"/pay", payForm("2027-01-12"), notFound, nil)
	add(post, "/bills/"+e.billA+"/skip", url.Values{"due": {"2027-01-12"}}, notFound, nil)
	add(post, "/bills/"+e.billA+"/payments/"+e.payEntryA+"/undo", nil, notFound, nil)
	return rs
}

// label turns A's real ids in a path into readable names for subtest names, so
// a subtest reads "GET /expenses/{entry}/edit" and not a random id.
func (e *secEnv) label(path string) string {
	pairs := [][2]string{
		{e.payEntryA, "{payment}"}, {e.entryA, "{entry}"}, {e.entryTrashA, "{trashed}"},
		{e.entryNovA, "{novEntry}"}, {e.filterA, "{filter}"}, {e.tag1A, "{tag}"},
		{e.catBudgetedA, "{category}"}, {e.catArchivedA, "{archivedCategory}"},
		{e.projA, "{project}"}, {e.projClosedA, "{closedProject}"}, {e.billA, "{bill}"},
		{e.billB, "{ownBill}"}, {e.entryB, "{ownEntry}"},
	}
	for _, p := range pairs {
		path = strings.ReplaceAll(path, p[0], p[1])
	}
	return path
}

// D2: every id-taking route of ui.go, requested by B with A's real ids.
// Expected: 404, no A marker or id in the body, and the whole database
// (both accounts) byte-for-byte unchanged after each attempt.
func TestCrossAccountIDRoutes(t *testing.T) {
	e := newSecEnv(t)
	routes := e.secIDRoutes()
	for _, r := range routes {
		t.Run(r.method+" "+e.label(r.path), func(t *testing.T) {
			before := e.snapshot()
			resp := e.do("B", r.method, r.path, r.form, r.headers)
			if resp.status != r.want {
				t.Errorf("status = %d, want %d (body %.120q)", resp.status, r.want, resp.body)
			}
			if l := secLeaks(resp.body); len(l) > 0 {
				t.Errorf("body shows A markers %v", l)
			}
			for _, id := range e.aIDs() {
				if strings.Contains(resp.body, id) {
					t.Errorf("body echoes A's id %q", id)
				}
			}
			if loc := resp.header.Get("Location"); loc != "" {
				t.Errorf("unexpected redirect to %q", loc)
			}
			e.assertUnchanged(t, before)
		})
	}
	t.Run("routes cover ui.go", func(t *testing.T) { e.checkRouteCoverage(t, routes) })

	// A's receipt file is intact and still served to A.
	t.Run("A's receipt is untouched", func(t *testing.T) {
		r := e.do("A", http.MethodGet, "/expenses/"+e.receiptEntryA+"/receipt", nil, nil)
		if r.status != http.StatusOK || !strings.Contains(r.body, secReceipt) {
			t.Errorf("A's receipt: status %d, marker present %v", r.status, strings.Contains(r.body, secReceipt))
		}
	})
}

// checkRouteCoverage fails when ui.go gains an id-taking route that this suite
// does not hit. It parses the registered patterns from ui.go.
func (e *secEnv) checkRouteCoverage(t *testing.T, routes []secRoute) {
	t.Helper()
	src, err := os.ReadFile("ui.go")
	if err != nil {
		t.Fatalf("read ui.go: %v", err)
	}
	re := regexp.MustCompile(`r\.(GET|POST|PUT|DELETE)\("([^"]+)"`)
	covered := map[string]bool{}
	idRe := regexp.MustCompile(`/[a-z0-9]{15}`)
	for _, r := range routes {
		pat := idRe.ReplaceAllString(r.path, "/{id}")
		if i := strings.Index(pat, "?"); i >= 0 {
			pat = pat[:i]
		}
		covered[r.method+" "+pat] = true
	}
	for _, m := range re.FindAllStringSubmatch(string(src), -1) {
		method, pattern := m[1], m[2]
		if !strings.Contains(pattern, "{id}") || strings.HasPrefix(pattern, "/static") {
			continue
		}
		// Normalise the second id of the payment-undo route.
		norm := strings.ReplaceAll(pattern, "{entry}", "{id}")
		if !covered[method+" "+norm] {
			t.Errorf("route %s %s takes an id but no cross-account case hits it", method, pattern)
		}
	}
}
