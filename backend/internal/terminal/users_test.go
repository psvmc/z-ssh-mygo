package terminal

import (
	"reflect"
	"sort"
	"testing"
)

func TestParseSystemUsers(t *testing.T) {
	passwd := "root:x:0:0:root:/root:/bin/bash\ndaemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin\n" +
		"alice:x:1000:1000:Alice:/home/alice:/bin/bash\nbob:x:1001:1001::/home/bob:/bin/sh\n"
	groups := parseSystemGroups("root:x:0:\nsudo:x:27:alice\nalice:x:1000:\ndevs:x:1002:alice,bob\n")
	byUser := map[string][]string{}
	for _, g := range groups {
		for _, member := range g.Members {
			byUser[member] = append(byUser[member], g.Name)
		}
	}
	for name := range byUser {
		sort.Strings(byUser[name])
	}
	shadow := parseShadowStatuses("root:!*:19000:0:99999:7:::\nalice:$6$abc:19000:0:99999:7:::\nbob:*:19000:0:99999:7:::\n")
	groupNameByGID := map[int]string{0: "root", 1: "daemon", 27: "sudo", 1000: "alice", 1002: "devs"}
	sudoGroups := map[string]bool{"sudo": true, "wheel": true}

	users := parseSystemUsers(passwd, byUser, shadow, groupNameByGID, sudoGroups)
	if len(users) != 4 {
		t.Fatalf("len(users) = %d, want 4", len(users))
	}
	wantOrder := []string{"alice", "root", "bob", "daemon"}
	for i, want := range wantOrder {
		if users[i].Name != want {
			t.Fatalf("users[%d].Name = %q, want %q (status-first order)", i, users[i].Name, want)
		}
	}
	if users[0].Status != "active" || !users[0].IsSudo || users[0].IsSystem {
		t.Fatalf("unexpected alice entry: %+v", users[0])
	}
	if users[1].UID != 0 || !users[1].IsSystem {
		t.Fatalf("unexpected root entry: %+v", users[1])
	}
	if users[2].Status != "locked" || users[2].IsSudo || users[2].IsSystem {
		t.Fatalf("unexpected bob entry: %+v", users[2])
	}
	if !reflect.DeepEqual(users[0].Groups, []string{"alice", "devs", "sudo"}) {
		t.Fatalf("alice groups = %v", users[0].Groups)
	}
}

func TestEnrichGroupMembersWithPrimaryUsers(t *testing.T) {
	passwd := "root:x:0:0:root:/root:/bin/bash\nalice:x:1000:1000::/home/alice:/bin/bash\nbob:x:1001:1000::/home/bob:/bin/sh\n"
	groups := parseSystemGroups("root:x:0:\nalice:x:1000:\ndevs:x:1002:alice\n")
	users := parseSystemUsers(passwd, nil, nil, map[int]string{0: "root", 1000: "alice", 1002: "devs"}, nil)

	enrichGroupMembersWithPrimaryUsers(groups, users)
	want := map[string][]string{
		"root":  {"root"},
		"alice": {"alice", "bob"},
		"devs":  {"alice"},
	}
	for _, g := range groups {
		if !reflect.DeepEqual(g.Members, want[g.Name]) {
			t.Fatalf("group %s members = %v, want %v", g.Name, g.Members, want[g.Name])
		}
	}
}

func TestParseShadowStatuses(t *testing.T) {
	got := parseShadowStatuses("root:!*:1:0:99999:7:::\nlocked:!abc:1:0:99999:7:::\nplain:*:1:0:99999:7:::\nempty::1:0:99999:7:::\nactive:$6$xyz:1:0:99999:7:::\n")
	want := map[string]string{
		"root":   "locked",
		"locked": "locked",
		"plain":  "locked",
		"empty":  "no_password",
		"active": "active",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseShadowStatuses() = %v, want %v", got, want)
	}
}

func TestValidateSystemUsername(t *testing.T) {
	tests := []struct {
		name    string
		wantErr bool
	}{
		{"alice", false},
		{"_svc", false},
		{"app-user", false},
		{"www-data$", false},
		{"", true},
		{"1bad", true},
		{"BadName", true},
		{"user name", true},
		{"user;rm", true},
		{"a/b", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateSystemUsername(tt.name); (err != nil) != tt.wantErr {
				t.Fatalf("validateSystemUsername(%q) err = %v, wantErr %v", tt.name, err, tt.wantErr)
			}
		})
	}
}

func TestValidateGroupListAndSafePath(t *testing.T) {
	if got := normalizeGroupList("sudo, devs, sudo , wheel"); got != "sudo,devs,wheel" {
		t.Fatalf("normalizeGroupList() = %q", got)
	}
	if err := validateGroupList("sudo,devs,wheel"); err != nil {
		t.Fatalf("validateGroupList unexpected error: %v", err)
	}
	if err := validateGroupList("sudo,dev;rm"); err == nil {
		t.Fatal("validateGroupList should reject invalid group")
	}
	if err := validateSafePath("/bin/bash", "Shell"); err != nil {
		t.Fatalf("validateSafePath unexpected error: %v", err)
	}
	if err := validateSafePath("/home/../etc", "Home"); err == nil {
		t.Fatal("validateSafePath should reject path traversal")
	}
	if err := validateSafePath("/bin/bash;id", "Shell"); err == nil {
		t.Fatal("validateSafePath should reject shell metacharacters")
	}
}

func TestBuildShellCommandQuotesArgs(t *testing.T) {
	got := buildShellCommand("useradd", "-m", "-s", "/bin/bash", "alice")
	if got != "'useradd' '-m' '-s' '/bin/bash' 'alice'" {
		t.Fatalf("buildShellCommand() = %q", got)
	}
}
