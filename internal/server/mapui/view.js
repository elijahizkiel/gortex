const el = id => document.getElementById(id);
const labels = {calls:"Calls", types:"Types and methods", files:"Files and modules", imports:"Imports"};
let manifest = [], sequence = 0, offset = 0, next = 0, links = [];
function add(parent, tag, text) {
  const node = document.createElement(tag);
  node.textContent = text;
  parent.append(node);
  return node;
}
function params() { return new URLSearchParams(location.search); }
function go(p) { history.pushState(null,"","?"+p); offset=0; render(); }
function cardLink(parent,name,id) {
  const p=params(); p.set("focus",id); p.delete("q");
  const a=add(parent,"a",name); a.href="?"+p;
  a.onclick=e=>{if(e.button===0&&!e.ctrlKey&&!e.metaKey&&!e.shiftKey&&!e.altKey){e.preventDefault();go(p);}};
}
function draw() {
  const svg=el("lines"), box=svg.getBoundingClientRect();
  svg.innerHTML='<defs><marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" orient="auto"><path d="M0 0 L10 5 L0 10" fill="#14786d"/></marker></defs>';
  const rects=new Map(Array.from(el("cards").children,n=>[n.dataset.id,n.getBoundingClientRect()]));
  for(const edge of links){
    const a=rects.get(edge.from), b=rects.get(edge.to); if(!a||!b)continue;
    const right=b.left>a.left, vertical=a.left===b.left, down=b.top>a.top;
    const x1=(vertical?a.left+a.width/2:right?a.right:a.left)-box.left;
    const x2=(vertical?b.left+b.width/2:right?b.left:b.right)-box.left;
    const y1=(vertical?(down?a.bottom:a.top):a.top+a.height/2)-box.top;
    const y2=(vertical?(down?b.top:b.bottom):b.top+b.height/2)-box.top;
    const path=document.createElementNS(svg.namespaceURI,"path");
    path.setAttribute("d",edge.from===edge.to?`M ${x1} ${y1} c -30 -28 30 -28 0 0`:`M ${x1} ${y1} L ${x2} ${y2}`);
    path.setAttribute("fill","none");path.setAttribute("stroke","#14786d");path.setAttribute("marker-end","url(#arrow)");svg.append(path);
  }
}
function details(bundle,page,focus){
  const panel=el("detail");panel.hidden=!focus;if(!focus)return;
  add(panel,"h2",focus.name);add(panel,"p",[focus.kind,focus.language,focus.path].filter(Boolean).join(" · "));
  if(!focus.comments?.length)add(panel,"p",focus.indexed?"No source comments":"Comments not indexed yet");
  for(const c of focus.comments||[]){
    add(panel,"pre",c.text);
    add(panel,"a","Source lines "+c.start+"–"+c.end).href="/v1/maps/source?"+new URLSearchParams({repo:bundle.repo,revision:bundle.revision,id:focus.id,start:c.start,end:c.end});
  }
  if(page.members?.length)add(panel,"h3","Methods");
  for(const m of page.members||[]){
    cardLink(add(panel,"p",""),m.card.name,m.card.id);
    for(const l of m.calls||[]){
      const outgoing=l.from===m.card.id,id=outgoing?l.to:l.from;
      cardLink(add(panel,"div",outgoing?"Calls ":"Called by "),page.names[id]||id,id);
    }
  }
  if(page.links?.length)add(panel,"h3","Related cards");
  for(const l of page.links||[]){
    const outgoing=l.from===focus.id,id=outgoing?l.to:l.from;
    const name=l.kind==="member_of"?(outgoing?"Declares":"Belongs to"):(outgoing?"Outgoing ":"Incoming ")+l.kind.replaceAll("_"," ");
    cardLink(add(panel,"div",name+" · "),page.names[id]||id,id);
  }
}
async function loadManifest(){
  const r=await fetch("/v1/maps",{cache:"no-store"});if(!r.ok)throw Error("Cannot load map list");
  return r.json();
}
async function render(retry=true,preserveInput=false){
  const ticket=++sequence,p=params(),repo=p.get("repo")||manifest[0]?.repo||"",view=p.get("view")||"";
  el("repo").replaceChildren(...manifest.map(b=>new Option(b.repo,b.repo)));el("repo").value=repo;
  el("view").replaceChildren(new Option("Choose a map",""),...Object.entries(labels).map(([k,v])=>new Option(v,k)));el("view").value=view;
  if(!preserveInput)el("query").value=p.get("q")||"";el("detail").replaceChildren();el("detail").hidden=true;
  el("cards").replaceChildren();links=[];draw();el("more").hidden=true;
  const b=manifest.find(row=>row.repo===repo);
  if(!b||!labels[view]){el("status").textContent=b?"Choose a relationship map.":"Waiting for indexed repository maps.";return;}
  const focus=p.get("focus")||"";
  try{
    const request=new URLSearchParams({repo,view,q:p.get("q")||"",focus,offset,revision:b.revision});
    const r=await fetch("/v1/maps/view?"+request);if(ticket!==sequence)return;
    if(r.status===409&&retry){const latest=await loadManifest();if(ticket===sequence){manifest=latest;await render(false,preserveInput);}return;}
    if(!r.ok)throw Error(await r.text());const page=await r.json();if(ticket!==sequence)return;
    for(const c of page.cards){
      const node=add(el("cards"),"article","");node.dataset.id=c.id;if(c.id===focus)node.className="selected";
      cardLink(node,c.name,c.id);add(node,"small",c.kind);
    }
    links=page.edges;draw();next=page.next;el("more").hidden=!next;
    el("status").textContent=page.cards.length+" cards · "+links.length+" drawn links";
    details(b,page,page.cards.find(c=>c.id===focus));
  }catch(e){if(ticket===sequence)el("status").textContent=e.message;}
}
function change(keepFocus){
  const p=new URLSearchParams({repo:el("repo").value,view:el("view").value,q:el("query").value});
  if(keepFocus&&params().has("focus"))p.set("focus",params().get("focus"));go(p);
}
el("repo").onchange=()=>change(false);el("view").onchange=()=>change(true);
el("controls").onsubmit=e=>{e.preventDefault();change(false);};
el("more").onclick=()=>{offset=next;render();};
window.onpopstate=()=>{offset=0;render();};new ResizeObserver(draw).observe(el("cards"));
async function poll(){
  try{const latest=await loadManifest();if(JSON.stringify(latest)!==JSON.stringify(manifest)||!sequence){manifest=latest;await render(true,sequence>0);}}
  catch(e){el("status").textContent=e.message;}
  finally{setTimeout(poll,3000);}
}
poll();
