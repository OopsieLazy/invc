package server

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"net/url"
	"sort"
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
	fmt.Fprint(w, `const CACHE='invc-phone-v2';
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

var phoneIconCache = map[int][]byte{}

func (s *Server) phoneIcon(size int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, ok := phoneIconCache[size]
		if !ok {
			img := image.NewRGBA(image.Rect(0, 0, size, size))
			bg := color.RGBA{0, 0, 0, 255}
			fg := color.RGBA{156, 204, 101, 255}
			light := color.RGBA{242, 242, 242, 255}
			for y := 0; y < size; y++ {
				for x := 0; x < size; x++ {
					img.Set(x, y, bg)
				}
			}
			// simple terminal glyph: prompt chevron + underscore
			p := size / 12
			for i := 0; i < size/3; i++ {
				for k := 0; k < p; k++ {
					img.Set(size/4+i, size/4+i, fg)
					img.Set(size*3/4-i, size/4+i, fg)
				}
			}
			for y := size * 2 / 3; y < size*2/3+p; y++ {
				for x := size / 4; x < size*3/4; x++ {
					img.Set(x, y, light)
				}
			}
			var buf bytes.Buffer
			_ = png.Encode(&buf, img)
			data = buf.Bytes()
			phoneIconCache[size] = data
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(data)
	}
}

// phoneInfo returns phone-reachable URLs for the station's `phone` command.
// The access token is intentionally never included (enter it once on the phone).
func (s *Server) phoneInfo(w http.ResponseWriter, r *http.Request) {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	host := r.Host
	_, port, err := net.SplitHostPort(host)
	if err != nil {
		port = "8139"
	}
	type target struct {
		Label string `json:"label"`
		URL   string `json:"url"`
	}
	seen := map[string]bool{}
	var targets []target
	add := func(label, ip string) {
		if ip == "" || seen[ip] {
			return
		}
		seen[ip] = true
		targets = append(targets, target{Label: label, URL: scheme + "://" + net.JoinHostPort(ip, port) + s.BasePath + "/phone"})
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
			s := ip4.String()
			if strings.HasPrefix(s, "100.") {
				add("Tailscale", s)
			} else if ipn.IP.IsPrivate() {
				add("Wi-Fi / LAN", s)
			}
		}
	}
	sort.SliceStable(targets, func(i, j int) bool {
		if targets[i].Label != targets[j].Label {
			return targets[i].Label == "Tailscale"
		}
		return targets[i].URL < targets[j].URL
	})
	targets = append(targets, target{Label: "localhost", URL: scheme + "://" + net.JoinHostPort("127.0.0.1", port) + s.BasePath + "/phone"})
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

func (s *Server) phonePage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, phonePageHTML)
}

const phonePageHTML = `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<meta name="theme-color" content="#000000">
<meta name="apple-mobile-web-app-capable" content="yes">
<meta name="apple-mobile-web-app-status-bar-style" content="black">
<meta name="apple-mobile-web-app-title" content="INVC">
<link rel="apple-touch-icon" href="./icons/icon-192.png">
<link rel="manifest" href="./manifest.webmanifest">
<link rel="icon" href="./icons/icon-192.png">
<title>INVC Phone</title>
<style>
*{box-sizing:border-box}html,body{margin:0;background:#000;color:#ccc;font:14px/1.45 ui-monospace,Consolas,"Cascadia Mono",monospace}
body{padding:0 0 env(safe-area-inset-bottom)}header{position:sticky;top:0;z-index:2;background:#0c0c0c;border-bottom:1px solid #333;padding:10px 12px;display:flex;gap:8px;align-items:center}
header b{color:#9ccc65;letter-spacing:.08em;font-size:12px;white-space:nowrap}input,button{font:inherit;background:#000;color:#fff;border:1px solid #555;border-radius:0;padding:8px 10px;min-height:44px}
input{flex:1;min-width:0}button{cursor:pointer}button:disabled{opacity:.45}.muted{color:#888}.dim{color:#777}
main{padding:10px 12px 80px}.item{border-bottom:1px solid #222;padding:10px 2px;display:flex;gap:10px;justify-content:space-between;cursor:pointer}
.item .name{color:#fff;overflow-wrap:anywhere}.item .meta{color:#888;font-size:12px}.low{color:#f9f1a5}
#gate{padding:24px 16px;max-width:520px;margin:0 auto}#gate h1{font-size:18px;color:#9ccc65}#gate input{width:100%;margin:10px 0}
#detail{position:fixed;inset:0;background:#000;display:none;flex-direction:column;z-index:5}#detail.open{display:flex}
.rem{position:fixed;inset:0;background:#000;display:none;flex-direction:column;z-index:6}.rem.open{display:flex}
.qrbox{position:fixed;inset:0;background:rgba(0,0,0,.9);display:none;align-items:center;justify-content:center;z-index:20;padding:16px}.qrbox.open{display:flex}
.qrcard{background:#fff;color:#111;max-width:340px;width:100%;padding:16px;text-align:center;border:1px solid #333}.qrcard img{width:100%;max-width:280px;height:auto;display:block;margin:0 auto 10px}.qrcard .u{word-break:break-all;font-size:11px;margin:6px 0}.qrcard button{margin:2px}.rem .top{display:flex;gap:8px;align-items:center;padding:10px;border-bottom:1px solid #333;background:#0c0c0c}.rem .body{flex:1;overflow:auto;padding:12px}.remrow{display:flex;gap:8px;align-items:center;border-bottom:1px solid #222;padding:8px 0}.remrow .t{flex:1}.remrow.due .t{color:#f9f1a5}.remform{display:flex;flex-direction:column;gap:8px;margin:10px 0}.remform input{width:100%}
#detail .top{display:flex;gap:8px;align-items:center;padding:10px;border-bottom:1px solid #333;background:#0c0c0c}
#detail .body{flex:1;overflow:auto;padding:12px;padding-bottom:90px}
.fields div{margin:4px 0}.actions{display:flex;gap:8px;flex-wrap:wrap;margin:12px 0}.actions button{flex:1;min-width:80px}
#hostpanel{margin:10px 0;border:1px solid #333;background:#080808;padding:10px;display:none}
#hostpanel .hosthead{display:flex;justify-content:space-between;gap:8px;align-items:center;margin-bottom:6px}
#hostpanel .hosthead b{color:#9ccc65;font-size:12px;letter-spacing:.06em}
#hostpanel .hostactions{display:flex;gap:8px;flex-wrap:wrap;margin-top:8px}
#hostpanel .hostactions button{flex:1;min-width:110px}
#hostpanel code{color:#fff;background:#111;border:1px solid #333;padding:3px 6px;display:inline-block;word-break:break-all;margin-top:3px}
#status{padding:8px 12px;font-size:12px;color:#888;white-space:pre-wrap}
#photo{max-width:100%;max-height:260px;border:1px solid #9ccc65;display:none;margin:8px 0}
#tokenrow{display:none;padding:6px 12px;background:#111;gap:8px}
#tokenrow.open{display:flex}footer{position:fixed;bottom:0;left:0;right:0;background:#0c0c0c;border-top:1px solid #333;padding:6px 12px;font-size:11px;color:#777}
@media(prefers-reduced-motion:reduce){*{scroll-behavior:auto}}
</style></head><body>
<div id="gate">
<h1>INVC Phone</h1>
<p>Enter the phone passphrase shown on the station's <b>/phone</b> panel once on this device. It is stored only in this browser.</p>
<input id="gate-token" type="password" autocomplete="off" autocapitalize="off" autocorrect="off" spellcheck="false" aria-label="Phone passphrase" placeholder="word-word-word-passphrase">
<button id="gate-go" type="button">Connect</button>
<div id="gate-msg" class="dim" role="status"></div>
<p class="dim" style="margin-top:18px">Writes go straight to the shared station database. Install via browser menu when served over HTTPS.</p>
<button id="gate-qr" type="button" style="margin-top:10px">Show QR to open on phone</button>
</div>
<div id="app" style="display:none">
<header><b>INVC</b><input id="q" type="search" placeholder="search parts / bins" autocomplete="off" aria-label="Search inventory"><button id="qrbtn" type="button" aria-label="Show QR code for phone access" title="QR code">QR</button><button id="rembtn" type="button" aria-label="Reminders" title="Reminders">🔔</button><button id="clearq" type="button" aria-label="Clear search">×</button></header>
<div id="tokenrow"><input id="tok" type="password" placeholder="access token" aria-label="Access token"><button id="savetok" type="button">Save</button></div>
<main>
<div id="hostpanel" aria-label="Phone connection">
<div class="hosthead"><b>PHONE CONNECTION</b><span id="hoststate" class="dim">checking…</span></div>
<div id="hosturls"></div>
<div id="hostpasswrap" class="dim" style="display:none;margin-top:6px">Passphrase<br><code id="hostpass"></code></div>
<div class="hostactions"><button id="hosttoggle" type="button">Start phone connection</button><button id="hostrotate" type="button">New passphrase</button><button id="hostqr" type="button">Show QR</button></div>
<div class="dim" style="font-size:11px;margin-top:6px">Start opens a temporary HTTPS phone listener; stop closes it. Scan the QR to open this page, then enter the passphrase once. The token is never inside the QR.</div>
</div>
<div id="status" role="status" aria-live="polite">Loading…</div><div id="list"></div></main>
<footer><span id="stat">INVC phone · shared store</span></footer>
<div id="qrbox" class="qrbox" role="dialog" aria-modal="true" aria-label="Phone access QR code">
<div class="qrcard"><strong>Scan to open INVC Phone</strong><img id="qrimg" alt="QR code for this phone page URL"><div id="qrurl" class="u"></div>
<div class="dim" style="font-size:11px">The QR contains the address only — the access token is entered once on the phone.</div>
<button id="qrcopy" type="button">Copy URL</button><button id="qrclose" type="button">Close</button></div></div>
<div id="reminders" class="rem" role="dialog" aria-modal="true" aria-label="Reminders">
<div class="top"><button id="remback" type="button">← Back</button><b style="color:#9ccc65;font-size:12px">REMINDERS</b></div>
<div class="body">
<p class="dim" style="font-size:12px">Reminders are stored in the station database. Enable notifications to get phone alerts when due (iPhone: install this page to the Home Screen over HTTPS first).</p>
<button id="notifbtn" type="button">Enable phone notifications</button>
<div id="notifmsg" class="dim" style="font-size:12px;margin:6px 0"></div>
<div class="remform">
<input id="remtext" placeholder="reminder text (e.g. reorder solder)" maxlength="500" aria-label="Reminder text">
<input id="remdue" type="datetime-local" aria-label="Reminder due date and time">
<button id="remadd" type="button">Add reminder</button>
</div>
<div id="remlist"></div>
</div></div>
<div id="detail" role="dialog" aria-modal="true" aria-label="Item detail">
<div class="top"><button id="back" type="button" aria-label="Back to list">← Back</button><b id="dt-credit" style="color:#9ccc65;font-size:12px">ITEM</b></div>
<div class="body"><h2 id="dt-name" style="font-size:18px;color:#fff;overflow-wrap:anywhere"></h2>
<img id="photo" alt="stored component">
<div id="dt-fields" class="fields"></div>
<div class="actions"><button id="take1" type="button">take 1</button><button id="stock1" type="button">stock 1</button></div>
<div class="actions"><input id="qty" type="number" min="1" value="1" inputmode="numeric" aria-label="Quantity" style="flex:1"><button id="takeN" type="button">take N</button><button id="stockN" type="button">stock N</button></div>
<div class="actions"><input id="actual" type="number" min="0" inputmode="numeric" aria-label="Counted quantity" style="flex:1"><button id="countbtn" type="button">count</button></div>
<div class="dim" style="font-size:12px">Changes are logged with the current token/operator and update the station immediately.</div>
<div style="margin-top:14px;border-top:1px solid #222;padding-top:10px"><b style="color:#9ccc65;font-size:12px">ATTACHMENTS</b><div id="dt-attach"></div><input id="dt-file" type="file" style="display:none" aria-label="Add attachment"><button id="dt-addfile" type="button" style="margin-top:6px">Add file</button></div>
</div></div>
<script>
(function(){
  var items=[], selected=null, phonePass='', hostInfo=null, phoneListener=false, qrUrlText='';
  function $(id){return document.getElementById(id)}
  try{ phonePass=localStorage.getItem('invc.phone')||localStorage.getItem('invc.token')||''; }catch(e){}
  var base=location.pathname.replace(/\/phone\/?$/,'');
  var api=base+'/api/v1/';
  function headers(){var h={'Content-Type':'application/json','Accept':'application/json'}; if(phonePass) h['X-Invc-Phone']=phonePass; return h;}
  async function req(path,opts){opts=opts||{}; opts.headers=Object.assign(headers(),opts.headers||{});
    var res=await fetch(api+path,opts); if(res.status===401){showGate(phoneListener?'Enter the passphrase shown on the station.':'Passphrase required or incorrect.'); throw new Error('unauthorized');}
    var body=null; try{body=await res.json();}catch(e){} if(!res.ok) throw new Error((body&&body.error)||('HTTP '+res.status)); return body;}
  function showGate(msg){ $('gate').style.display='block'; $('app').style.display='none'; $('gate-msg').textContent=msg||''; $('gate-token').focus(); }
  function showApp(){ $('gate').style.display='none'; $('app').style.display='block'; }
  async function verifyPhonePass(p){ try{ var r=await fetch(api+'phone/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({passphrase:p})}); return r.ok; }catch(e){ return false; } }
  async function gateGo(){
    var p=$('gate-token').value.trim(); if(!p){ $('gate-msg').textContent='Enter the passphrase.'; return; }
    if(phoneListener && !(await verifyPhonePass(p))){ $('gate-msg').textContent='Incorrect passphrase.'; return; }
    phonePass=p; try{ localStorage.setItem('invc.phone',p); localStorage.removeItem('invc.token'); }catch(e){}
    $('gate-msg').textContent=''; loadItems();
  }
  $('gate-go').addEventListener('click',gateGo);
  $('gate-token').addEventListener('keydown',function(e){ if(e.key==='Enter'){ gateGo(); } });
  $('savetok').addEventListener('click',function(){ phonePass=$('tok').value.trim(); try{ localStorage.setItem('invc.phone',phonePass); }catch(e){} $('tokenrow').classList.remove('open'); loadItems(); });
  $('clearq').addEventListener('click',function(){ $('q').value=''; $('q').focus(); loadItems(); });
  var timer=null; $('q').addEventListener('input',function(){ clearTimeout(timer); timer=setTimeout(loadItems,180); });
  function el(tag,text,cls){var e=document.createElement(tag); if(text!=null)e.textContent=text; if(cls)e.className=cls; return e;}
  function renderList(){
    var list=$('list'); list.textContent='';
    if(!items.length){ list.appendChild(el('p','No matches.','dim')); return; }
    items.forEach(function(it){
      var d=el('div',null,'item'+(it.qty<=it.min?' low':''));
      var left=el('div'); left.appendChild(el('div',it.name,'name'));
      left.appendChild(el('div','C-'+String(it.cid).padStart(3,'0')+'  bin '+String(it.bin).padStart(4,'0')+'  qty '+it.qty+(it.qty<=it.min?'  LOW':''),'meta'));
      var right=el('div',(it.value||'')+(it.pkg?' ['+it.pkg+']':''),'meta');
      right.style.textAlign='right'; right.style.maxWidth='38%';
      d.appendChild(left); d.appendChild(right); d.addEventListener('click',function(){ openItem(it.cid); }); list.appendChild(d);
    });
  }
  async function loadItems(){
    try{
      var q=$('q').value.trim();
      var res=await req('items?limit=150&sort=bin'+(q?('&q='+encodeURIComponent(q)):''));
      items=res.rows||[]; showApp(); renderList();
      $('status').textContent=items.length+' shown'+(res.total!==undefined?(' of '+res.total):'');
      if(!token && items.length===0) { /* loopback may allow no token */ }
    }catch(e){ if(e.message!=='unauthorized'){ $('status').textContent='error: '+e.message; } }
  }
  function field(label,val){ var d=el('div'); d.appendChild(el('span',label+': ','dim')); d.appendChild(el('span',val||'-')); return d; }
  async function photo(cid){ var img=$('photo'); img.style.display='none'; img.removeAttribute('src'); if(!phonePass && phoneListener) return;
    try{ var r=await fetch(api+'items/'+cid+'/photo',{headers:headers()}); if(!r.ok) return;
      var blob=await r.blob(); var fr=new FileReader(); fr.onload=function(){ img.src=fr.result; img.style.display='block'; }; fr.readAsDataURL(blob);
    }catch(e){}
  }
  async function openItem(cid){
    try{
      var it=await req('items/'+cid); selected=it;
      $('dt-credit').textContent='C-'+String(it.cid).padStart(3,'0');
      $('dt-name').textContent=it.name;
      var f=$('dt-fields'); f.textContent='';
      f.appendChild(field('bin',String(it.bin).padStart(4,'0')));
      f.appendChild(field('qty',String(it.qty)));
      f.appendChild(field('min',String(it.min)));
      if(it.value) f.appendChild(field('value',it.value));
      if(it.pkg) f.appendChild(field('pkg',it.pkg));
      if(it.part) f.appendChild(field('part',it.part));
      if(it.supplier) f.appendChild(field('supplier',it.supplier));
      if(it.link){ var l=el('div'); l.appendChild(el('span','link: ','dim')); var a=el('a',it.link); a.href=it.link; a.target='_blank'; a.rel='noopener'; a.style.color='#ccc'; l.appendChild(a); f.appendChild(l); }
      if(it.notes) f.appendChild(field('notes',it.notes));
      $('qty').value='1'; $('actual').value=String(it.qty);
      $('photo').style.display='none'; photo(it.cid);
      loadPhoneAttachments(it.cid);
      $('detail').classList.add('open'); $('back').focus();
    }catch(e){ $('status').textContent='error: '+e.message; }
  }
  function fileB64(f){ return new Promise(function(resolve,reject){ var r=new FileReader(); r.onload=function(){ var s=String(r.result||''); var i=s.indexOf(','); resolve(i>=0?s.slice(i+1):''); }; r.onerror=function(){reject(new Error('read file'));}; r.readAsDataURL(f); }); }
  async function downloadAtt(id){
    try{ var res=await fetch(api+'attachments/'+id,{headers:headers()}); if(!res.ok) throw new Error('HTTP '+res.status);
      var blob=await res.blob(); var cd=res.headers.get('Content-Disposition')||''; var m=cd.match(/filename="?([^";]+)"?/i); var name=m?m[1]:('attachment-'+id);
      var a=document.createElement('a'); var u=URL.createObjectURL(blob); a.href=u; a.download=name; document.body.appendChild(a); a.click(); a.remove(); setTimeout(function(){URL.revokeObjectURL(u);},1000);
    }catch(e){ $('status').textContent='attachment: '+e.message; }
  }
  async function loadPhoneAttachments(cid){
    var box=$('dt-attach'); if(!box) return; box.textContent='';
    try{
      var list=await req('items/'+cid+'/attachments');
      if(!list.length){ box.appendChild(el('div','No attachments.','dim')); }
      list.forEach(function(at){
        var row=el('div',null,'fieldrow'); row.style.cssText='display:flex;gap:6px;align-items:center;margin:4px 0';
        row.appendChild(el('span',at.name+' ('+Math.max(1,Math.round(at.bytes/1024))+'k)'));
        var dl=el('button','get'); dl.type='button'; dl.setAttribute('aria-label','Download '+at.name); dl.addEventListener('click',function(){downloadAtt(at.id);}); row.appendChild(dl);
        var rm=el('button','rm'); rm.type='button'; rm.setAttribute('aria-label','Remove '+at.name); rm.addEventListener('click',async function(){ try{ await req('attachments/'+at.id,{method:'DELETE'}); loadPhoneAttachments(cid); }catch(e){ $('status').textContent='attachment: '+e.message; } }); row.appendChild(rm);
        box.appendChild(row);
      });
    }catch(e){ if(e.message!=='unauthorized') box.appendChild(el('div','attachments: '+e.message,'dim')); }
  }
  $('dt-addfile').addEventListener('click',function(){ $('dt-file').value=''; $('dt-file').click(); });
  $('dt-file').addEventListener('change',async function(){
    var f=$('dt-file').files&&$('dt-file').files[0]; if(!selected||!f) return;
    if(f.size>8*1024*1024){ $('status').textContent='attachment too large (max 8 MiB)'; return; }
    try{ var b64=await fileB64(f); await req('items/'+selected.cid+'/attachments',{method:'POST',body:JSON.stringify({name:f.name,mime:f.type||'application/octet-stream',data:b64})}); loadPhoneAttachments(selected.cid); }
    catch(e){ $('status').textContent='attachment: '+e.message; }
  });
  $('back').addEventListener('click',function(){ $('detail').classList.remove('open'); $('q').focus(); });
  async function adjust(delta){ if(!selected) return; try{ var out=await req('items/'+selected.cid+'/qty',{method:'POST',body:JSON.stringify({delta:delta})}); await openItem(selected.cid); $('status').textContent='qty now '+out.qty; loadItemsQuiet(); }catch(e){ $('status').textContent='error: '+e.message; } }
  async function countNow(){ if(!selected) return; var n=parseInt($('actual').value,10); if(!(n>=0)) return; try{ var out=await req('items/'+selected.cid+'/count',{method:'POST',body:JSON.stringify({actual:n,scope:'phone'})}); await openItem(selected.cid); $('status').textContent='counted → qty '+out.qty; loadItemsQuiet(); }catch(e){ $('status').textContent='error: '+e.message; } }
  async function loadItemsQuiet(){ try{ var res=await req('items?limit=150&sort=bin'); items=res.rows||[]; renderList(); }catch(e){} }
  $('take1').addEventListener('click',function(){ adjust(-1); });
  $('stock1').addEventListener('click',function(){ adjust(1); });
  $('takeN').addEventListener('click',function(){ var n=parseInt($('qty').value,10); if(n>0) adjust(-n); });
  $('stockN').addEventListener('click',function(){ var n=parseInt($('qty').value,10); if(n>0) adjust(n); });
  $('countbtn').addEventListener('click',countNow);
  function b64urlToU8(s){var pad='='.repeat((4-s.length%4)%4); var b=atob((s+pad).replace(/-/g,'+').replace(/_/g,'/')); var u=new Uint8Array(b.length); for(var i=0;i<b.length;i++)u[i]=b.charCodeAt(i); return u;}
  async function loadReminders(){
    try{
      var rs=await req('reminders?all=1'); var list=$('remlist'); list.textContent='';
      var now=Date.now();
      rs.forEach(function(r){
        var row=el('div',null,'remrow'+((!r.done_at&&r.due_at<=now)?' due':''));
        var due=new Date(r.due_at); var txt=r.text+'  ·  '+due.toLocaleString();
        row.appendChild(el('div',txt+(r.done_at?'  (done)':''),'t'));
        if(!r.done_at){ var b=el('button','done'); b.type='button'; b.addEventListener('click',async function(){ try{ await req('reminders/'+r.id+'/done',{method:'POST',body:'{}'}); loadReminders(); }catch(e){ $('notifmsg').textContent=e.message; } }); row.appendChild(b); }
        list.appendChild(row);
      });
      if(!rs.length) list.appendChild(el('p','No reminders yet.','dim'));
    }catch(e){ $('notifmsg').textContent='reminders: '+e.message; }
  }
  async function enableNotifications(){
    var msg=$('notifmsg');
    if(!('Notification' in window)||!('serviceWorker' in navigator)||!('PushManager' in window)){ msg.textContent='This browser needs the PWA installed to the Home Screen (iOS 16.4+) over HTTPS for push.'; return; }
    var perm=await Notification.requestPermission(); if(perm!=='granted'){ msg.textContent='Notification permission was not granted.'; return; }
    try{
      var key=await req('push/key'); var reg=await navigator.serviceWorker.ready;
      var sub=await reg.pushManager.subscribe({userVisibleOnly:true,applicationServerKey:b64urlToU8(key.publicKey)});
      var j=sub.toJSON();
      await req('push/subscribe',{method:'POST',body:JSON.stringify({endpoint:j.endpoint,p256dh:j.keys.p256dh,auth:j.keys.auth})});
      msg.textContent='Notifications enabled on this device.'; try{ var k=localStorage.getItem('invc.token')||''; await req('push/test',{method:'POST',body:'{}'}); }catch(e){}
    }catch(e){ msg.textContent='Could not enable notifications: '+e.message; }
  }
  function qrURLFor(u){ return location.pathname.replace(/\/phone\/?$/,'')+'/phone/qr.svg?url='+encodeURIComponent(u||location.href); }
  function currentQRUrl(){
    if(hostInfo && hostInfo.running && hostInfo.urls && hostInfo.urls.length) return hostInfo.urls[0].url;
    return location.href;
  }
  function showQR(u){
    qrUrlText=u||currentQRUrl();
    $('qrimg').src=qrURLFor(qrUrlText); $('qrurl').textContent=qrUrlText; $('qrcopy').textContent='Copy URL';
    $('qrbox').classList.add('open'); $('qrclose').focus();
  }
  function renderHost(){
    if(!hostInfo || !hostInfo.available){ $('hostpanel').style.display='none'; return; }
    $('hostpanel').style.display='block';
    $('hoststate').textContent=hostInfo.running?('running on HTTPS port '+hostInfo.port):'stopped';
    var box=$('hosturls'); box.textContent='';
    if(hostInfo.running){
      if(hostInfo.urls && hostInfo.urls.length){
        hostInfo.urls.forEach(function(u){ box.appendChild(el('div',u.label+': '+u.url,'dim')); });
      } else {
        box.appendChild(el('div','No Wi-Fi/Tailscale interface address found — connect this PC to the network and restart the connection.','dim'));
      }
    }
    $('hostpass').textContent=hostInfo.passphrase||'';
    $('hostpasswrap').style.display=hostInfo.running?'block':'none';
    $('hosttoggle').textContent=hostInfo.running?'Stop phone connection':'Start phone connection';
    $('hostqr').disabled=!(hostInfo.running && hostInfo.urls && hostInfo.urls.length);
  }
  async function loadHost(){
    try{
      var r=await fetch(api+'phone/host/status');
      if(!r.ok) return;
      hostInfo=await r.json(); renderHost();
    }catch(e){}
  }
  async function hostAction(action){
    var btn=$('hosttoggle'); btn.disabled=true;
    try{
      var res=await fetch(api+'phone/host/'+action,{method:'POST',headers:{'Content-Type':'application/json'},body:'{}'});
      var body=await res.json().catch(function(){return {};});
      if(!res.ok) throw new Error(body.error||('HTTP '+res.status));
      if(action==='passphrase' && hostInfo){ hostInfo.passphrase=body.passphrase; if(body.running!==undefined){ await loadHost(); } else renderHost(); $('hoststate').textContent='new passphrase created'+(hostInfo.running?' (reconnect phones with it)':''); }
      else await loadHost();
    }catch(e){ $('status').textContent='phone connection: '+e.message; }
    btn.disabled=false;
  }
  $('hosttoggle').addEventListener('click',function(){ if(!hostInfo) return; hostAction(hostInfo.running?'stop':'start'); });
  $('hostrotate').addEventListener('click',function(){ hostAction('passphrase'); });
  $('hostqr').addEventListener('click',function(){ if(hostInfo&&hostInfo.urls&&hostInfo.urls.length) showQR(hostInfo.urls[0].url); });
  $('qrbtn').addEventListener('click',function(){ showQR(currentQRUrl()); });
  $('gate-qr').addEventListener('click',function(){ showQR(currentQRUrl()); });
  $('qrclose').addEventListener('click',function(){ $('qrbox').classList.remove('open'); });
  $('qrbox').addEventListener('click',function(e){ if(e.target===$('qrbox')) $('qrbox').classList.remove('open'); });
  $('qrcopy').addEventListener('click',function(){ try{ navigator.clipboard.writeText(qrUrlText||currentQRUrl()); $('qrcopy').textContent='Copied'; }catch(e){} });
  $('notifbtn').addEventListener('click',enableNotifications);
  $('rembtn').addEventListener('click',function(){ $('reminders').classList.add('open'); loadReminders(); });
  $('remback').addEventListener('click',function(){ $('reminders').classList.remove('open'); });
  $('remadd').addEventListener('click',async function(){
    var t=$('remtext').value.trim(); if(!t){ $('notifmsg').textContent='enter reminder text'; return; }
    var dv=$('remdue').value; var due=dv?new Date(dv).getTime():Date.now();
    try{ await req('reminders',{method:'POST',body:JSON.stringify({text:t,due_at:due})}); $('remtext').value=''; $('remdue').value=''; loadReminders(); }
    catch(e){ $('notifmsg').textContent='error: '+e.message; }
  });
  if('serviceWorker' in navigator){ try{ navigator.serviceWorker.register('./sw.js'); }catch(e){} }
  async function boot(){
    var st={}; try{ st=await (await fetch(api+'phone/status')).json(); }catch(e){}
    phoneListener=!!st.phone_listener;
    if(phoneListener){
      $('hostpanel').style.display='none';
      if(phonePass){
        if(await verifyPhonePass(phonePass)){ showApp(); loadItems(); return; }
        phonePass=''; try{ localStorage.removeItem('invc.phone'); }catch(e){}
      }
      showGate('Enter the passphrase shown on the station /phone panel.');
      return;
    }
    loadHost();
    loadItems();
    setInterval(function(){ if(!document.hidden){ loadHost(); if($('reminders').classList.contains('open')) loadReminders(); } },15000);
  }
  boot();
})();
</script></body></html>`
