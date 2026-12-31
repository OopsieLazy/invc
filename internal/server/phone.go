package server

import (
	_ "embed"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

func (s *Server) phoneManifest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	fmt.Fprint(w, `{"name":"INVC Phone","short_name":"INVC","start_url":"./phone","scope":"./","display":"standalone","background_color":"#000000","theme_color":"#000000","icons":[{"src":"./icons/icon-192.png","sizes":"192x192","type":"image/png"},{"src":"./icons/icon-512.png","sizes":"512x512","type":"image/png"}]}`)
}

func (s *Server) phoneServiceWorker(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	fmt.Fprint(w, `const CACHE='invc-phone-v3';
const SHELL=['./phone','./manifest.webmanifest','./icons/icon-192.png','./icons/icon-512.png'];
self.addEventListener('install',e=>{self.skipWaiting();e.waitUntil(caches.open(CACHE).then(c=>c.addAll(SHELL)));});
self.addEventListener('activate',e=>{e.waitUntil(caches.keys().then(ks=>Promise.all(ks.filter(k=>k!==CACHE).map(k=>caches.delete(k)))).then(()=>self.clients.claim()));});
self.addEventListener('push',e=>{
  let title='INVC reminder',body='A reminder is due — tap to open INVC';
  try{ if(e.data){ const d=e.data.json(); if(d.title)title=d.title; if(d.body)body=d.body; } }catch(_){}
  e.waitUntil(self.registration.showNotification(title,{body,icon:'./icons/icon-192.png',badge:'./icons/icon-192.png',tag:'invc-reminders',renotify:false}));
});
self.addEventListener('notificationclick',e=>{e.notification.close();e.waitUntil(clients.matchAll({type:'window',includeUncontrolled:true}).then(cs=>{for(const c of cs){if(c.url.includes('/phone')){return c.focus();}}return clients.openWindow('./phone');}));});
self.addEventListener('fetch',e=>{
  const u=new URL(e.request.url);
  if(e.request.method!=='GET'||u.pathname.includes('/api/')) return;
  e.respondWith(fetch(e.request).then(r=>{const copy=r.clone();caches.open(CACHE).then(c=>c.put(e.request,copy));return r;}).catch(()=>caches.match(e.request)));
});`)
}

//go:embed icon-192.png
var phoneIcon192 []byte

//go:embed icon-512.png
var phoneIcon512 []byte

func (s *Server) phoneIcon(size int) http.HandlerFunc {
	data := phoneIcon192
	if size == 512 {
		data = phoneIcon512
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(data)
	}
}

// routeSourceIP returns the local IPv4 address the kernel would use to send
// UDP packets to target. A connected UDP socket only consults the routing table
// and sends nothing; it needs no netlink socket, so it still works inside
// systemd units whose RestrictAddressFamilies omits AF_NETLINK.
func routeSourceIP(target string) string {
	c, err := net.Dial("udp4", target)
	if err != nil {
		return ""
	}
	defer c.Close()
	if a, ok := c.LocalAddr().(*net.UDPAddr); ok && a.IP != nil {
		if ip4 := a.IP.To4(); ip4 != nil {
			return ip4.String()
		}
	}
	return ""
}

// PhoneReachableURLs lists the LAN/Wi-Fi and Tailscale IPv4 addresses a phone
// can use to reach this station, with the matching page URL (Tailscale first).
// net.Interfaces() on Linux borrows an AF_NETLINK socket; when a restricted
// service unit blocks that, enumeration comes back empty and the phone panel
// would hide its QR code. Routing-table probes provide a fallback address, and
// a missing Tailscale entry is probed even if LAN enumeration succeeded.
func PhoneReachableURLs(port int, basePath, scheme, path string) []PhoneURL {
	seen := map[string]bool{}
	var out []PhoneURL
	add := func(label, ip string) {
		if ip == "" || seen[ip] {
			return
		}
		seen[ip] = true
		out = append(out, PhoneURL{Label: label, URL: scheme + "://" + net.JoinHostPort(ip, strconv.Itoa(port)) + basePath + path})
	}
	hasLabel := func(label string) bool {
		for _, u := range out {
			if u.Label == label {
				return true
			}
		}
		return false
	}
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipn.IP.To4()
			if ip4 == nil {
				continue
			}
			ip := ip4.String()
			if strings.HasPrefix(ip, "100.") {
				add("Tailscale", ip)
			} else if ipn.IP.IsPrivate() {
				add("Wi-Fi / LAN", ip)
			}
		}
	}
	if !hasLabel("Tailscale") {
		if ip := routeSourceIP("100.100.100.100:41641"); strings.HasPrefix(ip, "100.") {
			add("Tailscale", ip)
		}
	}
	if !hasLabel("Wi-Fi / LAN") {
		if ip := routeSourceIP("8.8.8.8:53"); ip != "" {
			if parsed := net.ParseIP(ip); parsed != nil && parsed.IsPrivate() {
				add("Wi-Fi / LAN", ip)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Label != out[j].Label {
			return out[i].Label == "Tailscale"
		}
		return out[i].URL < out[j].URL
	})
	return out
}

// phoneInfo returns phone-reachable URLs for the station's `phone` command.
// The access token is intentionally never included (enter it once on the phone).
func (s *Server) phoneInfo(w http.ResponseWriter, r *http.Request) {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	_, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		port = "8139"
	}
	portNum, err := strconv.Atoi(port)
	if err != nil {
		portNum = 8139
		port = "8139"
	}
	targets := PhoneReachableURLs(portNum, s.BasePath, scheme, "/phone")
	targets = append(targets, PhoneURL{Label: "localhost", URL: scheme + "://" + net.JoinHostPort("127.0.0.1", port) + s.BasePath + "/phone"})
	writeJSON(w, http.StatusOK, map[string]any{
		"urls": targets, "tls": scheme == "https",
		"manifest": s.BasePath + "/manifest.webmanifest",
	})
}

func (s *Server) phoneQRSVG(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.URL.Query().Get("url"))
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(raw) > 106 {
		writeErr(w, http.StatusBadRequest, errors.New("url must be an http(s) URL up to 106 bytes"))
		return
	}
	svg := qrEncodeSVG(raw)
	if svg == "" {
		writeErr(w, http.StatusBadRequest, errors.New("url is too long for the local QR encoder"))
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, svg)
}

// phonePage serves the same embedded command terminal as /app, with PWA head
// tags and a phone-mode marker (detected client-side from the /phone path). The
// page is a vertical mini version of the station UI: departments, prompt, live
// search, slash palette and every server-side CLI command; phone-only features
// (passphrase gate, QR, reminders/push) live in the shared template behind
// PHONE_MODE checks.
func (s *Server) phonePage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	page := strings.Replace(appHTML,
		`<link rel="icon" href="./icons/icon-192.png">
<title>INVC</title>`,
		`<meta name="theme-color" content="#000000">
<meta name="apple-mobile-web-app-capable" content="yes">
<meta name="apple-mobile-web-app-status-bar-style" content="black">
<meta name="apple-mobile-web-app-title" content="INVC">
<meta name="application-name" content="INVC Phone">
<link rel="apple-touch-icon" href="./icons/icon-192.png">
<link rel="manifest" href="./manifest.webmanifest">
<link rel="icon" href="./icons/icon-192.png">
<title>INVC Phone</title>`, 1)
	// Do not open the on-screen keyboard before the phone gate has been passed.
	page = strings.Replace(page, " autofocus", "", 1)
	fmt.Fprint(w, page)
}
