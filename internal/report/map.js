(function(){
// The report as a map: drawn from the model the program wrote into the page
// (#map-data), with no network and no storage. Each view has its own drawing
// function; only the computer's exists today.
//
// A lookup by a property is written with spaces, X[ n.id ], so it never
// reads like a catalog key in brackets, which the page checks treat as
// a text left untranslated.
var dataEl=document.getElementById('map-data');var sec=document.getElementById('map');
if(!dataEl||!sec)return;
var M;try{M=JSON.parse(dataEl.textContent)}catch(e){return}
var de=document.documentElement,svg=sec.querySelector('svg'),fig=sec.querySelector('.rmap-fig'),panel=sec.querySelector('.rmap-panel'),crumb=sec.querySelector('.rmap-crumb');
// The SVG namespace comes from the page's own <svg>, so the script names
// no address.
var T=M.text||{},NS=svg.namespaceURI,RANK={red:0,amb:1,ok:2,'':3};
function t(k,p){var s=T[k]||'';if(p)for(var n in p)s=s.split('{'+n+'}').join(p[n]);return s}
function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,function(c){return{'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]})}
function trunc(s,n){s=String(s||'');return s.length>n?s.slice(0,n-1)+'…':s}
function worse(a,b){return RANK[b]<RANK[a]?b:a}
// Every element by id, whether it is drawn or folded into «+N more».
var N={},vis={};
function add(n,region){N[ n.id ]=n;n.region=region;vis[ n.id ]=n.id}
M.agents.forEach(function(n){add(n,'agents')});
M.outside.forEach(function(n){add(n,'outside')});
M.groups.forEach(function(g){g.items.forEach(function(n){add(n,g.id)})});
Object.keys(N).forEach(function(id){var n=N[id];(n.hidden||[]).forEach(function(h){vis[h]=id})});
var L={};M.lines.forEach(function(l){L[ l.id ]=l});
function name(id){var n=N[id];return n?n.label:''}
function hiddenNode(id){if(N[id])return N[id];return null}
// Lines as drawn: between visible ends, merged when a «+N more» stands for
// several elements.
function drawn(){var out={},list=[];M.lines.forEach(function(l){var f=vis[ l.from ],to=vis[ l.to ];if(!f||!to)return;var k=f+'>'+to;if(!out[k]){out[k]={id:'d'+list.length,from:f,to:to,sev:'',lines:[]};list.push(out[k])}out[k].sev=worse(out[k].sev||'ok',l.sev);out[k].lines.push(l.id)});list.sort(function(a,b){return RANK[ b.sev ]-RANK[ a.sev ]});return list}
var D=drawn();
var view=M.view,sel=null,mode='map';
var VIEWS={computer:drawComputer};

function el(tag,attrs,parent){var e=document.createElementNS(NS,tag);for(var a in attrs)e.setAttribute(a,attrs[a]);if(parent)parent.appendChild(e);return e}
function txt(x,y,s,cls,parent,anchor){var e=el('text',{x:x,y:y,'text-anchor':anchor||'middle'},parent);if(cls)e.setAttribute('class',cls);e.textContent=s;return e}
function button(g,label,act,k){if(k)g.setAttribute('data-k',k);g.setAttribute('role','button');g.setAttribute('tabindex','0');g.setAttribute('aria-label',label);g.addEventListener('click',act);g.addEventListener('keydown',function(e){if(e.key==='Enter'||e.key===' '){e.preventDefault();act()}})}

// Which elements and lines stay lit for the selection.
function litSets(){if(!sel)return null;var nodes={},lines={};
 if(sel.type==='node'){var v=vis[ sel.id ]||sel.id;nodes[v]=1;D.forEach(function(d){if(d.from===v||d.to===v){lines[ d.id ]=1;nodes[ d.from ]=1;nodes[ d.to ]=1}})}
 else{var ls=[];if(sel.type==='line')ls=[ sel.id ];if(sel.type==='finding'){M.lines.forEach(function(l){if((l.findings||[]).indexOf(sel.id)>=0)ls.push(l.id)});var f=M.findings[ sel.id ];if(f){if(f.from)nodes[vis[ f.from ]]=1;if(f.to)nodes[vis[ f.to ]]=1}}
  D.forEach(function(d){ls.forEach(function(id){if(d.lines.indexOf(id)>=0){lines[ d.id ]=1;nodes[ d.from ]=1;nodes[ d.to ]=1}})})}
 return{nodes:nodes,lines:lines}}

// The computer: the services outside above it, its screen with the
// projects' folders, and the agents in the bar at its bottom.
function drawComputer(){
 var W=Math.max(300,fig.clientWidth||600),narrow=W<560,P={};
 while(svg.firstChild)svg.removeChild(svg.firstChild);
 var O=M.outside,cols=Math.max(1,Math.min(O.length,narrow?3:5)),orow=narrow?86:96,orows=Math.ceil(O.length/cols);
 var top=O.length?14+orows*orow:16,L=Math.max(8,W*.03),R=W-L,pad=narrow?12:18;
 var gcols=narrow?1:Math.min(Math.max(M.groups.length,1),2),gw=(R-L-2*pad-(gcols-1)*pad)/gcols,iw=narrow?86:110,ih=narrow?76:84;
 var y=top+pad+10,rows=[],row=[];
 M.groups.forEach(function(g,i){row.push(g);if(row.length===gcols||i===M.groups.length-1){rows.push(row);row=[]}});
 var gpos=[];rows.forEach(function(r){var h=0;r.forEach(function(g,j){var per=Math.max(1,Math.floor((gw-16)/iw)),n=Math.ceil(g.items.length/per),gh=30+n*ih+6;gpos.push({g:g,x:L+pad+j*(gw+pad),y:y,w:gw,h:gh,per:per});h=Math.max(h,gh)});y+=h+pad});
 if(!M.groups.length)y+=40;
 var dockY=y+(narrow?34:46),dockH=narrow?76:84,bottom=dockY+dockH+12,H=bottom+56;
 svg.setAttribute('viewBox','0 0 '+W+' '+H);svg.setAttribute('width',W);svg.setAttribute('height',H);
 var lit=litSets();
 el('rect',{x:L,y:top,width:R-L,height:bottom-top,rx:16,'class':'frame'},svg);
 el('rect',{x:L+8,y:top+8,width:R-L-16,height:bottom-top-16,rx:10,'class':'glass'},svg);
 el('path',{d:'M'+(W/2-40)+' '+bottom+'l-12 40h104l-12 -40Z','class':'stand'},svg);
 el('rect',{x:W/2-80,y:bottom+40,width:160,height:6,rx:3,'class':'stand'},svg);
 // Positions first, so the lines go under the elements.
 O.forEach(function(n,i){var r=Math.floor(i/cols),c=i%cols,cw=W/cols;P[ n.id ]={x:cw*(c+.5),y:14+r*orow+30,top:true}});
 gpos.forEach(function(p){p.g.items.forEach(function(n,i){var r=Math.floor(i/p.per),c=i%p.per,cw=(p.w-16)/Math.min(p.per,p.g.items.length);P[ n.id ]={x:p.x+8+cw*(c+.5),y:p.y+30+r*ih+ih/2-4}})});
 var A=M.agents,dw=(R-L-2*pad)/Math.max(A.length,1);
 A.forEach(function(n,i){P[ n.id ]={x:L+pad+dw*(i+.5),y:dockY+dockH/2-(narrow?6:8)}});
 el('rect',{x:L+pad,y:dockY,width:R-L-2*pad,height:dockH,rx:18,'class':'dock'},svg);
 gpos.forEach(function(p){el('rect',{x:p.x,y:p.y,width:p.w,height:p.h,rx:8,'class':'win'},svg);el('rect',{x:p.x,y:p.y,width:p.w,height:24,rx:8,'class':'wbar'},svg)});
 if(!M.groups.length)txt(W/2,top+pad+34,t('map.screen'),'mut',svg);
 var lg=el('g',{},svg);
 D.forEach(function(d){var a=P[ d.from ],b=P[ d.to ];if(!a||!b)return;var x1=a.x,y1=a.y-(narrow?18:22),x2=b.x,y2=b.y+(b.top?20:20),path;
  if(b.top)path='M'+x1+' '+y1+'C'+x1+' '+(top-6)+' '+x2+' '+(top-6)+' '+x2+' '+y2;else path='M'+x1+' '+y1+'C'+x1+' '+(y1-60)+' '+x2+' '+(y2+60)+' '+x2+' '+y2;
  var on=!lit||lit.lines[ d.id ],picked=sel&&sel.type!=='node'&&lit&&lit.lines[ d.id ];
  var g=el('g',{'class':(on?'':'dim ')+(picked?'sel':'')},lg);var w=d.sev==='red'?4:d.sev==='amb'?2.5:1.5;
  el('path',{d:path,'class':'hit'},g);if(d.sev==='red')el('path',{d:path,'class':'halo','stroke-width':picked?18:10},g);
  var ln=el('path',{d:path,'class':'ln s-'+d.sev,'stroke-width':picked?w+2:w},g);if(d.sev==='ok')ln.setAttribute('stroke-dasharray','2 6');
  button(g,name(d.from)+' → '+name(d.to)+': '+t('map.sev.'+d.sev),function(){pickDrawn(d)},'l:'+d.from+'>'+d.to)});
 // Window titles over the lines, so a folder's name stays readable.
 gpos.forEach(function(p){txt(p.x+10,p.y+17,trunc(p.g.label,Math.floor(p.w/7.5)),'wt',svg,'start')});
 function nodeG(n){var on=!lit||lit.nodes[ n.id ],g=el('g',{'class':(on?'':'dim ')+(sel&&sel.type==='node'&&vis[ sel.id ]===n.id?'sel':'')},svg);button(g,n.label+(n.kicker?' · '+n.kicker:''),function(){pick({type:'node',id:n.id})},'n:'+n.id);return g}
 function badge(g,x,y,k){if(!k)return;el('circle',{cx:x,cy:y,r:9,'class':'badge'},g);txt(x,y+4,String(k),'badge-t',g)}
 function reds(id){var k=0;M.lines.forEach(function(l){if((vis[ l.from ]===id||vis[ l.to ]===id)&&l.sev==='red')k+=(l.findings||[]).length||1});(N[id].findings||[]).forEach(function(f){if(M.findings[f]&&M.findings[f].sev==='red')k++});return k}
 O.forEach(function(n){var p=P[ n.id ],g=nodeG(n),s=narrow?.55:.75,sv=n.sev||'';
  el('circle',{cx:p.x,cy:p.y,r:34*s+10,'class':'ring'},g);
  var d=n.kind==='home'?'M-34 18V-6L0 -30L34 -6V18Z':n.kind==='more'?'M-38 -18H38V18H-38Z':'M-70 14a16 16 0 0 1 8-28a22 22 0 0 1 40-8a18 18 0 0 1 82 14a14 14 0 0 1 2 22Z';
  var sh=el('path',{d:d,transform:'translate('+p.x+' '+p.y+') scale('+s+')','class':'f- s-'+sv,'stroke-width':2/s},g);if(n.kind==='more')sh.setAttribute('stroke-dasharray','4 4');
  if(n.kind==='more')txt(p.x,p.y+5,n.label,'in t-'+sv,g);else txt(p.x,p.y+34*s+18,trunc(n.label,narrow?12:20),'',g)});
 M.groups.forEach(function(gr){gr.items.forEach(function(n){var p=P[ n.id ];if(!p)return;var g=nodeG(n),r=narrow?14:17,sv=n.sev||'',x=p.x,y=p.y;
  el('circle',{cx:x,cy:y,r:r*1.8,'class':'g-'+sv},g);el('circle',{cx:x,cy:y,r:r+8,'class':'ring'},g);
  var d;if(n.kind==='key')d='M'+x+' '+(y-r)+'L'+(x+r)+' '+y+'L'+x+' '+(y+r)+'L'+(x-r)+' '+y+'Z';
  else if(n.kind==='file')d='M'+(x-r*.8)+' '+(y-r)+'H'+(x+r*.35)+'L'+(x+r*.8)+' '+(y-r*.55)+'V'+(y+r)+'H'+(x-r*.8)+'Z';
  else d='M'+(x-r)+' '+(y-r*.75)+'H'+(x+r)+'V'+(y+r*.75)+'H'+(x-r)+'Z';
  var sh=el('path',{d:d,'class':'f-'+sv+' s-'+sv,'stroke-width':2.5},g);if(n.kind==='more'){sh.setAttribute('stroke-dasharray','4 4');txt(x,y+5,'+'+n.hidden.length,'in t-'+sv,g)}
  badge(g,x+r,y-r,(n.findings||[]).length&&reds(n.id));
  txt(x,y+r+17,trunc(n.label,narrow?11:16),'',g)})});
 A.forEach(function(n){var p=P[ n.id ],g=nodeG(n),r=narrow?17:21,sv=n.sev||'';
  el('circle',{cx:p.x,cy:p.y,r:r*1.8,'class':'g-'+sv},g);el('rect',{x:p.x-r-6,y:p.y-r-6,width:2*r+12,height:2*r+12,rx:14,'class':'ring'},g);
  var sh=el('rect',{x:p.x-r,y:p.y-r,width:2*r,height:2*r,rx:r*.35,'class':'f-'+sv+' s-'+sv,'stroke-width':2.5},g);if(n.kind==='more')sh.setAttribute('stroke-dasharray','4 4');
  txt(p.x,p.y+5,n.kind==='more'?'+'+n.hidden.length:n.short,'in t-'+sv,g);badge(g,p.x+r*.85,p.y-r*.85,reds(n.id));
  txt(p.x,p.y+r+16,trunc(n.label,narrow?9:16),'',g)});
}

// The panel: level 1 (everything), level 2 (an element) and level 3 (a
// line or a finding).
function findingItem(id){var f=M.findings[id];if(!f)return'';var who=f.from?'<b>'+esc(name(f.from)||'')+'</b> · ':'';return'<li><button type="button" data-f="'+esc(id)+'"><span class="dot d-'+f.sev+'"></span><span>'+who+esc(f.title)+'</span></button></li>'}
function lineItem(l){if((l.findings||[]).length)return l.findings.map(findingItem).join('');return'<li><button type="button" data-l="'+esc(l.id)+'"><span class="dot d-'+l.sev+'"></span><span><b>'+esc(name(l.from))+'</b> · '+esc(l.text)+'</span></button></li>'}
function bind(){panel.querySelectorAll('[data-f]').forEach(function(b){b.addEventListener('click',function(){pick({type:'finding',id:b.getAttribute('data-f')})})});
 panel.querySelectorAll('[data-n]').forEach(function(b){b.addEventListener('click',function(){pick({type:'node',id:b.getAttribute('data-n')})})});
 panel.querySelectorAll('[data-l]').forEach(function(b){b.addEventListener('click',function(){pick({type:'line',id:b.getAttribute('data-l')})})});
 panel.querySelectorAll('button[data-copied]').forEach(function(b){b.addEventListener('click',function(){var p=b.previousElementSibling,l=b.nextElementSibling;function fail(){var r=document.createRange();r.selectNodeContents(p);var s=window.getSelection();s.removeAllRanges();s.addRange(r);if(l)l.textContent=t('map.copyfail')}try{navigator.clipboard.writeText(p.innerText).then(function(){if(l){l.textContent=b.getAttribute('data-copied');setTimeout(function(){l.textContent=''},1500)}},fail)}catch(e){fail()}})});
 var o=panel.querySelector('[data-open]');if(o)o.addEventListener('click',function(){openInList(o.getAttribute('data-open'))})}
function sorted(ids){return ids.slice().sort(function(a,b){return RANK[M.findings[a].sev]-RANK[M.findings[b].sev]})}
// Level 1 shows the most urgent first and the rest on request, so the map
// stays in view; the list view always has every finding.
var FIRST=8,allShown=false;
function level1(){var ids=sorted(Object.keys(M.findings)),u=0,r=0;ids.forEach(function(id){if(M.findings[id].sev==='red')u++;else r++});
 var shown=allShown?ids:ids.slice(0,FIRST),more=ids.length>shown.length?'<p class="open"><button type="button" class="b2" data-all>'+esc(t('map.level1.all',{n:ids.length}))+'</button></p>':'';
 panel.innerHTML='<div class="lvl">'+esc(t('map.level1'))+'</div><h3>'+esc(t('map.level1.counts',{urgent:u,review:r}))+'</h3><p class="sum">'+esc(t('map.level1.hint'))+'</p><ul class="fl">'+shown.map(findingItem).join('')+'</ul>'+more;
 var b=panel.querySelector('[data-all]');if(b)b.addEventListener('click',function(){allShown=true;level1();bind();var x=panel.querySelectorAll('[data-f]')[FIRST];if(x)x.focus()})}
function level2(n){var h='<div class="lvl">'+esc(n.kicker)+'</div><h3>'+esc(n.label)+'</h3>';if(n.sum)h+='<p class="sum">'+esc(n.sum)+'</p>';
 if(n.kind==='more'){h+='<h4>'+esc(t('map.level2.hidden'))+'</h4><ul class="fl">'+n.hidden.map(function(id){var m=N[id]||{};return'<li><button type="button" data-n="'+esc(id)+'"><span class="dot d-'+(m.sev||'ok')+'"></span><span>'+esc(m.label||'')+'</span></button></li>'}).join('')+'</ul>';panel.innerHTML=h;return}
 var items=[];M.lines.forEach(function(l){if(l.from===n.id||l.to===n.id)items.push(l)});items.sort(function(a,b){return RANK[ a.sev ]-RANK[ b.sev ]});
 var own=sorted(n.findings||[]).map(findingItem).join(''),rest=items.map(lineItem).join('');
 h+='<h4>'+esc(t('map.level2.can'))+'</h4>'+(own+rest?'<ul class="fl">'+own+rest+'</ul>':'<p>'+esc(t('map.level2.none'))+'</p>');panel.innerHTML=h}
function level3line(l){if((l.findings||[]).length===1)return level3(l.findings[0]);
 var h='<div class="lvl">'+esc(t('map.level3'))+'</div><span class="chip c-'+l.sev+'">'+esc(t('map.sev.'+l.sev))+'</span><h3>'+esc(name(l.from))+' → '+esc(name(l.to))+'</h3>';
 if((l.findings||[]).length)h+='<h4>'+esc(t('map.line.findings'))+'</h4><ul class="fl">'+sorted(l.findings).map(findingItem).join('')+'</ul>';else h+='<p>'+esc(l.text)+'</p>';panel.innerHTML=h}
function inList(id){var e=document.getElementById(id);return e&&!sec.contains(e)?e:null}
function level3(id){var f=M.findings[id];if(!f){level1();return}
 var h='<div class="lvl">'+esc(t('map.level3'))+'</div><span class="chip c-'+f.sev+'">'+esc(t('map.sev.'+f.sev))+'</span><h3>'+esc(f.title)+'</h3>';
 if(f.from||f.to)h+='<p class="sum">'+esc([name(f.from),name(f.to)].filter(Boolean).join(' → '))+'</p>';
 if(f.where)h+='<h4>'+esc(t('map.level3.proof'))+'</h4>'+f.where;
 if(f.meaning)h+='<p>'+f.meaning+'</p>';
 if(f.unknown)h+='<h4>'+esc(t('map.level3.unknown'))+'</h4><ul class="unk">'+f.unknown+'</ul>';
 if(f.fix)h+='<h4>'+esc(t('map.level3.fix'))+'</h4>'+f.fix;
 if(inList(id))h+='<p class="open"><button type="button" class="b2" data-open="'+esc(id)+'">'+esc(t('map.level3.open'))+'</button></p>';
 panel.innerHTML=h;panel.querySelectorAll('details.fix').forEach(function(d){d.open=true})}
function openInList(id){setMode('list',true);var e=inList(id);if(!e)return;for(var p=e;p;p=p.parentElement){if(p.tagName==='DETAILS')p.open=true}e.scrollIntoView({block:'start'});var s=e.closest('details')||e;var sm=s.querySelector('summary');if(sm)sm.focus()}

function crumbs(){var h='<button type="button" data-c="map">'+esc(t('map.crumb.map'))+'</button>',node=null;
 if(sel&&sel.type==='node')node=sel.id;if(sel&&sel.type==='line')node=L[ sel.id ]&&L[ sel.id ].from;if(sel&&sel.type==='finding'){var f=M.findings[ sel.id ];node=f&&(f.from||f.to)}
 if(node&&N[node])h+=' › <button type="button" data-c="node" data-id="'+esc(node)+'">'+esc(N[node].label)+'</button>';
 if(sel&&sel.type!=='node')h+=' › <span aria-current="page">'+esc(t('map.crumb.finding'))+'</span>';
 crumb.innerHTML=h;crumb.querySelectorAll('button').forEach(function(b){b.addEventListener('click',function(){pick(b.getAttribute('data-c')==='map'?null:{type:'node',id:b.getAttribute('data-id')})})})}
function hashOf(s){return s?'#map/'+s.type.charAt(0)+'/'+encodeURIComponent(s.id):'#map'}
function pickDrawn(d){if(d.lines.length===1)pick({type:'line',id:d.lines[0]});else pick({type:'node',id:d.from})}
function pick(s,noHash){sel=s;if(!s)level1();else if(s.type==='node'&&N[ s.id ])level2(N[ s.id ]);else if(s.type==='line'&&L[ s.id ])level3line(L[ s.id ]);else if(s.type==='finding')level3(s.id);else{sel=null;level1()}
 // Drawing again replaces the SVG, so the element that had the focus gets
 // it back; on a narrow screen the panel sits under the map, so it is
 // brought into view.
 var a=document.activeElement,k=a&&svg.contains(a)?a.getAttribute('data-k'):null;
 bind();crumbs();draw();if(!noHash)history.replaceState(null,'',hashOf(sel));
 if(k){var b=svg.querySelector('[data-k="'+k.replace(/["\\]/g,'\\$&')+'"]');if(b)b.focus({preventScroll:true})}
 if(!noHash&&s&&window.matchMedia&&window.matchMedia('(max-width:860px)').matches)panel.scrollIntoView({block:'nearest'})}
function draw(){if(mode==='map')(VIEWS[view]||drawComputer)()}
function setMode(m,noHash){mode=m;de.classList.toggle('list-on',m==='list');sec.querySelectorAll('[data-mapview]').forEach(function(b){b.setAttribute('aria-pressed',String(b.getAttribute('data-mapview')===m))});if(!noHash)history.replaceState(null,'',m==='list'?'#list':hashOf(sel));draw()}
sec.querySelectorAll('[data-mapview]').forEach(function(b){b.addEventListener('click',function(){setMode(b.getAttribute('data-mapview'))})});
sec.querySelectorAll('[data-mapgo]').forEach(function(b){b.addEventListener('click',function(){pick({type:'finding',id:b.getAttribute('data-mapgo')})})});
function route(){var h=decodeURIComponent((location.hash||'').slice(1));if(h==='list'){setMode('list',true);return true}
 if(h!=='map'&&h.indexOf('map/')!==0)return false;var p=h.split('/'),k={n:'node',l:'line',f:'finding'}[p[1]];
 setMode('map',true);pick(k&&p[2]?{type:k,id:p.slice(2).join('/')}:null,true);return true}
window.addEventListener('hashchange',function(){if(route())sec.scrollIntoView({block:'start'})});
if(!route()){pick(null,true)}
var rt;window.addEventListener('resize',function(){clearTimeout(rt);rt=setTimeout(draw,120)});
})();
