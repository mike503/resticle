//go:build scenario

package scenarios

var setupScenarios = []scenario{
	{
		group: "Setup and repository", title: "Create a repository",
		what: "init creates each configured repository; a dry run only says what it would do.",
		why:  "The first thing a new install does.",
		run: func(s *S) {
			s.Config("")
			_, code := s.Run("init", "--dry-run")
			s.Exit(code, 0)
			_, code = s.Run("init")
			s.Exit(code, 0)
			_, code = s.Restic("cat", "config")
			s.Exit(code, 0)
		},
	},
	{
		group: "Setup and repository", title: "Create a repository twice", failure: true,
		what: "A second init fails and leaves the repository alone.",
		why:  "Existing backups cannot be reinitialised by accident.",
		run: func(s *S) {
			s.Config("")
			s.Init()
			out, code := s.Run("init")
			s.Exit(code, 1)
			s.Has("output", out, "already")
		},
	},
	{
		group: "Setup and repository", title: "List snapshots and unlock",
		what: "snapshots and unlock run against every configured repository.",
		why:  "Routine inspection without exporting restic variables.",
		run: func(s *S) {
			s.Files("data/a")
			s.Config("sources:\n  - $WORK/data\n")
			s.Init()
			_, code := s.Run("backup")
			s.Exit(code, 0)
			out, code := s.Run("snapshots")
			s.Exit(code, 0)
			s.Has("output", out, "testhost")
			_, code = s.Run("unlock")
			s.Exit(code, 0)
		},
	},
	{
		group: "Setup and repository", title: "Passwords are masked",
		what: "config prints the settings in use with the password hidden.",
		why:  "Safe to paste into a bug report.",
		run: func(s *S) {
			s.Config("sources:\n  - $WORK\n")
			out, code := s.Run("config")
			s.Exit(code, 0)
			s.Has("output", out, "password: ***")
			s.Lacks("output", out, "demo-password")
		},
	},
	{
		group: "Setup and repository", title: "Sources and include mode together", failure: true,
		what: "Setting both is rejected with an explanation.",
		why:  "One of the two would be ignored, and you would not know which.",
		run: func(s *S) {
			s.Config("mode: include\nsources:\n  - $WORK\n")
			out, code := s.Run("config")
			s.Exit(code, 1)
			s.Has("output", out, "sources cannot be set")
		},
	},
	{
		group: "Setup and repository", title: "Include settings without include mode", failure: true,
		what: "An include block in exclude mode is rejected.",
		why:  "It nearly always means the mode line was forgotten.",
		run: func(s *S) {
			s.Config("include:\n  file: list.txt\n")
			out, code := s.Run("config")
			s.Exit(code, 1)
			s.Has("output", out, "mode is not")
		},
	},
	{
		group: "Setup and repository", title: "Unknown mode", failure: true,
		what: "Only include and exclude are accepted.",
		why:  "A typo never falls back to a different selection.",
		run: func(s *S) {
			s.Config("mode: inclde\n")
			out, code := s.Run("backup")
			s.Exit(code, 1)
			s.Has("output", out, "inclde")
		},
	},
	{
		group: "Setup and repository", title: "Version and help",
		what: "-V and help describe the program and its commands.",
		why:  "Confirms which build you are running.",
		run: func(s *S) {
			out, code := s.Run("-V")
			s.Exit(code, 0)
			s.Has("output", out, "resticle ")
			out, code = s.Run("help")
			s.Exit(code, 0)
			s.Has("output", out, "includes [root]")
		},
	},
	{
		group: "Setup and repository", title: "Unknown command", failure: true,
		what: "A mistyped command prints an error and the help.",
		why:  "Scripts fail loudly.",
		run: func(s *S) {
			out, code := s.Run("bakcup")
			s.Exit(code, 1)
			s.Has("output", out, "unknown command")
		},
	},
}
