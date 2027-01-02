package clireview

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/beside"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
)

const (
	// shaderEnv is set, to a shaderOrder, for a kiln review that only compiles the path tracer's shaders.
	shaderEnv = "KILN_REVIEW_SHADERS"
	// shaderLimit is how long that process and those after it live at most. A busy machine takes a minute for each.
	shaderLimit = 5 * time.Minute
	// shaderPlaces is for how many reviews at once it compiles on macOS. Other drivers keep one store for all processes.
	shaderPlaces = 4
	// shaderTries is how many such processes, shaderLimit apart, reviews start without a picture to show for them.
	shaderTries = 3
)

// shaderRuns is what is known of the processes that this kiln started to compile shaders.
type shaderRuns struct {
	Started time.Time `json:"started"`
	Tries   int       `json:"tries"`
}

func shaderSlot() *clicore.BuildCache { return clicore.OpenContentCache("review shaders") }

// shaderLock is the file that is there while a process of this user compiles shaders, or for shaderLimit after one that did not end well began, and that names the review which started it. It is empty without a cache.
func shaderLock() string {
	dir := clicore.BuildCacheDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(dir), "review-shaders.lock")
}

// compileBeside has another process compile the path tracer's shaders, since this one ends before the driver has them, and reports whether the next review can count on them. There is one such process at a time, none on a build server, whose machine nobody reviews on again, and none after shaderTries that led to nothing.
func compileBeside() bool {
	slot := shaderSlot()
	if slot == nil || !beside.OwnProcess || os.Getenv("CI") != "" {
		return false
	}
	places := 1
	if runtime.GOOS == "darwin" {
		places = shaderPlaces
	}
	now := time.Now()
	return compileOnce(shaderLock(), slot, now, func() error {
		return beside.Start([]string{"review"}, shaderEnv+"="+shaderOrder{places, now.Add(shaderLimit), os.Getpid()}.String())
	})
}

// compileOnce is compileBeside with its lock, its record, its clock and what starts the process.
func compileOnce(lock string, slot *clicore.BuildCache, now time.Time, start func() error) bool {
	var runs shaderRuns
	slot.Kept(&runs)
	if info, err := os.Stat(lock); err == nil {
		if age := now.Sub(info.ModTime()); age < shaderLimit {
			// Of another kiln's shaders this one knows nothing.
			return now.Sub(runs.Started) < shaderLimit
		}
		// Its process is long gone.
		_ = os.Remove(lock)
	}
	if runs.Tries >= shaderTries || now.Sub(runs.Started) < shaderLimit {
		return false
	}
	if os.MkdirAll(filepath.Dir(lock), 0o755) != nil {
		return false
	}
	f, err := os.OpenFile(lock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		// Another review was faster.
		return os.IsExist(err)
	}
	_, _ = fmt.Fprint(f, os.Getpid())
	_ = f.Close()
	slot.Keep(nil, shaderRuns{Started: now, Tries: runs.Tries + 1})
	if start() != nil {
		_ = os.Remove(lock)
		return false
	}
	return true
}

// shadersCame forgets the processes that compiled shaders once a picture was traced with them.
func shadersCame() {
	slot := shaderSlot()
	var runs shaderRuns
	if _, ok := slot.Kept(&runs); ok && runs.Tries > 0 {
		slot.Keep(nil, shaderRuns{Started: runs.Started})
	}
}

// shadersUnasked takes back the process that an interrupted review started, so that the next one starts its own.
func shadersUnasked() {
	slot := shaderSlot()
	var runs shaderRuns
	if _, ok := slot.Kept(&runs); ok && runs.Tries > 0 {
		slot.Keep(nil, shaderRuns{Tries: runs.Tries - 1})
	}
}

// compileShaders is the work of the process that compileBeside starts, and said what it set shaderEnv to. It ends after shaderLimit whatever the driver does, and at once where the review was interrupted or, of two that found the same old lock, was not the one that holds the new one.
//
// macOS keeps the shaders of a program in several places, and a process uses the first that no other running one holds. So the process starts once the review that asked for it is over, whose place the next review takes, and while it holds a place another like it compiles for the one after: reviews that run beside one another then find shaders too.
func compileShaders(said string) {
	order, err := readShaderOrder(said)
	if err != nil {
		return
	}
	lock := shaderLock()
	unlock := func() {
		if order.holds(lock) {
			_ = os.Remove(lock)
		}
	}
	end := time.AfterFunc(time.Until(order.until), func() {
		unlock()
		os.Exit(1)
	})
	defer end.Stop()
	if !beside.Await() {
		shadersUnasked()
		unlock()
		return
	}
	if !order.holds(lock) {
		return
	}
	stills, err := climesh.OpenStills()
	if err == nil {
		defer stills.Close()
		err = stills.Compile(nil)
	}
	if err == nil && order.places > 1 {
		order.places--
		if beside.RunNow([]string{"review"}, shaderEnv+"="+order.String()) == nil {
			return
		}
	}
	unlock()
}

// shaderOrder tells a process to compile shaders for so many places until then, for the review whose process was by.
type shaderOrder struct {
	places int
	until  time.Time
	by     int
}

func (o shaderOrder) String() string {
	return fmt.Sprintf("%d@%d@%d", o.places, o.until.Unix(), o.by)
}

// holds reports whether lock is that of o's review.
func (o shaderOrder) holds(lock string) bool {
	by, err := os.ReadFile(lock)
	return err == nil && string(by) == strconv.Itoa(o.by)
}

func readShaderOrder(said string) (o shaderOrder, err error) {
	var unix int64
	_, err = fmt.Sscanf(said, "%d@%d@%d", &o.places, &unix, &o.by)
	o.until = time.Unix(unix, 0)
	return o, err
}
