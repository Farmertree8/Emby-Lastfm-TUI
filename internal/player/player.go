package player

import (
	"fmt"
	"log"
	"math/rand"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"emby-tui-scrobbler/internal/emby"
)

const progressInterval = 10 * time.Second

// playedThresholdPercent is the share of a track that must be played
// before the track counts as played in Emby.
const playedThresholdPercent = 90

type Player struct {
	emby *emby.Client

	mu      sync.Mutex
	current *os.Process
	skip    chan struct{}
	stop    chan struct{}
	stopped bool

	// name is empty and durationTicks is 0 when playback stops.
	OnTrackChange func(name string, durationTicks int64)
}

func New(e *emby.Client) *Player {
	return &Player{
		emby: e,
	}
}

// ticks converts a duration to Emby ticks (100 ns each).
func ticks(d time.Duration) int64 {
	return int64(d / 100)
}

func (p *Player) playAndWait(item emby.Item, skip, stop <-chan struct{}) {

	cmd := exec.Command(
		"mpv",
		"--vo=null",
		"--force-window=no",
		"--cover-art-auto=fuzzy",
		"--force-media-title="+item.Name,
		p.emby.StreamURL(item.Id),
	)

	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}

	if err := cmd.Start(); err != nil {
		log.Println("mpv error:", err)
		return
	}

	started := time.Now()
	duration := time.Duration(item.RunTimeTicks) * 100

	p.mu.Lock()
	p.current = cmd.Process
	p.mu.Unlock()

	p.emby.ReportStart(item.Id)

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	progressDone := make(chan struct{})
	go func() {
		t := time.NewTicker(progressInterval)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				p.emby.ReportProgress(item.Id, ticks(time.Since(started)))
			case <-progressDone:
				return
			}
		}
	}()

	killMpv := func() {
		kill := exec.Command("taskkill", "/F", "/T", "/PID", fmt.Sprintf("%d", cmd.Process.Pid))
		kill.Run()
		<-done
	}

	var waitErr error

	select {
	case waitErr = <-done:
		// finished naturally
	case <-skip:
		killMpv()
	case <-stop:
		killMpv()
	}

	close(progressDone)

	position := time.Since(started)
	if duration > 0 && position > duration {
		position = duration
	}

	played := duration > 0 && position*100 >= duration*playedThresholdPercent
	if played && waitErr == nil {
		position = duration
	}

	p.emby.ReportStopped(item.Id, ticks(position))

	if played {
		p.emby.MarkPlayed(item.Id)
	}
}

func (p *Player) PlayMany(items []emby.Item) {

	skip := make(chan struct{}, 1)
	stop := make(chan struct{})

	p.mu.Lock()
	p.skip = skip
	p.stop = stop
	p.stopped = false
	p.mu.Unlock()

	for _, it := range items {

		p.mu.Lock()
		stopped := p.stopped
		p.mu.Unlock()

		if stopped {
			if p.OnTrackChange != nil {
				p.OnTrackChange("", 0)
			}
			return
		}

		if p.OnTrackChange != nil {
			p.OnTrackChange(it.Name, it.RunTimeTicks)
		}

		p.playAndWait(it, skip, stop)
	}

	// Queue finished naturally
	if p.OnTrackChange != nil {
		p.OnTrackChange("", 0)
	}

	p.mu.Lock()
	p.current = nil
	p.mu.Unlock()
}

func (p *Player) Skip() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.skip != nil {
		select {
		case p.skip <- struct{}{}:
		default:
		}
	}
}

func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.stopped = true

	if p.stop != nil {
		close(p.stop)
		p.stop = nil
		p.skip = nil
	}
	if p.current != nil {
		kill := exec.Command("taskkill", "/F", "/T", "/PID", fmt.Sprintf("%d", p.current.Pid))
		kill.Run()
		p.current = nil
	}
}

func Shuffle(items []emby.Item) []emby.Item {

	rand.Seed(time.Now().UnixNano())

	rand.Shuffle(len(items), func(i, j int) {
		items[i], items[j] = items[j], items[i]
	})

	return items
}
