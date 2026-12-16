export const W=800,H=600;
export type Point={x:number;y:number};
export type Operation={kind:'stroke';color:string;width:number;points:Point[]}|{kind:'fill';color:string;point:Point}|{kind:'clear'};
function fill(ctx:CanvasRenderingContext2D,p:Point,color:string){
	const scale=ctx.getTransform().a,width=ctx.canvas.width,height=ctx.canvas.height;
	const img=ctx.getImageData(0,0,width,height),d=img.data;
	const x=Math.min(width-1,Math.max(0,Math.floor(p.x*scale))),y=Math.min(height-1,Math.max(0,Math.floor(p.y*scale)));
	const start=y*width+x, i=start*4, target=[d[i],d[i+1],d[i+2],d[i+3]];
 const n=parseInt(color.slice(1),16), replacement=[n>>16,(n>>8)&255,n&255,255];
 if(target.every((v,j)=>v===replacement[j]))return;
 const stack=[start], seen=new Uint8Array(W*H);seen[start]=1;
 while(stack.length){
  const k=stack.pop()!,a=k*4;
  if(!target.every((v,j)=>v===d[a+j]))continue;
  d.set(replacement,a);
	 const col=k%width;
	 for(const next of [col>0?k-1:-1,col<width-1?k+1:-1,k-width,k+width]){
	  if(next>=0&&next<width*height&&!seen[next]){seen[next]=1;stack.push(next);}
  }
 }
 ctx.putImageData(img,0,0);
}
export function render(ctx:CanvasRenderingContext2D,ops:Operation[]){
 ctx.fillStyle='#ffffff';ctx.fillRect(0,0,W,H);
 for(const op of ops){
  if(op.kind==='clear'){ctx.fillStyle='#ffffff';ctx.fillRect(0,0,W,H);continue;}
  if(op.kind==='fill'){fill(ctx,op.point,op.color);continue;}
  const [first,...rest]=op.points;if(!first)continue;
  ctx.strokeStyle=ctx.fillStyle=op.color;ctx.lineWidth=op.width;ctx.lineCap='round';ctx.lineJoin='round';
  ctx.beginPath();ctx.arc(first.x,first.y,op.width/2,0,Math.PI*2);ctx.fill();
  ctx.beginPath();ctx.moveTo(first.x,first.y);for(const p of rest)ctx.lineTo(p.x,p.y);ctx.stroke();
 }
}
