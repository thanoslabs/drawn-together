import { useEffect, useRef, useState, type KeyboardEvent } from 'react';
import { H, render, W, type Point, type Operation } from './drawing';
import { deserialize, serialize } from './drawing-format';

const STORAGE_KEY = 'drawn-together-etch-a-sketch-v1';
const INK = '#b34d39';
const START: Point = { x: W / 2, y: H / 2 };

function loadDrawing(): Operation[] {
  try {
    const value = localStorage.getItem(STORAGE_KEY);
    return value ? deserialize(value) : [];
  } catch {
    return [];
  }
}

export function EtchASketch() {
  const canvas = useRef<HTMLCanvasElement>(null);
  const drawing = useRef<HTMLDivElement>(null);
  const [operations, setOperations] = useState<Operation[]>(loadDrawing);
  const [cursor, setCursor] = useState<Point>(START);
  const cursorRef = useRef(cursor);
  const heldDirections = useRef(new Set<string>());

  useEffect(() => {
    try {
      localStorage.setItem(STORAGE_KEY, serialize(operations));
    } catch {
      // Keep the drawing usable when local storage is disabled or full.
    }
  }, [operations]);

  useEffect(() => {
    const element = canvas.current;
    if (!element) return;
    const paint = () => {
      const dpr = Math.max(1, window.devicePixelRatio || 1);
      element.width = Math.round(W * dpr);
      element.height = Math.round(H * dpr);
      const context = element.getContext('2d');
      if (!context) return;
      context.setTransform(dpr, 0, 0, dpr, 0, 0);
      render(context, operations);
      const point = cursorRef.current;
      context.strokeStyle = '#292c28';
      context.lineWidth = 1.5;
      context.beginPath();
      context.arc(point.x, point.y, 7, 0, Math.PI * 2);
      context.stroke();
      context.beginPath();
      context.moveTo(point.x - 12, point.y);
      context.lineTo(point.x + 12, point.y);
      context.moveTo(point.x, point.y - 12);
      context.lineTo(point.x, point.y + 12);
      context.stroke();
    };
    paint();
    window.addEventListener('resize', paint);
    return () => window.removeEventListener('resize', paint);
  }, [operations, cursor]);

  useEffect(() => {
    drawing.current?.focus();
  }, []);

  function move(event: KeyboardEvent<HTMLDivElement>) {
    if (!event.key.startsWith('Arrow')) return;
    event.preventDefault();
    heldDirections.current.add(event.key);
    const horizontal = Number(heldDirections.current.has('ArrowRight')) - Number(heldDirections.current.has('ArrowLeft'));
    const vertical = Number(heldDirections.current.has('ArrowDown')) - Number(heldDirections.current.has('ArrowUp'));
    if (horizontal === 0 && vertical === 0) return;
    const step = event.shiftKey ? 2 : 12;
    const diagonalScale = horizontal !== 0 && vertical !== 0 ? Math.SQRT1_2 : 1;
    const start = cursorRef.current;
    const end = {
      x: Math.max(0, Math.min(W, start.x + horizontal * step * diagonalScale)),
      y: Math.max(0, Math.min(H, start.y + vertical * step * diagonalScale)),
    };
    if (start.x === end.x && start.y === end.y) return;
    setOperations(value => [...value, {
      kind: 'stroke', color: INK, width: 3, points: [start, end],
    }]);
    cursorRef.current = end;
    setCursor(end);
  }

  function clear() {
    setOperations([{ kind: 'clear' }]);
    cursorRef.current = START;
    setCursor(START);
    drawing.current?.focus();
  }

  function undo() {
    setOperations(value => {
      const next = value.slice(0, -1);
      let lastClear = -1;
      next.forEach((operation, index) => {
        if (operation.kind === 'clear') lastClear = index;
      });
      const previous = [...next.slice(lastClear + 1)].reverse().find(operation => operation.kind === 'stroke');
      const point = previous?.kind === 'stroke' ? previous.points.at(-1) ?? START : START;
      cursorRef.current = point;
      setCursor(point);
      return next;
    });
    drawing.current?.focus();
  }

  return <div className="etch-game">
    <div
      ref={drawing}
      className="etch-keyboard"
      role="group"
      tabIndex={0}
      aria-label="Etch-a-Sketch drawing controls"
      onClick={() => drawing.current?.focus()}
      onKeyDown={move}
      onKeyUp={event => heldDirections.current.delete(event.key)}
      onBlur={() => heldDirections.current.clear()}
    >
      <p><strong>Use the arrow keys to draw.</strong> Hold one key from each axis for diagonal lines. Opposing keys cancel each other; hold Shift for finer steps.</p>
      <canvas ref={canvas} width={W} height={H} aria-label="Your Etch-a-Sketch drawing" />
      <div className="etch-status" aria-live="polite">Cursor: {Math.round(cursor.x)}, {Math.round(cursor.y)}</div>
    </div>
    <div className="tools etch-actions">
      <button onClick={undo} disabled={!operations.some(operation => operation.kind === 'stroke')}>Undo last move</button>
      <button className="primary" onClick={clear}>Shake to clear</button>
    </div>
  </div>;
}
