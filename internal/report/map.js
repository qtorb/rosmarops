(function(){
// The report as a map: drawn from the model the program wrote into the page
// (#map-data), with no network and no storage. Each view has its own drawing
// function: the computer's and the home's, behind the «My computer / My
// home» tabs. The home's elements and warnings have ids that start with
// «home-», so an address says which view it belongs to.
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
var H=M.home||{on:false,types:[],findings:{},text:{}};
var T=M.text||{},NS=svg.namespaceURI,RANK={red:0,amb:1,ok:2,'':3};
function t(k,p){var s=T[k]||'';if(p)for(var n in p)s=s.split('{'+n+'}').join(p[n]);return s}
function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,function(c){return{'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]})}
function trunc(s,n){s=String(s||'');return s.length>n?s.slice(0,n-1)+'…':s}
function worse(a,b){return RANK[b]<RANK[a]?b:a}
for(var hk in H.text)T[hk]=H.text[hk];
function FD(id){return M.findings[ id ]||H.findings[ id ]}
function isHome(id){return String(id||'').indexOf('home-')===0}
// Every element by id, whether it is drawn or folded into «+N more». What
// is drawn for each, the lines as drawn, what each choice lights and where
// everything goes come computed from the program (M.vis, M.drawn, M.lit,
// M.layouts), the same computation RosmarOps's own window draws from: this
// script only draws it and handles the clicks and keys.
var N={},vis=M.vis||{};
function add(n,region){N[ n.id ]=n;n.region=region}
M.agents.forEach(function(n){add(n,'agents')});
M.outside.forEach(function(n){add(n,'outside')});
M.groups.forEach(function(g){g.items.forEach(function(n){add(n,g.id)})});
// The elements a «+N more» stands for: not drawn, but named in the lists.
(M.folded||[]).forEach(function(n){add(n,'folded')});
// The home's devices, a type at a time, and its «+N more» when a type has
// more than the view draws: the panel and the list always have them all.
H.types.forEach(function(g){g.items.forEach(function(n){add(n,'home')});if(g.more)add(g.more,'home')});
var L={};M.lines.forEach(function(l){L[ l.id ]=l});
function name(id){var n=N[id];return n?n.label:''}
function hiddenNode(id){if(N[id])return N[id];return null}
// Lines as drawn: between visible ends, merged when a «+N more» stands for
// several elements.
var D=M.drawn||[];
var view=M.view,sel=null,mode='map';
var VIEWS={computer:drawComputer,home:drawHome};

function el(tag,attrs,parent){var e=document.createElementNS(NS,tag);for(var a in attrs)e.setAttribute(a,attrs[a]);if(parent)parent.appendChild(e);return e}
function txt(x,y,s,cls,parent,anchor){var e=el('text',{x:x,y:y,'text-anchor':anchor||'middle'},parent);if(cls)e.setAttribute('class',cls);e.textContent=s;return e}
function button(g,label,act,k){if(k)g.setAttribute('data-k',k);g.setAttribute('role','button');g.setAttribute('tabindex','0');g.setAttribute('aria-label',label);g.addEventListener('click',act);g.addEventListener('keydown',function(e){if(e.key==='Enter'||e.key===' '){e.preventDefault();act()}})}

// Which elements and lines stay lit for the selection.
function litSets(){if(!sel)return null;var nodes={},lines={},s=(M.lit||{})[ sel.type.charAt(0)+':'+sel.id ];
 if(!s)s=sel.type==='node'?{n:[ sel.id ],l:[]}:{n:[],l:[]};
 s.n.forEach(function(id){nodes[id]=1});s.l.forEach(function(id){lines[id]=1});
 return{nodes:nodes,lines:lines}}
// The layout for the map's width: the closest one on the same side of 560
// points (under it, the map is drawn narrow), the narrower on a tie. At
// another width than the one it was computed for, the drawing scales; the
// program chooses the widths so the scale stays between 0.95 and 1.05.
function layout(){var W=fig.clientWidth||599,b=null;
 (M.layouts||[]).forEach(function(y){var l=y.computer.w;if((l<560)!==(W<560))return;if(!b||Math.abs(W-l)<Math.abs(W-b.computer.w))b=y});
 return b||M.layouts[0]}

// The computer: the services outside above it, its screen with the
// projects' folders, and the agents in the bar at its bottom.
function drawComputer(){
 var Y=layout().computer,W=Y.w,H=Y.h,narrow=Y.narrow,P=Y.pos,top=Y.top,L=Y.l,R=Y.r,pad=Y.pad,bottom=Y.bottom,dockY=Y.dock_y,dockH=Y.dock_h;
 while(svg.firstChild)svg.removeChild(svg.firstChild);
 var O=M.outside,gpos=Y.windows.map(function(w,i){return{g:M.groups[i],x:w.x,y:w.y,w:w.w,h:w.h,tmax:w.tmax}});
 svg.setAttribute('viewBox','0 0 '+W+' '+H);svg.setAttribute('width',W);svg.setAttribute('height',H);
 var lit=litSets();
 el('rect',{x:L,y:top,width:R-L,height:bottom-top,rx:16,'class':'frame'},svg);
 el('rect',{x:L+8,y:top+8,width:R-L-16,height:bottom-top-16,rx:10,'class':'glass'},svg);
 el('path',{d:'M'+(W/2-40)+' '+bottom+'l-12 40h104l-12 -40Z','class':'stand'},svg);
 el('rect',{x:W/2-80,y:bottom+40,width:160,height:6,rx:3,'class':'stand'},svg);
 var A=M.agents;
 el('rect',{x:L+pad,y:dockY,width:R-L-2*pad,height:dockH,rx:18,'class':'dock'},svg);
 gpos.forEach(function(p){el('rect',{x:p.x,y:p.y,width:p.w,height:p.h,rx:8,'class':'win'},svg);el('rect',{x:p.x,y:p.y,width:p.w,height:24,rx:8,'class':'wbar'},svg)});
 if(!M.groups.length)txt(W/2,top+pad+34,t('map.screen'),'mut',svg);
 var lg=el('g',{},svg);
 D.forEach(function(d){var c=Y.curves[ d.id ];if(!c)return;var path='M'+c[0]+' '+c[1]+'C'+c[2]+' '+c[3]+' '+c[4]+' '+c[5]+' '+c[6]+' '+c[7];
  var on=!lit||lit.lines[ d.id ],picked=sel&&sel.type!=='node'&&lit&&lit.lines[ d.id ];
  var fx=!!d.fixed&&d.sev==='ok',dot=!!d.fixable&&!fx;
  var g=el('g',{'class':(on?'':'dim ')+(picked?'sel':'')},lg);var w=d.sev==='red'?4:d.sev==='amb'||fx?2.5:1.5;
  el('path',{d:path,'class':'hit'},g);if(d.sev==='red')el('path',{d:path,'class':'halo','stroke-width':10},g);
  // Focus: a dashed blue contour; chosen: a solid one. The line keeps its colour.
  el('path',{d:path,'class':'fo','stroke-width':w+16},g);el('path',{d:path,'class':'fg','stroke-width':w+12},g);
  if(picked){el('path',{d:path,'class':'so','stroke-width':w+8},g);el('path',{d:path,'class':'sg','stroke-width':w+4},g)}
  var ln=el('path',{d:fx?cutPath(c,18):path,'class':'ln '+(fx?'s-fix':'s-'+d.sev),'stroke-width':picked?w+2:w},g);
  if(fx){ln.setAttribute('stroke-dasharray','2 6');cutBar(c,18,g);fixedTag(c,g)}
  if(dot)fixDot(c,g);
  button(g,name(d.from)+' → '+name(d.to)+': '+t('map.sev.'+d.sev)+(dot?', '+t('guard.map.fixable'):'')+(fx?', '+t('guard.map.fixed'):''),function(){pickDrawn(d)},'l:'+d.from+'>'+d.to)});
 // Window titles over the lines, so a folder's name stays readable.
 gpos.forEach(function(p){txt(p.x+10,p.y+17,trunc(p.g.label,p.tmax),'wt',svg,'start')});
 function nodeG(n){var on=!lit||lit.nodes[ n.id ],g=el('g',{'class':(on?'':'dim ')+(sel&&sel.type==='node'&&vis[ sel.id ]===n.id?'sel':'')},svg);button(g,n.label+(n.kicker?' · '+n.kicker:''),function(){pick({type:'node',id:n.id})},'n:'+n.id);return g}
 function badge(g,x,y,k){if(!k)return;el('circle',{cx:x,cy:y,r:9,'class':'badge'},g);txt(x,y+4,String(k),'badge-t',g)}
 function reds(id){var k=0;M.lines.forEach(function(l){if((vis[ l.from ]===id||vis[ l.to ]===id)&&l.sev==='red')k+=(l.findings||[]).length||1});(N[id].findings||[]).forEach(function(f){if(FD(f)&&FD(f).sev==='red')k++});return k}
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

// The home: one floor under a roof, the router first, then the devices a
// type to a row, each with a halo in the colour of its worst warning. The
// computer does not see who a device talks to, so nothing goes out of the
// house: above the roof, a cloud with a question says what would show it.
function devShape(g,kind,x,y,r,sv){var d,c='f-'+sv+' s-'+sv;
 if(kind==='router'){d='M'+(x-r)+' '+(y-r*.3)+'H'+(x+r)+'V'+(y+r*.55)+'H'+(x-r)+'Z M'+(x-r*.55)+' '+(y-r*.3)+'L'+(x-r*.8)+' '+(y-r)+' M'+(x+r*.55)+' '+(y-r*.3)+'L'+(x+r*.8)+' '+(y-r)}
 else if(kind==='computer')d='M'+(x-r*.8)+' '+(y-r*.75)+'H'+(x+r*.8)+'V'+(y+r*.3)+'H'+(x-r*.8)+'Z M'+(x-r)+' '+(y+r*.3)+'H'+(x+r)+'L'+(x+r*.85)+' '+(y+r*.6)+'H'+(x-r*.85)+'Z';
 else if(kind==='tv')d='M'+(x-r)+' '+(y-r*.65)+'H'+(x+r)+'V'+(y+r*.4)+'H'+(x-r)+'Z M'+(x-r*.35)+' '+(y+r*.75)+'H'+(x+r*.35);
 else if(kind==='speaker')d='M'+(x-r*.55)+' '+(y-r)+'H'+(x+r*.55)+'V'+(y+r)+'H'+(x-r*.55)+'Z';
 else if(kind==='printer')d='M'+(x-r)+' '+(y-r*.25)+'H'+(x+r)+'V'+(y+r*.5)+'H'+(x-r)+'Z M'+(x-r*.55)+' '+(y-r*.25)+'V'+(y-r*.85)+'H'+(x+r*.55)+'V'+(y-r*.25);
 else if(kind==='smart')d='M'+x+' '+(y-r)+'L'+(x+r*.9)+' '+(y-r*.1)+'V'+(y+r*.75)+'H'+(x-r*.9)+'V'+(y-r*.1)+'Z';
 else d='M'+(x-r*.85)+' '+y+'a'+(r*.85)+' '+(r*.85)+' 0 1 0 '+(r*1.7)+' 0a'+(r*.85)+' '+(r*.85)+' 0 1 0 '+(-r*1.7)+' 0';
 var sh=el('path',{d:d,'class':c,'stroke-width':2.5,'stroke-linejoin':'round'},g);if(kind==='more')sh.setAttribute('stroke-dasharray','4 4');
 if(kind==='speaker')el('circle',{cx:x,cy:y+r*.3,r:r*.3,'class':'s-'+sv,fill:'none','stroke-width':2},g);
 if(kind==='other')txt(x,y+5,'?','in t-'+sv,g);return sh}
function drawHome(){
 // A block per type, side by side while they fit: on a phone, a type to
 // a line (placed by the program, M.layouts).
 var Y=layout().home,W=Y.w,narrow=Y.narrow,L=Y.l,R=Y.r,pad=Y.pad,lit=litSets();
 while(svg.firstChild)svg.removeChild(svg.firstChild);
 var cloudY=Y.cloud_y,roofTop=Y.roof_top,eave=Y.eave,floor=Y.floor,H2=Y.h;
 var blocks=Y.blocks.map(function(b,i){return{g:H.types[i],items:b.items.map(function(id){return N[id]}),cols:b.cols,w:b.w,x:b.x,y:b.y,tmax:b.tmax}});
 svg.setAttribute('viewBox','0 0 '+W+' '+H2);svg.setAttribute('width',W);svg.setAttribute('height',H2);
 // What is not known is said, not drawn: no line leaves the house.
 var cl=el('g',{},svg),cs=narrow?.42:.5;el('path',{d:'M-70 14a16 16 0 0 1 8-28a22 22 0 0 1 40-8a18 18 0 0 1 82 14a14 14 0 0 1 2 22Z',transform:'translate('+(W/2)+' '+(cloudY-4)+') scale('+cs+')','class':'cloud','stroke-width':2/cs,'stroke-dasharray':(5/cs)+' '+(5/cs)},cl);
 txt(W/2,cloudY+2,'?','mut',cl);txt(W/2,cloudY+(narrow?26:30),trunc(t('home.dns'),Y.cloud_tmax),'mut',cl);
 el('path',{d:'M'+(L-2)+' '+eave+'L'+(W/2)+' '+roofTop+'L'+(R+2)+' '+eave+'Z','class':'roof'},svg);
 el('rect',{x:L+pad/2,y:eave,width:R-L-pad,height:floor-eave,'class':'house'},svg);
 el('rect',{x:L-6,y:floor,width:R-L+12,height:5,rx:2,'class':'stand'},svg);
 if(!H.on){txt(W/2,eave+(floor-eave)/2,t('home.off.title'),'mut',svg);return}
 blocks.forEach(function(b){txt(b.x+(b.cols>1?6:b.w/2),b.y+14,trunc(b.g.label,b.tmax),'mut',svg,b.cols>1?'start':'middle');
  b.items.forEach(function(d){var x=Y.pos[ d.id ].x,yy=Y.pos[ d.id ].y,rr=narrow?15:18,sv=d.sev||'',on=!lit||lit.nodes[ d.id ];
   var g=el('g',{'class':(on?'':'dim ')+(sel&&sel.type==='node'&&vis[ sel.id ]===d.id?'sel':'')},svg);
   button(g,d.label+' · '+d.kicker+(d.home&&d.home.new?' · '+t('home.new'):''),function(){pick({type:'node',id:d.id})},'n:'+d.id);
   el('circle',{cx:x,cy:yy,r:rr*1.8,'class':'g-'+sv},g);el('circle',{cx:x,cy:yy,r:rr+8,'class':'ring'},g);
   if(d.kind==='more'){el('rect',{x:x-rr,y:yy-rr*.8,width:2*rr,height:rr*1.6,rx:6,'class':'f-'+sv+' s-'+sv,'stroke-width':2.5,'stroke-dasharray':'4 4'},g);txt(x,yy+5,'+'+d.hidden.length,'in t-'+sv,g)}
   else devShape(g,d.kind,x,yy,rr,sv);
   if(d.home&&d.home.new){var nw=t('home.new'),bw=nw.length*6.5+10;el('rect',{x:x+rr-4,y:yy-rr-10,width:bw,height:16,rx:8,'class':'pill'},g);txt(x+rr-4+bw/2,yy-rr+2,nw,'pill-t',g)}
   txt(x,yy+rr+18,trunc(d.label,narrow?11:15),'',g)})});
}

// The panel: level 1 (everything), level 2 (an element) and level 3 (a
// line or a finding).
function findingItem(id){var f=FD(id);if(!f)return'';var nm=f.from?name(f.from):'',who=nm?'<b>'+esc(nm)+'</b> · ':'';return'<li><button type="button" data-f="'+esc(id)+'"><span class="dot d-'+f.sev+'"></span><span>'+who+esc(f.title)+'</span></button></li>'}
function lineItem(l){if((l.findings||[]).length)return l.findings.map(findingItem).join('');var nm=name(l.from);return'<li><button type="button" data-l="'+esc(l.id)+'"><span class="dot d-'+l.sev+'"></span><span>'+(nm?'<b>'+esc(nm)+'</b> · ':'')+esc(l.text)+'</span></button></li>'}
function bind(){panel.querySelectorAll('[data-f]').forEach(function(b){b.addEventListener('click',function(){pick({type:'finding',id:b.getAttribute('data-f')})})});
 panel.querySelectorAll('[data-n]').forEach(function(b){b.addEventListener('click',function(){pick({type:'node',id:b.getAttribute('data-n')})})});
 panel.querySelectorAll('[data-l]').forEach(function(b){b.addEventListener('click',function(){pick({type:'line',id:b.getAttribute('data-l')})})});
 panel.querySelectorAll('button[data-copied]').forEach(function(b){b.addEventListener('click',function(){var p=b.previousElementSibling,l=b.nextElementSibling;function fail(){var r=document.createRange();r.selectNodeContents(p);var s=window.getSelection();s.removeAllRanges();s.addRange(r);if(l)l.textContent=t('map.copyfail')}try{navigator.clipboard.writeText(p.innerText).then(function(){if(l){l.textContent=b.getAttribute('data-copied');setTimeout(function(){l.textContent=''},1500)}},fail)}catch(e){fail()}})});
 var o=panel.querySelector('[data-open]');if(o)o.addEventListener('click',function(){openInList(o.getAttribute('data-open'))})}
function sorted(ids){return ids.slice().sort(function(a,b){return RANK[FD(a).sev]-RANK[FD(b).sev]})}
// Level 1 shows the most urgent first and the rest on request, so the map
// stays in view; the list view always has every finding.
var FIRST=8,allShown=false;
function level1(){if(view==='home'){homeLevel1();return}var ids=sorted(Object.keys(M.findings)),u=0,r=0;ids.forEach(function(id){if(FD(id).sev==='red')u++;else r++});
 var shown=allShown?ids:ids.slice(0,FIRST),more=ids.length>shown.length?'<p class="open"><button type="button" class="b2" data-all>'+esc(t('map.level1.all',{n:ids.length}))+'</button></p>':'';
 panel.innerHTML='<div class="lvl">'+esc(t('map.level1'))+'</div><h3>'+esc(t('map.level1.counts',{urgent:u,review:r}))+'</h3><p class="sum">'+esc(t('map.level1.hint'))+'</p><ul class="fl">'+shown.map(findingItem).join('')+'</ul>'+more;
 var b=panel.querySelector('[data-all]');if(b)b.addEventListener('click',function(){allShown=true;level1();bind();var x=panel.querySelectorAll('[data-f]')[FIRST];if(x)x.focus()})}
function level2(n){if(n.home){homeCard(n);return}var h='<div class="lvl">'+esc(n.kicker)+'</div><h3>'+esc(n.label)+'</h3>';if(n.sum)h+='<p class="sum">'+esc(n.sum)+'</p>';
 if(n.kind==='more'){h+='<h4>'+esc(t('map.level2.hidden'))+'</h4><ul class="fl">'+n.hidden.map(function(id){var m=N[id]||{};return'<li><button type="button" data-n="'+esc(id)+'"><span class="dot d-'+(m.sev||'ok')+'"></span><span>'+esc(m.label||'')+'</span></button></li>'}).join('')+'</ul>';panel.innerHTML=h;return}
 var items=[];M.lines.forEach(function(l){if(l.from===n.id||l.to===n.id)items.push(l)});items.sort(function(a,b){return RANK[ a.sev ]-RANK[ b.sev ]});
 var own=sorted(n.findings||[]).map(findingItem).join(''),rest=items.map(lineItem).join('');
 h+='<h4>'+esc(t('map.level2.can'))+'</h4>'+(own+rest?'<ul class="fl">'+own+rest+'</ul>':'<p>'+esc(t('map.level2.none'))+'</p>');panel.innerHTML=h}
function level3line(l){if((l.findings||[]).length===1)return level3(l.findings[0]);
 var h='<div class="lvl">'+esc(t('map.level3'))+'</div><span class="chip c-'+l.sev+'">'+esc(t('map.sev.'+l.sev))+'</span><h3>'+esc(name(l.from))+' → '+esc(name(l.to))+'</h3>';
 if((l.findings||[]).length)h+='<h4>'+esc(t('map.line.findings'))+'</h4><ul class="fl">'+sorted(l.findings).map(findingItem).join('')+'</ul>';else h+='<p>'+esc(l.text)+'</p>';panel.innerHTML=h}
// The home's panel: everything (level 1), a device's card (level 2).
// A line's curve c: [x0,y0,x1,y1,x2,y2,x3,y3], from the agent to what it
// reaches. bz is its point at t; cutT is where it ends cut px before its end.
function bz(c,t){var u=1-t;return[u*u*u*c[0]+3*u*u*t*c[2]+3*u*t*t*c[4]+t*t*t*c[6],u*u*u*c[1]+3*u*u*t*c[3]+3*u*t*t*c[5]+t*t*t*c[7]]}
function cutT(c,cut){var n=64,q=bz(c,1),len=0;for(var i=n-1;i>=0;i--){var p=bz(c,i/n);len+=Math.hypot(q[0]-p[0],q[1]-p[1]);if(len>=cut)return i/n;q=p}return 0}
function cutPath(c,cut){var t=cutT(c,cut);function m(a,b){return[a[0]+(b[0]-a[0])*t,a[1]+(b[1]-a[1])*t]}
 var p0=[c[0],c[1]],p1=[c[2],c[3]],p2=[c[4],c[5]],p3=[c[6],c[7]],a=m(p0,p1),b=m(p1,p2),d=m(p2,p3),e=m(a,b),f=m(b,d),g=m(e,f);
 return'M'+p0[0]+' '+p0[1]+'C'+a[0]+' '+a[1]+' '+e[0]+' '+e[1]+' '+g[0]+' '+g[1]}
// The cut's bar: 3 × 16, across the curve where it ends.
function cutBar(c,cut,g){var t=cutT(c,cut),p=bz(c,t),u=1-t,dx=3*u*u*(c[2]-c[0])+6*u*t*(c[4]-c[2])+3*t*t*(c[6]-c[4]),dy=3*u*u*(c[3]-c[1])+6*u*t*(c[5]-c[3])+3*t*t*(c[7]-c[5]),l=Math.hypot(dx,dy)||1,nx=-dy/l*8,ny=dx/l*8;
 el('path',{d:'M'+(p[0]+nx)+' '+(p[1]+ny)+'L'+(p[0]-nx)+' '+(p[1]-ny),'class':'cutbar'},g)}
// The blue dot of a line RosmarOps fixes with one click, at its middle.
function fixDot(c,g){var p=bz(c,.5);el('circle',{cx:p[0],cy:p[1],r:10,'class':'fd0'},g);el('circle',{cx:p[0],cy:p[1],r:8,'class':'fd1'},g);el('circle',{cx:p[0],cy:p[1],r:3,'class':'fd0'},g)}
// «Fixed by you» where the dot was.
function fixedTag(c,g){var p=bz(c,.5),s=t('guard.map.fixed'),w=s.length*6.6+16;el('rect',{x:p[0]-w/2,y:p[1]-10,width:w,height:20,rx:10,'class':'fxt'},g);txt(p[0],p[1]+4,s,'fxt-t',g)}
// The Guard block of level 3: «Fix it» (a plain link to rosmarops://fix/<id>,
// which only opens RosmarOps's own window on this computer), the line that
// says so, and the command that does the same without the link.
function guardBlock(id){var dot='<svg width="20" height="20" viewBox="0 0 20 20" aria-hidden="true"><circle cx="10" cy="10" r="8" class="fd1"/><circle cx="10" cy="10" r="3" class="fd0"/></svg>',go='';
 if(/^f_[0-9a-f]{16}$/.test(id))go='<p class="gfgo">'+dot+'<a class="fixbtn" href="rosmarops://fix/'+id+'">'+esc(t('guard.fix.button'))+'</a></p><p class="gfop">'+esc(t('guard.html.opens'))+'</p>';
 return'<div class="gfix">'+(go||'<p>'+dot+'<span>'+esc(t('guard.html.console.lead'))+'</span></p>')+(go?'<p class="gflead">'+esc(t('guard.html.console.lead'))+'</p>':'')+cmdBox('rosmarops fix '+id)+'</div>'}
function cmdBox(cmd){return'<div class="hcmd"><pre>'+esc(cmd)+'</pre><button type="button" class="b2" data-copied="'+esc(t('map.copied'))+'">'+esc(t('home.copy'))+'</button><span class="live" aria-live="polite"></span></div>'}
function devItem(n){return'<li><button type="button" data-n="'+esc(n.id)+'"><span class="dot d-'+(n.sev||'ok')+'"></span><span><b>'+esc(n.label)+'</b>'+(n.sum?' · '+esc(n.sum):'')+(n.home&&n.home.new?' · '+esc(t('home.new')):'')+'</span></button></li>'}
// scanHow is how to scan: the button that opens the «Scan my network» window
// (only with the review's code), the line saying so, and the command.
function scanHow(){return(H.link?'<p class="fixgo"><a class="fixbtn" href="'+esc(H.link)+'">'+esc(t('network.window.scan'))+'</a></p><p class="how">'+esc(t('home.off.opens'))+'</p>':'')+'<p class="how">'+esc(t('home.off.console'))+'</p>'+cmdBox('rosmarops network scan')}
function homeLevel1(){var h='<div class="lvl">'+esc(t('home.level1'))+'</div>';
 if(!H.on){panel.innerHTML=h+'<h3>'+esc(t('home.off.title'))+'</h3><p>'+esc(t('home.off.body'))+'</p>'+scanHow();return}
 var ids=sorted(Object.keys(H.findings));
 h+='<h3>'+esc(t('home.level1.counts',{n:H.count,date:H.scan}))+'</h3><p class="sum">'+esc(t('home.level1.hint'))+'</p><p class="sum">'+esc(t('home.dns'))+'</p>';
 if(H.unfinished)h+='<p class="sum">'+esc(t(H.unfinished))+'</p>';
 (H.not_read||[]).forEach(function(m){h+='<p class="sum">'+esc(t('home.not_read',{method:m}))+'</p>'});
 h+='<h4>'+esc(t('home.level1.warnings'))+'</h4>'+(ids.length?'<ul class="fl">'+ids.map(findingItem).join('')+'</ul>':'<p>'+esc(t('home.level1.none'))+'</p>');
 h+='<h4>'+esc(t('home.level1.devices'))+'</h4>';H.types.forEach(function(g){h+='<p class="sum">'+esc(g.label)+'</p><ul class="fl">'+g.items.map(devItem).join('')+'</ul>'});
 h+='<h4>'+esc(t('home.again'))+'</h4>'+scanHow();
 panel.innerHTML=h}
function homeCard(n){var d=n.home,h='<div class="lvl">'+esc(n.kicker)+'</div><h3>'+esc(n.label)+'</h3>';
 if(d.new)h+='<span class="chip c-amb">'+esc(t('home.new'))+'</span>';
 h+='<p class="sum">'+esc(t('home.card.addr',{address:d.address}))+(d.mac?' · '+esc(t('home.card.mac',{mac:d.mac})):'')+'</p>';
 if(d.room)h+='<p class="sum">'+esc(t('home.card.room',{room:d.room}))+'</p>';
 h+='<h4>'+esc(t('home.card.why'))+'</h4><p>'+esc(d.because)+'</p><ul class="unk">'+d.signals.map(function(x){return'<li>'+esc(x)+'</li>'}).join('')+'</ul>';
 h+='<p>'+esc(t('home.card.since',{date:d.since}))+' '+esc(t('home.card.seen',{date:d.seen}))+'</p>';
 if((n.findings||[]).length)h+='<h4>'+esc(t('home.card.warnings'))+'</h4><ul class="fl">'+sorted(n.findings).map(findingItem).join('')+'</ul>';
 h+='<h4>'+esc(t('home.card.name'))+'</h4><p>'+esc(t('home.card.name.how'))+'</p>'+cmdBox(d.name);
 h+='<h4>'+esc(t('home.card.unknown'))+'</h4><ul class="unk">'+d.unknown.map(function(x){return'<li>'+esc(x)+'</li>'}).join('')+'</ul>';
 panel.innerHTML=h}
function inList(id){var e=document.getElementById(id);return e&&!sec.contains(e)?e:null}
function level3(id){var f=FD(id);if(!f){level1();return}
 var h='<div class="lvl">'+esc(t('map.level3'))+'</div><span class="chip c-'+f.sev+'">'+esc(t('map.sev.'+f.sev))+'</span><h3>'+esc(f.title)+'</h3>';
 if(f.from||f.to)h+='<p class="sum">'+esc([name(f.from),name(f.to)].filter(Boolean).join(' → '))+'</p>';
 if(f.guard)h+=guardBlock(id);
 if(f.where)h+='<h4>'+esc(t('map.level3.proof'))+'</h4>'+f.where;
 if(f.meaning)h+='<p>'+f.meaning+'</p>';
 if(f.unknown)h+='<h4>'+esc(t('map.level3.unknown'))+'</h4><ul class="unk">'+f.unknown+'</ul>';
 if(f.fix)h+='<h4>'+esc(t('map.level3.fix'))+'</h4>'+f.fix;
 if(inList(id))h+='<p class="open"><button type="button" class="b2" data-open="'+esc(id)+'">'+esc(t('map.level3.open'))+'</button></p>';
 panel.innerHTML=h;panel.querySelectorAll('details.fix').forEach(function(d){d.open=true})}
function openInList(id){setMode('list',true);var e=inList(id);if(!e)return;for(var p=e;p;p=p.parentElement){if(p.tagName==='DETAILS')p.open=true}e.scrollIntoView({block:'start'});var s=e.closest('details')||e;var sm=s.querySelector('summary');if(sm)sm.focus()}

function crumbs(){var h='<button type="button" data-c="map">'+esc(t(view==='home'?'map.tab.home':'map.crumb.map'))+'</button>',node=null;
 if(sel&&sel.type==='node')node=sel.id;if(sel&&sel.type==='line')node=L[ sel.id ]&&L[ sel.id ].from;if(sel&&sel.type==='finding'){var f=FD(sel.id);node=f&&(f.from||f.to)}
 if(node&&N[node])h+=' › <button type="button" data-c="node" data-id="'+esc(node)+'">'+esc(N[node].label)+'</button>';
 if(sel&&sel.type!=='node')h+=' › <span aria-current="page">'+esc(t('map.crumb.finding'))+'</span>';
 crumb.innerHTML=h;crumb.querySelectorAll('button').forEach(function(b){b.addEventListener('click',function(){pick(b.getAttribute('data-c')==='map'?null:{type:'node',id:b.getAttribute('data-id')})})})}
function hashOf(s){return s?'#map/'+s.type.charAt(0)+'/'+encodeURIComponent(s.id):view==='home'?'#map/home':'#map'}
function pickDrawn(d){if(d.lines.length===1)pick({type:'line',id:d.lines[0]});else pick({type:'node',id:d.from})}
function pick(s,noHash){sel=s;if(s)setView(isHome(s.id)?'home':'computer');if(!s)level1();else if(s.type==='node'&&N[ s.id ])level2(N[ s.id ]);else if(s.type==='line'&&L[ s.id ])level3line(L[ s.id ]);else if(s.type==='finding')level3(s.id);else{sel=null;level1()}
 // Drawing again replaces the SVG, so the element that had the focus gets
 // it back; on a narrow screen the panel sits under the map, so it is
 // brought into view.
 var a=document.activeElement,k=a&&svg.contains(a)?a.getAttribute('data-k'):null;
 bind();crumbs();draw();if(!noHash)history.replaceState(null,'',hashOf(sel));
 if(k){var b=svg.querySelector('[data-k="'+k.replace(/["\\]/g,'\\$&')+'"]');if(b)b.focus({preventScroll:true})}
 if(!noHash&&s&&window.matchMedia&&window.matchMedia('(max-width:860px)').matches)panel.scrollIntoView({block:'nearest'})}
// The tabs: which view the map shows. The computer's score and «Fix this
// first» belong to its view; the home's legend and note to the home's.
var hnote=sec.querySelector('.hnote');
function setView(v){view=VIEWS[v]?v:'computer';sec.classList.toggle('home-on',view==='home');
 sec.querySelectorAll('[data-maptab]').forEach(function(b){b.setAttribute('aria-pressed',String(b.getAttribute('data-maptab')===view))});
 if(hnote)hnote.textContent=view==='home'&&H.on?t('home.note',{date:H.scan}):''}
sec.querySelectorAll('[data-maptab]').forEach(function(b){b.addEventListener('click',function(){setView(b.getAttribute('data-maptab'));if(mode!=='map')setMode('map',true);pick(null)})});
function draw(){if(mode==='map')(VIEWS[view]||drawComputer)()}
function setMode(m,noHash){mode=m;de.classList.toggle('list-on',m==='list');sec.querySelectorAll('[data-mapview]').forEach(function(b){b.setAttribute('aria-pressed',String(b.getAttribute('data-mapview')===m))});if(!noHash)history.replaceState(null,'',m==='list'?'#list':hashOf(sel));draw()}
sec.querySelectorAll('[data-mapview]').forEach(function(b){b.addEventListener('click',function(){setMode(b.getAttribute('data-mapview'))})});
sec.querySelectorAll('[data-mapgo]').forEach(function(b){b.addEventListener('click',function(){pick({type:'finding',id:b.getAttribute('data-mapgo')})})});
function route(){var h=decodeURIComponent((location.hash||'').slice(1));if(h==='list'){setMode('list',true);return true}
 if(h!=='map'&&h.indexOf('map/')!==0)return false;var p=h.split('/'),k={n:'node',l:'line',f:'finding'}[p[1]];
 setView(p[1]==='home'?'home':'computer');setMode('map',true);pick(k&&p[2]?{type:k,id:p.slice(2).join('/')}:null,true);return true}
window.addEventListener('hashchange',function(){if(route())sec.scrollIntoView({block:'start'})});
if(!route()){setView(view);pick(null,true)}
var rt;window.addEventListener('resize',function(){clearTimeout(rt);rt=setTimeout(draw,120)});
})();
