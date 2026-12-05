package sniff

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"meridian/internal/netmon"
	"meridian/internal/proto"
)

var captureID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// recording writes matching packets' headers to a PCAP file.
type recording struct {
	id    string
	path  string
	mt    *netmon.Matcher
	until time.Time
	max   int64

	mu      sync.Mutex
	f       *os.File
	buf     *bufio.Writer
	w       *netmon.PcapWriter
	packets int64
	full    bool
	ended   chan struct{}
}

func (r *recording) add(ts time.Time, p netmon.Packet, data []byte, wire int) {
	if !r.mt.Match(p) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.w == nil || r.full {
		return
	}
	if ts.After(r.until) || r.w.Size() >= r.max {
		r.full = true
		select {
		case r.ended <- struct{}{}:
		default:
		}
		return
	}
	if err := r.w.Write(ts, data, wire); err != nil {
		r.full = true
		select {
		case r.ended <- struct{}{}:
		default:
		}
		return
	}
	r.packets++
}

func (m *Monitor) recording() bool { return len(*m.recs.Load()) > 0 }

func (m *Monitor) captureDir() string { return filepath.Join(m.dir, "captures") }

// StartCapture starts a recording (ActionNetCapture). The file goes up to the panel when it ends.
func (m *Monitor) StartCapture(a proto.NetCaptureArgs) error {
	if !captureID.MatchString(a.ID) {
		return errors.New("bad recording id")
	}
	if a.Seconds < 1 || a.Seconds > proto.NetCaptureSecs {
		return fmt.Errorf("a recording lasts 1 to %d seconds", proto.NetCaptureSecs)
	}
	if a.MaxBytes < 1<<16 || a.MaxBytes > proto.NetCaptureBytes {
		return fmt.Errorf("a recording holds 64 KB to %d MB", proto.NetCaptureBytes>>20)
	}
	if a.Snap < proto.NetCaptureMinSnap || a.Snap > proto.NetCaptureSnap {
		return fmt.Errorf("a recording keeps %d to %d bytes of each packet", proto.NetCaptureMinSnap, proto.NetCaptureSnap)
	}
	mt, err := toFilter(a.Filter).Compile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(m.captureDir(), 0o700); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.recState[a.ID]; ok {
		return nil // asked twice (an action resent): the first one runs
	}
	if len(*m.recs.Load()) >= 2 {
		return errors.New("two recordings run on this server already - wait for one to end")
	}
	path := filepath.Join(m.captureDir(), a.ID+".pcap")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	buf := bufio.NewWriterSize(f, 256<<10)
	w, err := netmon.NewPcapWriter(buf, a.Snap)
	if err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	r := &recording{id: a.ID, path: path, mt: mt, until: time.Now().Add(time.Duration(a.Seconds) * time.Second),
		max: a.MaxBytes, f: f, buf: buf, w: w, ended: make(chan struct{}, 1)}
	m.recState[a.ID] = &proto.NetCapture{ID: a.ID, State: "recording", Started: time.Now().Unix()}
	list := append(append([]*recording(nil), *m.recs.Load()...), r)
	m.recs.Store(&list)
	m.retarget(true) // a recording needs the capture even while the monitor is off
	go m.runRecording(r)
	return nil
}

// StopCapture ends a recording early (ActionNetCaptureStop); what it has goes up.
func (m *Monitor) StopCapture(id string) {
	for _, r := range *m.recs.Load() {
		if r.id == id {
			select {
			case r.ended <- struct{}{}:
			default:
			}
		}
	}
}

func (m *Monitor) runRecording(r *recording) {
	t := time.NewTimer(time.Until(r.until))
	select {
	case <-t.C:
	case <-r.ended:
		t.Stop()
	case <-m.ctx.Done():
		t.Stop()
	}
	r.mu.Lock()
	packets, size := r.packets, r.w.Size()
	err := r.buf.Flush()
	if cerr := r.f.Close(); err == nil {
		err = cerr
	}
	r.w = nil
	r.mu.Unlock()
	m.mu.Lock()
	list := []*recording{}
	for _, x := range *m.recs.Load() {
		if x != r {
			list = append(list, x)
		}
	}
	m.recs.Store(&list)
	st := m.recState[r.id]
	st.Packets, st.Bytes, st.Ended = packets, size, time.Now().Unix()
	if err != nil {
		st.State, st.Error = "failed", "could not write the recording: "+err.Error()
		os.Remove(r.path)
		m.mu.Unlock()
		return
	}
	st.State = "uploading"
	m.retarget(true)
	m.mu.Unlock()
	m.send(r.id, r.path)
}

// ResumeUploads sends recordings an earlier run of the agent left (call once at start).
func (m *Monitor) ResumeUploads() {
	files, _ := filepath.Glob(filepath.Join(m.captureDir(), "*.pcap"))
	for _, path := range files {
		id := filepath.Base(path[:len(path)-len(".pcap")])
		if !captureID.MatchString(id) {
			continue
		}
		fi, err := os.Stat(path)
		if err != nil {
			continue
		}
		m.mu.Lock()
		if _, ok := m.recState[id]; ok {
			m.mu.Unlock()
			continue
		}
		m.recState[id] = &proto.NetCapture{ID: id, State: "uploading", Bytes: fi.Size(), Ended: fi.ModTime().Unix()}
		m.mu.Unlock()
		go m.send(id, path)
	}
}

// send uploads a recording piece by piece, trying again (for up to a day) while the panel cannot be
// reached; the file goes once the panel has it all.
func (m *Monitor) send(id, path string) {
	setErr := func(state, msg string) {
		m.mu.Lock()
		if st := m.recState[id]; st != nil {
			st.State, st.Error = state, msg
		}
		m.mu.Unlock()
	}
	f, err := os.Open(path)
	if err != nil {
		setErr("failed", "the recording is gone: "+err.Error())
		return
	}
	defer f.Close()
	fi, _ := f.Stat()
	size := fi.Size()
	buf := make([]byte, proto.NetCaptureChunk)
	deadline := time.Now().Add(24 * time.Hour)
	var off int64
	for wait := 2 * time.Second; ; {
		n, rerr := f.ReadAt(buf, off)
		if rerr != nil && !errors.Is(rerr, io.EOF) {
			setErr("failed", "could not read the recording: "+rerr.Error())
			return
		}
		end := off+int64(n) >= size
		if err := m.upload(m.ctx, id, off, buf[:n], end); err != nil {
			if m.ctx.Err() != nil {
				return // the agent stops: the next run sends it
			}
			if time.Now().After(deadline) {
				setErr("failed", "the panel did not take the recording for a day: "+err.Error())
				os.Remove(path)
				return
			}
			log.Printf("netmon: recording %s: upload: %v", id, err)
			select {
			case <-time.After(wait):
			case <-m.ctx.Done():
				return
			}
			if wait < 5*time.Minute {
				wait *= 2
			}
			continue
		}
		wait = 2 * time.Second
		off += int64(n)
		m.mu.Lock()
		if st := m.recState[id]; st != nil {
			st.Sent = off
		}
		m.mu.Unlock()
		if end {
			break
		}
	}
	os.Remove(path)
	m.mu.Lock()
	if st := m.recState[id]; st != nil {
		st.State, st.Finished, st.Error = "done", true, ""
	}
	m.mu.Unlock()
}

// captureStates lists the recordings for a live report; finished ones are listed for 10 minutes.
func (m *Monitor) captureStates() []proto.NetCapture {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []proto.NetCapture
	now := time.Now().Unix()
	for id, st := range m.recState {
		if (st.State == "done" || st.State == "failed") && st.Ended > 0 && now-st.Ended > 600 {
			delete(m.recState, id)
			continue
		}
		c := *st
		if c.State == "recording" {
			for _, r := range *m.recs.Load() {
				if r.id == id {
					r.mu.Lock()
					if r.w != nil {
						c.Packets, c.Bytes = r.packets, r.w.Size()
					}
					r.mu.Unlock()
				}
			}
		}
		out = append(out, c)
	}
	return out
}
