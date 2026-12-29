package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/arran4/git-tag-inc"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
)

func findHighestVersionTag(r *git.Repository) (*gittaginc.Tag, error) {
	iter, err := r.Tags()
	if err != nil {
		return nil, err
	}
	var highest *gittaginc.Tag
	if err := iter.ForEach(func(ref *plumbing.Reference) error {
		t, _ := gittaginc.ParseTag(ref.Name().Short())
		if t == nil {
			return nil
		}
		t.Hash = ref.Hash().String()
		if highest == nil || highest.LessThan(t) {
			highest = t
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return highest, nil
}

func getTagFromStrOrPath(input string) *gittaginc.Tag {
	// check if it's a file path
	if strings.HasPrefix(input, "/") || strings.HasPrefix(input, "./") || strings.HasPrefix(input, "../") {
		absPath, err := filepath.Abs(input)
		if err == nil {
			r, err := git.PlainOpen(absPath)
			if err == nil {
				// Get the highest tag in this repo
				tag, _ := findHighestVersionTag(r)
				if tag != nil {
					return tag
				}
			}
		}
	}
	t, _ := gittaginc.ParseTag(input)
	return t
}

func main() {
	var stdin io.Reader
	if len(os.Args) == 1 {
		if stat, err := os.Stdin.Stat(); err == nil && stat.Mode()&os.ModeCharDevice == 0 {
			stdin = os.Stdin
		}
	}
	os.Exit(run(os.Args[1:], stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var input string
	if len(args) > 0 {
		input = strings.Join(args, " ")
	} else if stdin != nil {
		data, err := io.ReadAll(stdin)
		if err == nil {
			input = string(data)
		}
	}

	input = strings.TrimSpace(input)

	if input == "" {
		_, _ = fmt.Fprint(stderr, "Usage: git-tag-cmp <tag1> <op> <tag2>\n")
		return 2
	}

	// First try to parse with standard operators
	// We need to order the operators from longest to shortest in regex
	re := regexp.MustCompile(`(?i)^(.+?)(more-recent-than-or-equal|morerecentthanorequal|older-than-or-equal|olderthanorequal|less-than-or-equal|lessthanorequal|greater-than-or-equal|greaterthanorequal|more-recent-than|morerecentthan|older-than|olderthan|newer-than|newerthan|less-than|lessthan|greater-than|greaterthan|not-equal|notequal|equals|equal|<=|>=|<|>|==|!=|-lt|-le|-gt|-ge|-eq|-ne|lt|le|gt|ge|eq|ne)(.+?)$`)
	matches := re.FindStringSubmatch(input)

	var tag1Str, op, tag2Str string

	if len(matches) == 4 {
		tag1Str = strings.TrimSpace(matches[1])
		op = strings.ToLower(matches[2])
		tag2Str = strings.TrimSpace(matches[3])
	} else {
		// Try parsing space separated
		parts := strings.Fields(input)
		if len(parts) == 3 {
			tag1Str = parts[0]
			op = strings.ToLower(parts[1])
			tag2Str = parts[2]
		} else {
			_, _ = fmt.Fprint(stderr, "Invalid format. Expected <tag1> <op> <tag2>\n")
			return 2
		}
	}

	tag1 := getTagFromStrOrPath(tag1Str)
	if tag1 == nil {
		_, _ = fmt.Fprintf(stderr, "Invalid tag or path: %s\n", tag1Str)
		return 2
	}

	tag2 := getTagFromStrOrPath(tag2Str)
	if tag2 == nil {
		_, _ = fmt.Fprintf(stderr, "Invalid tag or path: %s\n", tag2Str)
		return 2
	}

	lessThan := tag1.LessThan(tag2)
	greaterThan := tag2.LessThan(tag1)
	equal := !lessThan && !greaterThan

	result := false
	switch op {
	case "<", "-lt", "lt", "less-than", "lessthan", "older-than", "olderthan":
		result = lessThan
	case "<=", "-le", "le", "less-than-or-equal", "lessthanorequal", "older-than-or-equal", "olderthanorequal":
		result = lessThan || equal
	case ">", "-gt", "gt", "greater-than", "greaterthan", "newer-than", "newerthan", "more-recent-than", "morerecentthan":
		result = greaterThan
	case ">=", "-ge", "ge", "greater-than-or-equal", "greaterthanorequal", "newer-than-or-equal", "newerthanorequal", "more-recent-than-or-equal", "morerecentthanorequal":
		result = greaterThan || equal
	case "==", "-eq", "eq", "equal", "equals":
		result = equal
	case "!=", "-ne", "ne", "not-equal", "notequal":
		result = !equal
	default:
		_, _ = fmt.Fprintf(stderr, "Unknown operator: %s\n", op)
		return 2
	}

	_, _ = fmt.Fprintln(stdout, result)
	if result {
		return 0
	}
	return 1
}
