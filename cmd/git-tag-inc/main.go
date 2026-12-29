// Copyright (c) 2025, Arran Ubels
// All rights reserved.
//
// This source code is licensed under the BSD-style license found in the
// LICENSE file in the root directory of this source tree.

package main

import (
	"bytes"
	_ "embed"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"text/template"
	"time"

	"github.com/arran4/git-tag-inc"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/pkg/errors"
)

var (
	verbose          = flag.Bool("verbose", false, "Extra output")
	showVersion      = flag.Bool("version", false, "Print version information")
	dry              = flag.Bool("dry", false, "Dry run")
	printVersionOnly = flag.Bool("print-version-only", false, "Print next version only")
	outputTag        = flag.Bool("output-tag", false, "Print the exact resulting tag on successful local tagging or dry run")
	ignore           = flag.Bool("ignore", true, "Ignore uncommitted files")
	repeating        = flag.Bool("repeating", false, "Allow new tags to repeat a previous")
	allowBackwards   = flag.Bool("allow-backwards", false, "Allow numeric arguments to decrease version counters")
	skipForwards     = flag.Bool("skip-forwards", false, "Automatically bump the patch when numeric arguments go backwards")
	force            = flag.Bool("force", false, "Force the operation (implies --allow-backwards, --repeating, --ignore)")
	// TODO: consider supporting other naming modes such as "xyzzy",
	// "hybrid" or "octarine" which some teams use internally.
	mode = flag.String("mode", "auto", "Naming mode: auto, semver, legacy, or arraneous")
	baseVersion      = flag.String("base-version", "", "String mode: explicit base version to increment. If '-' is provided, reads from stdin. Operates entirely offline and bypasses git repository checks.")
	stableBase       = flag.Bool("stable-base", false, "Select the highest stable version as the increment base")
	releaseRemote    = flag.String("remote", "", "Use the named Git remote's tags instead of local tags")
	releaseBranch    = flag.String("branch", "", "Authoritative remote branch for tag preparation")
	releaseCommit    = flag.String("commit", "", "Full validated commit hash for tag preparation")
	pushTag          = flag.Bool("push", false, "Prepare and push an immutable tag to the selected remote")
	existingTag      = flag.String("existing-tag", "", "Recover an existing remote tag at the validated commit")
	selectedTag      = flag.String("tag", "", "Explicit remote tag to select or create")

	out io.Writer = os.Stderr
)

// nolint: gochecknoglobals
var (
	version = "dev"
	commit  = ""
	branch  = ""
	date    = ""
	builtBy = ""
	repo    = "https://github.com/arran4/git-tag-inc"
)

func main() {
	flag.Usage = Usage
	flag.Parse()

	args := flag.Args()
	hasDash := false
	var filteredArgs []string
	for _, arg := range args {
		if arg == "-" {
			hasDash = true
		} else {
			filteredArgs = append(filteredArgs, arg)
		}
	}

	baseVersionStr := *baseVersion
	if hasDash || baseVersionStr == "-" {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			log.Printf("Failed to read from stdin: %v", err)
			os.Exit(1)
		}
		baseVersionStr = strings.TrimSpace(string(b))
	}

	if *force {
		*allowBackwards = true
		*repeating = true
		*ignore = true
	}

	if *printVersionOnly {
		*dry = true
		out = io.Discard
		log.SetOutput(io.Discard)
	}
	if *showVersion {
		printVersion()
		return
	}
	if !*verbose {
		log.SetFlags(0)
	}
	if *verbose {
		_, _ = fmt.Fprintf(out, "Version: %s (%s) by %s commit %s\n", version, date, builtBy, commit)
	}
	flags := gittaginc.CommandsToFlags(filteredArgs, *mode)
	hasIncrement := flags.Major || flags.Minor || flags.Patch || flags.Release || flags.Env != "" || flags.Stage != ""
	if *releaseRemote != "" || *pushTag || *existingTag != "" || *selectedTag != "" || *releaseBranch != "" || *releaseCommit != "" {
		if baseVersionStr != "" || hasDash || !flags.Valid || (*existingTag != "" && *selectedTag != "") ||
			((*existingTag != "" || *selectedTag != "") && hasIncrement) ||
			(*existingTag == "" && *selectedTag == "" && !hasIncrement) {
			log.Print("invalid combination of remote tag options and increment commands")
			os.Exit(1)
		}
		req := releaseRequest{
			remote: *releaseRemote, branch: *releaseBranch, commit: *releaseCommit,
			existing: *existingTag, selected: *selectedTag, flags: flags,
			stable: *stableBase, allowBackwards: *allowBackwards, skipForwards: *skipForwards,
			prepare: *pushTag, dry: *dry,
		}
		if err := runRemoteRelease(req, os.Stdout); err != nil {
			// Calculation-only mode discards the legacy diagnostic logger.
			_, _ = fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if !flags.Valid || !hasIncrement {
		Usage()
		return
	}

	if baseVersionStr != "" {
		t, err := gittaginc.ParseTag(baseVersionStr)
		if err != nil {
			_, _ = fmt.Fprintf(out, "Invalid base version tag: %s (%v)\n", baseVersionStr, err)
			os.Exit(1)
		}

		if *mode != "auto" {
			t.Mode = *mode
		}
		if err := t.Increment(flags, *allowBackwards, *skipForwards); err != nil {
			_, _ = fmt.Fprintf(out, "%v\n", err)
			os.Exit(1)
		}
		// Ensure output goes directly to stdout, without any prefixes like "Largest:" or "Creating".
		fmt.Println(t.String())
		return
	}

	r, err := openRepository(".", log.Default())
	if err != nil {
		os.Exit(1)
	}

	var tagger *object.Signature
	if !*printVersionOnly {
		cfg, cfgErr := r.ConfigScoped(config.SystemScope)
		if cfgErr == nil {
			if cfg.User.Name == "" || cfg.User.Email == "" {
				_, _ = fmt.Fprintf(out, "git user.name or user.email not configured\n")
				_, _ = fmt.Fprintf(out, "Run `git config --global user.name \"Your Name\"` and `git config --global user.email \"you@example.com\"`\n")
				os.Exit(1)
				return
			}
			tagger = &object.Signature{
				Name:  cfg.User.Name,
				Email: cfg.User.Email,
				When:  time.Now(),
			}
		}
	}

	if !*ignore {
		wt, err := r.Worktree()
		if err != nil {
			log.Printf("Failed to get worktree: %v", err)
			os.Exit(1)
		}
		s, err := wt.Status()
		if err != nil {
			log.Printf("Failed to get worktree status: %v", err)
			os.Exit(1)
		}
		if !s.IsClean() {
			_, _ = fmt.Fprintf(out, "There are uncommited changes in thils repo.\n")
			os.Exit(1)
			return
		}
	}

	currentHash, err := GetHash(r, nil)
	if err != nil {
		log.Printf("Failed to get current hash: %v", err)
		os.Exit(1)
	}
	if !*repeating && currentHash != "" {
		lastSimilar, err := FindHighestSimilarVersionTag(r, flags.Env)
		if err != nil {
			_, _ = fmt.Fprintf(out, "Failed to find highest similar version tag: %v", err)
			os.Exit(1)
		}
		if lastSimilar != nil {
			lastSimilarHash, err := GetHash(r, lastSimilar)
			if err != nil {
				switch {
				case errors.Is(err, plumbing.ErrObjectNotFound):
				default:
					log.Printf("Failed to get hash for similar version: %v", err)
					os.Exit(1)
				}
			} else {
				if len(lastSimilarHash) > 0 && lastSimilarHash == currentHash {
					_, _ = fmt.Fprintf(out, "Hash is the same for this and previous tag: (%s) %s and %s\n", lastSimilar, lastSimilarHash, currentHash)
					os.Exit(1)
					return
				}
			}
		}
	}

	highest, err := FindHighestVersionTag(r)
	if err != nil {
		_, _ = fmt.Fprintf(out, "Failed to find highest version tag: %v", err)
		os.Exit(1)
	}

	_, _ = fmt.Fprintf(out, "Largest: %s (%s)\n", highest, currentHash)

	if *stableBase {
		tags, listErr := r.Tags()
		if listErr != nil {
			log.Printf("Failed to list tags: %v", listErr)
			os.Exit(1)
		}
		var names []string
		if listErr = tags.ForEach(func(ref *plumbing.Reference) error {
			names = append(names, ref.Name().Short())
			return nil
		}); listErr != nil {
			log.Printf("Failed to list tags: %v", listErr)
			os.Exit(1)
		}
		highest, err = gittaginc.PlanRelease(names, flags, *allowBackwards, *skipForwards)
	} else {
		err = highest.Increment(flags, *allowBackwards, *skipForwards)
	}
	if err != nil {
		_, _ = fmt.Fprintf(out, "%v\n", err)
		os.Exit(1)
	}

	_, _ = fmt.Fprintf(out, "Creating %s\n", highest)
	if *printVersionOnly {
		fmt.Println(highest.String())
		return
	}

	h, err := r.Head()
	if err != nil {
		log.Printf("Failed to get HEAD: %v", err)
		os.Exit(1)
	}
	if !*dry {
		_, err = r.CreateTag(highest.String(), h.Hash(), &git.CreateTagOptions{
			Message: highest.String(),
			Tagger:  tagger,
		})
	} else {
		_, _ = fmt.Fprintf(out, "Dry run finished.\n")
	}
	if err != nil {
		log.Printf("Failed to create tag: %v", err)
		os.Exit(1)
	}
	if *outputTag {
		fmt.Println(highest.String())
	}
}

func openRepository(dir string, logger *log.Logger) (*git.Repository, error) {
	repo, err := git.PlainOpen(dir)
	if errors.Is(err, git.ErrRepositoryNotExists) {
		logger.Printf("Error: %v. Are you in a git repository?", err)
	} else if err != nil {
		logger.Printf("Error opening repository: %v", err)
	}
	return repo, err
}

func GetHash(r *git.Repository, lastSimilar *gittaginc.Tag) (string, error) {
	var err error
	var ref *plumbing.Reference
	var to *object.Tag
	if lastSimilar != nil {
		var hash plumbing.Hash
		if lastSimilar.Hash != "" {
			hash = plumbing.NewHash(lastSimilar.Hash)
		} else {
			ref, err = r.Tag(lastSimilar.String())
			if err == git.ErrTagNotFound {
				return "", nil
			} else if err != nil {
				return "", err
			}
			hash = ref.Hash()
		}
		to, err = r.TagObject(hash)
		if err == git.ErrTagNotFound {
			return "", nil
		} else if err != nil {
			return "", err
		}
		return to.Target.String(), nil
	} else {
		ref, err = r.Head()
		if err == git.ErrTagNotFound {
			return "", nil
		} else if err != nil {
			return "", err
		}
		return ref.Hash().String(), nil
	}
}

func FindHighestSimilarVersionTag(r *git.Repository, env string) (*gittaginc.Tag, error) {
	t, err := FindHVersionTag(r, func(last, current *gittaginc.Tag) bool {
		if env == "test" && current.Test == nil {
			return false
		}
		if env == "uat" && current.Uat == nil {
			return false
		}
		if env == "" && (current.Uat != nil || current.Test != nil) {
			return false
		}
		return last.LessThan(current)
	})
	return t, err
}

func FindHighestVersionTag(r *git.Repository) (*gittaginc.Tag, error) {
	t, err := FindHVersionTag(r, func(last, current *gittaginc.Tag) bool {
		return last.LessThan(current)
	})
	return t, err
}

func FindHVersionTag(r *git.Repository, stop func(last, current *gittaginc.Tag) bool) (*gittaginc.Tag, error) {
	iter, err := r.Tags()
	if err != nil {
		return nil, err
	}
	var startMode string
	if *mode == "auto" {
		startMode = gittaginc.ModeSemver
	} else {
		startMode = *mode
	}
	highest := &gittaginc.Tag{Mode: startMode}
	if err := iter.ForEach(func(ref *plumbing.Reference) error {
		if *verbose {
			_, _ = fmt.Fprintf(out, "Ref: %s\n", ref.Name())
		}
		t, _ := gittaginc.ParseTag(ref.Name().Short())
		if t == nil {
			return nil
		}
		if *mode != "auto" {
			t.Mode = *mode
		}
		t.Hash = ref.Hash().String()
		if stop(highest, t) {
			highest = t
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return highest, nil
}

//go:embed usage.txt
var usageText string

func Usage() {
	out := flag.CommandLine.Output()

	var buf bytes.Buffer
	flag.VisitAll(func(f *flag.Flag) {
		fmt.Fprintf(&buf, "  -%s", f.Name)
		name, usage := flag.UnquoteUsage(f)
		if len(name) > 0 {
			fmt.Fprintf(&buf, " %s", name)
		}
		if len(usage) > 24 {
			fmt.Fprintf(&buf, "\n    \t")
		} else {
			fmt.Fprintf(&buf, "\t")
		}
		fmt.Fprintf(&buf, "%s", usage)
		if f.DefValue != "" {
			fmt.Fprintf(&buf, " (default %s)", f.DefValue)
		}
		fmt.Fprint(&buf, "\n")
	})

	t, err := template.New("usage").Parse(usageText)
	if err != nil {
		panic(err)
	}

	data := struct {
		ProgramName     string
		Flags           string
		IsArraneousMode bool
	}{
		ProgramName:     os.Args[0],
		Flags:           buf.String(),
		IsArraneousMode: *mode == gittaginc.ModeArraneous,
	}

	if err := t.Execute(out, data); err != nil {
		panic(err)
	}
}

func printVersion() {
	fmt.Printf("git-tag-inc version %s\n", version)
	fmt.Printf("commit: %s\n", commit)
	fmt.Printf("branch: %s\n", branch)
	fmt.Printf("built: %s by %s\n", date, builtBy)
	fmt.Printf("repo: %s\n", repo)
	fmt.Printf("credits: Arran Ubels\n")
}
