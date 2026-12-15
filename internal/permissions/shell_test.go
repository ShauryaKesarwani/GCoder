package permissions

import "testing"

func TestShellPolicy(t *testing.T) {
	for _, command := range []string{"ls -la", "pwd", "cargo test"} {
		if Check(command, []string{"cargo test"}) != Allow {
			t.Error(command)
		}
	}
	for _, command := range []string{"ls && whoami", "ls $(whoami)", "ls > new", "ls; echo test", "cargo test", "go test ./...", "python3 hello.py", "npm install", "rm file"} {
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
