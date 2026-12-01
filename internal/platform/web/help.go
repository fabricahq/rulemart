// The pages that help visitors: the FAQ, and the feedback page, whose topics open prefilled GitHub issues in the
// repository that owns each topic.

package web

import (
	"net/http"
	"net/url"
)

const (
	faqHref      = "/faq"
	feedbackHref = "/feedback"
)

// trailGuideRepositoryURL is trailguide's public repository, whose issues take feedback about the tool, the rule
// format, and the documentation.
const trailGuideRepositoryURL = "https://github.com/fabricahq/trailguide"

// feedbackTopic is one row of the feedback page: what the feedback is about, and the repository whose issues take it.
type feedbackTopic struct {
	// key names the topic's label, topic:<key>, which both repositories have.
	key, label, example string
	// repository is the address of the GitHub repository that owns the topic, such as repositoryURL.
	repository string
}

// feedbackGroup is one heading of the feedback page and its topics.
type feedbackGroup struct {
	name   string
	topics []feedbackTopic
}

// feedbackGroups are the feedback page's topics, in its order. Skillmart topics open issues in Skillmart's repository,
// and trailguide topics in trailguide's repository.
var feedbackGroups = []feedbackGroup{
	{name: "Skillmart", topics: []feedbackTopic{
		{key: "hub", label: "Using Skillmart", example: "Finding rules, library and rule pages, checking out, and anything missing.", repository: repositoryURL},
	}},
	{name: "trailguide", topics: []feedbackTopic{
		{key: "cli", label: "The tool", example: "The trailguide CLI: commands, syncing, error messages, and config.", repository: trailGuideRepositoryURL},
		{key: "format", label: "Rule format", example: "Frontmatter fields, groups, impact levels, and how rules are written.", repository: trailGuideRepositoryURL},
		{key: "docs", label: "Documentation", example: "Anything unclear, wrong, or hard to find.", repository: trailGuideRepositoryURL},
	}},
	{name: "Anything else", topics: []feedbackTopic{
		{key: "other", label: "Ideas and questions", example: "Anything that doesn't fit above.", repository: repositoryURL},
	}},
}

// issueURL returns the address that opens a new issue about the topic in its repository: titled with the topic's
// label as a prefix, since GitHub drops labels for people who can't set them, with the labels feedback and
// topic:<key>, and a body that asks what happened and why it matters.
func (t feedbackTopic) issueURL() string {
	body := "**Topic:** " + t.label + "\n\n**What happened, or what would you change?**\n\n\n**Why it matters to you:**\n\n\n---\nOpened from Skillmart"
	q := url.Values{"title": {"[" + t.label + "] "}, "body": {body}, "labels": {"feedback,topic:" + t.key}}
	return t.repository + "/issues/new?" + q.Encode()
}

// faq shows the questions visitors ask most, and their answers.
func (s *server) faq(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, faqPage(s.pageChrome(faqHref)))
}

// feedback shows the topics a visitor can give feedback on, each opening a prefilled issue on GitHub.
func (s *server) feedback(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, feedbackPage(s.pageChrome(feedbackHref)))
}
