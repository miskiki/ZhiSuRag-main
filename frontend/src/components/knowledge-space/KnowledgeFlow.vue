<template>
  <div class="knowledge-flow" :style="{ opacity: strength }" aria-hidden="true">
    <canvas ref="canvas" />
  </div>
</template>

<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, watch } from 'vue'

const props = defineProps<{ paused: boolean; strength: number; scene: string }>()
const emit = defineEmits<{ 'reduced-motion': [value: boolean] }>()
const canvas = ref<HTMLCanvasElement>()
let dispose = () => {}
let sync = () => {}
let refresh = () => {}
watch(() => [props.paused, props.scene], () => { refresh(); sync() }, { flush: 'post' })

onMounted(() => {
  const surface = canvas.value!
  const context = surface.getContext('2d')
  if (!context) return
  const ctx = context
  const preference = matchMedia('(prefers-reduced-motion: reduce)')
  type Point = { x: number; y: number }
  type Path = { a: Point; b: Point; c: Point; d: Point }
  let width = 0, height = 0, sidebarWidth = 236
  let frame = 0, time = 0, last = 0, drawn = 0
  let clearances: Path[] = []
  const point = (path: Path, t: number): Point => {
    const q = 1 - t
    return { x: q**3*path.a.x + 3*q*q*t*path.b.x + 3*q*t*t*path.c.x + t**3*path.d.x,
      y: q**3*path.a.y + 3*q*q*t*path.b.y + 3*q*t*t*path.c.y + t**3*path.d.y }
  }
  function stroke(path: Path, start = 0, end = 1) {
    ctx.beginPath()
    if (start === 0 && end === 1) {
      ctx.moveTo(path.a.x,path.a.y)
      ctx.bezierCurveTo(path.b.x,path.b.y,path.c.x,path.c.y,path.d.x,path.d.y)
    } else {
      for(let i=0;i<=12;i++){
        const p=point(path,start+(end-start)*i/12)
        if(i)ctx.lineTo(p.x,p.y);else ctx.moveTo(p.x,p.y)
      }
    }
    ctx.stroke()
  }
  function packet(path: Path, phase: number, duration: number, color = '69,145,105') {
    const head=(time/duration+phase)%1
    for(let i=0;i<5;i++){
      const end=head-i*.007
      if(end<=0)continue
      ctx.strokeStyle=`rgba(${color},${.62*(1-i/5)})`
      ctx.lineWidth=i===0?1.8:1.3
      stroke(path,Math.max(0,end-.007),end)
    }
  }
  function wash(x: number,y: number,radius: number,color: string) {
    const gradient=ctx.createRadialGradient(x,y,0,x,y,radius)
    gradient.addColorStop(0,color);gradient.addColorStop(1,'rgba(255,255,255,0)')
    ctx.fillStyle=gradient;ctx.fillRect(0,0,width,height)
  }
  function rebuild() {
    const bounds=surface.getBoundingClientRect()
    width=bounds.width;height=bounds.height
    if(!width || !height)return
    sidebarWidth=document.querySelector('.aside_box')?.getBoundingClientRect().width ?? 236
    const ratio=Math.min(devicePixelRatio || 1,1.5)
    surface.width=Math.round(width*ratio);surface.height=Math.round(height*ratio)
    ctx.setTransform(ratio,0,0,ratio,0,0)
    const main=Math.max(0,width-sidebarWidth)
    // Stronger moving signals sit in real layout gaps rather than behind copy.
    const hero=document.querySelector('.design-hero')?.getBoundingClientRect()
    const stats=document.querySelector('.wb-stats')?.getBoundingClientRect()
    const filters=document.querySelector('.resource-filters')?.getBoundingClientRect()
    const gaps=[hero ? hero.top-12 : filters ? filters.bottom+10 : 90,stats ? stats.bottom+12 : -1]
    clearances=gaps.filter(y=>y>76 && y<height-50).map(y=>({
      a:{x:sidebarWidth+15,y},b:{x:sidebarWidth+main*.34,y:y-7},
      c:{x:sidebarWidth+main*.72,y:y+7},d:{x:width-24,y},
    }))
    render()
  }
  function line(x: number,y: number,x2: number,y2: number) {
    ctx.beginPath();ctx.moveTo(x,y);ctx.lineTo(x2,y2);ctx.stroke()
  }
  function drawContourField() {
    // A continuous, ordered vector manifold. No text, document or speech motifs.
    for(const band of [0,1])for(let lane=0;lane<13;lane++){
      const spread=lane*10
      const drift=Math.sin(time*.35+lane*.13)*7
      const baseline=band===0 ? height*.26 : height*.88
      const path={a:{x:-80,y:baseline+spread},
        b:{x:width*.26,y:baseline-130+spread+drift},
        c:{x:width*.72,y:baseline+145-spread*.25-drift},
        d:{x:width+90,y:baseline-70+spread*.6}}
      const color=band===0 ? '94,143,165' : '68,147,124'
      ctx.strokeStyle=`rgba(${color},${lane%4===0?.24:.105})`
      ctx.lineWidth=lane%4===0?1:.65;stroke(path)
      if(lane%4===0)packet(path,lane*.07+band*.35,7+band,color)
    }
  }
  function drawVectorLattice() {
    // Consistent isometric coordinates express semantic neighbourhoods.
    const centers=[{x:sidebarWidth*.44,y:height*.64,size:14,rows:8,cols:6},
      {x:width-68,y:height*.48,size:17,rows:9,cols:9}]
    centers.forEach((center,index)=>{
      ctx.save();ctx.translate(center.x,center.y)
      const step=center.size, phase=(time/4+index*.4)%1
      for(let row=0;row<center.rows;row++)for(let col=0;col<center.cols;col++){
        const x=(col-row)*step,y=(col+row)*step*.48
        const emphasis=Math.max(0,1-Math.abs((col+row)/(center.rows+center.cols-2)-phase)*5)
        ctx.strokeStyle=`rgba(103,151,169,${.11+emphasis*.16})`;ctx.lineWidth=.7
        if(col<center.cols-1)line(x,y,x+step,y+step*.48)
        if(row<center.rows-1)line(x,y,x-step,y+step*.48)
        ctx.beginPath();ctx.arc(x,y,emphasis>.6?2.3:1.15,0,Math.PI*2)
        ctx.fillStyle=`rgba(${emphasis>.6?'49,145,119':'98,147,165'},${.27+emphasis*.43})`;ctx.fill()
      }
      ctx.restore()
    })
    // A rectangular sample field with a moving retrieval plane; dots, never glyphs.
    const startX=sidebarWidth+(width-sidebarWidth)*.63,startY=height*.105
    if(width>850){
      const phase=(time/3.2)%1
      for(let row=0;row<5;row++)for(let col=0;col<13;col++){
        const pulse=Math.max(0,1-Math.abs(col-phase*13)/2)
        ctx.fillStyle=`rgba(${pulse>.5?'47,146,121':'105,147,173'},${.24+pulse*.48})`
        ctx.beginPath();ctx.arc(startX+col*13,startY+row*10,1.2+pulse*.6,0,Math.PI*2);ctx.fill()
      }
      const beam=ctx.createLinearGradient(startX+phase*156,startY-8,startX+phase*156,startY+50)
      beam.addColorStop(0,'rgba(65,149,131,0)');beam.addColorStop(.5,'rgba(65,149,131,.48)');beam.addColorStop(1,'rgba(65,149,131,0)')
      ctx.strokeStyle=beam;ctx.lineWidth=1.2;line(startX+phase*156,startY-8,startX+phase*156,startY+50)
    }
  }
  function drawVisibleChannels() {
    clearances.forEach((path,index)=>{
      const color=index%2 ? '92,136,162' : '69,145,105'
      ctx.strokeStyle=`rgba(${color},.22)`;ctx.lineWidth=.9;stroke(path)
      packet(path,index*.34,10,color);packet(path,.5+index*.12,10,color)
      for(const t of [.18,.52,.86]){
        const p=point(path,t);ctx.fillStyle='rgba(250,253,252,.9)'
        ctx.strokeStyle=`rgba(${color},.36)`;ctx.beginPath();ctx.arc(p.x,p.y,2,0,Math.PI*2);ctx.fill();ctx.stroke()
      }
    })
    for(const [index,x] of [15,sidebarWidth-10,width-15].entries()){
      if(sidebarWidth<100 && index===1)continue
      const path={a:{x,y:110},b:{x:x+10,y:height*.36},c:{x:x-10,y:height*.66},d:{x,y:height-90}}
      ctx.strokeStyle='rgba(104,147,158,.18)';ctx.lineWidth=.8;stroke(path)
      packet(path,index*.28,11+index,'88,143,164')
    }
  }
  function render() {
    if(!width || !height)return
    ctx.clearRect(0,0,width,height)
    wash(width*(.05+Math.sin(time*.04)*.025),height*.64,width*.42,'rgba(171,211,191,.20)')
    wash(width*.92,height*(.30+Math.sin(time*.035)*.04),width*.43,'rgba(166,195,217,.22)')
    ctx.fillStyle='rgba(118,146,160,.055)'
    for(let x=24;x<width;x+=48)for(let y=24;y<height;y+=48)ctx.fillRect(x,y,.8,.8)
    drawContourField();drawVectorLattice();drawVisibleChannels()
  }
  function tick(now: number) {
    if(last)time+=Math.min((now-last)/1000,.1)
    last=now
    if(now-drawn>=1000/30){render();drawn=now}
    frame=requestAnimationFrame(tick)
  }
  sync=()=>{
    cancelAnimationFrame(frame);last=0
    if(!props.paused && !preference.matches && !document.hidden)frame=requestAnimationFrame(tick)
    else render()
  }
  refresh=rebuild
  const preferenceChanged=()=>{emit('reduced-motion',preference.matches);sync()}
  const resize=new ResizeObserver(rebuild)
  resize.observe(surface)
  const sidebar=document.querySelector('.aside_box')
  if(sidebar)resize.observe(sidebar)
  document.addEventListener('visibilitychange',sync)
  preference.addEventListener('change',preferenceChanged)
  preferenceChanged()
  dispose=()=>{
    cancelAnimationFrame(frame);resize.disconnect()
    document.removeEventListener('visibilitychange',sync)
    preference.removeEventListener('change',preferenceChanged)
  }
})
onBeforeUnmount(()=>dispose())
</script>

<style scoped>
.knowledge-flow{position:fixed;inset:0;pointer-events:none;background:linear-gradient(135deg,#f9fbfc,#f3f7f8 50%,#f8fbfa);transition:opacity .3s}
canvas{display:block;width:100%;height:100%}
</style>
