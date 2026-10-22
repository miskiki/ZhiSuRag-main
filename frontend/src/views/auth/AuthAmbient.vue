<template>
  <canvas ref="canvasRef" class="auth-ambient" aria-hidden="true"></canvas>
</template>

<script setup>
import { ref, onMounted, onBeforeUnmount } from 'vue'

const emit = defineEmits(['motion-change'])
const canvasRef = ref(null)
let cleanup = () => {}
let toggle = () => {}
defineExpose({ toggle: () => toggle() })

onMounted(() => {
const canvas = canvasRef.value
const ctx = canvas.getContext('2d')
if (!ctx) return
const buffer = document.createElement('canvas')
const base = buffer.getContext('2d')
if (!base) return
const preference = matchMedia('(prefers-reduced-motion: reduce)')
let paused=preference.matches,W=0,H=0,cx=0,cy=0,radius=0,time=0,lastFrame=0,raf=0,previous=-1,seed=26;
let dx=0,dy=0,vx=0,vy=0,expansion=0,ev=0,lastTrail=-1;
const groups=[],paths=[],streaks=[],trails=[],ripples=[];
const TAU=Math.PI*2;
function random(){seed=(seed*1664525+1013904223)>>>0;return seed/4294967296;}
function cubic(a,b,c,d,p){const q=1-p;return q*q*q*a+3*q*q*p*b+3*q*p*p*c+p*p*p*d;}
function along(e,p){return [cubic(e.a.x,e.c1x,e.c2x,e.b.x,p),cubic(e.a.y,e.c1y,e.c2y,e.b.y,p)];}
function resetSpring(){dx=dy=vx=vy=expansion=ev=0;previous=lastTrail=-1;trails.length=ripples.length=0;}
function arrive(angle,strength,t){vx-=Math.cos(angle)*strength*64;vy-=Math.sin(angle)*strength*64;ev+=strength*.035;if(t-lastTrail>.04||strength>.4){trails.push({angle,t,strength});ripples.push({angle,t,strength});lastTrail=t;}while(trails.length>90)trails.shift();while(ripples.length>32)ripples.shift();}
function settle(delta){const steps=Math.max(1,Math.ceil(delta/.012)),step=delta/steps;for(let i=0;i<steps;i++){vx+=(-484*dx-26*vx)*step;vy+=(-484*dy-26*vy)*step;dx+=vx*step;dy+=vy*step;ev+=(-784*expansion-24*ev)*step;expansion+=ev*step;}dx=Math.max(-3,Math.min(3,dx));dy=Math.max(-3,Math.min(3,dy));expansion=Math.max(-.004,Math.min(.004,expansion));}
function makePath(a,b,phase,speed){const distance=b.x-a.x,angle=Math.atan2(b.y-cy,b.x-cx),endsAtCircle=b.port;return {a,b,phase,speed,opacity:.045+random()*.08,c1x:a.x+distance*.4,c1y:a.y,c2x:endsAtCircle?b.x+Math.sin(angle)*64:b.x-distance*.35,c2y:endsAtCircle?b.y-Math.cos(angle)*64:b.y,angle};}
function build(){
 seed=26;groups.length=paths.length=streaks.length=0;resetSpring();cx=W/2;cy=H/2+(W>800?(window.innerHeight<=780?15:17):15);
 // Keep a compact ring independent of form mode and full-page background size.
 const chromeHeight=W>800?(window.innerHeight<=780?114:142):118;
 const sceneHeight=Math.max(400,Math.min(H,window.innerHeight)-chromeHeight);
 radius=W>800?Math.max(260,Math.min(280,sceneHeight*.42,W*.215)):260;
 const top=Math.max(42,H*.13),bottom=H-Math.max(42,H*.10),counts=[22,16,6,10,26],columns=[.025,.17,0,0,.975];
 counts.forEach((count,column)=>{const nodes=[];for(let i=0;i<count;i++){const p=(i+.5)/count;let x=W*columns[column],y=top+(bottom-top)*p;if(column===1)x+=W*.02*(1-(p*2-1)**2);let angle=0;if(column===2||column===3){angle=column===2?Math.PI*(1.34-i/(count-1)*.68):Math.PI*(-.38+i/(count-1)*.76);x=cx+Math.cos(angle)*radius;y=cy+Math.sin(angle)*radius;}nodes.push({x,y,port:column===2||column===3,angle,phase:.5+i/count*2.9,column});}groups.push(nodes);});
 for(const [from,to,connections] of [[0,1,4],[1,2,12]])for(const target of groups[to]){const chosen=new Set();while(chosen.size<connections)chosen.add(Math.floor(random()*groups[from].length));for(const i of chosen)paths.push(makePath(groups[from][i],target,random(),.10+random()*.12));}
 for(const source of groups[4]){const chosen=new Set();while(chosen.size<3)chosen.add(Math.floor(random()*groups[3].length));for(const i of chosen)paths.push(makePath(source,groups[3][i],random(),.10+random()*.12));}
 for(let i=0;i<72;i++){const target=groups[3][i%groups[3].length],source={x:Math.max(W+35,cx+radius+80),y:target.y+(random()-.5)*110};const path=makePath(source,target,random(),.17+random()*.22);path.opacity=.025+random()*.04;path.bright=random()>.5;streaks.push(path);}
 drawBase();
}
function drawBase(){
 base.clearRect(0,0,W,H);base.fillStyle='#ffffff';base.fillRect(0,0,W,H);
 const light=base.createRadialGradient(cx,cy,radius*.65,cx,cy,Math.max(W*.62,radius*1.5));light.addColorStop(0,'#e4f8ed70');light.addColorStop(1,'#ffffff00');base.fillStyle=light;base.fillRect(0,0,W,H);
 for(const e of [...paths,...streaks]){base.beginPath();base.moveTo(e.a.x,e.a.y);base.bezierCurveTo(e.c1x,e.c1y,e.c2x,e.c2y,e.b.x,e.b.y);base.strokeStyle='rgba(85,152,114,'+e.opacity+')';base.lineWidth=.7;base.stroke();}
 for(const group of groups)for(const dot of group){base.beginPath();base.arc(dot.x,dot.y,dot.port?2.3:1.1,0,TAU);base.fillStyle=dot.port?'#51c88e75':'#93b6a359';base.fill();}
}
function ring(t){
 ctx.save();ctx.translate(cx+dx,cy+dy);ctx.scale(1+expansion,1+expansion);
 const fill=ctx.createRadialGradient(0,0,radius*.12,0,0,radius);fill.addColorStop(0,'#ffffff');fill.addColorStop(1,'#fcfefdfd');ctx.fillStyle=fill;ctx.beginPath();ctx.arc(0,0,radius*.978,0,TAU);ctx.fill();
 for(const [scale,color,width] of [[.961,'#00b75e0e',.65],[.994,'#33bd7a4d',.8],[1.008,'#8ad9ad5c',.8],[1.037,'#00b75e12',.55]]){ctx.beginPath();ctx.arc(0,0,radius*scale,0,TAU);ctx.strokeStyle=color;ctx.lineWidth=width;ctx.stroke();}
 for(let i=0;i<3;i++){const angle=t*.34+i*TAU/3;ctx.beginPath();ctx.arc(0,0,radius*1.008,angle,angle+(i===0?.28:.16));ctx.strokeStyle=i===0?'#00c566b3':'#3dcc858c';ctx.lineWidth=i===0?1.6:1.15;ctx.stroke();}
 for(const trail of trails){const age=t-trail.t;if(age<0||age>2.4)continue;const angle=trail.angle+age*.62,opacity=(1-age/2.4)*Math.min(.85,.30+trail.strength);ctx.beginPath();ctx.arc(0,0,radius*1.012,angle-.032,angle+.05);ctx.strokeStyle='rgba(0,197,102,'+opacity+')';ctx.lineWidth=1.15+trail.strength*.55;ctx.stroke();}
 for(const ripple of ripples){const age=t-ripple.t;if(age<0||age>.5)continue;const opacity=(1-age/.5)*Math.min(.62,ripple.strength*.65),x=Math.cos(ripple.angle)*radius,y=Math.sin(ripple.angle)*radius;ctx.beginPath();ctx.arc(x,y,2+age*18,0,TAU);ctx.strokeStyle='rgba(0,197,102,'+opacity+')';ctx.lineWidth=.6;ctx.stroke();}
 ctx.restore();
}
function render(t){
 if(!W||!H)return;const dt=previous<0?0:Math.max(0,Math.min(.10,t-previous)),cycle=Math.floor(t/4.8),clock=t%4.8;
 if(previous>=0){for(const e of [...paths,...streaks])if(e.b.port&&(t*e.speed+e.phase)%1<(previous*e.speed+e.phase)%1)arrive(e.angle,.023,t);for(const node of [...groups[2],...groups[3]])if(node.lastCycle!==cycle&&clock>=node.phase&&clock-node.phase<.13){node.lastCycle=cycle;arrive(node.angle,.48,t);}}settle(dt);previous=t;
 ctx.clearRect(0,0,W,H);ctx.drawImage(buffer,0,0,W,H);
 for(const e of paths){const p=(t*e.speed+e.phase)%1,a=along(e,Math.max(0,p-.018)),b=along(e,p);ctx.beginPath();ctx.moveTo(a[0],a[1]);ctx.lineTo(b[0],b[1]);ctx.strokeStyle='#38b67b70';ctx.lineWidth=.8;ctx.stroke();}
 for(const e of streaks){const p=(t*e.speed+e.phase)%1,a=along(e,Math.max(0,p-(e.bright?.04:.018))),b=along(e,p);ctx.beginPath();ctx.moveTo(a[0],a[1]);ctx.lineTo(b[0],b[1]);ctx.strokeStyle=e.bright?'#00c56680':'#59b98c33';ctx.lineWidth=e.bright?.9:.6;ctx.stroke();}
 ring(t);
 for(const node of [...groups[2],...groups[3]]){const pulse=Math.exp(-Math.pow(clock-node.phase,2)/.035);if(pulse>.05){const glow=ctx.createRadialGradient(node.x,node.y,0,node.x,node.y,14);glow.addColorStop(0,'rgba(0,197,102,'+pulse*.22+')');glow.addColorStop(1,'rgba(0,197,102,0)');ctx.fillStyle=glow;ctx.fillRect(node.x-14,node.y-14,28,28);}ctx.beginPath();ctx.arc(node.x,node.y,2.3,0,TAU);ctx.fillStyle='rgba(0,177,91,'+(.32+pulse*.55)+')';ctx.fill();}
}
function resize(){const size=canvas.getBoundingClientRect();W=size.width;H=size.height;const ratio=Math.min(devicePixelRatio||1,2);canvas.width=buffer.width=Math.round(W*ratio);canvas.height=buffer.height=Math.round(H*ratio);ctx.setTransform(ratio,0,0,ratio,0,0);base.setTransform(ratio,0,0,ratio,0,0);build();render(time);}
function animate(now){raf=0;if(paused||document.hidden)return;if(!lastFrame)lastFrame=now;const delta=now-lastFrame;if(delta>=1000/30){time+=Math.min(delta/1000,.10);lastFrame=now;render(time);}raf=requestAnimationFrame(animate);}

function syncMotion() {
  emit('motion-change', paused)
  if (raf) cancelAnimationFrame(raf)
  raf = 0
  lastFrame = 0
  if (!paused && !document.hidden) raf = requestAnimationFrame(animate)
}
toggle = () => { paused = !paused; syncMotion() }
const changePreference = event => { paused = event.matches; syncMotion() }
preference.addEventListener('change', changePreference)
document.addEventListener('visibilitychange', syncMotion)
const observer = new ResizeObserver(resize)
observer.observe(canvas)
syncMotion()
cleanup = () => {
  cancelAnimationFrame(raf)
  observer.disconnect()
  preference.removeEventListener('change', changePreference)
  document.removeEventListener('visibilitychange', syncMotion)
}
})
onBeforeUnmount(() => cleanup())
</script>

<style scoped>
.auth-ambient { display: block; width: 100%; height: 100%; }
</style>
