// Command ingest stores what a trailguide library's release tags published in Skillmart's catalog:
//
//	ingest https://github.com/<owner>/<repository>
//
// It looks the repository up on GitHub, reads every release/<number> tag, and replaces the catalog's rows for the
// library in one transaction. Running it again on unchanged tags changes nothing. Operators run it to backfill a
// library, vetted or not; the worker function keeps vetted libraries current, and pages show only the libraries
// catalog/vetted.yaml lists.
//
// Set DATABASE_URL to a connection string, or DATABASE_URL_PARAMETER to the SSM parameter holding one, such as the
// worker's, whose login can write the catalog and nothing else. GITHUB_TOKEN, or GITHUB_TOKEN_PARAMETER naming the SSM
// parameter that holds it, authenticates the GitHub lookup when set. LOG_LEVEL and SKILLMART_RELEASE configure its logs, as internal/platform/logging describes.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/app"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/domain"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/render"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/source/git"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/source/github"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/store/postgres"
	"github.com/fabricahq/skillmart/internal/platform/database"
	"github.com/fabricahq/skillmart/internal/platform/database/migrate"
	"github.com/fabricahq/skillmart/internal/platform/logging"
	"github.com/fabricahq/skillmart/internal/platform/secret"
	"github.com/jackc/pgx/v5/pgconn"
)

func main() {
	flags := flag.NewFlagSet("ingest", flag.ContinueOnError)
	from := flags.String("from", "", "fetch the release tags from this Git URL or local repository instead, to preview a library's releases before they're pushed")
	if flags.Parse(os.Args[1:]) != nil || flags.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: ingest [-from <git URL or directory>] https://github.com/<owner>/<repository>")
		os.Exit(2)
	}
	logger, err := logging.New(os.Stdout, os.Getenv)
	if err != nil {
		logging.StartupFailed(logger, err)
		os.Exit(1)
	}
	// The log package then writes JSON lines through logger too.
	slog.SetDefault(logger)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	result, err := run(ctx, flags.Arg(0), *from)
	if err != nil {
		logger.Error("ingest failed", "error", err.Error())
		os.Exit(1)
	}
	repo := result.Repository
	logger.Info("ingested", "library", repo.FullName(), "host", repo.Host, "repository", repo.ID,
		"releases", result.Releases, "rules", result.Rules, "changed", result.Changed)
}

// run ingests the library at repositoryURL and returns what it did. It checks the URL and looks the repository up
// on GitHub before it reads the database settings, so a mistyped URL is reported as one. When from isn't empty, it
// fetches the release tags from there instead of GitHub, keeping the repository GitHub describes, so a library's
// maintainer can see its pages before pushing a release; the catalog then records from as where the library is
// fetched, so use it only on a local database.
func run(ctx context.Context, repositoryURL, from string) (app.Result, error) {
	if err := checkFrom(from, os.Getenv); err != nil {
		return app.Result{}, err
	}
	token, err := gitHubToken(ctx, os.Getenv)
	if err != nil {
		return app.Result{}, err
	}
	ingester := app.Ingester{
		Repositories: github.Client{Client: &http.Client{Timeout: 30 * time.Second}, BaseURL: "https://api.github.com", Token: token},
		Fetch:        git.Fetch,
		Renderer:     render.Renderer{},
		Limits:       domain.DefaultLimits,
	}
	repo, err := ingester.Resolve(ctx, repositoryURL)
	if err != nil {
		return app.Result{}, err
	}
	if from != "" {
		repo.CloneURL = from
	}
	source, err := database.SourceFromEnv(ctx, os.Getenv)
	if err != nil {
		return app.Result{}, err
	}
	schemaVersion, err := migrate.RequiredVersion()
	if err != nil {
		return app.Result{}, err
	}
	db := source.Open(schemaVersion)
	defer db.Close()
	ingester.Store = postgres.New(db)
	return ingester.IngestRepository(ctx, repo)
}

// gitHubToken returns the token GITHUB_TOKEN or GITHUB_TOKEN_PARAMETER holds, or nil when neither is set, so lookups go
// without one. A nil *secret.Secret in the interface would be a token that panics, so none stays a nil interface.
func gitHubToken(ctx context.Context, getenv func(string) string) (github.Token, error) {
	token, err := secret.FromEnv(ctx, getenv, "GITHUB_TOKEN")
	if err != nil || token == nil {
		return nil, err
	}
	return token, nil
}

// checkFrom fails unless from, where -from fetches the release tags, is empty or fit to preview: the catalog then records
// it as where the worker fetches the library, so it may only go to a database on this machine, which DATABASE_URL
// names, and it may hold no credentials, which the catalog and the logs would keep.
func checkFrom(from string, getenv func(string) string) error {
	if from == "" {
		return nil
	}
	if u, err := url.Parse(from); err != nil || u.User != nil || u.RawQuery != "" {
		return errors.New("-from isn't a URL or path without credentials or a query, which the catalog would store; use a credential helper or a local clone")
	}
	local := errors.New("-from records where the worker fetches the library, so it only ingests into a database on this machine: set DATABASE_URL to one at 127.0.0.1, localhost, or a Unix socket")
	if getenv("DATABASE_URL_PARAMETER") != "" {
		return local
	}
	// pgx reads hosts from the URL's query, such as host=, and from fallbacks, as well as its authority, so every host
	// it would try must be this machine.
	config, err := pgconn.ParseConfig(getenv("DATABASE_URL"))
	if err != nil || !loopback(config.Host) {
		return local
	}
	for _, fallback := range config.Fallbacks {
		if !loopback(fallback.Host) {
			return local
		}
	}
	return nil
}

// loopback reports whether host names this machine: localhost, a loopback address, or a Unix socket's directory.
func loopback(host string) bool {
	if host == "localhost" || strings.HasPrefix(host, "/") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
