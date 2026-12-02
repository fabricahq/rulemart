// Provenance: the file trailguide generates in a project, .trailguide/generated/provenance.json, or under .code-rules/ in a
// project from before Code Rules was renamed trailguide, which names the libraries the project imports and the version
// of each rule it holds.

package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/fabricahq/trailguide/trailguide"
)

// ProjectDirectory is the directory at a repository's root where trailguide keeps a project's files.
const ProjectDirectory = ".trailguide"

// LegacyProjectDirectory is where a project kept its files when trailguide was named Code Rules. trailguide still reads a
// project's files there while its repository has no ProjectDirectory, so Skillmart does too.
const LegacyProjectDirectory = ".code-rules"

// ProvenancePath returns where a project whose files are in directory, ProjectDirectory or LegacyProjectDirectory,
// keeps the provenance file trailguide generates, from its repository's root.
func ProvenancePath(directory string) string { return directory + "/generated/provenance.json" }

// Source is a library a project imports, as its provenance file records it.
type Source struct {
	// Name is the project's name for the source, which its rules' IDs start with.
	Name string
	// Library is the source's repository on GitHub, as owner/name, or empty for a source on another host or one that
	// takes only a folder of its repository, which isn't the library at the repository's root.
	Library string
	// Release is the library release the project last synced, or 0 when its provenance names none.
	Release int
	// Groups are the groups the project imports whole.
	Groups []string
	// Rules are the source's rules the project holds at a published version, by ID, which pages compare with the
	// library's current versions.
	Rules []PinnedRule
}

// PinnedRule is a library's rule at the version a project holds.
type PinnedRule struct {
	// Path is the rule's ID in its library, such as techs/go/return-errors.
	Path    string
	Version trailguide.RuleVersion
}

// provenanceFile is the part of provenance.json a read needs, as trailguide's build writes it (internal/build/output.go,
// renderProvenance): each source's name, repository, release, and groups, and each rule's ID and origin. trailguide
// publishes no parser for it yet, so this reads only those fields, and ignores the rest.
type provenanceFile struct {
	Sources []struct {
		Name       string   `json:"name"`
		Repository string   `json:"repository"`
		Release    int      `json:"release"`
		Groups     []string `json:"groups"`
	} `json:"sources"`
	Rules []struct {
		ID     string `json:"id"`
		Origin struct {
			Source string `json:"source"`
			// Version is null for a local rule, and for an imported file that isn't a published version.
			Version *string `json:"version"`
		} `json:"origin"`
	} `json:"rules"`
}

// sourceName matches a source name trailguide's configuration accepts (internal/rules/configuration.go,
// sourceNamePattern), which also reserves local for a project's own rules.
var sourceName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// ParseProvenance returns the sources a provenance file names, by name, each with the groups it imports and the rules
// the project holds of it at a published version. A source whose name trailguide's configuration wouldn't take is left
// out with its rules: anyone who can write to a repository can write its provenance file, and checkout copies a
// source's name into commands a visitor runs. A rule whose origin is local, such as a fork, holds no library's
// version, so it's left out, as is one whose ID or version trailguide wouldn't write. It fails for a file larger than
// MaxProvenanceBytes, one that isn't a provenance file's JSON, or one that names no sources.
func ParseProvenance(data []byte) ([]Source, error) {
	if len(data) > MaxProvenanceBytes {
		return nil, fmt.Errorf("parse provenance: the file is larger than %d bytes", MaxProvenanceBytes)
	}
	var file provenanceFile
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("parse provenance: %v", err)
	}
	if len(file.Sources) == 0 {
		return nil, errors.New("parse provenance: it names no sources")
	}
	sources := make([]Source, 0, len(file.Sources))
	index := map[string]int{}
	for _, s := range file.Sources {
		if !sourceName.MatchString(s.Name) || s.Name == "local" || index[s.Name] != 0 {
			continue
		}
		sources = append(sources, Source{
			Name: s.Name, Library: gitHubLibrary(s.Repository), Release: max(s.Release, 0), Groups: slices.Clone(s.Groups),
		})
		index[s.Name] = len(sources)
	}
	for _, rule := range file.Rules {
		at := index[rule.Origin.Source]
		if at == 0 || rule.Origin.Version == nil {
			continue
		}
		path, ok := strings.CutPrefix(rule.ID, rule.Origin.Source+":")
		if !ok || trailguide.ValidateRuleID(path, "rule") != nil {
			continue
		}
		version, err := trailguide.ParseRuleVersion(*rule.Origin.Version, "version")
		if err != nil {
			continue
		}
		sources[at-1].Rules = append(sources[at-1].Rules, PinnedRule{Path: path, Version: version})
	}
	slices.SortFunc(sources, func(a, b Source) int { return strings.Compare(a.Name, b.Name) })
	return sources, nil
}

// gitHubLibrary returns the repository a source's address names on GitHub, as owner/name, such as fabricahq/public-rules
// for https://github.com/fabricahq/public-rules.git, or for its SSH address, git@github.com:fabricahq/public-rules.git
// or ssh://git@github.com/fabricahq/public-rules.git, whatever the host's case, or empty for an address on another host or one it can't read.
func gitHubLibrary(address string) string {
	var rest string
	ok := false
	for _, prefix := range []string{"https://github.com/", "git@github.com:", "ssh://git@github.com/", "ssh://git@github.com:22/"} {
		if len(address) > len(prefix) && strings.EqualFold(address[:len(prefix)], prefix) {
			rest, ok = address[len(prefix):], true
			break
		}
	}
	if !ok {
		return ""
	}
	rest = strings.TrimSuffix(strings.TrimSuffix(rest, "/"), ".git")
	owner, name, ok := strings.Cut(rest, "/")
	if !ok || !githubLogin.MatchString(owner) || name == "" || strings.ContainsAny(name, "/?#") || len(name) > 100 {
		return ""
	}
	return owner + "/" + name
}
