package prof_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/alex-cos/prof"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cpuProfMu serializes tests that use the global CPU profiler.
var cpuProfMu sync.Mutex

// ---------------------------------------------------------------------------
// Server lifecycle
// ---------------------------------------------------------------------------

func TestStartNonBlockingAndStop(t *testing.T) {
	t.Parallel()

	s := prof.New(prof.WithPort(0))
	require.NoError(t, s.StartNonBlocking())
	time.Sleep(50 * time.Millisecond)
	s.Stop()
}

func TestStartBlockingAlreadyStarted(t *testing.T) {
	t.Parallel()

	s := prof.New(prof.WithPort(0))
	require.NoError(t, s.StartNonBlocking())
	t.Cleanup(s.Stop)
	time.Sleep(50 * time.Millisecond)

	err := s.StartBlocking()
	assert.Error(t, err)
}

func TestStopWithoutStart(t *testing.T) {
	t.Parallel()
	s := prof.New()
	s.Stop() // should not panic
}

// ---------------------------------------------------------------------------
// CPU Profiling
// ---------------------------------------------------------------------------

func TestStartAndStopCPUProfiling(t *testing.T) {
	t.Parallel()

	cpuProfMu.Lock()
	t.Cleanup(cpuProfMu.Unlock)

	dir := t.TempDir()
	s := prof.New(prof.WithOutputDir(dir))

	require.NoError(t, s.StartCPUProfiling(1))

	require.NoError(t, s.StopCPUProfiling())
}

func TestStartCPUProfilingAlreadyRunning(t *testing.T) {
	t.Parallel()

	cpuProfMu.Lock()
	t.Cleanup(cpuProfMu.Unlock)

	dir := t.TempDir()
	s := prof.New(prof.WithOutputDir(dir))

	require.NoError(t, s.StartCPUProfiling(10))
	t.Cleanup(func() { s.StopCPUProfiling() })

	assert.Error(t, s.StartCPUProfiling(10))
}

func TestStopCPUProfilingIdempotent(t *testing.T) {
	t.Parallel()

	cpuProfMu.Lock()
	t.Cleanup(cpuProfMu.Unlock)

	s := prof.New()

	assert.NoError(t, s.StopCPUProfiling())
	assert.NoError(t, s.StopCPUProfiling())
}

// ---------------------------------------------------------------------------
// Heap profiling
// ---------------------------------------------------------------------------

func TestWriteHeap(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	s := prof.New(prof.WithOutputDir(dir))

	path, err := s.WriteHeap()
	require.NoError(t, err)

	fi, err := os.Stat(path)
	require.NoError(t, err)
	assert.Positive(t, fi.Size(), "heap profile should be non-empty")
	assert.Equal(t, ".pprof", filepath.Ext(path))
}

// ---------------------------------------------------------------------------
// Goroutine profiling
// ---------------------------------------------------------------------------

func TestWriteGoroutines(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	s := prof.New(prof.WithOutputDir(dir))

	path, err := s.WriteGoroutines()
	require.NoError(t, err)

	fi, err := os.Stat(path)
	require.NoError(t, err)
	assert.Positive(t, fi.Size(), "goroutine profile should be non-empty")
}

// ---------------------------------------------------------------------------
// HTTP Handlers
// ---------------------------------------------------------------------------

func setupTestRouter(s *prof.Server) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	s.AttachRoutes(r)
	return r
}

func TestStatusHandler(t *testing.T) {
	t.Parallel()

	s := prof.New()
	r := setupTestRouter(s)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/status", nil)
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, false, body["profiling"])
}

func TestStartCPUHandler(t *testing.T) {
	t.Parallel()

	cpuProfMu.Lock()
	t.Cleanup(cpuProfMu.Unlock)

	dir := t.TempDir()
	s := prof.New(prof.WithOutputDir(dir))
	r := setupTestRouter(s)
	t.Cleanup(func() { s.StopCPUProfiling() })

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/cpu/start?seconds=2", nil)
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, "profiling_started", body["status"])
}

func TestStartCPUHandlerInvalidSeconds(t *testing.T) {
	t.Parallel()

	s := prof.New()
	r := setupTestRouter(s)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/cpu/start?seconds=abc", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestStopCPUHandler(t *testing.T) {
	t.Parallel()

	cpuProfMu.Lock()
	t.Cleanup(cpuProfMu.Unlock)

	dir := t.TempDir()
	s := prof.New(prof.WithOutputDir(dir))
	r := setupTestRouter(s)

	require.NoError(t, s.StartCPUProfiling(10))

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/cpu/stop", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestDownloadHandlerNoProfile(t *testing.T) {
	t.Parallel()

	s := prof.New()
	r := setupTestRouter(s)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/download", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestHeapHandler(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	s := prof.New(prof.WithOutputDir(dir))
	r := setupTestRouter(s)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/heap", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestGoroutinesHandler(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	s := prof.New(prof.WithOutputDir(dir))
	r := setupTestRouter(s)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/goroutines", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestBlockHandlers(t *testing.T) {
	t.Parallel()

	s := prof.New()
	r := setupTestRouter(s)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/block/start?rate=100", nil)
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodPost, "/block/stop", nil)
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestBlockStartHandlerInvalidRate(t *testing.T) {
	t.Parallel()

	s := prof.New()
	r := setupTestRouter(s)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/block/start?rate=abc", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestMutexHandlers(t *testing.T) {
	t.Parallel()

	s := prof.New()
	r := setupTestRouter(s)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/mutex/start?fraction=5", nil)
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodPost, "/mutex/stop", nil)
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMutexStartHandlerInvalidFraction(t *testing.T) {
	t.Parallel()

	s := prof.New()
	r := setupTestRouter(s)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/mutex/start?fraction=abc", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCleanupHandler(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	s := prof.New(prof.WithOutputDir(dir))
	r := setupTestRouter(s)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/cleanup?retention_hours=1", nil)
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, "manual_cleanup_done", body["status"])
}

func TestCleanupHandlerInvalidRetention(t *testing.T) {
	t.Parallel()

	s := prof.New()
	r := setupTestRouter(s)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/cleanup?retention_hours=abc", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---------------------------------------------------------------------------
// Cleanup
// ---------------------------------------------------------------------------

// writeAgedFile creates a file in dir and sets its modification time `age` in the past.
func writeAgedFile(t *testing.T, dir, name string, age time.Duration) string {
	t.Helper()

	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte("data"), 0o600))

	mtime := time.Now().Add(-age)
	require.NoError(t, os.Chtimes(path, mtime, mtime))

	return path
}

func requireExists(t *testing.T, path string, exists bool) {
	t.Helper()

	_, err := os.Stat(path)
	if exists {
		require.NoError(t, err, "%s should still exist", path)
	} else {
		require.ErrorIs(t, err, os.ErrNotExist, "%s should have been deleted", path)
	}
}

func TestCleanupOnlyRemovesStaleProfileFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	old := 48 * time.Hour

	staleCPU := writeAgedFile(t, dir, "cpu_20200101_000000.pprof", old)
	staleHeap := writeAgedFile(t, dir, "heap_20200101_000000.pprof", old)
	staleGoroutine := writeAgedFile(t, dir, "goroutine_20200101_000000.txt", old)
	freshCPU := writeAgedFile(t, dir, "cpu_20260101_000000.pprof", time.Minute)

	// Unrelated files must never be touched, even when old.
	unrelatedDB := writeAgedFile(t, dir, "important.db", old)
	unrelatedTxt := writeAgedFile(t, dir, "notes.txt", old)
	lookalike := writeAgedFile(t, dir, "cpu_backup.pprof", old)

	// A directory named like a profile must not be removed either.
	dirLookalike := filepath.Join(dir, "heap_20200101_000001.pprof")
	require.NoError(t, os.Mkdir(dirLookalike, 0o700))
	require.NoError(t, os.Chtimes(dirLookalike, time.Now().Add(-old), time.Now().Add(-old)))

	s := prof.New(prof.WithOutputDir(dir))
	r := setupTestRouter(s)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/cleanup?retention_hours=1", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Deleted int `json:"deleted"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, 3, body.Deleted)

	requireExists(t, staleCPU, false)
	requireExists(t, staleHeap, false)
	requireExists(t, staleGoroutine, false)

	requireExists(t, freshCPU, true)
	requireExists(t, unrelatedDB, true)
	requireExists(t, unrelatedTxt, true)
	requireExists(t, lookalike, true)
	requireExists(t, dirLookalike, true)
}

func TestCleanupKeepsProfileBeingRecorded(t *testing.T) {
	t.Parallel()
	cpuProfMu.Lock()
	t.Cleanup(cpuProfMu.Unlock)

	dir := t.TempDir()
	s := prof.New(prof.WithOutputDir(dir))
	r := setupTestRouter(s)

	require.NoError(t, s.StartCPUProfiling(10))
	t.Cleanup(func() { s.StopCPUProfiling() })

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/status", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var status struct {
		File string `json:"file"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &status))
	require.NotEmpty(t, status.File)

	// Make the active profile look ancient.
	ancient := time.Now().Add(-72 * time.Hour)
	require.NoError(t, os.Chtimes(status.File, ancient, ancient))

	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodPost, "/cleanup?retention_hours=1", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	requireExists(t, status.File, true)
}

func TestCleanupHandlerRejectsInvalidRetention(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	stale := writeAgedFile(t, dir, "cpu_20200101_000000.pprof", 48*time.Hour)

	s := prof.New(prof.WithOutputDir(dir))
	r := setupTestRouter(s)

	for _, v := range []string{"0", "-1", "10abc", "1.5", "abc"} {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest(http.MethodPost, "/cleanup?retention_hours="+v, nil)
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code, "retention_hours=%s", v)
	}

	requireExists(t, stale, true)
}

func TestCleanupMissingOutputDir(t *testing.T) {
	t.Parallel()

	s := prof.New(prof.WithOutputDir(filepath.Join(t.TempDir(), "does-not-exist")))
	r := setupTestRouter(s)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/cleanup", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRunDailyCleanup(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	stale := writeAgedFile(t, dir, "heap_20200101_000000.pprof", 48*time.Hour)
	fresh := writeAgedFile(t, dir, "heap_20260101_000000.pprof", time.Minute)
	unrelated := writeAgedFile(t, dir, "important.db", 48*time.Hour)

	s := prof.New(prof.WithOutputDir(dir))
	s.RunDailyCleanup(time.Hour)
	t.Cleanup(s.Stop)

	// The first pass runs immediately, not after 24h.
	require.Eventually(t, func() bool {
		_, err := os.Stat(stale)
		return os.IsNotExist(err)
	}, 5*time.Second, 10*time.Millisecond)

	requireExists(t, fresh, true)
	requireExists(t, unrelated, true)
}

func TestRunDailyCleanupStoppedByStop(t *testing.T) {
	t.Parallel()

	s := prof.New(prof.WithOutputDir(t.TempDir()))
	s.RunDailyCleanup(time.Hour)
	s.RunDailyCleanup(time.Hour) // replaces the previous one

	s.Stop()
	s.Stop() // idempotent
}

// ---------------------------------------------------------------------------
// Output directory
// ---------------------------------------------------------------------------

func TestOutputDirIsCreated(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "a", "b")
	s := prof.New(prof.WithOutputDir(dir))

	path, err := s.WriteHeap()
	require.NoError(t, err)
	assert.Equal(t, dir, filepath.Dir(path))
	requireExists(t, path, true)
}

func TestDefaultOutputDirIsDedicated(t *testing.T) {
	t.Parallel()

	path, err := prof.New().WriteGoroutines()
	require.NoError(t, err)
	t.Cleanup(func() { os.Remove(path) }) // nolint: errcheck

	assert.Equal(t, "prof", filepath.Base(filepath.Dir(path)))
}
