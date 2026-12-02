// What assembly needs from rendering: where a Markdown file came from, where its links lead, and a renderer that keeps
// within a byte allowance.

package domain

import (
	"errors"
	"net/url"
	"path"
	"regexp"
	"strings"
)

// MarkdownSource is where a Markdown file came from, which its relative links and images resolve against: a rule's
// file, or one of the Markdown files among its assets.
type MarkdownSource struct {
	// Repository is the library's GitHub repository, as owner/name, which links to its pages on Skillmart and its files
	// on GitHub name. Assembly renders with LibraryPlaceholder in its place.
	Repository string
	// File is the Markdown file's library path, such as practices/testing/verify-retry-limits.md.
	File string
	// Rule is the path of the rule whose version covers File, such as practices/testing/verify-retry-limits: File is
	// the rule's own file, or one of its own assets. It's empty for a shared asset, which no rule's version covers.
	Rule string
	// Title is the rule's title, which its page shows above the body, so the body's leading heading that repeats it
	// goes; empty for an asset, whose headings all stay.
	Title string
	// Tag published the rule's version, and LatestTag is the library's latest release. Files the rule's version
	// covers, its Markdown and its own assets, link to Tag; library-wide files link to LatestTag.
	Tag, LatestTag string
	// Layout is where the release Tag keeps the library's files, which File's links resolve in, and LatestLayout
	// where LatestTag does, which links to library-wide files lead to. Both are RootLayout when they're zero.
	Layout, LatestLayout Layout
	// Assets are the files Skillmart shows on pages of their own, by their library paths: a link to one leads to its
	// page, and an image of one loads from Skillmart when Skillmart keeps its bytes.
	Assets map[string]AssetAddress
	// Commit, when it isn't empty, is the commit Tag points to, which File's own images load at instead: an overview
	// page's images, like its gallery and video, stay as the release published them even if the tag moves.
	Commit string
}

// AssetAddress is where Skillmart shows an asset.
type AssetAddress struct {
	// Page is the asset's page.
	Page string
	// Image is where Skillmart serves the asset's bytes as an image, or empty when it doesn't: the file isn't an
	// image, or is past what ingestion keeps.
	Image string
}

// Renderer renders what pages show of a library's files within a byte allowance: Markdown, its links and images leading
// where its MarkdownSource says, and code. render.Renderer implements it; assembly takes it as a value so that what reads the catalog doesn't carry a
// Markdown renderer.
type Renderer interface {
	// Markdown returns the HTML a page shows for a Markdown body, from source, and how many bytes of allowance it used:
	// the HTML, and each link it rewrote. It fails with ErrOverAllowance, without building past allowance, when the HTML
	// would need more.
	Markdown(body string, source MarkdownSource, allowance int64) (html string, used int64, err error)
	// Code returns the HTML a page shows for the text of file, a text file in a library, as code, and how many bytes of
	// allowance it used, failing as Markdown does.
	Code(text, file string, allowance int64) (html string, used int64, err error)
	// Links returns the distinct destinations of a Markdown body's links and images, as a page reads them, with
	// backslash escapes and character references resolved, in the order they first appear, and how many bytes of
	// allowance they used: each destination once, however many references name it. It fails as Markdown does when they
	// would need more.
	Links(body string, allowance int64) (destinations []string, used int64, err error)
}

// ErrOverAllowance reports a render that would build more than its allowance.
var ErrOverAllowance = errors.New("the HTML needs more bytes than its allowance")

// resolveLink returns the repository file that destination, a link or image in the repository file from, names, and
// the query and fragment to keep after it. A relative destination resolves against from's directory, and one that
// starts with / against the root, which rooted reports, so a layout can place it. target is empty for the root,
// including for destinations that climb above it. ok is false for a destination that isn't a path in the
// repository: one with a scheme or host, or only a query or fragment.
func resolveLink(from, destination string) (target, suffix string, rooted, ok bool) {
	u, err := url.Parse(destination)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Opaque != "" || u.Path == "" {
		return "", "", false, false
	}
	if u.RawQuery != "" {
		suffix += "?" + u.RawQuery
	}
	if u.Fragment != "" {
		suffix += "#" + u.EscapedFragment()
	}
	rooted = strings.HasPrefix(u.Path, "/")
	target = path.Clean(u.Path)
	if !rooted {
		target = path.Join(path.Dir(from), u.Path)
	}
	target = strings.TrimPrefix(target, "/")
	if target == "." || target == ".." || strings.HasPrefix(target, "../") {
		target = ""
	}
	return target, suffix, rooted, true
}

// LinkURL returns where a link in the file leads: a relative destination opens an asset's page on Skillmart, keeping its
// fragment, or the file on GitHub at the release that holds it, and anything else, such as an absolute URL or a
// fragment, stays as written.
func (s MarkdownSource) LinkURL(destination string) string {
	target, suffix, ok := s.Layout.ResolveLink(s.File, destination)
	if !ok {
		return destination
	}
	if library, ok := s.Layout.LibraryPath(target); ok {
		if asset, ok := s.Assets[library]; ok {
			if _, fragment, _ := strings.Cut(suffix, "#"); fragment != "" {
				return asset.Page + "#" + fragment
			}
			return asset.Page
		}
	}
	if target == "" {
		return TreeURL(s.Repository, s.LatestTag) + suffix
	}
	if s.Layout != RootLayout && target == string(s.Layout) {
		// The directory that holds the library, such as a destination of / names, opens where the latest release
		// keeps it.
		root := TreeURL(s.Repository, s.LatestTag)
		if s.LatestLayout != RootLayout {
			root += "/" + EscapePath(string(s.LatestLayout))
		}
		return root + suffix
	}
	tag, file := s.locate(target)
	return BlobURL(s.Repository, tag, file) + suffix
}

// ImageURL returns where an image in the file loads from: an asset Skillmart keeps loads from Skillmart, another relative
// source from GitHub at the release that holds it, and an absolute one stays as written.
func (s MarkdownSource) ImageURL(destination string) string {
	target, suffix, ok := s.Layout.ResolveLink(s.File, destination)
	if !ok || target == "" {
		return destination
	}
	if library, ok := s.Layout.LibraryPath(target); ok {
		if asset, ok := s.Assets[library]; ok && asset.Image != "" {
			return asset.Image
		}
	}
	tag, file := s.locate(target)
	if s.Commit != "" && tag == s.Tag {
		return CommitRawURL(s.Repository, s.Commit, file) + suffix
	}
	return RawURL(s.Repository, tag, file) + suffix
}

// locate returns the release whose tree holds target, a repository file a link names as Tag's layout places it, as
// the page shows it, and its path there: the rule's own release for its file and its asset directory, and the latest
// release, where LatestLayout places it, for every other library file. A file that isn't the library's stays at Tag,
// whose tree its link was written against.
func (s MarkdownSource) locate(target string) (tag, file string) {
	library, ok := s.Layout.LibraryPath(target)
	switch {
	case !ok:
		return s.Tag, target
	case s.Rule != "" && (library == RuleFile(s.Rule) || strings.HasPrefix(library, RuleAssetDir(s.Rule))):
		return s.Tag, target
	}
	return s.LatestTag, s.LatestLayout.RepositoryPath(library)
}

// LibraryPlaceholder stands in for a library's owner/name in the links assembly renders, which LinksForLibrary
// replaces with the address of the library a page shows. Stored text then names no library: copied to another
// library's rows, or read after the library's repository is renamed, it still leads only within the library whose
// page shows it. No GitHub login holds an underscore, so no library's address holds it.
const LibraryPlaceholder = "_owner_/_name_"

// placeholderLink matches the start of a link or image's address that names LibraryPlaceholder: a page of Skillmart's,
// a file on GitHub, or a raw file there. Rendering escapes every < in text, so only its own attributes match.
var placeholderLink = regexp.MustCompile(`((?:href|src)="(?:https://github\.com|https://raw\.githubusercontent\.com)?/)` +
	regexp.QuoteMeta(LibraryPlaceholder) + `/`)

// LinksForLibrary returns html, as assembly rendered it, with each link and image that names LibraryPlaceholder naming
// fullName, the owner/name of the library whose page shows it.
func LinksForLibrary(html, fullName string) string {
	return placeholderLink.ReplaceAllString(html, "${1}"+strings.ReplaceAll(fullName, "$", "$$")+"/")
}
