// Store and read a library's stacks and skills.

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/store"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/views"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/domain"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/store/postgres/generated/catalogdb"
)

// writeSkills upserts lib's stacks and skills on their names, and deletes the ones its latest release no longer
// publishes.
func (w *writer) writeSkills(lib domain.Library) {
	stackNames := make([]string, len(lib.Stacks))
	for i, s := range lib.Stacks {
		stackNames[i] = s.Name
		overview, err := json.Marshal(s.Overview)
		if err != nil {
			if w.err == nil {
				w.err = fmt.Errorf("encode the overview page of stack %s: %v", s.Name, err)
			}
			return
		}
		w.exec("upsert stack "+s.Name, func() (int64, error) {
			return w.q.UpsertStack(w.ctx, catalogdb.UpsertStackParams{
				LibraryID: w.library, Name: s.Name, Title: s.Title, Summary: s.Summary, Html: s.HTML, Overview: overview,
			})
		})
	}
	skillNames := make([]string, len(lib.Skills))
	for i, s := range lib.Skills {
		skillNames[i] = s.Name
		params, err := skillParams(w.library, s)
		if err != nil {
			if w.err == nil {
				w.err = err
			}
			return
		}
		w.exec("upsert skill "+s.Name, func() (int64, error) { return w.q.UpsertSkill(w.ctx, params) })
	}
	w.exec("delete stale skills", func() (int64, error) {
		return w.q.DeleteSkillsExcept(w.ctx, catalogdb.DeleteSkillsExceptParams{LibraryID: w.library, Names: skillNames})
	})
	w.exec("delete stale stacks", func() (int64, error) {
		return w.q.DeleteStacksExcept(w.ctx, catalogdb.DeleteStacksExceptParams{LibraryID: w.library, Names: stackNames})
	})
}

// skillParams returns the row of skill s of the library whose catalog id is library.
func skillParams(library int64, s domain.Skill) (catalogdb.UpsertSkillParams, error) {
	history, err := json.Marshal(nonNil(s.History))
	if err != nil {
		return catalogdb.UpsertSkillParams{}, fmt.Errorf("encode the history of skill %s: %v", s.Name, err)
	}
	overview, err := json.Marshal(s.Overview)
	if err != nil {
		return catalogdb.UpsertSkillParams{}, fmt.Errorf("encode the overview page of skill %s: %v", s.Name, err)
	}
	params := catalogdb.UpsertSkillParams{
		LibraryID: library, Name: s.Name, SkillID: s.ID, Stack: s.Stack, Level: s.Level, Title: s.Title,
		Description: s.Description, SkillType: s.Type, Version: s.Version, Html: s.HTML, Markdown: s.Markdown,
		MarkdownHtml: s.MarkdownHTML,
		SourcePath:   s.SourcePath, BuiltPath: s.BuiltPath, Curated: s.IsCurated(),
		Uses: nonNil(s.Uses), Rules: nonNil(s.Rules), History: history,
		Overview: overview, OpeningHtml: s.OpeningHTML,
	}
	origin := s.Fork
	if s.Upstream != nil {
		origin = s.Upstream
	}
	if origin != nil {
		// origin_id holds the skill's folder in the origin's repository, and origin_path the folder the source takes.
		params.OriginSource, params.OriginRepository, params.OriginID = origin.Source, origin.Repository, origin.Folder
		params.OriginPath = origin.Path
		params.OriginRef, params.OriginReason = origin.Ref, origin.Reason
	}
	return params, nil
}

// nonNil returns list, or an empty list for nil, which the columns store as an empty array.
func nonNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// skillFromRow returns the skill a row of skills stores.
func skillFromRow(row catalogdb.Skill) (domain.Skill, error) {
	s := domain.Skill{
		Name: row.Name, ID: row.SkillID, Stack: row.Stack, Level: row.Level, Title: row.Title,
		Description: row.Description, Type: row.SkillType, Version: row.Version, HTML: row.Html, Markdown: row.Markdown, MarkdownHTML: row.MarkdownHtml,
		SourcePath: row.SourcePath, BuiltPath: row.BuiltPath, Uses: row.Uses, Rules: row.Rules,
	}
	if err := json.Unmarshal(row.History, &s.History); err != nil {
		return domain.Skill{}, fmt.Errorf("decode the history of skill %s: %v", row.Name, err)
	}
	s.OpeningHTML = row.OpeningHtml
	if err := json.Unmarshal(row.Overview, &s.Overview); err != nil {
		return domain.Skill{}, fmt.Errorf("decode the overview page of skill %s: %v", row.Name, err)
	}
	if row.OriginSource != "" {
		origin := &domain.SkillOrigin{
			Source: row.OriginSource, Repository: row.OriginRepository, Path: row.OriginPath, Folder: row.OriginID,
			Ref: row.OriginRef, Reason: row.OriginReason,
		}
		if row.Curated {
			s.Upstream = origin
		} else {
			s.Fork = origin
		}
	}
	return s, nil
}

// LibrarySkills returns the library owner/name, matched as LibraryPage matches it, with its stacks and skills and the
// titles of its current rules, or store.ErrNotFound.
func (s *Store) LibrarySkills(ctx context.Context, vetted []domain.LibraryKey, owner, name string) (views.LibrarySkills, error) {
	var page views.LibrarySkills
	err := s.read(ctx, func(q *catalogdb.Queries) error {
		lib, id, err := library(ctx, q, vetted, owner, name)
		if err != nil {
			return err
		}
		page = views.LibrarySkills{Library: lib, RuleTitles: map[string]string{}}
		stacks, err := q.ListStacks(ctx, id)
		if err != nil {
			return err
		}
		for _, st := range stacks {
			stack := domain.Stack{Name: st.Name, Title: st.Title, Summary: st.Summary, HTML: st.Html}
			if err := json.Unmarshal(st.Overview, &stack.Overview); err != nil {
				return fmt.Errorf("decode the overview page of stack %s: %v", st.Name, err)
			}
			page.Stacks = append(page.Stacks, stack)
		}
		skills, err := q.ListSkills(ctx, id)
		if err != nil {
			return err
		}
		for _, row := range skills {
			skill, err := skillFromRow(row)
			if err != nil {
				return err
			}
			page.Skills = append(page.Skills, skill)
		}
		rules, err := q.ListCurrentRules(ctx, id)
		if err != nil {
			return err
		}
		for _, r := range rules {
			page.RuleTitles[r.Path] = r.Title
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return views.LibrarySkills{}, fmt.Errorf("load skills of %s/%s: %w", owner, name, store.ErrNotFound)
	}
	if err != nil {
		return views.LibrarySkills{}, fmt.Errorf("load skills of %s/%s: %v", owner, name, err)
	}
	return page, nil
}

// AllSkills returns the skills of the vetted libraries, and with unvetted, of the listed ones too, as ListAllSkills
// orders them.
func (s *Store) AllSkills(ctx context.Context, vetted []domain.LibraryKey, unvetted bool) ([]views.SkillCard, error) {
	var cards []views.SkillCard
	err := s.read(ctx, func(q *catalogdb.Queries) error {
		rows, err := q.ListAllSkills(ctx, catalogdb.ListAllSkillsParams{Vetted: vettedKeys(vetted), IncludeUnvetted: unvetted})
		if err != nil {
			return err
		}
		for _, row := range rows {
			skill := domain.Skill{
				Name: row.Name, ID: row.SkillID, Stack: row.Stack, Level: row.Level, Title: row.Title,
				Description: row.Description, Type: row.SkillType, Version: row.Version, Uses: row.Uses, Rules: row.Rules,
			}
			if err := json.Unmarshal(row.Overview, &skill.Overview); err != nil {
				return fmt.Errorf("decode the overview page of skill %s: %v", row.Name, err)
			}
			if row.OriginSource != "" {
				origin := &domain.SkillOrigin{
					Source: row.OriginSource, Repository: row.OriginRepository, Path: row.OriginPath, Folder: row.OriginID,
					Ref: row.OriginRef, Reason: row.OriginReason,
				}
				if row.Curated {
					skill.Upstream = origin
				} else {
					skill.Fork = origin
				}
			}
			cards = append(cards, views.SkillCard{
				Library: libraryRef(row.Owner, row.LibraryName, row.OwnerAvatarUrl), Vetted: row.Vetted,
				StackTitle: row.StackTitle, StackSummary: row.StackSummary, Skill: skill,
			})
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list skills: %v", err)
	}
	return cards, nil
}
