package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/backpack/backpack/internal/manage"
	"github.com/backpack/backpack/internal/manage/tunnelspec"
	"github.com/backpack/backpack/internal/node"
)

// Tunnel management endpoints.
//
// The panel used to be able only to watch: tunnels were created, edited and
// restarted from the CLI menu over SSH, and the dashboard said "monitoring
// only" out loud. Everything here is that menu, reachable from the browser —
// the setup wizard, the edit screen and the four service actions.
//
// Nothing new is decided in this file. Each handler validates that the request
// is well-formed and hands it to the same manage function the CLI calls, so
// there is one definition of what a tunnel is and one place where it is
// written. All of it sits behind requireAuth: the read-only remote token can
// watch a tunnel, never change one.

// maxTunnelBody caps a setup or edit request. A filled form is a couple of
// kilobytes; anything near this is a mistake or an attack.
const maxTunnelBody = 64 << 10

// decodeJSON reads a JSON request body into v, with a size cap.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxTunnelBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// handleTunnelOptions serves the menus the setup form is built from: the
// transport families with their variants, the performance presets, and the
// menus the advanced drawers need — the spoof carrier's packet profiles, the
// packet carrier's flag cycles and this machine's network interfaces. They come
// from manage rather than being written into the page, so a transport added to
// the CLI appears in the panel without touching the HTML.
func (s *server) handleTunnelOptions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"families":      manage.TransportFamilies(),
		"presets":       manage.Presets(),
		"spoofProfiles": manage.SpoofProfiles(),
		"pckFlags":      manage.PckFlagCycles(),
		"interfaces":    manage.RoutableInterfaces(),
		// The stream transports' encryption: every mode, and which
		// transport carries which.
		"encryptionChoices": manage.EncryptionChoices(),
		"encryption":        manage.EncryptionByTransport(),
		// Speed: every mode, and the transports that carry stripe.
		"speedChoices": manage.SpeedChoices(),
		"speed":        manage.StripeTransports(),
	})
}

// handleTunnelSuggest answers the two "roll one for me" buttons: a fresh
// 64-character token, and a free four-digit port.
func (s *server) handleTunnelSuggest(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("what") {
	case "token":
		writeJSON(w, map[string]any{"token": manage.NewToken()})
	case "port":
		p := manage.SuggestPort()
		if p == 0 {
			http.Error(w, "could not find a free port to suggest", http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, map[string]any{"port": p})
	default:
		http.Error(w, "ask for token or port", http.StatusBadRequest)
	}
}

// handleTunnelDefaults returns the advanced settings a preset produces for a
// given role and transport — what the Fine Tune drawer shows before anything is
// edited, and what it snaps back to when the preset changes.
func (s *server) handleTunnelDefaults(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	writeJSON(w, manage.PresetTune(q.Get("preset"), q.Get("role"), q.Get("transport")))
}

// handleTunnelCreate builds a tunnel from the setup form.
//
// A tunnel that is created but does not come up is reported as such rather than
// as a failure: the config is on disk either way, and the usual cause — a port
// already in use — is something the operator fixes by editing the tunnel, not
// by creating it again.
func (s *server) handleTunnelCreate(w http.ResponseWriter, r *http.Request) {
	// The HTTPS transports name the address Kharej dials in their private
	// certificate: the one this panel was reached on, as the setup link uses.
	create := func(n manage.NewTunnel) (string, bool, error) {
		n.Host = panelHost(r)
		return manage.CreateTunnel(n)
	}
	serveCreate(w, r, create, func(n manage.NewTunnel) string { return n.Name })
}

// handleTunnelSettings serves one tunnel's editable settings, for filling the
// Edit form.
func (s *server) handleTunnelSettings(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		http.Error(w, "missing name", http.StatusBadRequest)
		return
	}
	// A direct tunnel keeps its settings in its own table, and TunnelSettingsOf
	// reads [server] and [client] — so sending one there came back as "not a
	// client tunnel" and the Edit button did nothing at all.
	if t, ok := manage.Find(name); ok && (manage.IsDirectKind(t) || manage.IsNativeKind(t)) {
		set, err := manage.DirectSettingsOf(name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeJSON(w, map[string]any{"kind": "direct", "direct": set})
		return
	}

	set, err := manage.TunnelSettingsOf(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	// The source IP and interface belong to the Kharej/client side. When this
	// form is opened on the paired Iran/server side, read those answers from the
	// node so the operator can edit them without logging into that machine.
	if local, ok := manage.Find(name); ok && local.Role == "server" {
		if pair, paired := manage.PairFor(name); paired {
			if hub := s.nodes.Runner(); hub != nil {
				if remote := peerConnOnNode(hub, pair.Node, pair.PeerName); remote != nil {
					set.Conn = *remote
					set.ConnRemote = true
				}
			}
		}
	}
	writeJSON(w, set)
}

// tunnelEditRequest is the Edit form: which tunnel, and what to change.
type tunnelEditRequest struct {
	Name string `json:"name"`
	manage.TunnelEdit

	// Direct carries the direct form's own fields. Separate from the embedded
	// reverse edit rather than merged into it, because the two share almost no
	// keys and a merged struct would let a reverse form silently set a
	// layer-3-only value.
	Direct manage.DirectEdit `json:"direct"`

	// Review asks what the edit would change instead of making it. Nothing is
	// written and nothing restarts; the answer is the list the menu's Review
	// Changes shows, credentials hidden.
	Review bool `json:"review"`
}

// handleTunnelEdit applies the Edit form. Every change lands in one write and
// one restart, and a tunnel that will not come up on the new settings is put
// back on the old ones — the same guarantee the CLI's edit screen gives.
func (s *server) handleTunnelEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req tunnelEditRequest
	if err := decodeJSON(w, r, &req); err != nil {
		http.Error(w, "could not read the form: "+err.Error(), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		http.Error(w, "missing name", http.StatusBadRequest)
		return
	}
	if req.Review {
		var (
			changes []tunnelspec.Change
			err     error
		)
		if t, ok := manage.Find(req.Name); ok && (manage.IsDirectKind(t) || manage.IsNativeKind(t)) {
			changes, err = manage.ReviewDirectEdit(req.Name, req.Direct)
		} else {
			changes, err = manage.ReviewTunnelEdit(req.Name, req.TunnelEdit)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if changes == nil {
			changes = []tunnelspec.Change{}
		}
		writeJSON(w, map[string]any{"changes": changes})
		return
	}
	if t, ok := manage.Find(req.Name); ok && (manage.IsDirectKind(t) || manage.IsNativeKind(t)) {
		if err := manage.EditDirectSettings(req.Name, req.Direct); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, s.afterEdit(req.Name, r))
		return
	}
	if err := manage.EditTunnelSettings(req.Name, req.TunnelEdit); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// On the Iran/server side, Conn is filled with the paired Kharej's
	// current values by handleTunnelSettings. Carry it across only for a server
	// end; a client-side edit must preserve the far server's independent values.
	var peerConn *manage.ConnTune
	if req.Conn != nil {
		if local, ok := manage.Find(req.Name); ok && local.Role == "server" {
			peerConn = req.Conn
		}
	}
	writeJSON(w, s.afterEditWithConn(req.Name, peerConn, r))
}

// alsoOnNode drives the same service on the other server.
//
// A tunnel is one tunnel in two places and its state is one state. Stopping
// only this end does not stop the tunnel: it leaves the other half dialling
// something that will never answer, retrying on its timer for as long as
// somebody leaves it that way. Starting only this end cannot bring it up at
// all. So the card's buttons reach across, exactly as its Edit does.
//
// Delete is still not carried by this. It reaches across only when it was asked
// to, as its own question with its own answer — see the delete branch above. A
// delete here has never implied one there, and the difference between the two
// is that this one has no undo.
func (s *server) alsoOnNode(name, action string) map[string]any {
	out := map[string]any{"status": "ok"}
	op := map[string]string{
		"start": node.OpStart, "stop": node.OpStop, "restart": node.OpRestart,
	}[action]
	if op == "" {
		return out
	}
	pair, paired := manage.PairFor(name)
	if !paired {
		return out
	}
	out["node"] = pair.Node

	hub := s.nodes.Runner()
	if hub == nil || !hub.IsOnline(pair.Node) {
		out["status"] = "partial"
		out["peerError"] = pair.Node + " could not be reached, so its end was not " + action + "ed"
		out["peerHint"] = "This end is " + action + "ed. Do it again once that server is back."
		return out
	}
	peer := pair.PeerName
	if peer == "" {
		peer = name // an older pairing, before the far end's name was recorded
	}
	if err := hub.Call(pair.Node, op, node.NameRequest{Name: peer}, nil); err != nil {
		out["status"] = "partial"
		out["peerError"] = err.Error()
		out["peerHint"] = "This end is " + action + "ed and " + pair.Node + "'s is not."
		return out
	}
	out["peer"] = map[string]any{"name": peer, "done": true}

	// A tunnel stopped on purpose is not a tunnel that has drifted. Without
	// this the drift report would name every deliberately-stopped far end for
	// ever, which is how a report becomes something nobody opens.
	if s.want != nil && action != "restart" {
		_ = s.want.SetRunning(pair.Node, peer, action == "start")
	}
	return out
}

// afterEdit carries a change through to the tunnel's other end, when that end
// is on a managed server.
//
// A tunnel built across a node is one tunnel in two places, and half the values
// on this form are ones both ends have to agree on — the port, the transport,
// the MTU. Changing them here and not there does not produce a slower tunnel;
// it produces one that stops carrying traffic, with both machines reporting
// themselves as running. So the far end is rewritten from this one's finished
// configuration, by the same path that created it.
//
// The reply describes what actually happened rather than reporting success for
// the half that worked. Nothing is rolled back here: this end's change is
// legitimate, the node applies its own rollback if the new configuration will
// not start there, and an operator told exactly which end is behind can fix it.
func (s *server) afterEdit(name string, r *http.Request) map[string]any {
	return s.afterEditWithConn(name, nil, r)
}

func (s *server) afterEditWithConn(name string, peerConn *manage.ConnTune, r *http.Request) map[string]any {
	out := map[string]any{"status": "ok"}
	nodeName, ok := manage.NodeFor(name)
	if !ok {
		return out
	}
	out["node"] = nodeName

	hub := s.nodes.Runner()
	if hub == nil {
		out["status"] = "partial"
		out["peerError"] = "managed servers are turned off, so " + nodeName + " could not be updated"
		out["peerHint"] = "This end changed. Turn the listener back on and save again to move " +
			nodeName + " with it."
		return out
	}
	// nil: an edit rewrites the far end from this one's configuration, and the
	// far end's own connectivity is not in it. Sending an empty drawer would
	// clear the proxy or the interface that was set when it was created, so the
	// push reads the far end's current ones back off the node instead.
	if _, err := s.pushPeerEnd(hub, nodeName, name, peerConn, r); err != nil {
		out["status"] = "partial"
		out["peerError"] = err.Error()
		out["peerHint"] = "This end changed and " + nodeName + " did not. " +
			"Save again once it is back."
		return out
	}
	out["peer"] = map[string]any{"updated": true}
	return out
}

// handleTunnelAction runs one of the four service actions on a tunnel, or
// restarts every tunnel at once.
func (s *server) handleTunnelAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.ParseForm()
	action := r.FormValue("action")

	// Restarting everything names no tunnel, so it is answered before the name
	// is required.
	if action == "restartall" {
		ok, failed := manage.RestartAll()
		writeJSON(w, map[string]any{"status": "ok", "restarted": ok, "failed": failed})
		return
	}

	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		http.Error(w, "missing name", http.StatusBadRequest)
		return
	}
	if _, ok := manage.Find(name); !ok {
		http.Error(w, fmt.Sprintf("no such tunnel %q", name), http.StatusNotFound)
		return
	}

	var err error
	switch action {
	case "start":
		err = manage.Start(name)
	case "stop":
		err = manage.Stop(name)
	case "restart":
		err = manage.Restart(name)
	case "delete":
		// Read before the delete, which is what forgets it.
		pair, paired := manage.PairFor(name)
		// The far end is its own question, asked separately, and answered here
		// only if it was answered there. Absent means no — a delete of this end
		// has never implied one of the other, and it still does not.
		alsoFar := paired && r.FormValue("alsoFarEnd") == "1"

		err = manage.Delete(name)
		if err == nil && paired {
			out := map[string]any{"status": "ok", "node": pair.Node}
			switch {
			case !alsoFar:
				out["note"] = "Removed from this server. The other end is still on " +
					pair.Node + " — it was not asked to be removed, so remove it there when you want it gone."
			default:
				peer := pair.PeerName
				if peer == "" {
					peer = name
				}
				hub := s.nodes.Runner()
				if hub == nil || !hub.IsOnline(pair.Node) {
					out["status"] = "partial"
					out["peerError"] = pair.Node + " could not be reached, so its end is still there"
					out["peerHint"] = "Remove " + peer + " on " + pair.Node + " when it is back."
					break
				}
				if derr := hub.Call(pair.Node, node.OpDelete, node.NameRequest{Name: peer}, nil); derr != nil {
					out["status"] = "partial"
					out["peerError"] = "this end is gone; " + pair.Node + " refused: " + derr.Error()
					out["peerHint"] = "Remove " + peer + " on " + pair.Node + " by hand."
					break
				}
				// Deleted on purpose, so it is no longer expected. A record
				// left behind here would report a tunnel the operator
				// themselves removed as missing.
				if s.want != nil {
					_ = s.want.Forget(pair.Node, peer)
				}
				out["note"] = "Removed from both servers."
			}
			writeJSON(w, out)
			return
		}
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, s.alsoOnNode(name, action))
}

// The direct-tunnel half of the panel's setup form.
//
// Separate handlers from the reverse ones, on the same terms as everything else
// in the direct work: the reverse create path is in production, and there is no
// version of "add a branch to it" that cannot break it.

// handleDirectOptions serves the lists the direct form is built from — the
// carriers and the tuning presets — so the panel and the CLI wizard cannot
// drift into offering different things.
func (s *server) handleDirectOptions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		// AmneziaWG and the kernel tunnels sit in the same grid: they are
		// direct tunnels too, with their own fields.
		"carriers": append(manage.PanelDirectCarriers(), manage.NativeCarriers()...),
		"presets":  manage.DirectPresets(),
		// The forged-source carrier's packet profiles, so the form offers the
		// same list the CLI does rather than a copy that drifts.
		"spoofProfiles": manage.SpoofProfiles(),
		// PCK's KCP speed modes and ciphers, for its fine-tune menus.
		"pckModes":  manage.PckModes(),
		"pckBlocks": manage.PckBlocks(),
	})
}

// handleDirectDefaults fills a blank direct form: a free subnet, a free
// interface, a suggested port, and a token.
//
// The token is offered to the kharej side only. Offering one on both ends means
// somebody accepts the default twice and ends up with two different tokens —
// and a mismatched token is answered with silence by design, so it presents as
// a blocked port rather than as the typo it is. The CLI wizard is asymmetric
// for the same reason; the panel has to be too, or the two disagree about the
// one value that must match.
func (s *server) handleDirectDefaults(w http.ResponseWriter, r *http.Request) {
	side := r.URL.Query().Get("side")
	out := manage.SuggestDirectDefaults(side)
	out["tunnelPort"] = manage.SuggestDirectPort()
	// The Iran side makes the token and hands it over in its code; a kharej
	// set up by hand is given the Iran server's, never a fresh one of its
	// own, or pressing Enter on both ends would leave two different tokens.
	if strings.EqualFold(strings.TrimSpace(side), "kharej") {
		delete(out, "token")
	}
	writeJSON(w, out)
}

// handleDirectCreate builds a direct tunnel from the form.
func (s *server) handleDirectCreate(w http.ResponseWriter, r *http.Request) {
	serveCreate(w, r, manage.CreateDirectTunnel, func(n manage.NewDirectTunnel) string { return n.Name })
}

// serveCreate is a POST that builds a tunnel from a form: decode it, create the
// tunnel, and report the unit and whether it came up.
func serveCreate[F any](w http.ResponseWriter, r *http.Request, create func(F) (string, bool, error), name func(F) string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var form F
	if err := decodeJSON(w, r, &form); err != nil {
		http.Error(w, "could not read the form: "+err.Error(), http.StatusBadRequest)
		return
	}
	service, active, err := create(form)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{
		"status":  "ok",
		"name":    strings.TrimSpace(name(form)),
		"service": service,
		"active":  active,
	})
}
