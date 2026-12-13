import { StrictMode, useState } from 'react';
import { createRoot } from 'react-dom/client';
import './style.css';

function App() {
  const [view, setView] = useState<'home' | 'practice'>('home');
  const [notice, setNotice] = useState('');
  return <div className="shell">
    <header><button className="brand" onClick={() => {setView('home');setNotice('');}}>drawn together<span>.</span></button><span className="edition">Party games for everyone</span></header>
    <main>
      {view === 'home' ? <>
        <section className="hero">
          <div className="intro"><p className="eyebrow">A little creativity. A lot of chaos.</p><h1>Good drawings.<br/>Bad drawings.<br/><em>Good company.</em></h1><p>Gather your friends for drawing, guessing and ridiculous misunderstandings. Artistic talent entirely optional.</p>
          <div className="actions"><button className="primary" onClick={() => setNotice('Room creation is coming in the multiplayer milestone.')}>Create a room</button><button onClick={() => setNotice('Joining rooms is coming in the multiplayer milestone.')}>Join a room</button></div>
          <button className="link" onClick={() => {setView('practice');setNotice('');}}>Explore the drawing studio →</button><p role="status">{notice}</p></div>
          <div className="paper" aria-hidden="true"><svg viewBox="0 0 300 240"><path d="M70 160 Q35 85 95 76 Q135 40 160 88 Q220 48 240 115 Q265 170 150 205 Q100 195 70 160Z" fill="#f3c46b" stroke="#292c28" strokeWidth="4"/><path d="M100 120 l8 4 m65 -4 l8 -4 M118 145 Q145 170 168 145 M35 45 l15 12 m195 -20 l-15 18 M260 185 l18 8" fill="none" stroke="#292c28" strokeWidth="5" strokeLinecap="round"/></svg><span>masterpiece? probably.</span></div>
        </section>
        <section aria-labelledby="games"><h2 id="games">Pick your kind of chaos</h2><div className="games"><article><span className="tag">First up</span><h3>Draw &amp; Guess</h3><p>One draws. Everyone guesses.</p></article><article><span className="tag">Coming later</span><h3>Impostor</h3><p>Same prompt. Almost.</p></article><article><span className="tag">Coming later</span><h3>Spectator view</h3><p>Put the party on the big screen.</p></article></div></section>
      </> : <section><button className="link" onClick={() => setView('home')}>← Back home</button><h1>Drawing studio</h1><p>The drawing canvas arrives in M2.</p><div className="studio" aria-label="Drawing canvas placeholder">A blank page awaits.</div></section>}
    </main><footer>Drawn Together · A thanoslabs project</footer>
  </div>;
}
const root = document.getElementById('root');
if (!root) throw new Error('Missing application root');
createRoot(root).render(<StrictMode><App /></StrictMode>);
