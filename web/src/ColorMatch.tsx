import { useEffect, useState } from 'react';

type Phase = 'ready' | 'showing' | 'matching' | 'result';

function randomColor() {
  return `#${Math.floor(Math.random() * 0x1000000).toString(16).padStart(6, '0')}`;
}

function closeness(target: string, guess: string) {
  const targetRgb = [1, 3, 5].map(index => Number.parseInt(target.slice(index, index + 2), 16));
  const guessRgb = [1, 3, 5].map(index => Number.parseInt(guess.slice(index, index + 2), 16));
  const difference = targetRgb.reduce((total, channel, index) => total + Math.abs(channel - guessRgb[index]), 0);
  return Math.round(100 * (1 - difference / (3 * 255)));
}

export function ColorMatch() {
  const [phase, setPhase] = useState<Phase>('ready');
  const [target, setTarget] = useState('#000000');
  const [guess, setGuess] = useState('#808080');

  useEffect(() => {
    if (phase !== 'showing') return;
    const timer = window.setTimeout(() => setPhase('matching'), 1600);
    return () => window.clearTimeout(timer);
  }, [phase]);

  function startRound() {
    setTarget(randomColor());
    setGuess('#808080');
    setPhase('showing');
  }

  return <div className="color-match">
    {phase === 'ready' && <>
      <p>Memorize the target colour, then recreate it. A higher score means a closer match.</p>
      <button className="primary" onClick={startRound}>Show target colour</button>
    </>}
    {phase === 'showing' && <>
      <p>Remember this colour…</p>
      <div className="color-target" style={{ backgroundColor: target }} aria-label="Target colour shown briefly" />
    </>}
    {phase === 'matching' && <>
      <p>The target is hidden. Pick the closest colour you can remember.</p>
      <label className="color-picker">Your match <input type="color" value={guess} onChange={event => setGuess(event.target.value)} /></label>
      <button className="primary" onClick={() => setPhase('result')}>Check my match</button>
    </>}
    {phase === 'result' && <>
      <p className="color-score">Closeness score: <strong>{closeness(target, guess)}%</strong></p>
      <div className="color-results">
        <div><span>Target</span><div className="color-swatch" style={{ backgroundColor: target }} /></div>
        <div><span>Your match</span><div className="color-swatch" style={{ backgroundColor: guess }} /></div>
      </div>
      <button onClick={startRound}>Try another colour</button>
    </>}
  </div>;
}
