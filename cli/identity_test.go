package cli

import "testing"

func TestWithoutIdentity(t *testing.T) {
	for _, c := range []struct {
		name, in, want string
		n              int
	}{
		{"a whole section", "[user]\n\tname = A\n\temail = a@example.com\n[core]\n\teditor = vi\n", "[core]\n\teditor = vi\n", 2},
		{"other settings stay", "[core]\n\tx = 1\n[User]\n\tName=A\n\tuseConfigOnly = true\n\tsigningKey = K\n", "[core]\n\tx = 1\n[User]\n\tuseConfigOnly = true\n", 2},
		{"on the heading's line", "[user] name = A\n\temail = a@example.com\n[core]\n", "[core]\n", 2},
		{"a value over two lines", "[user]\n\tname = A \\\n B\n\tx = 1\n", "[user]\n\tx = 1\n", 1},
		{"twice", "[user]\n name = A\n[a]\n[user]\n email = b\n", "[a]\n", 2},
		{"nothing else", "[user]\n name = A\n", "", 1},
		{"other sections' names", "[remote \"x\"]\n\tname = A\n[user \"y\"]\n\tname = B\n[color]\n\temail = c\n", "[remote \"x\"]\n\tname = A\n[user \"y\"]\n\tname = B\n[color]\n\temail = c\n", 0},
		{"no identity", "[user]\n\tuseConfigOnly = true", "[user]\n\tuseConfigOnly = true", 0},
		{"a comment stays", "[user]\n\t# work\n\tname = A\n", "[user]\n\t# work\n", 1},
	} {
		if got, n := withoutIdentity([]byte(c.in)); string(got) != c.want || n != c.n {
			t.Errorf("%s: %d dropped, got %q, want %d and %q", c.name, n, got, c.n, c.want)
		}
	}
}
