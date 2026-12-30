package app

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/herdr"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

// rcAllRemote is the herdr-remote side of a test with two computers,
// the other one's tunnel ready.
type rcAllRemote struct {
	hosts []herdr.RemoteHost
	state string
}

func (f rcAllRemote) Info() (string, bool, []herdr.RemoteHost, error) {
	return "tok", true, f.hosts, nil
}
func (f rcAllRemote) Status(id string) (herdr.TunnelStatus, error) {
	st := f.state
	if st == "" {
		st = herdr.TunnelReady
	}
	return herdr.TunnelStatus{State: st, Route: "direct"}, nil
}
func (rcAllRemote) Connect(string) error   { return nil }
func (rcAllRemote) Reconnect(string) error { return nil }

// rcAllAppTest is a window with two computers: this one and "studio"
// (Studio), whose chat is k. The prefs go to a temp folder.
func rcAllAppTest(t *testing.T) (*App, *App, *ui.Tester) {
	t.Helper()
	dir, _ := os.MkdirTemp("", "rcall")
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(dir, "prefs.json"))
	prev := i18n.Language()
	i18n.SetLanguage("en")
	t.Cleanup(func() { i18n.SetLanguage(prev) })

	r := New()
	r.post = func(fn func()) { fn() }
	r.rawConnectTestState()
	r.rc.loaded = true
	k := r.rcAllKidTest("studio")
	r.rc.kids = map[string]*App{"studio": k}
	r.hds.reg = herdr.NewRegistry("http://127.0.0.1:1", rcAllRemote{hosts: []herdr.RemoteHost{{ID: "studio", Label: "Studio"}}}, hdsPrefs{})
	r.hds.reg.Refresh()
	r.hds.reg.TakeStatus("studio", herdr.TunnelStatus{State: herdr.TunnelReady, Route: "direct"})
	r.hds.watched = map[string]bool{}
	t.Cleanup(r.hds.reg.Close)
	r.sidebarShown = true
	r.sidebarMode = "project"
	tt := ui.NewTester(r.View, 1280, 820)
	return r, k, tt
}

// rawConnectTestState gives a an empty local chat that is up.
func (a *App) rawConnectTestState() {
	a.connected, a.threadsReady = true, true
}

// rcAllKidTest is a remote chat of host that is connected with its
// threads, as one that was the one shown would be.
func (r *App) rcAllKidTest(host string) *App {
	k := New()
	k.rc.parent, k.rc.host = r, host
	k.post = r.post
	k.connected, k.threadsReady = true, true
	k.sidebarShown = true
	return k
}

func rcAllThread(id, title, wsID, at string) api.Thread {
	t := api.Thread{ID: id, Title: title, UpdatedAt: at}
	if wsID != "" {
		t.WorkspaceID = &wsID
	}
	return t
}

func rcAllFrame(tt *ui.Tester) {
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
}

// All computers picks no computer: this computer's chat stays front,
// the picker remembers it, and Herdr stays on the computer it shows.
func TestRcAllPickKeepsThisComputerAndHerdr(t *testing.T) {
	r, k, _ := rcAllAppTest(t)
	k.connected, k.threadsReady = true, true
	r.hds.reg.Select("studio")
	r.rcSelect(rcAllHosts)
	if r.rc.sel != rcAllHosts || r.rcFront() != r || r.rc.pending != "" {
		t.Fatalf("All computers: sel=%q front=%v pending=%q", r.rc.sel, r.rcFront() == k, r.rc.pending)
	}
	if got := r.hds.reg.State().Selected; got != "studio" {
		t.Fatalf("Herdr moved to %q", got)
	}
	var pref string
	artPrefGet(rcSelectedKey, &pref)
	if pref != rcAllHosts {
		t.Fatalf("remembered pick = %q", pref)
	}
	r.rcSync()
	if r.rc.sel != rcAllHosts || r.rc.pending != "" {
		t.Fatalf("after a frame: sel=%q pending=%q", r.rc.sel, r.rc.pending)
	}
	// Picking one computer leaves All computers.
	r.rcSelect("studio")
	if r.rc.sel != "studio" || r.rcFront() != k {
		t.Fatalf("pick of Studio: sel=%q", r.rc.sel)
	}
	if got := r.hds.reg.State().Selected; got != "studio" {
		t.Fatalf("Herdr = %q", got)
	}
}

// The computer picker offers All computers when there is another
// computer; picking it turns the Alma side to All computers. With one
// computer the picker keeps to it.
func TestRcAllPickerEntry(t *testing.T) {
	r, k, tt := rcAllAppTest(t)
	now := time.Now().UTC().Format(time.RFC3339)
	r.threads = []api.Thread{rcAllThread("lt1", "Local alpha", "p-local", now)}
	r.sb.workspaces = []api.Workspace{{ID: "p-local", Name: "Notes", Path: "/tmp/notes"}}
	k.threads = []api.Thread{rcAllThread("rt1", "Remote alpha", "p-tools", now)}
	k.sb.workspaces = []api.Workspace{{ID: "p-tools", Name: "tools", Path: "/home/cube/tools"}}
	rcAllFrame(tt)
	if tt.HasText("All computers") {
		t.Fatalf("All computers shown on this computer's chat: %v", tt.Texts())
	}
	bar, ok := tt.Find("This Mac")
	if !ok {
		t.Fatalf("no computer picker: %v", tt.Texts())
	}
	tt.ClickAt(bar.X+bar.W/2, bar.Y+bar.H/2)
	rcAllFrame(tt)
	if tt.HasText("2.100") || !tt.HasText("Studio") {
		t.Fatalf("the picker lists the computers wrong: %v", tt.Texts())
	}
	for i := 0; i < 30; i++ { // the popover's entrance
		tt.Advance(16 * time.Millisecond)
	}
	rcAllShot(t, tt, "rc-all-picker-menu")
	all, ok := tt.Find("All computers")
	if !ok {
		t.Fatalf("the picker has no All computers: %v", tt.Texts())
	}
	tt.ClickAt(all.X+all.W/2, all.Y+all.H/2)
	rcAllFrame(tt)
	if r.rc.sel != rcAllHosts {
		t.Fatalf("picker's All computers: sel=%q", r.rc.sel)
	}
	for _, want := range []string{"This Mac", "Notes", "Local alpha", "Studio", "tools", "Remote alpha"} {
		if !tt.HasText(want) {
			t.Fatalf("All computers from the picker is missing %q: %v", want, tt.Texts())
		}
	}
}

// With one computer the picker lists no All computers.
func TestRcAllPickerHasNoneWithOneComputer(t *testing.T) {
	dir, _ := os.MkdirTemp("", "rcallone2")
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(dir, "prefs.json"))
	prev := i18n.Language()
	i18n.SetLanguage("en")
	t.Cleanup(func() { i18n.SetLanguage(prev) })
	r := New()
	r.post = func(fn func()) { fn() }
	r.connected, r.threadsReady = true, true
	r.hds.reg = herdr.NewRegistry("http://127.0.0.1:1", rcAllRemote{}, hdsPrefs{})
	r.hds.reg.Refresh()
	r.hds.watched = map[string]bool{}
	t.Cleanup(r.hds.reg.Close)
	r.sidebarShown = true
	tt := ui.NewTester(r.View, 1280, 820)
	rcAllFrame(tt)
	bar, ok := tt.Find("This Mac")
	if !ok {
		t.Fatalf("no computer picker: %v", tt.Texts())
	}
	tt.ClickAt(bar.X+bar.W/2, bar.Y+bar.H/2)
	rcAllFrame(tt)
	if tt.HasText("All computers") {
		t.Fatalf("one computer offered All computers: %v", tt.Texts())
	}
	// And All computers remembered from before falls back to this one.
	r.rc.sel = rcAllHosts
	r.rcSync()
	if r.rc.sel != "" {
		t.Fatalf("All computers kept with one computer: %q", r.rc.sel)
	}
}

// With only this computer left, All computers is this computer again.
func TestRcAllLeavesWithOneComputer(t *testing.T) {
	dir, _ := os.MkdirTemp("", "rcallone")
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(dir, "prefs.json"))
	r := New()
	r.post = func(fn func()) { fn() }
	r.connected, r.threadsReady = true, true
	r.hds.reg = herdr.NewRegistry("http://127.0.0.1:1", rcAllRemote{}, hdsPrefs{})
	r.hds.reg.Refresh()
	t.Cleanup(r.hds.reg.Close)
	r.rc.sel = rcAllHosts
	r.rcSync()
	if r.rc.sel != "" {
		t.Fatalf("All computers stayed with one computer: %q", r.rc.sel)
	}
}

// A chat picked in All computers opens on its own computer: a loaded one
// at once, one still loading as soon as its chat is ready; this
// computer's opens here.
func TestRcAllOpenChatOnItsComputer(t *testing.T) {
	r, k, _ := rcAllAppTest(t)
	r.threads = []api.Thread{rcAllThread("lt1", "Local one", "", time.Now().UTC().Format(time.RFC3339))}
	k.threads = []api.Thread{
		rcAllThread("rt1", "Remote one", "", time.Now().UTC().Format(time.RFC3339)),
		rcAllThread("rt2", "Remote two", "", time.Now().UTC().Format(time.RFC3339)),
	}
	r.rcSelect(rcAllHosts)

	// Loaded: switches at once and opens the chat there.
	r.rcAllOpen("studio", "rt1")
	if r.rc.sel != "studio" || r.rcFront() != k || k.current != "rt1" {
		t.Fatalf("loaded pick: sel=%q kid=%v kid.current=%q", r.rc.sel, r.rcFront() == k, k.current)
	}
	if r.current == "rt1" {
		t.Fatal("the chat opened on this computer too")
	}

	// Still loading: All computers waits, then commits and opens it.
	r.rcSelect(rcAllHosts)
	k.connected, k.threadsReady = false, false
	r.rcAllOpen("studio", "rt2")
	if r.rc.sel != rcAllHosts || r.rc.pending != "studio" || k.current != "rt1" {
		t.Fatalf("loading pick: sel=%q pending=%q kid.current=%q", r.rc.sel, r.rc.pending, k.current)
	}
	k.connected, k.threadsReady = true, true
	r.rcSync()
	if r.rc.sel != "studio" || k.current != "rt2" {
		t.Fatalf("after loading: sel=%q kid.current=%q", r.rc.sel, k.current)
	}

	// This computer's: back here and its chat opens here.
	r.rcSelect(rcAllHosts)
	r.rcAllOpen(herdr.LocalHostID, "lt1")
	if r.rc.sel != "" || r.rcFront() != r || r.current != "lt1" {
		t.Fatalf("local pick: sel=%q current=%q", r.rc.sel, r.current)
	}
	if k.current != "rt2" {
		t.Fatalf("the remote chat moved: %q", k.current)
	}
}

// A loaded computer picked from the menu (not from a chat row) clears no
// chat: it shows its own current one.
func TestRcAllLeavingByMenuClearsThePendingChat(t *testing.T) {
	r, k, _ := rcAllAppTest(t)
	k.threads = []api.Thread{rcAllThread("rt1", "Remote one", "", time.Now().UTC().Format(time.RFC3339))}
	r.rcSelect(rcAllHosts)
	k.connected, k.threadsReady = false, false
	r.rcAllOpen("studio", "rt1")
	if r.rc.pending != "studio" {
		t.Fatalf("pending=%q", r.rc.pending)
	}
	r.rcSelect("") // the menu's This Mac
	k.connected, k.threadsReady = true, true
	r.rcSync()
	if r.rc.sel != "" || k.current != "" {
		t.Fatalf("the old row opened a chat: sel=%q kid.current=%q", r.rc.sel, k.current)
	}
}

// The unread count of All computers is every computer's, for the picker
// line and the Alma tab.
func TestRcAllUnreadTotal(t *testing.T) {
	r, k, _ := rcAllAppTest(t)
	r.threads = []api.Thread{rcAllThread("lt1", "Local one", "", time.Now().UTC().Format(time.RFC3339))}
	k.threads = []api.Thread{rcAllThread("rt1", "Remote one", "", time.Now().UTC().Format(time.RFC3339))}
	r.unread["lt1"] = true
	k.unread["rt1"] = true
	if got := r.rcUnread(rcAllHosts); got != 2 {
		t.Fatalf("All computers unread = %d, want 2", got)
	}
	if r.rcUnread(herdr.LocalHostID) != 1 || r.rcUnread("studio") != 1 {
		t.Fatalf("per computer: local %d studio %d", r.rcUnread(herdr.LocalHostID), r.rcUnread("studio"))
	}
	if got := r.rcUnread(rcAllHosts); got != r.rcUnread(herdr.LocalHostID)+r.rcUnread("studio") {
		t.Fatalf("total %d != sum", got)
	}
}

// rcAllShot saves the tester's screen when ALMA_E2E_SHOTS names a folder.
func rcAllShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("ALMA_E2E_SHOTS")
	if dir == "" {
		return
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, tt.Image()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// All computers draws a section per computer, its projects inside each,
// this computer first; a project with no chats is left out; a chat row
// opens its chat on its own computer; a computer folds; pinned chats
// from both computers sit in one Pinned section on top.
func TestRcAllSidebarGroupsAndOpens(t *testing.T) {
	r, k, tt := rcAllAppTest(t)
	now := time.Now().UTC().Format(time.RFC3339)
	r.threads = []api.Thread{
		rcAllThread("lt1", "Local alpha", "p-local", now),
		rcAllThread("lt2", "Local beta", "p-local", now),
	}
	r.sb.workspaces = []api.Workspace{
		{ID: "p-local", Name: "Notes", Path: "/tmp/notes"},
		{ID: "p-empty", Name: "Quiet local", Path: "/tmp/quiet"},
	}
	k.threads = []api.Thread{
		rcAllThread("rt1", "Remote alpha", "p-tools", now),
		rcAllThread("rt2", "Remote beta", "p-tools", now),
	}
	k.sb.workspaces = []api.Workspace{
		{ID: "p-tools", Name: "tools", Path: "/home/cube/tools"},
		{ID: "p-empty2", Name: "Quiet remote", Path: "/home/cube/quiet"},
	}
	r.rcSelect(rcAllHosts)
	r.sbTouch()
	k.sbTouch()
	rcAllFrame(tt)

	for _, want := range []string{"All computers", "This Mac", "Studio", "Notes", "tools", "Local alpha", "Remote alpha", "Local beta", "Remote beta"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q on screen: %v", want, tt.Texts())
		}
	}
	for _, not := range []string{"Quiet local", "Quiet remote"} { // projects with no chats: out of the combined list
		if tt.HasText(not) {
			t.Fatalf("empty project %q listed in All computers", not)
		}
	}
	y := func(s string) float32 {
		f, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q on screen", s)
		}
		return f.Y
	}
	if !(y("This Mac") < y("Notes") && y("Notes") < y("Local alpha") && y("Local alpha") < y("Studio") &&
		y("Studio") < y("tools") && y("tools") < y("Remote alpha")) {
		t.Fatalf("sections out of order: This Mac %.1f Notes %.1f Local %.1f Studio %.1f tools %.1f Remote %.1f",
			y("This Mac"), y("Notes"), y("Local alpha"), y("Studio"), y("tools"), y("Remote alpha"))
	}
	rcAllShot(t, tt, "rc-all-computers")

	// A chat under Studio opens on Studio.
	f, _ := tt.Find("Remote alpha")
	tt.ClickAt(f.X+f.W/2, f.Y+f.H/2)
	rcAllFrame(tt)
	if r.rc.sel != "studio" || k.current != "rt1" {
		t.Fatalf("click on Remote alpha: sel=%q kid.current=%q", r.rc.sel, k.current)
	}
	rcAllShot(t, tt, "rc-all-opened-studio")

	// Back to All computers; a chat of this computer's opens here.
	r.rcSelect(rcAllHosts)
	rcAllFrame(tt)
	f, ok := tt.Find("Local alpha")
	if !ok {
		t.Fatalf("All computers not back after picking Studio: %v", tt.Texts())
	}
	tt.ClickAt(f.X+f.W/2, f.Y+f.H/2)
	rcAllFrame(tt)
	if r.rc.sel != "" || r.current != "lt1" {
		t.Fatalf("click on Local alpha: sel=%q current=%q", r.rc.sel, r.current)
	}

	// A computer's header folds its projects away.
	r.rcSelect(rcAllHosts)
	rcAllFrame(tt)
	h, ok := tt.Find("Studio")
	if !ok {
		t.Fatalf("no Studio header: %v", tt.Texts())
	}
	tt.ClickAt(h.X+h.W/2, h.Y+h.H/2)
	rcAllFrame(tt)
	if tt.HasText("Remote alpha") || tt.HasText("tools") {
		t.Fatalf("Studio still open after folding: %v", tt.Texts())
	}
	if !tt.HasText("Local alpha") {
		t.Fatal("folding Studio hid this computer's chats")
	}
	h, _ = tt.Find("Studio")
	tt.ClickAt(h.X+h.W/2, h.Y+h.H/2)
	rcAllFrame(tt)
	if !tt.HasText("Remote alpha") {
		t.Fatal("Studio stayed folded")
	}

	// Pinned on both computers: one Pinned section above them, each row
	// opening on its own computer.
	slot := 1
	r.threads[0].SidebarPinSlot = &slot
	k.threads[0].SidebarPinSlot = &slot
	r.sbTouch()
	k.sbTouch()
	rcAllFrame(tt)
	pn, ok := tt.Find("Pinned")
	if !ok {
		t.Fatalf("no Pinned section: %v", tt.Texts())
	}
	// This Mac's header itself (not the pinned row's tag, which reads the
	// same): the left column's text.
	macY := float32(1e9)
	for _, f := range tt.FindAll("This Mac") {
		if f.X < 120 && f.Y < macY {
			macY = f.Y
		}
	}
	if pn.Y > macY {
		t.Fatalf("Pinned %.1f is not above This Mac's header %.1f", pn.Y, macY)
	}
	// A row shows as its label and its text: two finds each, so 4 in the
	// sidebar is two rows, one under its project and one in Pinned. (The
	// window's title is the open chat's and is no row.)
	side := func(s string) []ui.Rect {
		var out []ui.Rect
		for _, f := range tt.FindAll(s) {
			if f.X < 400 {
				out = append(out, f)
			}
		}
		return out
	}
	if got := len(side("Local alpha")); got != 4 {
		t.Fatalf("Local alpha finds = %d, want 4 (project row and pinned row)", got)
	}
	if got := len(side("Remote alpha")); got != 4 {
		t.Fatalf("Remote alpha finds = %d, want 4 (project row and pinned row)", got)
	}
	rcAllShot(t, tt, "rc-all-computers-pinned")
	// The pinned row of Studio is the one in Pinned, above This Mac.
	rows := side("Remote alpha")
	top := rows[0]
	for _, f := range rows[1:] {
		if f.Y < top.Y {
			top = f
		}
	}
	if top.Y > macY {
		t.Fatalf("pinned Remote alpha at %.1f, not above This Mac's header %.1f", top.Y, macY)
	}
	tt.ClickAt(top.X+top.W/2, top.Y+top.H/2)
	rcAllFrame(tt)
	if r.rc.sel != "studio" || k.current != "rt1" {
		t.Fatalf("pinned row of Studio: sel=%q kid.current=%q", r.rc.sel, k.current)
	}
}
