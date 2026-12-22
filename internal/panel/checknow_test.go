package panel

import (
	"fmt"
	"strings"
	"testing"

	"meridian/internal/proto"
)

// TestCheckNow: a browser has servers check at once - those that can, each once at a time; the others are
// named with the reason - and the answer ends it. Tokens cannot.
func TestCheckNow(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	add := func(name, ip string, caps *proto.Caps) int64 {
		sid := id(b.must("POST", "/api/servers", map[string]any{"name": name, "address": ip}, 201)["server"].(map[string]any)["id"])
		if caps != nil {
			helloCaps(t, h, sid, ip, *caps)
			srv, _ := h.p.serverByID(t.Context(), sid)
			if _, err := h.p.ingest(t.Context(), srv, &proto.Report{Instance: "i", Live: &proto.Live{TS: now()}}); err != nil {
				t.Fatal(err)
			}
		}
		return sid
	}
	can := add("Tokyo", "203.0.113.10", &proto.Caps{Systemd: true, Guard: true, GuardMore: true, CheckNow: true})
	old := add("Paris", "203.0.113.11", &proto.Caps{Systemd: true, Guard: true, GuardMore: true})
	gone := add("Oslo", "203.0.113.12", nil)

	out := b.must("POST", "/api/security/check", map[string]any{}, 202)
	if fmt.Sprint(out["asked"]) != fmt.Sprintf("[%d]", can) || len(out["skipped"].([]any)) != 2 ||
		!strings.Contains(fmt.Sprint(out["skipped"]), "agent 1.7.7") || !strings.Contains(fmt.Sprint(out["skipped"]), "is offline") {
		t.Fatalf("all servers: %v", out)
	}
	if serverJSON(b, can)["checking"] != true || serverJSON(b, old)["checking"] != nil || serverJSON(b, gone)["checking"] != nil {
		t.Error("which servers are checking")
	}
	if out = b.must("POST", "/api/security/check", map[string]any{"servers": []int64{can}}, 202); len(out["asked"].([]any)) != 0 || !strings.Contains(fmt.Sprint(out), "already") {
		t.Errorf("asked twice: %v", out)
	}
	acts := stateOf(t, h, can).Actions
	if len(acts) != 1 || acts[0].Kind != proto.ActionCheckNow {
		t.Fatalf("what the agent is asked: %+v", acts)
	}
	srv, _ := h.p.serverByID(t.Context(), can)
	if _, err := h.p.ingest(t.Context(), srv, &proto.Report{Instance: "i", ActionResults: []proto.ActionResult{{ID: acts[0].ID, OK: true, Output: "checked now: 1 of 1 protections in force"}}}); err != nil {
		t.Fatal(err)
	}
	if serverJSON(b, can)["checking"] != nil {
		t.Error("answered, and still checking")
	}
	b.must("POST", "/api/security/check", map[string]any{"servers": []int64{can}}, 202)
	b.must("POST", "/api/security/check", map[string]any{"servers": []int64{99999}}, 404)
	tok := b.must("POST", "/api/tokens", map[string]any{"name": "t", "scope": "full", "days": 1}, 201)["token"].(string)
	if code, _, _ := h.bearer(tok).do("POST", "/api/security/check", map[string]any{}); code != 401 && code != 403 {
		t.Errorf("a token may check servers: %d", code)
	}
}
