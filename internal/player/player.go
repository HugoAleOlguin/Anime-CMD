package player

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/HugoAleOlguin/Anime-CMD/internal/config"
	"github.com/HugoAleOlguin/Anime-CMD/internal/extractors"
)

type Backend string

const (
	BackendMPV Backend = "mpv"
	BackendVLC Backend = "vlc"
)

type Player struct {
	Path         string
	Backend      Backend
	LastDuration string
	EndedEOF     bool
}

type PlayResult struct {
	ExitCode int
	LastPos  string
	Elapsed  int
}

var (
	reFullAV  = regexp.MustCompile(`(?:AV|V):\s*(\d{2}:\d{2}:\d{2})\s*/\s*(\d{2}:\d{2}:\d{2})`)
	reShortAV = regexp.MustCompile(`(?:AV|V):\s*(\d{2}:\d{2}:\d{2})`)
)

func New() *Player {
	p := &Player{}
	p.Path, p.Backend = detectPlayer()
	return p
}

func detectPlayer() (string, Backend) {
	if mpv := findBinary("mpv", windowsMPVCandidates()); mpv != "" {
		return mpv, BackendMPV
	}
	if vlc := findBinary("vlc", windowsVLCCandidates()); vlc != "" {
		return vlc, BackendVLC
	}
	return "", ""
}

func findBinary(name string, winCandidates []string) string {
	if p, err := exec.LookPath(name); err == nil && p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		for _, c := range winCandidates {
			if c != "" {
				if st, err := os.Stat(c); err == nil && !st.IsDir() {
					return c
				}
			}
		}
	}
	return ""
}

func windowsMPVCandidates() []string {
	home, _ := os.UserHomeDir()
	localApp := os.Getenv("LOCALAPPDATA")
	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	return []string{
		filepath.Join(exeDir, "mpv.exe"),
		filepath.Join(home, ".anime", "mpv.exe"),
		filepath.Join(localApp, "Programs", "mpv", "mpv.exe"),
		filepath.Join(localApp, "Microsoft", "WinGet", "Links", "mpv.exe"),
		`C:\Program Files\mpv\mpv.exe`,
		`C:\Program Files (x86)\mpv\mpv.exe`,
		filepath.Join(home, "scoop", "shims", "mpv.exe"),
		filepath.Join(home, "scoop", "apps", "mpv", "current", "mpv.exe"),
	}
}

func windowsVLCCandidates() []string {
	home, _ := os.UserHomeDir()
	localApp := os.Getenv("LOCALAPPDATA")
	return []string{
		`C:\Program Files\VideoLAN\VLC\vlc.exe`,
		`C:\Program Files (x86)\VideoLAN\VLC\vlc.exe`,
		filepath.Join(localApp, "Programs", "VideoLAN", "VLC", "vlc.exe"),
		filepath.Join(home, "scoop", "shims", "vlc.exe"),
		filepath.Join(home, "scoop", "apps", "vlc", "current", "vlc.exe"),
	}
}

func HMSToSeconds(ts string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(ts), ":")
	if len(parts) != 3 {
		return 0, false
	}
	h, e1 := strconv.Atoi(parts[0])
	m, e2 := strconv.Atoi(parts[1])
	s, e3 := strconv.Atoi(parts[2])
	if e1 != nil || e2 != nil || e3 != nil {
		return 0, false
	}
	return h*3600 + m*60 + s, true
}

func (p *Player) IsEpisodeFinished(lastPos string) bool {
	if p.EndedEOF {
		return true
	}
	posS, ok1 := HMSToSeconds(lastPos)
	durS, ok2 := HMSToSeconds(p.LastDuration)
	if ok1 && ok2 && durS >= 60 {
		return float64(posS)/float64(durS) >= 0.92 || (durS-posS) <= 60
	}
	return false
}

func (p *Player) BuildArgs(streamURL, mediaTitle, startPos, referer string) ([]string, error) {
	if !extractors.IsSafeHTTPURL(streamURL) {
		return nil, fmt.Errorf("URL de stream no permitida o insegura: %s", streamURL)
	}
	if p.Path == "" {
		return nil, errors.New("no se encontró mpv ni vlc en el sistema; ejecutá el instalador para configurarlo")
	}
	if startPos == "" {
		startPos = "00:00:00"
	}

	if p.Backend == BackendVLC {
		args := []string{
			"--play-and-exit",
			"--no-video-title-show",
			fmt.Sprintf("--meta-title=%s", mediaTitle),
			fmt.Sprintf("--http-user-agent=%s", config.UserAgent),
		}
		if secs, ok := HMSToSeconds(startPos); ok && secs > 0 {
			args = append(args, fmt.Sprintf("--start-time=%d", secs))
		}
		if referer != "" {
			args = append(args, fmt.Sprintf("--http-referrer=%s", referer))
		}
		args = append(args, "--", streamURL)
		return args, nil
	}

	args := []string{
		"--cache=yes",
		"--demuxer-max-bytes=64M",
		"--demuxer-readahead-secs=30",
		"--hwdec=auto-safe",
		fmt.Sprintf("--start=%s", startPos),
		"--msg-level=ffmpeg=no",
		fmt.Sprintf("--force-media-title=%s", mediaTitle),
		fmt.Sprintf("--user-agent=%s", config.UserAgent),
	}
	if referer != "" {
		args = append(args, fmt.Sprintf("--referrer=%s", referer))
	}
	args = append(args, "--", streamURL)
	return args, nil
}

func (p *Player) Play(streamURL, mediaTitle, startPos, referer string) (PlayResult, error) {
	args, err := p.BuildArgs(streamURL, mediaTitle, startPos, referer)
	if err != nil {
		return PlayResult{ExitCode: 1, LastPos: startPos}, err
	}

	p.LastDuration = ""
	p.EndedEOF = false
	if startPos == "" {
		startPos = "00:00:00"
	}

	cmd := exec.Command(p.Path, args...)
	logPath := config.MPVLogPath()
	logFile, err := os.Create(logPath)
	if err == nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}

	tStart := time.Now()
	runErr := cmd.Run()
	elapsed := int(time.Since(tStart).Seconds())
	if logFile != nil {
		_ = logFile.Close()
	}

	exitCode := 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = 1
		}
	}

	lastPos := startPos
	if p.Backend == BackendMPV {
		if raw, err := os.ReadFile(logPath); err == nil {
			content := string(raw)
			if strings.Contains(content, "End of file") {
				p.EndedEOF = true
			}
			if ms := reFullAV.FindAllStringSubmatch(content, -1); len(ms) > 0 {
				last := ms[len(ms)-1]
				lastPos = last[1]
				p.LastDuration = last[2]
			} else if ms := reShortAV.FindAllStringSubmatch(content, -1); len(ms) > 0 {
				lastPos = ms[len(ms)-1][1]
			}
		}
	}

	return PlayResult{
		ExitCode: exitCode,
		LastPos:  lastPos,
		Elapsed:  elapsed,
	}, nil
}
