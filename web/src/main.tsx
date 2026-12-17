import { StrictMode, useEffect, useMemo, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { QRCodeSVG } from 'qrcode.react';
import './style.css';
import { DrawingStudio } from './DrawingStudio';
import { EtchASketch } from './EtchASketch';
import { ColorMatch } from './ColorMatch';
import { RoomClient, type GameView, type PlayerView, type RoomEvent, type RoomView } from './room-client';
import type { Operation } from './drawing';

type Session={code:string;playerId:string;token:string;name:string;host:boolean;shareUrl:string;room:RoomView};
type SpectatorState={room:RoomView;game:GameView};
const soloPrompts=['a wobbly tower','a sleepy dragon','a very fancy sandwich','a tiny submarine','an anxious houseplant','a robot on holiday','a runaway kite','a cat astronaut','a mysterious mailbox','a bicycle made of cake'];
const appBase=import.meta.env.BASE_URL;

function loadSession():Session|null{try{const value=localStorage.getItem('drawn-together-session');if(!value)return null;const session=JSON.parse(value) as Session;const requested=new URLSearchParams(location.search).get('room');return requested&&requested.toUpperCase()===session.code?session:null;}catch{return null;}}

function App() {
  const search=new URLSearchParams(location.search);
  const [session,setSession]=useState<Session|null>(loadSession);
  const [view,setView]=useState<'home'|'practice'|'solo'|'etch'|'color-match'|'room'|'spectator'>(search.has('spectate')?'spectator':loadSession()?'room':'home');
  const [name,setName]=useState(''),[roomCode,setRoomCode]=useState(search.get('room')??search.get('spectate')??'');
  const [players,setPlayers]=useState<PlayerView[]>([]),[game,setGame]=useState<GameView|null>(null);
  const [guess,setGuess]=useState(''),[guessFeedback,setGuessFeedback]=useState('');
  const [incoming,setIncoming]=useState<Operation[]>([]),[error,setError]=useState(''),[connected,setConnected]=useState(false),[spectator,setSpectator]=useState<SpectatorState|null>(null);
  const [soloPrompt,setSoloPrompt]=useState(''),[soloSeconds,setSoloSeconds]=useState(60),[soloActive,setSoloActive]=useState(false),[soloRound,setSoloRound]=useState(0);
  const client=useMemo(()=>session?new RoomClient(session.code,session.playerId,session.token,session.name,onEvent,setConnected):null,[session?.code,session?.playerId,session?.token]);
  useEffect(()=>{if(session)localStorage.setItem('drawn-together-session',JSON.stringify(session));},[session]);
  function onEvent(event:RoomEvent){
    if(event.type==='room.state'&&event.room){setPlayers(event.room.players);if(event.room.drawing.length)setIncoming(event.room.drawing);}
    if(event.type==='player.joined'||event.type==='player.left'){if(event.players)setPlayers(event.players);}
    if(event.type==='game.state'&&event.game){setGame(event.game);if(event.game.drawing)setIncoming(event.game.drawing);}
    if(event.type==='guess.result')setGuessFeedback(event.correct?'Correct! The prompt is revealed.':'Not quite — try another guess.');
    if(event.type==='draw'&&event.operation&&event.playerId!==session?.playerId)setIncoming(s=>[...s,event.operation!]);
    if(event.type==='error')setError(event.error??'Room connection error');
  }
  useEffect(()=>{if(!client)return;return()=>client.close();},[client]);
  useEffect(()=>{if(view!=='solo'||!soloActive)return;const timer=window.setInterval(()=>setSoloSeconds(value=>{if(value<=1){setSoloActive(false);return 0;}return value-1;}),1000);return()=>window.clearInterval(timer);},[view,soloActive]);
  useEffect(()=>{if(view!=='spectator')return;let alive=true;const code=(search.get('spectate')??roomCode).toUpperCase();const refresh=async()=>{try{const response=await fetch(`/api/rooms/${encodeURIComponent(code)}/spectate`);if(!response.ok)throw new Error('Room not found');const data=await response.json() as SpectatorState;if(alive)setSpectator(data);}catch(e){if(alive)setError(e instanceof Error?e.message:'Unable to load spectator view');}};void refresh();const timer=window.setInterval(refresh,2000);return()=>{alive=false;window.clearInterval(timer);};},[view]);
  async function enterRoom(kind:'create'|'join'){
    setError('');
    try{
      const url=kind==='create'?'/api/rooms':`/api/rooms/${encodeURIComponent(roomCode.toUpperCase())}/join`;
      const response=await fetch(url,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({name})});
      if(!response.ok)throw new Error((await response.text()).trim()||'Could not enter that room');
      const next=await response.json() as Session;setSession(next);setPlayers(next.room.players);setIncoming(next.room.drawing);setView('room');history.replaceState(null,'',`${appBase}?room=${next.code}`);
    }catch(e){setError(e instanceof Error?e.message:'Could not enter that room');}
  }
  const invite=session?new URL(`${appBase}?room=${session.code}`,location.origin).toString():'';
  return <div className="shell">
    <header><button className="brand" onClick={()=>{setView('home');history.replaceState(null,'',appBase);}}>drawn together<span>.</span></button><span className="edition">Party games for everyone</span></header>
    <main>
      {view==='home'?<>
        <section className="hero"><div className="intro"><p className="eyebrow">A little creativity. A lot of chaos.</p><h1>Good drawings.<br/>Bad drawings.<br/><em>Good company.</em></h1><p>Gather your friends for drawing, guessing and ridiculous misunderstandings. Artistic talent entirely optional.</p>
          <div className="lobby-form"><label>Your name<input maxLength={24} value={name} onChange={e=>setName(e.target.value)} placeholder="Pick a name"/></label><div className="actions"><button className="primary" disabled={!name.trim()} onClick={()=>void enterRoom('create')}>Create an online room</button></div><label>Room code<input maxLength={8} value={roomCode} onChange={e=>setRoomCode(e.target.value.toUpperCase())} placeholder="ABCD"/></label><button disabled={!name.trim()||roomCode.trim().length<4} onClick={()=>void enterRoom('join')}>Join an online room</button>{error&&<p className="error" role="alert">{error}</p>}<p className="offline-note">Online rooms need the multiplayer server. The local games below work directly in your browser.</p></div>
          <button className="link" onClick={()=>setView('practice')}>Explore the drawing studio →</button>
        </div><div className="paper" aria-hidden="true"><svg viewBox="0 0 300 240"><path d="M70 160 Q35 85 95 76 Q135 40 160 88 Q220 48 240 115 Q265 170 150 205 Q100 195 70 160Z" fill="#f3c46b" stroke="#292c28" strokeWidth="4"/><path d="M100 120 l8 4 m65 -4 l8 -4 M118 145 Q145 170 168 145 M35 45 l15 12 m195 -20 l-15 18 M260 185 l18 8" fill="none" stroke="#292c28" strokeWidth="5" strokeLinecap="round"/></svg><span>masterpiece? probably.</span></div></section>
        <section aria-labelledby="practice-games"><h2 id="practice-games">Practice</h2><p>Try the drawing tools and local game ideas. These modes work without a server.</p><div className="games"><article><span className="tag">Works offline</span><h3>Scratch pad</h3><p>Try the brush, bucket, replay and export tools. Your drawing stays in this browser.</p><button onClick={()=>setView('practice')}>Open scratch pad</button></article><article><span className="tag">Keyboard game</span><h3>Etch-a-Sketch</h3><p>Draw with the arrow keys, including diagonal strokes. Your sketch is saved here.</p><button onClick={()=>setView('etch')}>Play with the keyboard</button></article><article><span className="tag">Test game mode</span><h3>Colour match</h3><p>Memorize a colour, recreate it with the picker, and see how close you got.</p><button onClick={()=>setView('color-match')}>Try colour match</button></article></div></section>
        <section aria-labelledby="local-games"><h2 id="local-games">Play on this device</h2><div className="games"><article><span className="tag">Solo challenge</span><h3>Sketch sprint</h3><p>Get a prompt and draw against a one minute timer. No room or server needed.</p><button className="primary" onClick={()=>{setSoloPrompt('');setSoloSeconds(60);setSoloActive(false);setSoloRound(value=>value+1);setView('solo');}}>Play solo</button></article><article><span className="tag">Online</span><h3>Draw &amp; Guess</h3><p>Invite friends to a shared room when the multiplayer server is available.</p></article></div></section>
        <section aria-labelledby="games"><h2 id="games">More ways to play</h2><div className="games"><article><span className="tag">Coming later</span><h3>Impostor</h3><p>Same prompt. Almost.</p></article><article><span className="tag">On the big screen</span><h3>Spectator view</h3><p>Watch from the TV with a QR invite.</p></article></div></section>
      </>:null}
      {view==='practice'&&<section><button className="link" onClick={()=>setView('home')}>← Back home</button><p className="eyebrow">Practice · runs locally</p><h1>Scratch pad</h1><p>Try the tools freely. Your drawing is saved in this browser.</p><DrawingStudio storageKey="drawn-together-test-pad-v1"/></section>}
      {view==='etch'&&<section className="room-page"><button className="link" onClick={()=>setView('home')}>← Back home</button><p className="eyebrow">Keyboard game · runs locally</p><h1>Etch-a-Sketch</h1><p>Take the knobs for a spin. Move around with your keyboard and make a picture one step at a time.</p><EtchASketch/></section>}
      {view==='color-match'&&<section className="room-page"><button className="link" onClick={()=>setView('home')}>← Back home</button><p className="eyebrow">Practice game mode · runs locally</p><h1>Colour match</h1><p>Remember a target colour, then match it as closely as you can.</p><ColorMatch/></section>}
      {view==='solo'&&<section className="room-page solo-page"><button className="link" onClick={()=>{setSoloActive(false);setView('home');}}>← Back home</button><p className="eyebrow">Single player · runs locally</p><h1>Sketch sprint</h1>{soloActive?<><p className="solo-prompt">Draw: <strong>{soloPrompt}</strong></p><p className="solo-timer" role="timer">{Math.floor(soloSeconds/60)}:{String(soloSeconds%60).padStart(2,'0')}</p><DrawingStudio key={soloRound} storageKey={`drawn-together-solo-${soloRound}`} readOnly={!soloActive}/></>:soloSeconds===0?<><p className="phase">Time’s up. Your prompt was <strong>{soloPrompt}</strong>.</p><p>Your sketch is saved in this browser. Start another round whenever you like.</p><button className="primary" onClick={()=>{const next=soloPrompts[Math.floor(Math.random()*soloPrompts.length)];setSoloPrompt(next);setSoloSeconds(60);setSoloRound(value=>value+1);setSoloActive(true);}}>Another prompt</button><DrawingStudio key={soloRound} storageKey={`drawn-together-solo-${soloRound}`} readOnly/></>:<><p>Start the timer and sketch the prompt before time runs out.</p><button className="primary" onClick={()=>{const next=soloPrompts[Math.floor(Math.random()*soloPrompts.length)];setSoloPrompt(next);setSoloSeconds(60);setSoloRound(value=>value+1);setSoloActive(true);}}>Start a one minute round</button></>}</section>}
      {view==='room'&&session&&<section className="room-page"><p className="eyebrow">{connected?'Connected':'Connecting…'} · {session.host?'Host':'Player'}</p><h1>Room {session.code}</h1><p>Share this link so everyone can join the game.</p><div className="invite"><div><strong>{session.code}</strong><p>{invite}</p><button onClick={()=>void navigator.clipboard?.writeText(invite)}>Copy invite link</button></div><QRCodeSVG value={invite} size={144} title="Room invite QR code"/></div><h2>Players</h2><ul className="player-list">{players.map(p=><li key={p.id}>{p.name}{p.host?' · host':''}{p.connected?'':' · reconnecting'}</li>)}</ul>
        {session.host&&game?.phase==='lobby'&&<div className="tools"><label>Game mode<select onChange={e=>client?.send({type:'host.setMode',name:e.target.value})} value={game.mode}><option value="draw-guess">Draw &amp; Guess</option></select></label><button className="primary" disabled={players.length<2} onClick={()=>client?.send({type:'host.start'})}>Start game</button></div>}
        {game&&game.phase!=='lobby'&&<><p className="phase">Round {game.round} · {game.phase}{game.prompt?` · Your prompt: ${game.prompt}`:''}</p>{game.phase==='reveal'&&game.winnerId&&<p>{players.find(p=>p.id===game.winnerId)?.name??'A player'} guessed correctly!</p>}<DrawingStudio incoming={incoming} onOperation={op=>client?.sendDrawing(op)} readOnly={game.role!=='artist'}/>{game.phase==='guess'&&game.role==='guesser'&&<form className="guess-form" onSubmit={event=>{event.preventDefault();setGuessFeedback('');client?.send({type:'guess',guess});setGuess('');}}><label htmlFor="guess">Your guess</label><div><input id="guess" maxLength={64} value={guess} onChange={event=>setGuess(event.target.value)} autoComplete="off"/><button className="primary" disabled={!guess.trim()}>Guess</button></div>{guessFeedback&&<p aria-live="polite">{guessFeedback}</p>}</form>}{session.host&&<button onClick={()=>client?.send({type:'host.advance'})}>{game.phase==='reveal'?'Start next round':'Next phase'}</button>}</>}
        {game?.scores&&game.scores.length>0&&<aside className="scoreboard"><h2>Leaderboard</h2><ol>{game.scores.map(score=><li key={score.playerId}><span>{score.name}</span><strong>{score.score}</strong></li>)}</ol></aside>}
        {session.host&&<p><a href={`${appBase}?spectate=${session.code}`} target="_blank" rel="noreferrer">Open TV spectator view</a></p>}{error&&<p className="error" role="alert">{error}</p>}
      </section>}
      {view==='spectator'&&<section className="room-page spectator"><p className="eyebrow">Read-only spectator screen</p><h1>{spectator?`Room ${spectator.room.code}`:'Joining the room…'}</h1>{spectator&&<><div className="spectator-head"><h2>{spectator.game.mode} · {spectator.game.phase}</h2><QRCodeSVG value={`${location.origin}${appBase}?room=${spectator.room.code}`} size={128} title="Join this room"/></div><p>{spectator.room.players.length} players · Round {spectator.game.round}</p>{spectator.game.phase==='draw'&&<DrawingStudio incoming={spectator.game.drawing??[]} readOnly/>}{spectator.game.phase==='guess'&&<DrawingStudio incoming={spectator.game.drawing??[]} readOnly/>}{spectator.game.phase==='reveal'&&<><p>Prompt: {spectator.game.prompt}</p><DrawingStudio incoming={spectator.game.drawing??[]} readOnly/></>}{spectator.game.scores&&<aside className="scoreboard"><h2>Leaderboard</h2><ol>{spectator.game.scores.map(score=><li key={score.playerId}><span>{score.name}</span><strong>{score.score}</strong></li>)}</ol></aside>}</>}{error&&<p className="error" role="alert">{error}</p>}</section>}
    </main><footer>Drawn Together · A thanoslabs project</footer>
  </div>;
}
const root = document.getElementById('root');
if (!root) throw new Error('Missing application root');
createRoot(root).render(<StrictMode><App /></StrictMode>);
