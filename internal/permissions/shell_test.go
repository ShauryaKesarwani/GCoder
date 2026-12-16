package permissions

import "testing"

func TestShellPolicy(t *testing.T) {
	for _, command := range []string{"ls -la", "pwd", "cargo test"} {
		if Check(command, []string{"cargo test"}) != Allow {
			t.Error(command)
		}
	}
	for _, command := range []string{"ls && whoami", "ls $(whoami)", "ls > new", "python3 hello.py", "npm install", "rm file"} {
		if Check(command, nil) != Ask {
			t.Error(command)
		}
	}
	for _, command := range []string{"sudo ls", "cat .env", "cat ../outside", "rm -rf /", "rm -rf *", "git reset --hard", "ls\npwd", `type C:\Users\file`, `cat ".git/config"`} {
		if Check(command, []string{command}) != Deny {
			t.Error(command)
		}
	}
}

func TestProjectCommands(t *testing.T) {
	for _, command := range []string{
		`curl -s -o /dev/null -w "HTTP %{http_code}\n" http://localhost:5150/`,
		`sleep 3; curl -s -o /dev/null -w "HTTP %{http_code}\n" http://localhost:5150/ ; echo ---; tail -20 "my_notes/server.log" 2>/dev/null || tail -20 server.log 2>/dev/null`,
		`curl -sS -X POST -H 'Content-Type: application/json' -d '{"title":"a; b"}' http://127.0.0.1:5150/api/notes`,
		`curl -X DELETE 'http://[::1]:5150/api/notes/1'`,
		`which cargo rustc loco; cargo --version && rustc -vV`,
		`cd "Project A" && cargo check && cargo fmt --check && cargo test 2>&1 | tail -n 20`,
		`cd app && cargo run -- start --port 5150`, `cargo loco start`,
		`loco new --name my_notes --db sqlite --bg async --assets serverside --os windows --allow-in-git-repo`,
		`go test ./...`, `npm run build`, `ls; echo test`,
	} {
		if decision, reason := Evaluate(command, nil, "Git Bash", false); decision != Allow {
			t.Errorf("%s: %s %s", command, decision, reason)
		}
		if decision, _ := Evaluate(command, nil, "Bash", true); decision != Ask {
			t.Errorf("strict mode: %s", command)
		}
	}
	for _, command := range []string{
		`cd app && cargo install something`, `cargo test; python3 script.py`, `sleep 11`, `sleep 1 &`,
		`which cargo || whoami`, `command -v cargo; command python`, `cargo build --config other`,
		`tail <(whoami)`, "echo `whoami`", `echo "$(whoami)"`, `tail x > other`, `cd "$DIR"`, `cd -`,
		`curl http://localhost.evil/`, `curl http://localhost@evil/`, `curl 'http://localhost:80{,evil}/'`,
		`curl http://localhost/ https://example.org`, `curl -L http://localhost/`, `curl --config file http://localhost/`,
		`curl -d @source http://localhost/`, `curl -w '%output{file}' http://localhost/`, `curl -o file http://localhost/`,
	} {
		if Check(command, nil) == Allow {
			t.Errorf("unexpected automatic approval: %s", command)
		}
	}
	for _, command := range []string{`tail /dev/null/../etc/passwd`, `ls /dev/null /etc`, `cargo test >.env`, `tail /dev/nullx`, `cd ../outside && cargo test`} {
		if decision, reason := Evaluate(command, []string{command}, "Bash", false); decision != Deny || reason == "" {
			t.Errorf("expected explained denial: %s", command)
		}
	}
}
