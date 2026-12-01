package web_test

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/fabricahq/skillmart/internal/platform/web"
	"golang.org/x/net/html"
)

// Every page's footer leads to Fabrica, to what Skillmart is, the feedback page, and how Skillmart treats visitors'
// data, in that order, and, by GitHub's mark, to Skillmart's source. It doesn't repeat the header's sections, and the
// about page, not the footer, leads to trailguide.
func TestEveryPagesFooterLeadsToAboutFeedbackPrivacyAndSource(t *testing.T) {
	handler := newSite(t, unvettedCatalog())
	want := []string{
		"Fabrica https://fabricahq.com",
		"About /about",
		"Feedback /feedback",
		"Privacy /privacy",
		"Source on GitHub https://github.com/fabricahq/skillmart",
	}
	for _, path := range []string{"/", library, unvettedLibrary, "/search?q=errors", "/example/missing", "/about", "/about/vetting", "/privacy", "/faq", "/feedback"} {
		page := get(t, handler, path).Body.String()
		doc, err := html.Parse(strings.NewReader(page[strings.Index(page, "<footer"):]))
		if err != nil {
			t.Fatal(err)
		}
		// Each link is named by its text, or, drawn as an icon, by its label.
		var got []string
		for n := range doc.Descendants() {
			if n.Type == html.ElementNode && n.Data == "a" {
				got = append(got, cmp.Or(attribute(n, "aria-label"), nodeText(n))+" "+attribute(n, "href"))
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: the footer links %q, want %q", path, got, want)
		}
	}
}

// The about page says, in about one screen, why Skillmart exists, what trailguide is, and that Skillmart is a visual
// interface over its libraries, and leads to the vetting page for the rest. Its prose is Josh's to edit, so the test
// checks the page's shape and links, not the words. It has an address of its
// own for search engines.
func TestAboutPageSaysWhatSkillmartAndTrailGuideAreAndLeadsToVetting(t *testing.T) {
	handler := newSiteAt(t, newCatalog(), "https://skillmart.example")

	resp := get(t, handler, "/about")

	if resp.Code != http.StatusOK {
		t.Fatalf("answered %d", resp.Code)
	}
	page := resp.Body.String()
	assertShows(t, page, "About", "About Skillmart")
	if got := proseParagraphs(t, page); len(got) < 4 || !strings.Contains(got[0], "agents") || !strings.Contains(strings.Join(got, " "), "trailguide") {
		t.Errorf("the body is\n%s\nwant at least four paragraphs, opening with why agents need rules and naming trailguide", strings.Join(got, "\n"))
	}
	if got := canonicalLinks(t, page); !slices.Equal(got, []string{"https://skillmart.example/about"}) {
		t.Errorf("names %q as canonical", got)
	}
	for _, href := range []string{
		"https://trailguide.fabricahq.com",
		"/about/vetting",
		"https://github.com/fabricahq/skillmart",
		"/feedback",
	} {
		if !strings.Contains(page, `href="`+href+`"`) {
			t.Errorf("the page doesn't link to %s", href)
		}
	}
}

// proseParagraphs returns the text of each paragraph in a page's prose, its body below the title, with its runs of
// whitespace collapsed to one space.
func proseParagraphs(t *testing.T, body string) []string {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var paragraphs []string
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && slices.Contains(strings.Fields(attribute(n, "class")), "prose") {
			for p := range n.Descendants() {
				if p.Type == html.ElementNode && p.Data == "p" {
					paragraphs = append(paragraphs, strings.Join(strings.Fields(visibleTextOf(p)), " "))
				}
			}
		}
	}
	return paragraphs
}

// The vetting page explains vetting, keeps the section anchors other pages link to, and says where to report a
// problem; its wording is Josh's to edit. It has an address of its own for search engines. Where listing
// isn't available, it names listing a library without leading to the form.
func TestVettingPageExplainsVettingAndHowToGetALibraryVetted(t *testing.T) {
	handler := newSiteAt(t, newCatalog(), "https://skillmart.example")

	resp := get(t, handler, "/about/vetting")

	if resp.Code != http.StatusOK {
		t.Fatalf("answered %d", resp.Code)
	}
	page := resp.Body.String()
	assertShows(t, page, "About", "Library vetting", "Report a problem", "Include unvetted libraries", unvettedWarning,
		"List it on Skillmart",
		// Only a repository's maintainers may list it.
		"Anyone signed in with GitHub who has write access to a public repository that publishes a trailguide library can list it.")
	for _, id := range []string{"vetting", "unvetted", "get-vetted", "report"} {
		if !strings.Contains(page, `id="`+id+`"`) {
			t.Errorf("the page has no %s section for links to land on", id)
		}
	}
	if got := canonicalLinks(t, page); !slices.Equal(got, []string{"https://skillmart.example/about/vetting"}) {
		t.Errorf("names %q as canonical", got)
	}
	if got := links(t, page, "catalog/vetted.yaml"); !slices.Equal(got, []string{"https://github.com/fabricahq/skillmart/blob/main/catalog/vetted.yaml"}) {
		t.Errorf("vetted.yaml leads to %q", got)
	}
	if got := links(t, page, "unvetted libraries"); !slices.Equal(got, []string{"/unvetted"}) {
		t.Errorf("unvetted libraries leads to %q", got)
	}
	if got := links(t, page, "Ask to vet a library"); len(got) != 1 || !strings.Contains(got[0], "template=ask-to-vet-a-library.yml") {
		t.Errorf("asking to vet leads to %q", got)
	}
	if got := links(t, page, "report a problem"); !slices.Equal(got, []string{"https://github.com/fabricahq/skillmart/issues/new/choose"}) {
		t.Errorf("reporting a problem leads to %q", got)
	}
	if got := links(t, page, "List it on Skillmart"); len(got) != 0 {
		t.Errorf("without listing, List it on Skillmart leads to %q", got)
	}
}

// Where listing is available, the vetting page's steps lead to the listing form.
func TestVettingPageLeadsToListingWhenListingIsAvailable(t *testing.T) {
	site := newListingSite(t)

	page := body(t, send(t, site.handler, request{method: http.MethodGet, target: "/about/vetting"}))

	if got := links(t, page, "List it on Skillmart"); !slices.Equal(got, []string{"/me/add"}) {
		t.Errorf("List it on Skillmart leads to %q", got)
	}
}

// The privacy page says what Skillmart keeps, for how long, and who else sees it, and it says Skillmart uses no
// analytics until a token turns Cloudflare's on, when it names them.
func TestPrivacyPageSaysWhatSkillmartKeepsAndWhetherItCountsVisits(t *testing.T) {
	without := get(t, newSite(t, newCatalog()), "/privacy")
	with := get(t, newSiteWith(t, web.Options{AnalyticsToken: "0123456789abcdef0123456789abcdef"}), "/privacy")

	for _, resp := range []*httptestResponse{{without.Code, without.Body.String()}, {with.Code, with.Body.String()}} {
		if resp.code != http.StatusOK {
			t.Fatalf("answered %d", resp.code)
		}
		assertShows(t, resp.body, "GitHub user ID", "__Host-skillmart-session", "30 days", "IP address", "180 days",
			"Delete your account", "6 hours", "Amazon Web Services", "Neon",
			"A library's page shows the username you last signed in with as who added it, while your listing stands.",
			"the organizations you belong to", "GitHub gives Skillmart a token for your account", "encrypted with a key that only its server holds",
			"Signing out deletes the token along with the session", "whether you sign out of this browser or everywhere",
			"Skillmart is run by Fabrica", "What Skillmart reads from GitHub", "the names of your organizations",
			"at most 200 of them, most recently pushed first", ".trailguide/generated/provenance.json",
			"which rule versions it holds", "Skillmart keeps nothing else about your repositories, and none of their code",
			"No other visitor ever sees any information about your private repositories",
			"It never reads their code", "until you delete your account",
			"what it read of your GitHub account, and its record of the GitHub App's installations",
			"only when you act: when you sign in, press Refresh, or return from installing the app",
			"reads fail until the suspension is lifted", "It never reads in the background",
			"What it did read stays until a later read replaces it",
			"whether you have write access to each repository, which decides whether you can add it to Skillmart",
			"Skillmart reads it from GitHub with your token when you confirm its address and when you add it, and keeps nothing of that read beyond the listing")
		// Without GitHubWebhook, GitHub's deliveries don't reach the webhook, so nothing discards a snapshot when an
		// installation changes on GitHub, and opening the dashboard shows the snapshot Skillmart keeps without reading
		// GitHub again.
		for _, promise := range []string{"installation on GitHub discards it", "when you open your dashboard"} {
			if strings.Contains(visibleText(t, resp.body), promise) {
				t.Errorf("the page promises %q", promise)
			}
		}
	}
	webhook := "GitHub also tells Skillmart when an installation you read through is uninstalled"
	for _, resp := range []*httptestResponse{{without.Code, without.Body.String()}, {with.Code, with.Body.String()}} {
		if strings.Contains(visibleText(t, resp.body), webhook) {
			t.Error("without the webhook, the page says GitHub's deliveries reach Skillmart")
		}
	}
	assertShows(t, without.Body.String(), "Skillmart uses no analytics service.")
	if strings.Contains(visibleText(t, without.Body.String()), "Cloudflare Web Analytics") {
		t.Error("without a token, the page names Cloudflare Web Analytics")
	}
	assertShows(t, with.Body.String(), "Cloudflare Web Analytics", "sets no cookie", "on every page, signed in or not")
}

// Once GitHub's deliveries reach the webhook, the privacy page says a change to an installation on GitHub discards
// what Skillmart read through it, instead of saying what Skillmart read stays after such a change.
func TestPrivacyPageSaysWhatTheWebhookDiscardsOnceDeliveriesArrive(t *testing.T) {
	resp := get(t, newSiteWith(t, web.Options{GitHubWebhook: true}), "/privacy")

	if resp.Code != http.StatusOK {
		t.Fatalf("answered %d", resp.Code)
	}
	assertShows(t, resp.Body.String(),
		"GitHub also tells Skillmart when an installation you read through is uninstalled, suspended, or unsuspended, or changes which repositories it reads",
		"Skillmart then asks GitHub about the installation, forgets it if it's uninstalled",
		"Otherwise, what it did read stays until a later read replaces it")
	if strings.Contains(visibleText(t, resp.Body.String()), "What it did read stays") {
		t.Error("the page says what Skillmart read outlives a change on GitHub")
	}
}

// httptestResponse is a response's status and body, for tests that check two at once.
type httptestResponse struct {
	code int
	body string
}

// A library's pages, vetted or not, lead to a report about it, with the library filled in, on GitHub.
func TestLibraryPagesLeadToAReportAboutTheLibrary(t *testing.T) {
	handler := newSite(t, unvettedCatalog())

	for path, want := range map[string]string{library: "example/rules", unvettedLibrary: "stranger/rules"} {
		got := links(t, get(t, handler, path).Body.String(), "Report this library")
		if len(got) != 1 {
			t.Errorf("%s: %d report links", path, len(got))
			continue
		}
		u, err := url.Parse(got[0])
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if u.Host != "github.com" || u.Path != "/fabricahq/skillmart/issues/new" || q.Get("template") != "report-a-library.yml" ||
			q.Get("library") != want || q.Get("title") != "Report: "+want {
			t.Errorf("%s: reports at %s", path, got[0])
		}
	}
}

// The sign-in page says what Skillmart keeps of a GitHub account, and leads to the whole of it.
func TestSignInPageLeadsToPrivacy(t *testing.T) {
	site := newAccountsSite(t, nil)

	page := body(t, send(t, site.handler, request{method: http.MethodGet, target: "/signin"}))

	if got := links(t, page, "How Skillmart treats your data"); !slices.Equal(got, []string{"/privacy"}) {
		t.Errorf("leads to %q", got)
	}
}
