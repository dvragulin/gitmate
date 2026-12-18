package git

import "testing"

func TestStatusPorcelain(t *testing.T) {
	data := []byte("# branch.oid abc\x00# branch.head main\x00# branch.upstream origin/main\x00# branch.ab +2 -3\x00" +
		"2 R. N... metadata new file\x00? this is the old filename\x00" + "? untracked\nfile\x00")
	s, err := ParseStatus(data)
	if err != nil || s.Branch != "main" || s.Upstream != "origin/main" || s.Ahead != 2 || s.Behind != 3 ||
		!s.Dirty || s.Changed != 1 || s.Untracked != 1 || s.Detached {
		t.Fatalf("status=%+v, err=%v", s, err)
	}
	s, err = ParseStatus([]byte("# branch.oid abc\x00# branch.head (detached)\x00"))
	if err != nil || !s.Detached || s.Dirty {
		t.Fatalf("detached status=%+v, err=%v", s, err)
	}
	if _, err := ParseStatus([]byte("# branch.ab +x -1\x00")); err == nil {
		t.Fatal("accepted malformed ahead/behind count")
	}
}

func TestOrigins(t *testing.T) {
	for _, value := range []string{"-n", "ext::anything", "file:///tmp/foo", "https://user:secret@example.net/root", "ssh://user:secret@example.net/root", "https://example.net/root?token=secret"} {
		if err := ValidateURL(value, ""); err == nil {
			t.Errorf("accepted unsafe URL %q", value)
		}
	}
	if !OriginEqual("git@gitlab.example.net:group/repo.git", "ssh://git@gitlab.example.net:22/group/repo") {
		t.Fatal("equivalent GitLab SSH URLs did not match")
	}
	if OriginEqual("git@gitlab.example.net:group/repo.git", "git@gitlab.example.net:other/repo.git") {
		t.Fatal("accepted a different repository")
	}
}
