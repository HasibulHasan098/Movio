(function(g){
  g.global=g; g.self=g; g.window=g;
  g.atob=function(s){return Buffer.from(String(s),'base64').toString('binary')};
  g.btoa=function(s){return Buffer.from(String(s),'binary').toString('base64')};
  g.TextEncoder=class{encode(s){return new Uint8Array(Buffer.from(String(s),'utf8'))}};
  g.TextDecoder=class{constructor(l){this.l=(l||'utf-8').toLowerCase()}decode(b){if(!b)return'';var u=b.buffer?new Uint8Array(b.buffer,b.byteOffset,b.byteLength):new Uint8Array(b);return Buffer.from(u).toString(this.l.indexOf('8')>0?'utf8':'latin1')}};
  g.AbortController=class{constructor(){this.signal={aborted:false,addEventListener(){},removeEventListener(){}}}abort(){this.signal.aborted=true}};
  class Headers{constructor(o){this.m={};if(o){if(o instanceof Headers)o.forEach((v,k)=>this.set(k,v));else if(Array.isArray(o))o.forEach(p=>this.append(p[0],p[1]));else for(const k in o)this.set(k,o[k])}}
    get(k){const v=this.m[String(k).toLowerCase()];return v===undefined?null:v}has(k){return String(k).toLowerCase() in this.m}
    set(k,v){this.m[String(k).toLowerCase()]=String(v)}append(k,v){k=String(k).toLowerCase();this.m[k]=k in this.m?this.m[k]+', '+v:String(v)}delete(k){delete this.m[String(k).toLowerCase()]}
    forEach(f){for(const k in this.m)f(this.m[k],k,this)}entries(){return Object.entries(this.m)[Symbol.iterator]()}keys(){return Object.keys(this.m)[Symbol.iterator]()}values(){return Object.values(this.m)[Symbol.iterator]()}[Symbol.iterator](){return this.entries()}}
  g.Headers=Headers;
  class Response{constructor(r){this.status=r.status;this.statusText=r.statusText||'';this.ok=r.status>=200&&r.status<300;this.url=r.url;this.headers=new Headers(r.headers);this._t=r.text;this._b=r.b64;this.redirected=false;this.bodyUsed=false}
    text(){return Promise.resolve(this._t)}json(){try{return Promise.resolve(JSON.parse(this._t))}catch(e){return Promise.reject(e)}}
    arrayBuffer(){const b=Buffer.from(this._b||'', 'base64');return Promise.resolve(b.buffer.slice(b.byteOffset,b.byteOffset+b.byteLength))}
    blob(){return this.arrayBuffer()}clone(){return new Response({status:this.status,statusText:this.statusText,url:this.url,headers:this.headers.m,text:this._t,b64:this._b})}}
  g.Response=Response;
  g.fetch=function(input,init){init=init||{};
    let url=typeof input==='string'?input:(input&&input.url)||String(input);
    let method=(init.method||(input&&input.method)||'GET').toUpperCase();
    let hs=new Headers(init.headers||(input&&input.headers)); let body=init.body;
    if(body&&typeof body==='object'&&!(body instanceof ArrayBuffer)&&!ArrayBuffer.isView(body)){
      if(body.constructor&&body.constructor.name==='URLSearchParams'){ if(!hs.has('content-type'))hs.set('content-type','application/x-www-form-urlencoded;charset=UTF-8'); body=body.toString()}
      else body=String(body)}
    if(body instanceof ArrayBuffer||ArrayBuffer.isView(body))body=Buffer.from(body).toString('binary');
    return __httpFetch(url,method,hs.m,body==null?'':String(body),init.redirect||'follow').then(r=>new Response(r));
  };
  g.__quiet={log(){},info(){},debug(){},warn(){},error(){}};
  g.__mods={};
  g.__require=function(n){
    if(n==='cheerio-without-node-native'||n==='cheerio')return __bundle['cheerio-without-node-native'];
    if(n==='crypto-js')return __bundle['crypto-js'];
    if(n==='util')return {inherits(){},promisify:f=>f,format:(...a)=>a.join(' ')};
    if(n==='ws')return function(){throw new Error('ws unsupported')};
    throw new Error('Cannot find module '+n);
  };
  g.__load=function(key,code){if(g.__mods[key])return;const module={exports:{}};const fn=new Function('module','exports','require','console',code);fn(module,module.exports,g.__require,g.__quiet);g.__mods[key]=module.exports};
  g.__run=function(key,id,type,s,e,ok,err){try{const m=g.__mods[key];if(typeof m.getStreams!=='function'){err('no getStreams export');return}
    Promise.resolve(m.getStreams(id,type,s,e)).then(r=>ok(JSON.stringify(Array.isArray(r)?r:[])),x=>err(String(x&&x.message||x)))}catch(x){err(String(x&&x.message||x))}};
})(globalThis);

;(function(g){if(typeof Buffer!=='undefined'&&typeof Buffer.isBuffer!=='function'){Buffer.isBuffer=function(b){return b instanceof Buffer||(b&&b.constructor&&b.constructor.name==='Buffer')||false}}})(globalThis);
