import {serialize,deserialize,allowed} from './drawing-format';
import type {Operation} from './drawing';
const ops:Operation[]=[{kind:'stroke',color:'#123456',width:5,points:[{x:10,y:20}]},{kind:'fill',color:'#ffffff',point:{x:0,y:0}},{kind:'clear'}];
if(serialize(deserialize(serialize(ops)))!==serialize(ops))throw Error('Round trip failed');
for(const raw of ['{}','{"version":2,"operations":[]}','{"version":1,"operations":[{"kind":"stroke"}]}']){
 let rejected=false;try{deserialize(raw);}catch{rejected=true;}if(!rejected)throw Error('Invalid data accepted');
}
if(allowed('no-eraser','eraser',0)||allowed('limited','brush',20)||!allowed('limited','brush',19))throw Error('Modifier validation failed');
