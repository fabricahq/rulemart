// Describe a skill's or stack's overview page for its Overview tab, and its cover and video for lists.

package web

import (
	"path"
	"strconv"
	"strings"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/domain"
)

// overviewView is an overview page as its Overview tab shows it: the tagline as its headline, the pitch, the demo
// video, the gallery, then the rest of the page.
type overviewView struct {
	tagline string
	// pitchHTML is the page's first paragraph, rendered, and restHTML what follows it.
	pitchHTML, restHTML string
	video               *videoView
	gallery             []galleryImage
}

// videoView is an overview page's video: where it, its poster, and its captions are served, its type, and its title.
type videoView struct {
	src, mediaType, poster, captions, title string
}

// galleryImage is one slide or screenshot of an overview page's gallery.
type galleryImage struct {
	src, alt, caption string
}

// newOverviewView describes o, a page of the library fullName, or returns nil when it's nil.
func newOverviewView(fullName string, o *domain.Overview) *overviewView {
	if o == nil {
		return nil
	}
	v := &overviewView{tagline: o.Tagline, video: newVideoView(fullName, o)}
	v.pitchHTML, v.restHTML = splitPitch(domain.LinksForLibrary(o.HTML, fullName))
	for _, image := range o.Gallery {
		v.gallery = append(v.gallery, galleryImage{
			src: domain.CommitRawURL(fullName, o.Commit, image.File), alt: image.Alt, caption: image.Caption,
		})
	}
	return v
}

// newVideoView describes the video of o, a page of the library fullName, or returns nil when it has none.
func newVideoView(fullName string, o *domain.Overview) *videoView {
	if o == nil || o.Video == nil {
		return nil
	}
	v := &videoView{
		src: domain.MediaURL(fullName, o.Commit, o.Video.File), mediaType: "video/mp4",
		poster: domain.CommitRawURL(fullName, o.Commit, o.Video.Poster), title: o.Video.Title,
	}
	if strings.EqualFold(path.Ext(o.Video.File), ".webm") {
		v.mediaType = "video/webm"
	}
	if o.Video.Captions != "" {
		v.captions = domain.MediaURL(fullName, o.Commit, o.Video.Captions)
	}
	return v
}

// splitPitch returns html's opening paragraph, the page's pitch, and the rest of it; the pitch is empty when html
// doesn't open with a paragraph.
func splitPitch(html string) (pitch, rest string) {
	trimmed := strings.TrimSpace(html)
	if !strings.HasPrefix(trimmed, "<p>") {
		return "", html
	}
	end := strings.Index(trimmed, "</p>")
	if end < 0 {
		return "", html
	}
	return trimmed[:end+len("</p>")], strings.TrimSpace(trimmed[end+len("</p>"):])
}

// coverURL returns where the cover of o, a page of the library fullName, is served, or empty.
func coverURL(fullName string, o *domain.Overview) string {
	if o == nil || o.Cover == "" {
		return ""
	}
	return domain.CommitRawURL(fullName, o.Commit, o.Cover)
}

// galleryLabel names the image at index i of n in a gallery, for screen readers.
func galleryLabel(i, n int) string { return "Slide " + strconv.Itoa(i+1) + " of " + strconv.Itoa(n) }

// galleryCount is n as text.
func galleryCount(n int) string { return strconv.Itoa(n) }
