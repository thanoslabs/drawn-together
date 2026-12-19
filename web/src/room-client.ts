import type { Operation } from './drawing';

export type PlayerView = { id:string; name:string; connected:boolean; host:boolean };
export type RoomView = { code:string; players:PlayerView[]; drawing:Operation[]; sequence:number; phase:string; hostId:string; modeId?:string };
export type GameView = { mode:string; phase:string; endsAt?:string; round:number; playerCount:number; drawing?:Operation[]; prompt?:string; role?:string; winnerId?:string; scores?:{playerId:string;name:string;score:number}[] };
export type RoomEvent = { type:string; room?:RoomView; game?:GameView; players?:PlayerView[]; operation?:Operation; playerId?:string; error?:string; requestId?:string; sequence?:number; correct?:boolean };

export class RoomClient {
  private socket!:WebSocket;
  private heartbeat:number;
  private reconnectTimer:number|null=null;
  private closed=false;
  private attempt=0;
  private code:string;private playerId:string;private token:string;private name:string;private onEvent:(event:RoomEvent)=>void;private onStatus:(connected:boolean)=>void;
  constructor(code:string, playerId:string, token:string, name:string, onEvent:(event:RoomEvent)=>void,onStatus:(connected:boolean)=>void) {
    this.code=code;this.playerId=playerId;this.token=token;this.name=name;this.onEvent=onEvent;this.onStatus=onStatus;this.connect();
    this.heartbeat=window.setInterval(()=>this.send({type:'ping'}),20000);
  }
  private connect(){
    if(this.closed)return;
    const scheme=location.protocol==='https:'?'wss:':'ws:';
    const query=new URLSearchParams({room:this.code,name:this.name});
    const socket=new WebSocket(`${scheme}//${location.host}/ws?${query}`);this.socket=socket;
    socket.addEventListener('open',()=>{if(socket===this.socket)this.send({type:'auth',playerId:this.playerId,token:this.token});});
    socket.addEventListener('close',()=>{this.onStatus(false);if(!this.closed){const delay=Math.min(1000*2**this.attempt,15000);this.attempt++;this.reconnectTimer=window.setTimeout(()=>this.connect(),delay);}});
    socket.addEventListener('error',()=>{this.onStatus(false);socket.close();});
    socket.addEventListener('message',event=>{try{const value=JSON.parse(String(event.data)) as RoomEvent;if(value.type==='room.state'){this.attempt=0;this.onStatus(true);}this.onEvent(value)}catch{this.onEvent({type:'error',error:'Received an invalid server message'})}});
  }
  send(message:object){if(this.socket.readyState===WebSocket.OPEN)this.socket.send(JSON.stringify(message));}
  sendDrawing(operation:Operation){this.send({type:'draw',operation});}
  close(){this.closed=true;window.clearInterval(this.heartbeat);if(this.reconnectTimer!==null)window.clearTimeout(this.reconnectTimer);this.socket.close();}
  get state(){return this.socket.readyState;}
}
