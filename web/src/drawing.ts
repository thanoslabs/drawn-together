export const W=800,H=600;
export type Point={x:number;y:number};
export type Operation={kind:'stroke';color:string;width:number;points:Point[]}|{kind:'fill';color:string;point:Point}|{kind:'clear'};
function fill(ctx:CanvasRenderingContext2D,p:Point,color:string){
	const transform=ctx.getTransform(),width=ctx.canvas.width,height=ctx.canvas.height;
	const img=ctx.getImageData(0,0,width,height),d=img.data;
	const x=Math.min(width-1,Math.max(0,Math.floor(p.x*transform.a))),y=Math.min(height-1,Math.max(0,Math.floor(p.y*transform.d)));
	const start=(y*width+x)*4,target=[d[start],d[start+1],d[start+2],d[start+3]];
	const n=parseInt(color.slice(1),16),replacement=[n>>16,(n>>8)&255,n&255,255];
	if(target.every((v,j)=>v===replacement[j]))return;
	const matches=(px:number,py:number)=>{
		if(px<0||px>=width||py<0||py>=height)return false;
		const i=(py*width+px)*4;
		return target.every((v,j)=>d[i+j]===v);
	};
	const stack=[y*width+x];
	while(stack.length){
		const seed=stack.pop()!,row=Math.floor(seed/width),column=seed%width;
		if(!matches(column,row))continue;
		let left=column,right=column;
		while(left>0&&matches(left-1,row))left--;
		while(right<width-1&&matches(right+1,row))right++;
		for(let px=left;px<=right;px++)d.set(replacement,(row*width+px)*4);
		for(const adjacentRow of [row-1,row+1]){
			if(adjacentRow<0||adjacentRow>=height)continue;
			let inRun=false;
			for(let px=left;px<=right;px++){
				if(matches(px,adjacentRow)){
					if(!inRun)stack.push(adjacentRow*width+px);
					inRun=true;
				}else inRun=false;
			}
		}
	}
 ctx.putImageData(img,0,0);
}
export function applyOperation(ctx:CanvasRenderingContext2D,op:Operation){
	if(op.kind==='clear'){ctx.fillStyle='#ffffff';ctx.fillRect(0,0,W,H);return;}
	if(op.kind==='fill'){fill(ctx,op.point,op.color);return;}
	const [first,...rest]=op.points;if(!first)return;
	ctx.strokeStyle=ctx.fillStyle=op.color;ctx.lineWidth=op.width;ctx.lineCap='round';ctx.lineJoin='round';
	ctx.beginPath();ctx.arc(first.x,first.y,op.width/2,0,Math.PI*2);ctx.fill();
	ctx.beginPath();ctx.moveTo(first.x,first.y);for(const p of rest)ctx.lineTo(p.x,p.y);ctx.stroke();
}
export function render(ctx:CanvasRenderingContext2D,ops:Operation[]){
	ctx.fillStyle='#ffffff';ctx.fillRect(0,0,W,H);
	for(const op of ops)applyOperation(ctx,op);
}
