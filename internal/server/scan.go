package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"invc/internal/store"
)

var (
	reInvCode = regexp.MustCompile(`(?i)^INV:(\d{1,4})$`)
	reCID     = regexp.MustCompile(`(?i)^C-?(\d{1,9})$`)
	reBin     = regexp.MustCompile(`^\d{4}$`)
)

// ScanResult is the answer to "what does this scanned code point at?".
type ScanResult struct {
	Code    string       `json:"code"`
	Kind    string       `json:"kind"` // item | bin | empty
	Bin     int          `json:"bin,omitempty"`
	CID     int64        `json:"cid,omitempty"`
	Item    *store.Item  `json:"item,omitempty"`
	Items   []store.Item `json:"items,omitempty"`
	Message string       `json:"message,omitempty"`
}

// ResolveCode maps a scanned QR payload, bin number, or printed C-ID to inventory
// rows. It accepts the established label payload `INV:1101`, plain 4-digit bin
// numbers, and `C-0042` item IDs.
func ResolveCode(ctx context.Context, st store.Store, raw string) (ScanResult, error) {
	code := strings.TrimSpace(raw)
	if code == "" {
		return ScanResult{}, errors.New("empty scan code")
	}
	out := ScanResult{Code: code}
	if m := reInvCode.FindStringSubmatch(code); m != nil || reBin.MatchString(code) {
		digits := code
		if m != nil {
			digits = m[1]
		}
		if len(digits) < 3 {
			return ScanResult{}, fmt.Errorf("bin %q is too short (use e.g. INV:1101)", code)
		}
		bin, err := strconv.Atoi(digits)
		if err != nil || bin < 0 || bin > 9999 {
			return ScanResult{}, fmt.Errorf("not a 4-digit bin: %q", code)
		}
		out.Kind, out.Bin = "bin", bin
		page, err := st.Items(ctx, store.ItemQuery{Bin: &bin, Limit: store.MaxLimit})
		if err != nil {
			return out, err
		}
		out.Items = page.Rows
		if len(out.Items) == 0 {
			out.Kind = "empty"
			out.Message = fmt.Sprintf("bin %04d is empty — add something with: add <name> @%04d", bin, bin)
		}
		return out, nil
	}
	if m := reCID.FindStringSubmatch(code); m != nil {
		cid, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || cid <= 0 {
			return ScanResult{}, fmt.Errorf("not an item id: %q", code)
		}
		it, err := st.Item(ctx, cid)
		if errors.Is(err, store.ErrNotFound) {
			out.Kind = "empty"
			out.Message = fmt.Sprintf("%s does not exist on this inventory", store.CIDStr(cid))
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out.Kind, out.CID, out.Item = "item", cid, &it
		out.Bin = it.Bin
		out.Items = []store.Item{it}
		return out, nil
	}
	return out, fmt.Errorf("unrecognised scan code %q (expected INV:1101, 1101, or C-0042)", code)
}

func (s *Server) scanLookup(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	res, err := ResolveCode(r.Context(), s.St, code)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// scanPage is a deliberately bare phone-facing page: one code field, a lookup
// result, take/stock/count buttons, and optional camera QR detection where the
// browser supports BarcodeDetector. No framework, no external assets, no glitz.
func (s *Server) scanPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, scanPageHTML)
}

const scanPageHTML = `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="icon" href="data:,">
<title>INVC scan</title>
<style>
body{font:15px/1.4 ui-monospace,Consolas,monospace;background:#fff;color:#111;margin:0 auto;padding:12px;max-width:640px}
h1{font-size:16px;margin:0 0 10px}label{display:block;margin:8px 0 2px}
input,button{font:inherit;padding:6px 8px;border:1px solid #333;background:#fff;color:#111;border-radius:2px}
button{cursor:pointer;margin:2px}input{width:100%;box-sizing:border-box}
.row{display:flex;gap:6px;margin-top:8px}.row>*{flex:1}
#status{white-space:pre-wrap;margin-top:10px;min-height:1.4em}
.item{border-top:1px solid #bbb;padding:8px 0}.muted{color:#555}
@media(prefers-reduced-motion:reduce){*{scroll-behavior:auto}}
</style></head><body>
<h1>INVC scan</h1>
<label for="token">Access token (stored on this device only)</label>
<input id="token" type="password" autocomplete="off" aria-describedby="scanhint">
<div id="scanhint" class="muted">required when the station was started with a token</div>
<label for="code">Scanned code / bin / C-ID</label>
<input id="code" autocomplete="off" autocapitalize="characters" autofocus placeholder="INV:1101 or C-0042">
<div class="row"><button id="lookup" type="button">Look up</button><button id="camera" type="button">Camera QR</button></div>
<video id="video" playsinline muted hidden style="width:100%;margin-top:8px"></video>
<div id="status" role="status" aria-live="polite"></div>
<div id="results"></div>
<script>
(function(){
  var token=document.getElementById('token'),code=document.getElementById('code'),
      statusEl=document.getElementById('status'),results=document.getElementById('results'),
      video=document.getElementById('video');
  var api=location.pathname.replace(/\/scan\/?$/,'')+'/api/v1/';
  try{ token.value=localStorage.getItem('invc.token')||''; }catch(e){}
  token.addEventListener('change',function(){ try{ localStorage.setItem('invc.token',token.value.trim()); }catch(e){} });
  function say(t){ statusEl.textContent=t; }
  function headers(){ var h={'Content-Type':'application/json'}; var t=token.value.trim(); if(t) h['X-INVC-Token']=t; return h; }
  async function call(path,opts){ opts=opts||{}; opts.headers=Object.assign(headers(),opts.headers||{});
    var res=await fetch(api+path,opts); var body=null; try{ body=await res.json(); }catch(e){}
    if(!res.ok) throw new Error((body&&body.error)||('HTTP '+res.status)); return body; }
  function el(tag,text,cls){ var e=document.createElement(tag); if(text!==undefined) e.textContent=text; if(cls) e.className=cls; return e; }
  function render(res){
    results.textContent='';
    if(res.message){ results.appendChild(el('p',res.message,'muted')); }
    if(res.kind==='empty') return say('empty: '+res.code);
    say(res.kind+(res.bin?(' | bin '+String(res.bin).padStart(4,'0')):''));
    (res.items||[]).forEach(function(it){
      var box=el('div',undefined,'item');
      box.appendChild(el('div','C-'+String(it.cid).padStart(3,'0')+' | '+it.name+' | qty '+it.qty+' | min '+it.min));
      box.appendChild(el('div','bin '+String(it.bin).padStart(4,'0')+(it.value?' | '+it.value:'')+(it.pkg?' | '+it.pkg:''),'muted'));
      var row=el('div');
      var qty=document.createElement('input'); qty.type='number'; qty.min='1'; qty.value='1'; qty.setAttribute('aria-label','quantity'); qty.style.width='5em';
      row.appendChild(qty);
      ['take','stock'].forEach(function(action){
        var b=el('button',action); b.type='button';
        b.addEventListener('click',async function(){
          var n=parseInt(qty.value,10); if(!(n>0)) return say('enter a positive quantity');
          try{ var out=await call('items/'+it.cid+'/qty',{method:'POST',body:JSON.stringify({delta:action==='take'?-n:n})});
            await lookup(); say(action+' '+n+' → qty '+out.qty); }
          catch(err){ say('error: '+err.message); }
        });
        row.appendChild(b);
      });
      var actual=document.createElement('input'); actual.type='number'; actual.min='0'; actual.value=String(it.qty); actual.setAttribute('aria-label','counted quantity'); actual.style.width='5em';
      row.appendChild(actual);
      var cb=el('button','count'); cb.type='button';
      cb.addEventListener('click',async function(){
        var n=parseInt(actual.value,10); if(!(n>=0)) return say('enter a counted quantity');
        try{ var out=await call('items/'+it.cid+'/count',{method:'POST',body:JSON.stringify({actual:n,scope:'scan'})});
          await lookup(); say('counted → qty '+out.qty); }
        catch(err){ say('error: '+err.message); }
      });
      row.appendChild(cb);
      box.appendChild(row); results.appendChild(box);
    });
  }
  async function lookup(){
    var v=code.value.trim(); if(!v) return say('type or scan a code first');
    say('looking up…');
    try{ render(await call('scan?code='+encodeURIComponent(v),{method:'GET'})); }
    catch(err){ results.textContent=''; say('error: '+err.message); }
  }
  document.getElementById('lookup').addEventListener('click',lookup);
  code.addEventListener('keydown',function(e){ if(e.key==='Enter'){ e.preventDefault(); lookup(); } });
  document.getElementById('camera').addEventListener('click',async function(){
    if(!('BarcodeDetector' in window)) return say('camera QR needs BarcodeDetector (Chrome/Edge/Android). type the code instead.');
    try{
      var stream=await navigator.mediaDevices.getUserMedia({video:{facingMode:'environment'}});
      video.srcObject=stream; video.hidden=false; await video.play();
      var det=new BarcodeDetector({formats:['qr_code']});
      var timer=setInterval(async function(){
        try{ var found=await det.detect(video); if(found.length){ clearInterval(timer);
          stream.getTracks().forEach(function(t){t.stop();}); video.hidden=true;
          code.value=found[0].rawValue; lookup(); } }catch(e){}
      },250);
      say('point the camera at an INV label');
      video.addEventListener('click',function(){ clearInterval(timer); stream.getTracks().forEach(function(t){t.stop();}); video.hidden=true; say('camera stopped'); },{once:true});
    }catch(err){ say('camera unavailable: '+err.message); }
  });
})();
</script></body></html>`
