//go:build scenario

package scenarios

import (
	"crypto/rand"
	"io/fs"
	"path/filepath"
	"strings"
)

// repoSize is the bytes the repository takes on disk.
func repoSize(s *S) (n int64) {
	s.must(filepath.WalkDir(s.Path("repo"), func(_ string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			info, err := e.Info()
			if err != nil {
				return err
			}
			n += info.Size()
		}
		return err
	}))
	return n
}

// twoSnapshots backs up data twice, so there is history to rewrite.
func twoSnapshots(s *S) {
	s.Config("sources:\n  - $WORK/data\n")
	s.Init()
	for _, extra := range []string{"data/one", "data/two"} {
		s.Files(extra)
		_, code := s.Run("backup")
		s.Exit(code, 0)
	}
}

var rmScenarios = []scenario{
	{
		group: "Remove from snapshots", title: "Purge a big file and get the space back",
		what: "rm takes a file out of every snapshot and prunes its data. Other files stay, and the exclude file is not touched.",
		why:  "Something huge or secret got backed up and should not be kept.",
		run: func(s *S) {
			big := make([]byte, 3<<20)
			_, _ = rand.Read(big)
			s.Write("data/big.bin", string(big))
			twoSnapshots(s)
			before := repoSize(s)
			out, code := s.Run("rm", "--force", "data/big.bin")
			s.Exit(code, 0)
			s.Has("preview", out, "found in 2 snapshot(s)")
			s.Has("notes", out, "resticle exclude")
			s.Has("notes", out, "A folder is removed with everything in it")
			s.Has("notes", out, "Names are taken literally")
			after := repoSize(s)
			s.Check("the repository shrank by about 3 MiB", before-after > 2<<20, "freed bytes checked")
			s.Stored([]string{"data/one", "data/two"}, []string{"data/big.bin"})
		},
	},
	{
		group: "Remove from snapshots", title: "Asks first, and takes no answer as no", failure: true,
		what: "Without --force nothing happens unless you answer yes. A dry run never changes anything.",
		why:  "Removal cannot be undone.",
		run: func(s *S) {
			s.Files("data/keep")
			twoSnapshots(s)
			out, code := s.Run("rm", "data/keep")
			s.Exit(code, 1)
			s.Has("output", out, "nothing was changed")
			out, code = s.Run("rm", "-n", "data/keep")
			s.Exit(code, 0)
			s.Has("output", out, "dry run")
			s.Stored([]string{"data/keep"}, nil)
		},
	},
	{
		group: "Remove from snapshots", title: "Answer yes at the prompt", needs: "tmux",
		what: "The limitations are shown, then y removes the file.",
		why:  "The normal interactive use.",
		run: func(s *S) {
			s.Files("data/gone")
			twoSnapshots(s)
			tm := s.Terminal("rm", "data/gone")
			screen := tm.Wait("the question", func(sc string) bool { return strings.Contains(sc, "[y/N]") })
			tm.Record("the question", screen)
			tm.Keys("y", "Enter")
			screen = tm.Wait("completion", func(sc string) bool { return strings.Contains(sc, "resticle: removed") })
			tm.Record("removed", screen)
			s.Stored([]string{"data/one"}, []string{"data/gone"})
		},
	},
	{
		group: "Remove from snapshots", title: "A name with wildcard characters removes only itself",
		what: "* and [ in a file name are matched literally.",
		why:  "Removing one file must not take its neighbours.",
		run: func(s *S) {
			s.Files("data/a*[1]", "data/abc1", "data/a1")
			twoSnapshots(s)
			_, code := s.Run("rm", "-f", "data/a*[1]")
			s.Exit(code, 0)
			s.Stored([]string{"data/abc1", "data/a1"}, []string{"data/a*[1]"})
		},
	},
	{
		group: "Remove from snapshots", title: "A path that was never backed up", failure: true,
		what: "rm says so and changes nothing.",
		why:  "A typo should not look like success.",
		run: func(s *S) {
			s.Files("data/a")
			twoSnapshots(s)
			out, code := s.Run("rm", "-f", "data/nope")
			s.Exit(code, 1)
			s.Has("output", out, "not found in any snapshot")
		},
	},
}
