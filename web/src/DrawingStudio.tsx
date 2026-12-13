import './drawing.css';
import {useEffect,useRef,useState} from 'react';
import type {PointerEvent} from 'react';
import {W,H,render} from './drawing';
import {serialize,deserialize,allowed} from './drawing-format';
import type {Modifier} from './drawing-format';
import type {Point,Operation} from './drawing';
const palette=['#292c28','#ffffff','#b34d39','#f3c46b','#467b70','#3869b2','#8b55a5'];
export function DrawingStudio(){
 const canvas=useRef<HTMLCanvasElement>(null),active=useRef<number|null>(null);
 const [ops,setOps]=useState<Operation[]>([]),[redo,setRedo]=useState<Operation[]>([]);
 const [draft,setDraft]=useState<Extract<Operation,{kind:'stroke'}>|null>(null);
 const [color,setColor]=useState(palette[0]),[width,setWidth]=useState(5),[tool,setTool]=useState<'brush'|'eraser'|'fill'>('brush');
 const [modifier,setModifier]=useState<Modifier>('none'),[json,setJson]=useState(''),[error,setError]=useState(''),[frame,setFrame]=useState<number|null>(null);
 useEffect(()=>{if(frame===null)return;if(frame>=ops.length){setFrame(null);return;}const timer=window.setTimeout(()=>setFrame(frame+1),180);return()=>window.clearTimeout(timer);},[frame,ops.length]);
 const draftRef=useRef<typeof draft>(null);
 useEffect(()=>{const ctx=canvas.current?.getContext('2d',{willReadFrequently:true});if(ctx)render(ctx,frame!==null?ops.slice(0,frame):draft?[...ops,draft]:ops);},[ops,draft,frame]);
 function point(e:PointerEvent<HTMLCanvasElement>):Point{const r=e.currentTarget.getBoundingClientRect();return{x:Math.max(0,Math.min(W,(e.clientX-r.left)*W/r.width)),y:Math.max(0,Math.min(H,(e.clientY-r.top)*H/r.height))};}
 function commit(op:Operation){setOps(s=>[...s,op]);setRedo([]);}
 function start(e:PointerEvent<HTMLCanvasElement>){
  if(active.current!==null||e.button!==0||frame!==null||!allowed(modifier,tool,ops.length))return;
  const p=point(e);if(tool==='fill'){commit({kind:'fill',point:p,color:modifier==='monochrome'?'#292c28':color});return;}
  active.current=e.pointerId;e.currentTarget.setPointerCapture(e.pointerId);
  const s={kind:'stroke' as const,color:tool==='eraser'?'#ffffff':modifier==='monochrome'?'#292c28':color,width,points:[p]};draftRef.current=s;setDraft(s);
 }
 function move(e:PointerEvent<HTMLCanvasElement>){if(active.current!==e.pointerId||!draftRef.current)return;const s={...draftRef.current,points:[...draftRef.current.points,point(e)]};draftRef.current=s;setDraft(s);}
 function end(e:PointerEvent<HTMLCanvasElement>){if(active.current!==e.pointerId)return;active.current=null;if(draftRef.current)commit(draftRef.current);draftRef.current=null;setDraft(null);}
 function undo(){if(!ops.length||draft||frame!==null)return;setRedo(s=>[ops[ops.length-1],...s]);setOps(s=>s.slice(0,-1));}
 function forward(){if(!redo.length||draft||frame!==null)return;setOps(s=>[...s,redo[0]]);setRedo(s=>s.slice(1));}
 return <div className="drawing-studio"><div className="tools" aria-label="Drawing tools">{(['brush','eraser','fill'] as const).map(t=><button key={t} aria-pressed={tool===t} onClick={()=>setTool(t)}>{t}</button>)}<label>Size <input type="range" min="1" max="40" value={width} onChange={e=>setWidth(Number(e.target.value))}/></label></div><div className="tools">{palette.map(c=><button key={c} className="swatch" style={{background:c}} aria-label={'Colour '+c} aria-pressed={color===c} onClick={()=>{setColor(c);setTool('brush');}}/>)}</div><canvas ref={canvas} width={W} height={H} aria-label="Drawing canvas" onPointerDown={start} onPointerMove={move} onPointerUp={end} onPointerCancel={end} onLostPointerCapture={end}/><div className="tools"><button disabled={!ops.length||!!draft} onClick={undo}>Undo</button><button disabled={!redo.length||!!draft} onClick={forward}>Redo</button><button disabled={!!draft||frame!==null} onClick={()=>commit({kind:'clear'})}>Clear</button></div><div className="tools"><label>Modifier <select value={modifier} disabled={!!draft||frame!==null} onChange={e=>setModifier(e.target.value as Modifier)}><option value="none">None</option><option value="monochrome">Monochrome</option><option value="no-eraser">No eraser</option><option value="limited">20 operations</option></select></label><button disabled={!!draft||!ops.length||frame!==null} onClick={()=>setFrame(0)}>Replay</button><button disabled={frame===null} onClick={()=>setFrame(null)}>Stop</button></div><label>Drawing JSON<textarea rows={4} value={json} onChange={e=>setJson(e.target.value)}/></label><div className="tools"><button disabled={!!draft} onClick={()=>{setJson(serialize(ops));setError('');}}>Export</button><button disabled={!!draft||frame!==null} onClick={()=>{try{setOps(deserialize(json));setRedo([]);setError('');}catch{setError('Invalid or oversized drawing.');}}}>Import</button></div><p role="status">{error}</p></div>;
}
