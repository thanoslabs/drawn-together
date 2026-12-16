import type { Operation } from './drawing';

export type PlayerView = { id:string; name:string; connected:boolean; host:boolean };
export type RoomView = { code:string; players:PlayerView[]; drawing:Operation[]; sequence:number; phase:string; hostId:string; modeId?:string };
export type GameView = { mode:string; phase:string; endsAt?:string; round:number; playerCount:number; drawing?:Operation[]; prompt?:string; role?:string };
export type RoomEvent = { type:string; room?:RoomView; game?:GameView; players?:PlayerView[]; operation?:Operation; playerId?:string; error?:string; requestId?:string; sequence?:number };

export class RoomClient {
  private socket:WebSocket;
  private heartbeat:number;
  constructor(code:string, playerId:string, token:string, name:string, onEvent:(event:RoomEvent)=>void,onStatus:(connected:boolean)=>void) {
    const scheme=location.protocol==='https:'?'wss:':'ws:';
    const query=new URLSearchParams({room:code,name});
    this.socket=new WebSocket(`${scheme}//${location.host}/ws?${query}`);
    this.socket.addEventListener('open',()=>this.send({type:'auth',playerId,token}));
    this.socket.addEventListener('close',()=>onStatus(false));
    this.socket.addEventListener('error',()=>onStatus(false));
    this.socket.addEventListener('message',event=>{try{const value=JSON.parse(String(event.data)) as RoomEvent;if(value.type==='room.state')onStatus(true);onEvent(value)}catch{onEvent({type:'error',error:'Received an invalid server message'})}});
    this.heartbeat=window.setInterval(()=>this.send({type:'ping'}),20000);
  }
  send(message:object){if(this.socket.readyState===WebSocket.OPEN)this.socket.send(JSON.stringify(message));}
  sendDrawing(operation:Operation){this.send({type:'draw',operation});}
  close(){window.clearInterval(this.heartbeat);this.socket.close();}
  get state(){return this.socket.readyState;}
}
