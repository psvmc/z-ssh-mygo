package terminal

import "testing"

func TestRelocateRemoteWD(t *testing.T) {
	tests := []struct {
		name                 string
		wd, oldPath, newPath string
		want                 string
	}{
		{
			name: "rename current directory",
			wd:   "/data/apps/foo", oldPath: "/data/apps/foo", newPath: "/data/apps/bar",
			want: "/data/apps/bar",
		},
		{
			name: "rename ancestor of current directory",
			wd:   "/data/apps/foo/src", oldPath: "/data/apps/foo", newPath: "/data/apps/bar",
			want: "/data/apps/bar/src",
		},
		{
			name: "unrelated directory unchanged",
			wd:   "/data/other", oldPath: "/data/apps/foo", newPath: "/data/apps/bar",
			want: "/data/other",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := relocateRemoteWD(tt.wd, tt.oldPath, tt.newPath); got != tt.want {
				t.Fatalf("relocateRemoteWD() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResolveListDirAfterRename(t *testing.T) {
	tests := []struct {
		name                       string
		oldPath, newPath, dirQuery string
		want                       string
	}{
		{
			name:    "rename child while viewing parent",
			oldPath: "/data/apps/foo", newPath: "/data/apps/bar", dirQuery: "/data/apps",
			want: "/data/apps",
		},
		{
			name:    "rename current directory",
			oldPath: "/data/apps/foo", newPath: "/data/apps/bar", dirQuery: "/data/apps/foo",
			want: "/data/apps/bar",
		},
		{
			name:    "rename ancestor while inside subdirectory",
			oldPath: "/data/apps/foo", newPath: "/data/apps/bar", dirQuery: "/data/apps/foo/src",
			want: "/data/apps/bar/src",
		},
		{
			name:    "unrelated browse directory unchanged",
			oldPath: "/data/apps/foo", newPath: "/data/apps/bar", dirQuery: "/data/other",
			want: "/data/other",
		},
		{
			name:    "empty dir query defaults to parent of old path",
			oldPath: "/data/apps/foo", newPath: "/data/apps/bar", dirQuery: "",
			want: "/data/apps",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ResolveListDirAfterRename(tt.oldPath, tt.newPath, tt.dirQuery); got != tt.want {
				t.Fatalf("ResolveListDirAfterRename() = %q, want %q", got, tt.want)
			}
		})
	}
}
