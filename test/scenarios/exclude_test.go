//go:build scenario

package scenarios

import (
	"fmt"
	"os"
)

var excludeScenarios = []scenario{
	{
		group: "Exclude list", title: "Add, repeat and remove an exclude",
		what: "exclude writes an absolute path or keeps a bare pattern; repeating is harmless; --remove drops it.",
		why:  "The everyday way to stop backing something up.",
		run: func(s *S) {
			s.Files("data/cache/x")
			s.Config("sources:\n  - $WORK/data\n")
			_, code := s.Run("exclude", "data/cache", "*.tmp")
			s.Exit(code, 0)
			body := s.Show("excludes.txt")
			s.Has("exclude file", body, "$WORK/data/cache")
			s.Has("exclude file", body, "*.tmp")
			out, _ := s.Run("exclude", "data/cache")
			s.Has("output", out, "already")
			_, code = s.Run("exclude", "--remove", "data/cache")
			s.Exit(code, 0)
			s.Lacks("exclude file", s.Show("excludes.txt"), "data/cache")
		},
	},
	{
		group: "Exclude list", title: "Names with special characters",
		what: "Brackets, stars and dollar signs in real filenames are written so restic reads them literally.",
		why:  "Otherwise the exclude quietly fails to match.",
		run: func(s *S) {
			s.Files("data/[x]/f", "data/$HOME/f", "data/keep")
			s.Config("sources:\n  - $WORK/data\n")
			_, code := s.Run("exclude", "data/[x]", "data/$HOME")
			s.Exit(code, 0)
			s.Show("excludes.txt")
			s.Init()
			_, code = s.Run("backup")
			s.Exit(code, 0)
			s.Stored([]string{"data/keep"}, []string{"data/[x]/f", "data/$HOME/f"})
		},
	},
	{
		group: "Exclude list", title: "Removing a line that is not there", failure: true,
		what: "--remove reports the path it could not find and exits with an error.",
		why:  "A typo does not look like success.",
		run: func(s *S) {
			s.Config("")
			out, code := s.Run("exclude", "--remove", "nope")
			s.Exit(code, 1)
			s.Has("output", out, "not in exclude file")
		},
	},
	{
		group: "Exclude list", title: "Another session holds the lock", failure: true,
		what: "While the tree editor is open, the command line refuses to change the same file.",
		why:  "Two writers would overwrite each other.",
		run: func(s *S) {
			s.Config("")
			host, _ := os.Hostname()
			s.Write(".excludes.txt.tmp", fmt.Sprintf("pid=%d\nhost=%s\n", os.Getpid(), host))
			s.Show(".excludes.txt.tmp")
			out, code := s.Run("exclude", "*.log")
			s.Exit(code, 1)
			s.Has("output", out, "locked")
		},
	},
	{
		group: "Exclude list", title: "Check a path against the excludes",
		what: "check reports include (exit 0) or exclude (exit 2) with the pattern responsible.",
		why:  "Answers \"would this be backed up?\" instantly.",
		run: func(s *S) {
			s.Files("data/a.log", "data/a.txt")
			s.Config("sources:\n  - $WORK/data\n")
			s.Write("excludes.txt", "*.log\n")
			s.Show("excludes.txt")
			out, code := s.Run("check", "-c", "data/a.txt")
			s.Exit(code, 0)
			s.Has("output", out, "include")
			out, code = s.Run("check", "-c", "data/a.log")
			s.Exit(code, 2)
			s.Has("output", out, "*.log")
		},
	},
	{
		group: "Exclude list", title: "Check without a path", failure: true,
		what: "check with no path explains how to call it.",
		why:  "Exit 1 is kept apart from \"excluded\" (2) so scripts are not misled.",
		run: func(s *S) {
			s.Config("")
			out, code := s.Run("check")
			s.Exit(code, 1)
			s.Has("output", out, "path required")
		},
	},
}
