import './drawing.css';
import { useEffect, useRef, useState } from 'react';
import type { KeyboardEvent, PointerEvent } from 'react';
import { applyOperation, H, render, W } from './drawing';
import { allowed, deserialize, serialize } from './drawing-format';
import type { Modifier } from './drawing-format';
import type { Operation, Point } from './drawing';

const palette = ['#292c28', '#ffffff', '#b34d39', '#f3c46b', '#467b70', '#3869b2', '#8b55a5'];
type Tool = 'brush' | 'eraser' | 'fill';

function savedOperations(key?: string): Operation[] {
  if (!key) return [];
  try {
    const value = localStorage.getItem(key);
    return value ? deserialize(value) : [];
  } catch {
    return [];
  }
}

export function DrawingStudio({ onOperation, incoming = [], readOnly = false, storageKey }: {
  onOperation?: (op: Operation) => void;
  incoming?: Operation[];
  readOnly?: boolean;
  storageKey?: string;
}) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const active = useRef<number | null>(null);
  const cache = useRef<HTMLCanvasElement | null>(null);
  const cacheOps = useRef<Operation[] | null>(null);
  const cacheFrame = useRef<number | null>(null);
  const cacheDpr = useRef(0);
  const paintRef = useRef<() => void>(() => {});
  const draftRef = useRef<Extract<Operation, { kind: 'stroke' }> | null>(null);
  const frameRef = useRef<number | null>(null);
  const incomingCursor = useRef(0);

  const [ops, setOps] = useState<Operation[]>(() => savedOperations(storageKey));
  const [redo, setRedo] = useState<Operation[]>([]);
  const [draft, setDraft] = useState<Extract<Operation, { kind: 'stroke' }> | null>(null);
  const [color, setColor] = useState(palette[0]);
  const [width, setWidth] = useState(5);
  const [tool, setTool] = useState<Tool>('brush');
  const [modifier, setModifier] = useState<Modifier>('none');
  const [json, setJson] = useState('');
  const [error, setError] = useState('');
  const [frame, setFrame] = useState<number | null>(null);

  useEffect(() => {
    if (frame === null) return;
    if (frame >= ops.length) {
      setFrame(null);
      return;
    }
    const timer = window.setTimeout(() => setFrame(frame + 1), 180);
    return () => window.clearTimeout(timer);
  }, [frame, ops.length]);

  useEffect(() => {
    if (!storageKey) return;
    try {
      localStorage.setItem(storageKey, serialize(ops));
    } catch {
      // Keep drawing even when local storage is disabled or full.
    }
  }, [ops, storageKey]);

  useEffect(() => {
    if (incomingCursor.current < incoming.length) {
      setOps(current => [...current, ...incoming.slice(incomingCursor.current)]);
      incomingCursor.current = incoming.length;
    }
  }, [incoming]);

  function paint(force = false) {
    const visible = canvas.current;
    if (!visible) return;
    const dpr = Math.max(1, window.devicePixelRatio || 1);
    const pixelWidth = Math.round(W * dpr);
    const pixelHeight = Math.round(H * dpr);

    const previousOps = cacheOps.current;
    const canAppend = !force && !!cache.current && !!previousOps && frame === null && cacheFrame.current === null && cacheDpr.current === dpr && ops.length === previousOps.length + 1 && previousOps.every((operation, index) => ops[index] === operation);
    if (canAppend && cache.current) {
      const layerContext = cache.current.getContext('2d', { willReadFrequently: true });
      if (layerContext) {
        layerContext.setTransform(dpr, 0, 0, dpr, 0, 0);
        applyOperation(layerContext, ops[ops.length - 1]);
      }
      cacheOps.current = ops;
    } else if (force || !cache.current || cacheOps.current !== ops || cacheFrame.current !== frame || cacheDpr.current !== dpr) {
      const layer = cache.current ?? document.createElement('canvas');
      layer.width = pixelWidth;
      layer.height = pixelHeight;
      const layerContext = layer.getContext('2d', { willReadFrequently: true });
      if (layerContext) {
        layerContext.setTransform(dpr, 0, 0, dpr, 0, 0);
        render(layerContext, frame !== null ? ops.slice(0, frame) : ops);
      }
      cache.current = layer;
      cacheOps.current = ops;
      cacheFrame.current = frame;
      cacheDpr.current = dpr;
    }

    if (visible.width !== pixelWidth) visible.width = pixelWidth;
    if (visible.height !== pixelHeight) visible.height = pixelHeight;
    const context = visible.getContext('2d');
    if (!context || !cache.current) return;
    context.setTransform(dpr, 0, 0, dpr, 0, 0);
    context.clearRect(0, 0, W, H);
    context.drawImage(cache.current, 0, 0, W, H);
    if (draft && frame === null) {
      const [first, ...rest] = draft.points;
      if (!first) return;
      context.strokeStyle = context.fillStyle = draft.color;
      context.lineWidth = draft.width;
      context.lineCap = 'round';
      context.lineJoin = 'round';
      context.beginPath();
      context.arc(first.x, first.y, draft.width / 2, 0, Math.PI * 2);
      context.fill();
      context.beginPath();
      context.moveTo(first.x, first.y);
      for (const point of rest) context.lineTo(point.x, point.y);
      context.stroke();
    }
  }

  paintRef.current = () => paint();
  useEffect(() => {
    const resize = () => paintRef.current();
    window.addEventListener('resize', resize);
    paint(true);
    return () => window.removeEventListener('resize', resize);
  }, []);
  useEffect(() => {
    paintRef.current();
  }, [ops, draft, frame]);

  function point(event: PointerEvent<HTMLCanvasElement>): Point {
    const rect = event.currentTarget.getBoundingClientRect();
    return {
      x: Math.max(0, Math.min(W, (event.clientX - rect.left) * W / rect.width)),
      y: Math.max(0, Math.min(H, (event.clientY - rect.top) * H / rect.height)),
    };
  }

  function commit(operation: Operation) {
    setOps(current => [...current, operation]);
    setRedo([]);
    onOperation?.(operation);
  }

  function start(event: PointerEvent<HTMLCanvasElement>) {
    if (readOnly || active.current !== null || event.button !== 0 || frame !== null || !allowed(modifier, tool, ops.length)) return;
    const first = point(event);
    if (tool === 'fill') {
      commit({ kind: 'fill', point: first, color: modifier === 'monochrome' ? '#292c28' : color });
      return;
    }
    active.current = event.pointerId;
    event.currentTarget.setPointerCapture(event.pointerId);
    const stroke = {
      kind: 'stroke' as const,
      color: tool === 'eraser' ? '#ffffff' : modifier === 'monochrome' ? '#292c28' : color,
      width,
      points: [first],
    };
    draftRef.current = stroke;
    setDraft(stroke);
  }

  function move(event: PointerEvent<HTMLCanvasElement>) {
    if (active.current !== event.pointerId || !draftRef.current) return;
    draftRef.current.points.push(point(event));
    if (frameRef.current === null) {
      frameRef.current = requestAnimationFrame(() => {
        frameRef.current = null;
        if (draftRef.current) setDraft({ ...draftRef.current, points: [...draftRef.current.points] });
      });
    }
  }

  function end(event: PointerEvent<HTMLCanvasElement>) {
    if (active.current !== event.pointerId) return;
    active.current = null;
    if (frameRef.current !== null) {
      cancelAnimationFrame(frameRef.current);
      frameRef.current = null;
    }
    if (draftRef.current) commit({ ...draftRef.current, points: [...draftRef.current.points] });
    draftRef.current = null;
    setDraft(null);
  }

  function keyDown(event: KeyboardEvent<HTMLCanvasElement>) {
    if (readOnly || frame !== null || event.ctrlKey || event.metaKey || event.altKey) return;
    const keys: Record<string, Tool> = { q: 'brush', w: 'eraser', e: 'fill' };
    const shortcut = event.key.toLowerCase();
    const next = keys[shortcut];
    if (next) {
      event.preventDefault();
      setTool(next);
      return;
    }
    const paletteIndex = Number(event.key) - 1;
    if (Number.isInteger(paletteIndex) && paletteIndex >= 0 && paletteIndex < palette.length) {
      event.preventDefault();
      setColor(palette[paletteIndex]);
      setTool('brush');
    }
  }

  function undo() {
    if (!ops.length || draft || frame !== null) return;
    setRedo(current => [ops[ops.length - 1], ...current]);
    setOps(current => current.slice(0, -1));
  }

  function forward() {
    if (!redo.length || draft || frame !== null) return;
    setOps(current => [...current, redo[0]]);
    setRedo(current => current.slice(1));
  }

  const tools: Tool[] = ['brush', 'eraser', 'fill'];
  const labels: Record<Tool, string> = { brush: 'Brush (Q)', eraser: 'Eraser (W)', fill: 'Bucket (E)' };
  return <div className="drawing-studio" data-read-only={readOnly}>
    <div className="tools" aria-label="Drawing tools">
      {tools.map(item => <button key={item} aria-pressed={tool === item} onClick={() => setTool(item)}>{labels[item]}</button>)}
      <label>Size <input type="range" min="1" max="40" value={width} onChange={event => setWidth(Number(event.target.value))} /></label>
    </div>
    <div className="tools palette-row">{palette.map((value, index) => <button key={value} className="swatch" style={{ background: value }} title={`Palette colour ${index + 1}`} aria-label={`Colour ${value}, shortcut ${index + 1}`} aria-pressed={color === value} onClick={() => { setColor(value); setTool('brush'); }} />)}<label className="rainbow-picker" title="Choose a custom colour"><span aria-hidden="true">+</span><input type="color" value={color} aria-label="Choose a custom colour" onChange={event => { setColor(event.target.value); setTool('brush'); }} /></label></div>
    <p className="drawing-hint">Focus the canvas: Q brush, W eraser, E bucket, and 1–7 choose a palette colour.</p>
    <canvas ref={canvas} className={`tool-${tool}`} tabIndex={readOnly ? -1 : 0} width={W} height={H} aria-label={readOnly ? 'Spectator drawing canvas' : 'Drawing canvas. Press Q for brush, W for eraser, E for bucket, or 1 through 7 for palette colours.'} onKeyDown={keyDown} onPointerDown={start} onPointerMove={move} onPointerUp={end} onPointerCancel={end} onLostPointerCapture={end} />
    <div className="tools">
      <button disabled={!ops.length || !!draft} onClick={undo}>Undo</button>
      <button disabled={!redo.length || !!draft} onClick={forward}>Redo</button>
      <button disabled={!!draft || frame !== null} onClick={() => commit({ kind: 'clear' })}>Clear</button>
    </div>
    <div className="tools">
      <label>Modifier <select value={modifier} disabled={!!draft || frame !== null} onChange={event => setModifier(event.target.value as Modifier)}><option value="none">None</option><option value="monochrome">Monochrome</option><option value="no-eraser">No eraser</option><option value="limited">20 operations</option></select></label>
      <button disabled={!!draft || !ops.length || frame !== null} onClick={() => setFrame(0)}>Replay</button>
      <button disabled={frame === null} onClick={() => setFrame(null)}>Stop</button>
    </div>
    <label>Drawing JSON<textarea rows={4} value={json} onChange={event => setJson(event.target.value)} /></label>
    <div className="tools">
      <button disabled={!!draft} onClick={() => { setJson(serialize(ops)); setError(''); }}>Export</button>
      <button disabled={!!draft || frame !== null} onClick={() => { try { setOps(deserialize(json)); setRedo([]); setError(''); } catch { setError('Invalid or oversized drawing.'); } }}>Import</button>
    </div>
    <p role="status">{error}</p>
  </div>;
}
