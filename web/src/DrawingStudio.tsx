import './drawing.css';
import { useEffect, useRef, useState } from 'react';
import type { PointerEvent } from 'react';
type Point = { x: number; y: number };
type Stroke = Point[];
const W = 800, H = 600;
export function DrawingStudio() {
 const canvas = useRef<HTMLCanvasElement>(null);
 const active = useRef<number | null>(null);
 const [strokes, setStrokes] = useState<Stroke[]>([]);
 useEffect(() => {
  const c = canvas.current; if (!c) return;
  const ctx = c.getContext('2d'); if (!ctx) return;
  ctx.fillStyle = '#fff'; ctx.fillRect(0,0,W,H);
  ctx.strokeStyle = '#292c28'; ctx.fillStyle = '#292c28'; ctx.lineWidth = 5; ctx.lineCap = 'round'; ctx.lineJoin = 'round';
  for (const s of strokes) {
   if (!s.length) continue;
   ctx.beginPath(); ctx.arc(s[0].x,s[0].y,2.5,0,Math.PI*2); ctx.fill();
   ctx.beginPath(); ctx.moveTo(s[0].x,s[0].y);
   for (const p of s.slice(1)) ctx.lineTo(p.x,p.y);
   ctx.stroke();
  }
 }, [strokes]);
 function point(e: PointerEvent<HTMLCanvasElement>): Point {
  const r = e.currentTarget.getBoundingClientRect();
  return {x:Math.max(0,Math.min(W,(e.clientX-r.left)*W/r.width)),y:Math.max(0,Math.min(H,(e.clientY-r.top)*H/r.height))};
 }
 function start(e: PointerEvent<HTMLCanvasElement>) {
  if (active.current !== null || e.button !== 0) return;
  const p = point(e); active.current = e.pointerId; e.currentTarget.setPointerCapture(e.pointerId);
  setStrokes(s => [...s,[p]]);
 }
 function move(e: PointerEvent<HTMLCanvasElement>) {
  if (active.current !== e.pointerId) return;
  const p = point(e); setStrokes(s => s.length ? [...s.slice(0,-1),[...s[s.length-1],p]] : s);
 }
 function end(e: PointerEvent<HTMLCanvasElement>) { if(active.current === e.pointerId) active.current = null; }
 return <div className="drawing-studio"><p>Try drawing with your mouse, finger or stylus.</p><canvas ref={canvas} width={W} height={H} aria-label="Drawing canvas" onPointerDown={start} onPointerMove={move} onPointerUp={end} onPointerCancel={end} onLostPointerCapture={end}/><button onClick={() => {active.current=null;setStrokes([]);}}>Clear</button></div>;
}
