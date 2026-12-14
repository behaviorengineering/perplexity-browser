package session

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"

	"github.com/behaviorengineering/processconcierge/pkg/slots"
	"github.com/shirou/gopsutil/v4/process"
)

// shareSlotCount is how many servers can share one Chrome at once. Every server on a port must agree on it.
const shareSlotCount = 64

// launchRecordName is the file, in a port's share folder, that names the Chrome a server launched.
const launchRecordName = "launched-chrome.json"

// launchRecord names a Chrome that a server launched, by pid and start time, so a reused pid is never stopped.
type launchRecord struct {
	PID          int   `json:"pid"`
	CreateTimeMS int64 `json:"create_time_ms"`
}

// chromeShare tracks which servers are using the shared Chrome on one CDP port.
//
// Every server that connects holds a slot: a file in the port's folder, held with an operating-system lock
// that the system releases when the holder ends, however it ends. A server that launches Chrome records it.
// When a server leaves and no slot is held any more, it stops the recorded Chrome. A Chrome started by hand,
// such as with scripts/chrome-cdp.sh, has no record and is never stopped.
type chromeShare struct {
	slots  slots.Config
	record string
	slot   *slots.Slot
}

// newChromeShare returns the share for one CDP port under dir.
func newChromeShare(dir string, port int) *chromeShare {
	portDir := filepath.Join(dir, strconv.Itoa(port))
	return &chromeShare{
		slots:  slots.Config{Dir: portDir, Count: shareSlotCount},
		record: filepath.Join(portDir, launchRecordName),
	}
}

// hold takes a slot for this server, once. Later calls keep the slot already held.
func (s *chromeShare) hold(ctx context.Context) error {
	if ctx == nil {
		return newErr("chromeShare.hold", CodeInvalid, "context is required", nil)
	}
	if s.slot != nil {
		return nil
	}
	if err := os.MkdirAll(s.slots.Dir, 0o700); err != nil {
		return newErr("chromeShare.hold", CodeUnavailable, "create share folder", err)
	}
	slot, err := s.slots.Take(ctx)
	if err != nil {
		return newErr("chromeShare.hold", CodeUnavailable, "hold a share slot", err)
	}
	s.slot = slot
	return nil
}

// recordLaunch writes the launch record for a Chrome this server started.
func (s *chromeShare) recordLaunch(ctx context.Context, pid int) error {
	if ctx == nil {
		return newErr("chromeShare.recordLaunch", CodeInvalid, "context is required", nil)
	}
	created, err := createTimeMS(ctx, pid)
	if err != nil {
		return newErr("chromeShare.recordLaunch", CodeUnavailable, "read Chrome's start time", err)
	}
	data, err := json.Marshal(launchRecord{PID: pid, CreateTimeMS: created})
	if err != nil {
		return newErr("chromeShare.recordLaunch", CodeInvalid, "encode launch record", err)
	}
	if err := os.MkdirAll(s.slots.Dir, 0o700); err != nil {
		return newErr("chromeShare.recordLaunch", CodeUnavailable, "create share folder", err)
	}
	tmp := s.record + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return newErr("chromeShare.recordLaunch", CodeUnavailable, "write launch record", err)
	}
	if err := os.Rename(tmp, s.record); err != nil {
		return newErr("chromeShare.recordLaunch", CodeUnavailable, "save launch record", err)
	}
	return nil
}

// leave lets go of this server's slot. When no server holds a slot any more, it stops the recorded Chrome
// and reports true. A server that never held a slot leaves without looking, because it never used Chrome.
func (s *chromeShare) leave(ctx context.Context) (bool, error) {
	if ctx == nil {
		return false, newErr("chromeShare.leave", CodeInvalid, "context is required", nil)
	}
	if s.slot == nil {
		return false, nil
	}
	if err := s.slot.Release(); err != nil {
		return false, newErr("chromeShare.leave", CodeUnavailable, "release the share slot", err)
	}
	s.slot = nil
	free, err := s.slots.Free(ctx)
	if err != nil {
		return false, newErr("chromeShare.leave", CodeUnavailable, "count share slots", err)
	}
	if free < s.slots.Count {
		return false, nil
	}
	return s.stopRecorded(ctx)
}

// stopRecorded stops the recorded Chrome when it is still the process that was recorded, and removes the record.
func (s *chromeShare) stopRecorded(ctx context.Context) (bool, error) {
	data, err := os.ReadFile(s.record)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, newErr("chromeShare.stopRecorded", CodeUnavailable, "read launch record", err)
	}
	var rec launchRecord
	if err := json.Unmarshal(data, &rec); err != nil || rec.PID <= 0 {
		return false, s.dropRecord(newErr("chromeShare.stopRecorded", CodeInvalid, "launch record is unreadable", err))
	}
	created, err := createTimeMS(ctx, rec.PID)
	if err != nil || created != rec.CreateTimeMS {
		// Chrome is gone, or its pid now belongs to another program.
		return false, s.dropRecord(nil)
	}
	p, err := process.NewProcessWithContext(ctx, int32(rec.PID)) //nolint:gosec // pid came from os/exec, which fits int32
	if err != nil {
		return false, s.dropRecord(nil)
	}
	if err := p.TerminateWithContext(ctx); err != nil {
		return false, newErr("chromeShare.stopRecorded", CodeUnavailable, "stop the shared Chrome", err)
	}
	return true, s.dropRecord(nil)
}

// dropRecord removes the launch record, and returns cause, or the removal's own error when cause is nil.
func (s *chromeShare) dropRecord(cause error) error {
	if err := os.Remove(s.record); err != nil && !errors.Is(err, os.ErrNotExist) && cause == nil {
		return newErr("chromeShare.dropRecord", CodeUnavailable, "remove launch record", err)
	}
	return cause
}

// createTimeMS reads when a process started, in milliseconds since the epoch.
func createTimeMS(ctx context.Context, pid int) (int64, error) {
	p, err := process.NewProcessWithContext(ctx, int32(pid)) //nolint:gosec // pid came from os/exec, which fits int32
	if err != nil {
		return 0, err
	}
	return p.CreateTimeWithContext(ctx)
}
