package terminal

import "testing"

func TestNormalizeUploadRelativePath(t *testing.T) {
	tests := []struct {
		remoteDir string
		rel       string
		want      string
	}{
		{"/data/tools", "MyFolder/a.txt", "MyFolder/a.txt"},
		{"/data/tools/MyFolder", "MyFolder/a.txt", "a.txt"},
		{"/data/tools/MyFolder", "MyFolder/sub/a.txt", "sub/a.txt"},
		{"/data/tools", "a.txt", "a.txt"},
		{"/data/tools/MyFolder", "Other/a.txt", "Other/a.txt"},
		{"/", "MyFolder/a.txt", "MyFolder/a.txt"},
	}

	for _, tt := range tests {
		got := normalizeUploadRelativePath(tt.remoteDir, tt.rel)
		if got != tt.want {
			t.Fatalf("normalizeUploadRelativePath(%q, %q) = %q, want %q",
				tt.remoteDir, tt.rel, got, tt.want)
		}
	}
}
