package player

import "testing"

func TestPlayerSecurityAndBackends(t *testing.T) {
	p := &Player{Path: "mpv", Backend: BackendMPV}

	if _, err := p.BuildArgs("--script=evil.lua", "Title", "00:00:00", ""); err == nil {
		t.Fatal("expected error for CLI flag injection")
	}
	if _, err := p.BuildArgs("file:///C:/Windows/win.ini", "Title", "00:00:00", ""); err == nil {
		t.Fatal("expected error for file:// scheme")
	}

	args, err := p.BuildArgs("https://cdn.example.com/v.mp4", "Naruto - Cap 1", "00:05:10", "https://ref.example/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(args) < 2 || args[len(args)-2] != "--" || args[len(args)-1] != "https://cdn.example.com/v.mp4" {
		t.Fatalf("missing '--' delimiter before URL: %v", args)
	}

	// Verificar soporte VLC
	vlc := &Player{Path: "vlc", Backend: BackendVLC}
	vargs, err := vlc.BuildArgs("https://cdn.example.com/v.mp4", "Naruto", "00:02:00", "https://ref.example/")
	if err != nil {
		t.Fatalf("unexpected vlc error: %v", err)
	}
	if vargs[len(vargs)-2] != "--" {
		t.Fatalf("missing '--' delimiter in VLC args: %v", vargs)
	}

	// Verificar detección de fin de episodio
	p.LastDuration = "00:24:00"
	p.EndedEOF = false
	if p.IsEpisodeFinished("00:10:00") {
		t.Fatal("should not be finished at 10m/24m")
	}
	if !p.IsEpisodeFinished("00:22:30") {
		t.Fatal("should be finished at 22m30s/24m")
	}
	p.LastDuration = ""
	p.EndedEOF = true
	if !p.IsEpisodeFinished("00:00:00") {
		t.Fatal("should be finished on EOF")
	}
}
