//go:build scenario

package scenarios

import (
	"fmt"
	"os"
	"strings"
)

var treeScenarios = []scenario{
	{
		group: "Tree editor", title: "Partly excluded folders show before you open them", needs: "tmux",
		what: "Each folder is scanned in the background and marked [x] all, [-] part or [ ] none. A folder with a .nobackup marker is locked [#].",
		why:  "A tick must never claim more is backed up than really is.",
		run: func(s *S) {
			s.Files("data/clean/a", "data/mixed/deep/x.log", "data/mixed/deep/y", "data/marked/.nobackup", "data/marked/f")
			s.Write("excludes.txt", "*.log\n")
			s.Show("excludes.txt")
			tm := s.Terminal("excludes", "data")
			tm.Ready()
			screen := tm.Screen("first screen, nothing opened")
			tm.Row(screen, "clean", "[x]")
			tm.Row(screen, "mixed", "[-]")
			tm.Row(screen, "marked", "[#]")
			tm.Quit()
		},
	},
	{
		group: "Tree editor", title: "Untick a folder and save", needs: "tmux",
		what: "Space unticks the highlighted folder; s writes one exclude line.",
		why:  "The main way to build an exclude list.",
		run: func(s *S) {
			s.Files("data/keep/a", "data/drop/b")
			s.Config("sources:\n  - $WORK/data\n")
			tm := s.Terminal("excludes", "data")
			tm.Ready()
			tm.Select("drop")
			tm.Keys("Space")
			screen := tm.Screen("after unticking drop")
			tm.Row(screen, "drop", "[ ]")
			tm.Save()
			tm.Quit()
			s.Check("exclude file has the one line", s.Show("excludes.txt") == "$WORK/data/drop\n", s.Read("excludes.txt"))
		},
	},
	{
		group: "Tree editor", title: "Tick what to back up", needs: "tmux",
		what: "The include editor starts with nothing selected. Ticking adds lines, and unticking something inside a ticked folder adds an exclude. Hand-written lines stay.",
		why:  "Build a precise selection without typing paths, and still catch files added later.",
		run: func(s *S) {
			s.Files("apps/radarr/db", "apps/radarr/logs/l", "apps/plex/prefs", "apps/sonarr/cfg")
			s.Config(includeMode)
			s.Write("includes.txt", "# hand written\n$WORK/apps/*/cfg\n")
			s.Show("includes.txt")
			tm := s.Terminal("includes", "apps")
			tm.Ready()
			screen := tm.Screen("start: only the wildcard selects anything")
			tm.Row(screen, "radarr", "[ ]")
			tm.Row(screen, "sonarr", "[x]")
			tm.Select("radarr")
			tm.Keys("Space", "Enter")
			tm.Select("logs")
			tm.Keys("Space")
			screen = tm.Screen("inside radarr after unticking logs")
			tm.Row(screen, "db", "[x]")
			tm.Row(screen, "logs", "[ ]")
			tm.Keys("Left")
			tm.Ready()
			screen = tm.Screen("back at the top")
			tm.Row(screen, "radarr", "[-]")
			tm.Save()
			tm.Quit()
			inc := s.Show("includes.txt")
			s.Check("include file keeps hand-written lines and gains radarr", inc == "# hand written\n$WORK/apps/*/cfg\n$WORK/apps/radarr\n", inc)
			s.Has("exclude file", s.Show("excludes.txt"), "$WORK/apps/radarr/logs")
			s.Init()
			_, code := s.Run("backup")
			s.Exit(code, 0)
			s.Stored([]string{"apps/radarr/db", "apps/sonarr/cfg"}, []string{"apps/radarr/logs/l", "apps/plex/prefs"})
		},
	},
	{
		group: "Tree editor", title: "A wildcard match cannot be unticked", needs: "tmux", failure: true,
		what: "Items selected by a wildcard line stay ticked, and the status line names the line to edit.",
		why:  "restic would ignore an exclude for them, so pretending to untick would be a lie.",
		run: func(s *S) {
			s.Files("apps/a.db")
			s.Config(includeMode)
			s.Write("includes.txt", "$WORK/apps/*.db\n")
			s.Show("includes.txt")
			tm := s.Terminal("includes", "apps")
			tm.Ready()
			tm.Select("a.db")
			tm.Keys("Space")
			screen := tm.Screen("after pressing space")
			tm.Row(screen, "a.db", "[x]")
			s.Has("status line", screen, "edit the include file")
			tm.Quit()
		},
	},
	{
		group: "Tree editor", title: "Quit without saving", needs: "tmux",
		what: "q asks first; choosing Exit without saving leaves the file exactly as it was.",
		why:  "You can explore safely.",
		run: func(s *S) {
			s.Files("data/a/f")
			s.Write("excludes.txt", "*.log\n")
			tm := s.Terminal("excludes", "data")
			tm.Ready()
			tm.Select("a")
			tm.Keys("Space")
			tm.Screen("unticked but not saved")
			tm.Quit()
			body := s.Show("excludes.txt")
			s.Check("exclude file is unchanged", body == "*.log\n", body)
		},
	},
	{
		group: "Tree editor", title: "Saving keeps the editor open; q asks only about unsaved changes", needs: "tmux",
		what: "s (or w) saves and you stay where you were. q and Ctrl+C leave at once when nothing is unsaved. Otherwise they offer Save and exit (the default), Exit without saving, and Cancel.",
		why:  "No work lost to a stray key, and no needless question.",
		run: func(s *S) {
			s.Files("data/a/f", "data/b/f")
			s.Write("excludes.txt", "")
			tm := s.Terminal("excludes", "data")
			tm.Ready()
			tm.Select("a")
			tm.Keys("Space")
			tm.Save()
			screen := tm.Screen("saved, still open")
			tm.Row(screen, "a", "[ ]")
			s.Lacks("screen", screen, "unsaved")
			tm.Select("b")
			tm.Keys("Space", "q")
			screen = tm.Screen("q with an unsaved tick")
			s.Has("screen", screen, "[ Save and exit ]")
			tm.Keys("Escape")
			screen = tm.Screen("Escape cancels")
			s.Has("screen", screen, "unsaved")
			s.Lacks("screen", screen, "Save and exit")
			tm.Keys("q", "Enter")
			tm.Exited()
			body := s.Show("excludes.txt")
			s.Check("both ticks were written", body == "$WORK/data/a\n$WORK/data/b\n", body)
			for _, k := range []string{"q", "C-c"} {
				again := s.Terminal("excludes", "data")
				again.Ready()
				again.Keys(k)
				again.Exited() // no question to answer
			}
		},
	},
	{
		group: "Tree editor", title: "See how much is selected", needs: "tmux",
		what: "Each row shows the size of what would be backed up, not counting excluded files, and the top line the sum for the folder you are in. t adds a column with whole folder sizes, r recounts the current folder, h lists the keys, Home and End jump.",
		why:  "You can see what a selection costs before backing it up.",
		run: func(s *S) {
			s.Write("data/app/keep", strings.Repeat("k", 2000))
			s.Write("data/app/big.log", strings.Repeat("l", 7000))
			s.Write("data/other/x", strings.Repeat("x", 3000))
			s.Config(includeMode)
			s.Write("includes.txt", "$WORK/data/app\n")
			s.Write("excludes.txt", "*.log\n")
			s.Show("includes.txt")
			s.Show("excludes.txt")
			tm := s.Terminal("includes", "data")
			tm.Ready()
			screen := tm.Screen("selected sizes")
			s.Has("top line", screen, "selected 2.0K")
			s.Lacks("screen", screen, "9.0K")
			tm.Keys("t")
			screen = tm.Wait("the totals", func(sc string) bool { return strings.Contains(sc, "9.0K") })
			s.Has("screen", screen, "total")
			s.Has("screen", screen, "3.0K")
			s.Write("data/app/added", strings.Repeat("a", 5000))
			tm.Keys("r")
			screen = tm.Wait("the recount", func(sc string) bool { return strings.Contains(sc, "selected 7.0K") })
			s.Has("after a new file and r", screen, "selected 7.0K")
			tm.Keys("?")
			screen = tm.Screen("help")
			s.Has("help", screen, "recount here")
			tm.Keys("Escape", "h")
			screen = tm.Screen("h opens help too")
			s.Has("help", screen, "any key closes")
			tm.Keys("Escape", "End")
			screen = tm.Screen("End jumps to the last row")
			s.Has("status", screen, "other  ")
			tm.Keys("Home")
			screen = tm.Screen("Home jumps to the first")
			s.Has("status", screen, "app  ")
			tm.Quit()
		},
	},
	{
		group: "Tree editor", title: "Read-only while the file is locked", needs: "tmux", failure: true,
		what: "If another session holds the lock and you decline to break it, the tree opens read-only and refuses changes.",
		why:  "No two editors can clobber each other.",
		run: func(s *S) {
			s.Files("data/a/f")
			s.Write("excludes.txt", "")
			host, _ := os.Hostname()
			s.Write(".excludes.txt.tmp", fmt.Sprintf("pid=%d\nhost=%s\n", os.Getpid(), host))
			tm := s.Terminal("excludes", "data")
			tm.Wait("the lock question", func(sc string) bool { return strings.Contains(sc, "?") })
			tm.Screen("lock question")
			tm.Keys("n", "Enter")
			tm.Ready()
			tm.Select("a")
			tm.Keys("Space")
			screen := tm.Screen("after pressing space")
			s.Has("screen", screen, "read-only")
			tm.Row(screen, "a", "[x]")
			tm.Quit()
		},
	},
	{
		group: "Tree editor", title: "Progress is shown during a long scan", needs: "tmux",
		what: "While folders still read [?], a spinner names the folder being scanned, how many items have been checked and how many folders remain. It disappears when done.",
		why:  "You can tell it is working, not stuck.",
		run: func(s *S) {
			for d := range 40 {
				for f := range 100 {
					s.Write(fmt.Sprintf("big/tree/d%03d/f%03d", d, f), "")
				}
			}
			// Many patterns make each item slow enough to see the scan.
			var patterns strings.Builder
			for i := range 3000 {
				fmt.Fprintf(&patterns, "*.ignored%d\n", i)
			}
			s.Write("excludes.txt", patterns.String())
			tm := s.Terminal("excludes", "big")
			screen := tm.Wait("the spinner", func(sc string) bool { return strings.Contains(sc, "scanning tree/") })
			tm.Record("while scanning 4,000 files", screen)
			s.Has("screen", screen, "items checked")
			tm.Row(screen, "tree", "[?]")
			tm.Ready()
			screen = tm.Screen("finished")
			tm.Row(screen, "tree", "[x]")
			s.Lacks("screen", screen, "scanning")
			tm.Quit()
		},
	},
}
