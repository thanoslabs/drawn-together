import type {Operation,Point} from './drawing';
export type Modifier='none'|'monochrome'|'no-eraser'|'limited';
export function allowed(m:Modifier,tool:string,count:number){return !(m==='no-eraser'&&tool==='eraser')&&!(m==='limited'&&count>=20);}
export function serialize(operations:Operation[]){return JSON.stringify({version:1,operations});}
const validPoint=(p:unknown):p is Point=>{if(!p||typeof p!=='object')return false;const q=p as Point;return Number.isFinite(q.x)&&Number.isFinite(q.y)&&q.x>=0&&q.x<=800&&q.y>=0&&q.y<=600;};
const color=(c:unknown)=>typeof c==='string'&&/^#[0-9a-f]{6}$/i.test(c);
export function deserialize(raw:string):Operation[]{
 if(raw.length>2000000)throw Error('Too large');
 const data=JSON.parse(raw);
 if(!data||data.version!==1||!Array.isArray(data.operations)||data.operations.length>2000)throw Error('Invalid format');
 let points=0;
 return data.operations.map((op:Operation)=>{
  if(!op||typeof op!=='object')throw Error('Invalid operation');
  if(op.kind==='clear')return {kind:'clear'};
  if(op.kind==='fill'&&color(op.color)&&validPoint(op.point))return {kind:'fill',color:op.color,point:op.point};
  if(op.kind==='stroke'&&color(op.color)&&Number.isFinite(op.width)&&op.width>=1&&op.width<=40&&Array.isArray(op.points)&&op.points.length>0&&op.points.every(validPoint)){
   points+=op.points.length;if(points>50000)throw Error('Too many points');
   return {kind:'stroke',color:op.color,width:op.width,points:op.points.map(p=>({x:p.x,y:p.y}))};
  }
  throw Error('Invalid operation');
 });
}
