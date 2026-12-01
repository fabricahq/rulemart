// Where a library release keeps its files in its repository, and how a library path, the path rule IDs, release
// records, and pages use, maps to a repository path, the path the release's commit and GitHub use.

package domain

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/fabricahq/trailguide/trailguide"
)

// Layout is where a library release keeps its files in its repository: the directory that holds them, which the
// catalog stores for each release. Rule IDs and every library path stay the same in each layout, so a library that
// moved its files keeps its history.
type Layout string

const (
	// RootLayout keeps a library at its repository's root, as trailguide did before it moved libraries into
	// .trailguide/: rule-library.yaml, and the techs/, practices/, assets/, and changes/ directories. Every repository
	// path is the library path of the same name.
	RootLayout Layout = ""
	// TrailGuideLayout keeps a library in .trailguide/: its manifest is the library section of .trailguide/config.yaml,
	// its groups are in .trailguide/rules/, and its shared assets and change notes in .trailguide/assets/ and
	// .trailguide/changes/. License and notice files stay at their paths from the repository root.
	TrailGuideLayout Layout = trailguide.Directory
	// CodeRulesLayout is TrailGuideLayout in the directory's name from before Code Rules was renamed trailguide.
	CodeRulesLayout Layout = trailguide.LegacyDirectory
	// RulesLayout is library schema version 3's: groups live in rules/ and shared assets in rules/assets/ at the
	// repository root, beside skills/, while the manifest and change notes stay in .trailguide/.
	RulesLayout Layout = "rules"
)

// rulesLibrary places files as a library of library schema version 3 does, for RulesLayout.
var rulesLibrary = &trailguide.Library{SchemaVersion: 3}

// ParseLayout returns the layout whose directory is text, as the catalog stores it.
func ParseLayout(text string) (Layout, error) {
	switch layout := Layout(text); layout {
	case RootLayout, TrailGuideLayout, CodeRulesLayout, RulesLayout:
		return layout, nil
	}
	return "", fmt.Errorf("unknown library layout %q", text)
}

// DetectLayout returns the layout of the release whose commit holds files, as trailguide reads it: RootLayout when the
// root holds rule-library.yaml, RulesLayout when .trailguide/config.yaml declares library schema version 3 or later,
// or else the trailguide directory the commit has, .trailguide, or before the rename, .code-rules. A commit that has
// neither is read in RootLayout, the layout every library had before.
func DetectLayout(files Files) (Layout, error) {
	if _, err := files.Open(trailguide.LegacyManifest); err == nil {
		return RootLayout, nil
	} else if !errors.Is(err, ErrFileMissing) {
		return "", fmt.Errorf("%s: %v", trailguide.LegacyManifest, err)
	}
	if schema3, err := declaresSchemaThree(files); err != nil {
		return "", err
	} else if schema3 {
		return RulesLayout, nil
	}
	for _, layout := range []Layout{TrailGuideLayout, CodeRulesLayout} {
		// One file shows the directory is there; trailguide reads a commit's .code-rules/ only while it has no .trailguide/.
		held, err := files.List(string(layout)+"/", 0)
		if err != nil {
			return "", fmt.Errorf("list %s/: %v", layout, err)
		}
		if len(held) > 0 {
			return layout, nil
		}
	}
	return RootLayout, nil
}

// ManifestFile returns the repository path of the manifest, the file whose license the library declares.
func (l Layout) ManifestFile() string {
	if l == RootLayout {
		return trailguide.LegacyManifest
	}
	return l.RepositoryPath(trailguide.Manifest)
}

// declaresSchemaThree reports whether the commit's .trailguide/config.yaml declares a library of library schema
// version 3 or later. A manifest that's missing, too large to read, or invalid isn't one: assembly reads the manifest
// again and reports what's wrong with it.
func declaresSchemaThree(files Files) (bool, error) {
	file, err := files.Open(trailguide.Directory + "/" + trailguide.Manifest)
	if errors.Is(err, ErrFileMissing) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("%s/%s: %v", trailguide.Directory, trailguide.Manifest, err)
	}
	if file.Size() > maxManifestBytes {
		return false, nil
	}
	text, err := file.Read()
	if err != nil {
		return false, fmt.Errorf("%s/%s: %v", trailguide.Directory, trailguide.Manifest, err)
	}
	library, err := trailguide.ParseLibraryManifest(text, trailguide.Directory+"/"+trailguide.Manifest)
	return err == nil && library != nil && library.SchemaVersion >= rulesLibrary.SchemaVersion, nil
}

// maxManifestBytes bounds the manifest DetectLayout reads to learn its schema version; assembly reads it within
// ContentLimits.FileBytes.
const maxManifestBytes = 1 << 20

// RepositoryPath returns where the library file, or directory, at library path file lives in the repository, such as
// .trailguide/rules/techs/go/return-errors.md for techs/go/return-errors.md in TrailGuideLayout.
func (l Layout) RepositoryPath(file string) string {
	switch l {
	case RootLayout:
		return file
	case RulesLayout:
		return rulesLibrary.RepositoryPath(file)
	}
	repository := trailguide.RepositoryPath(file)
	if inside, found := strings.CutPrefix(repository, trailguide.Directory+"/"); found {
		return string(l) + "/" + inside
	}
	return repository
}

// LibraryPath returns the library path of the repository file, or directory, at file, the inverse of RepositoryPath.
// It reports false for a path that holds no library file, such as a project's files in the trailguide directory.
func (l Layout) LibraryPath(file string) (string, bool) {
	switch l {
	case RootLayout:
		return file, true
	case RulesLayout:
		return rulesLibrary.LibraryPath(file)
	case CodeRulesLayout:
		if inside, found := strings.CutPrefix(file, string(l)+"/"); found {
			file = trailguide.Directory + "/" + inside
		} else if file == string(l) || strings.HasPrefix(file, trailguide.Directory+"/") {
			return "", false
		}
	}
	return trailguide.LibraryPath(file)
}

// ResolveLink returns the repository file that destination, a link or image in the library file at library path
// from, names, and the query and fragment to keep after it. A relative destination resolves against the directory of
// from's repository path, and one that starts with / against the directory that holds the library: the repository's
// root in RootLayout and RulesLayout, and the trailguide directory otherwise, as trailguide resolves it. target is empty for the root,
// including for destinations that climb above it. ok is false for a destination that isn't a path in the repository:
// one with a scheme or host, or only a query or fragment.
func (l Layout) ResolveLink(from, destination string) (target, suffix string, ok bool) {
	target, suffix, rooted, ok := resolveLink(l.RepositoryPath(from), destination)
	if ok && rooted && l != RootLayout && l != RulesLayout {
		target = path.Join(string(l), target)
	}
	return target, suffix, ok
}

// ReleaseLayouts is where a library's releases keep its files: by number, the layout of each release whose layout
// differs from the one before's, the first release's included. A release it doesn't name keeps its files as the
// release before it does, and an empty ReleaseLayouts keeps every release in RootLayout.
type ReleaseLayouts map[int]Layout

// Of returns the layout of release number.
func (r ReleaseLayouts) Of(number int) Layout {
	from, layout := 0, RootLayout
	for n, l := range r {
		if n <= number && n > from {
			from, layout = n, l
		}
	}
	return layout
}

// ResolveLibraryLink returns the library path of the file that destination, a link or image in the library file at
// library path from, names, as ResolveLink finds it. ok is false when the destination isn't a path in the
// repository, or names the root or a file that isn't the library's.
func (l Layout) ResolveLibraryLink(from, destination string) (file string, ok bool) {
	target, _, ok := l.ResolveLink(from, destination)
	if !ok || target == "" {
		return "", false
	}
	return l.LibraryPath(target)
}
