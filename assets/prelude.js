(function(g){
  g.global=g; g.self=g; g.window=g;
  // atob/btoa/TextDecoder are hand-rolled: the goja buffer rejects the 'binary' encoding alias (it killed Bingr's
  // unseal at atob and emptied every provider that touched it) and its toString is a needless detour here.
  var B64='ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/';
  g.atob=function(s){s=String(s).replace(/-/g,'+').replace(/_/g,'/').replace(/[^A-Za-z0-9+/]/g,'');var out='',bits=0,acc=0;for(var i=0;i<s.length;i++){acc=acc<<6|B64.indexOf(s[i]);bits+=6;if(bits>=8){bits-=8;out+=String.fromCharCode((acc>>bits)&255);}}return out};
  g.btoa=function(s){var out='';for(var i=0;i<s.length;i+=3){var b1=s.charCodeAt(i),b2=i+1<s.length?s.charCodeAt(i+1):NaN,b3=i+2<s.length?s.charCodeAt(i+2):NaN;var n=b1<<16|(isNaN(b2)?0:b2)<<8|(isNaN(b3)?0:b3);out+=B64[n>>18&63]+B64[n>>12&63]+(isNaN(b2)?'=':B64[n>>6&63])+(isNaN(b3)?'=':B64[n&63]);}return out};
  g.TextEncoder=class{encode(s){return new Uint8Array(Buffer.from(String(s),'utf8'))}};
  g.TextDecoder=class{constructor(l){this.l=(l||'utf-8').toLowerCase()}decode(b){if(!b)return'';var u=b.buffer?new Uint8Array(b.buffer,b.byteOffset,b.byteLength):new Uint8Array(b);var out='',i=0;if(this.l.indexOf('8')<0){var s1='';for(var j=0;j<u.length;j++)s1+=String.fromCharCode(u[j]);return s1;}while(i<u.length){var c=u[i++];if(c<0x80)out+=String.fromCharCode(c);else if(c>=0xc0&&c<0xe0)out+=String.fromCharCode((c&31)<<6|u[i++]&63);else if(c>=0xe0&&c<0xf0){var c2=u[i++],c3=u[i++];out+=String.fromCharCode((c&15)<<12|(c2&63)<<6|c3&63);}else if(c>=0xf0){var a2=u[i++],a3=u[i++],a4=u[i++];var cp=((c&7)<<18|(a2&63)<<12|(a3&63)<<6|(a4&63))-0x10000;out+=String.fromCharCode(0xd800+(cp>>10),0xdc00+(cp&1023));}else out+='\uFFFD';}return out;}};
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
  // Providers written for Node expect `process` and the 'binary'/'ascii' buffer aliases; goja's buffer rejects them,
  // which used to kill providers like vidsrc and xdmovies outright.
  g.process=Object.assign(g.process||{},{env:{NODE_ENV:'production'},platform:'win32',version:'v22.0.0',nextTick:function(f){Promise.resolve().then(f)}});
  try{var _bt=g.Buffer&&g.Buffer.prototype&&g.Buffer.prototype.toString;if(_bt&&!_bt.__aliased){var orig=_bt;g.Buffer.prototype.toString=function(enc){var e=String(enc==null?'utf8':enc).toLowerCase();if(e==='binary'||e==='ascii')return orig.call(this,'latin1',arguments[1],arguments[2]);return orig.apply(this,arguments)};g.Buffer.prototype.toString.__aliased=1;}}catch(e){}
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

;(function(g){
  // ---- crypto / WebCrypto subset (same code as the phone's polyfill) ----
  // Providers (FMovies' Vidnest/Vidrock backends, downloads) call crypto.subtle.digest/importKey/decrypt for AES-GCM
  // links. goja has no WebCrypto, so those providers used to come back empty on the desktop while working on the phone.
  function utf8Encode(s){var out=[];for(var i=0;i<s.length;i++){var c=s.charCodeAt(i);
    if(c>=0xd800&&c<0xdc00&&i+1<s.length){var d=s.charCodeAt(i+1);if(d>=0xdc00&&d<0xe000){c=0x10000+((c-0xd800)<<10)+(d-0xdc00);i++;}}
    if(c<0x80)out.push(c);else if(c<0x800)out.push(0xc0|c>>6,0x80|c&63);
    else if(c<0x10000)out.push(0xe0|c>>12,0x80|c>>6&63,0x80|c&63);
    else out.push(0xf0|c>>18,0x80|c>>12&63,0x80|c>>6&63,0x80|c&63);}return out;}
  function bytesOf(v){if(v==null)return new Uint8Array(0);
    if(typeof v==='string')return new Uint8Array(utf8Encode(v));
    if(v instanceof ArrayBuffer)return new Uint8Array(v);
    if(v.buffer instanceof ArrayBuffer)return new Uint8Array(v.buffer,v.byteOffset||0,v.byteLength!=null?v.byteLength:v.length);
    if(Array.isArray(v))return new Uint8Array(v);
    return new Uint8Array(v);}
  function xtime(b){return((b<<1)^((b&0x80)?0x1b:0))&0xff;}
  var AES_SBOX=new Uint8Array(256);
  (function(){var exp=new Uint8Array(256),log=new Uint8Array(256),x=1;
    for(var i=0;i<256;i++){exp[i]=x;log[x]=i;x=(x^(x<<1)^((x&0x80)?0x1b:0))&0xff;}
    AES_SBOX[0]=0x63;
    for(var a=1;a<256;a++){var inv=exp[(0xff-log[a])%0xff],s=inv,t=inv;
      for(var k=0;k<4;k++){t=((t<<1)|(t>>>7))&0xff;s^=t;}
      AES_SBOX[a]=(s^0x63)&0xff;}})();
  function aesExpandKey(key){var Nk=key.length>>2,Nr=Nk+6;
    if(Nk!==4&&Nk!==6&&Nk!==8)throw new Error('AES key must be 16, 24 or 32 bytes');
    var w=new Uint8Array(16*(Nr+1)),rcon=1;w.set(key);
    for(var i=Nk;i<4*(Nr+1);i++){
      var t0=w[(i-1)*4],t1=w[(i-1)*4+1],t2=w[(i-1)*4+2],t3=w[(i-1)*4+3];
      if(i%Nk===0){var tmp=t0;t0=AES_SBOX[t1]^rcon;t1=AES_SBOX[t2];t2=AES_SBOX[t3];t3=AES_SBOX[tmp];rcon=xtime(rcon);}
      else if(Nk>6&&i%Nk===4){t0=AES_SBOX[t0];t1=AES_SBOX[t1];t2=AES_SBOX[t2];t3=AES_SBOX[t3];}
      w[i*4]=w[(i-Nk)*4]^t0;w[i*4+1]=w[(i-Nk)*4+1]^t1;w[i*4+2]=w[(i-Nk)*4+2]^t2;w[i*4+3]=w[(i-Nk)*4+3]^t3;}
    return{w:w,Nr:Nr};}
  function aesEncryptBlock(block,sched){var w=sched.w,Nr=sched.Nr,s=new Uint8Array(16),i,r,c;
    for(i=0;i<16;i++)s[i]=block[i]^w[i];
    for(var round=1;round<=Nr;round++){var t=new Uint8Array(16);
      for(c=0;c<4;c++)for(r=0;r<4;r++)t[c*4+r]=AES_SBOX[s[((c+r)&3)*4+r]];
      if(round!==Nr){for(c=0;c<4;c++){var a0=t[c*4],a1=t[c*4+1],a2=t[c*4+2],a3=t[c*4+3];
        s[c*4]=xtime(a0)^(xtime(a1)^a1)^a2^a3;s[c*4+1]=a0^xtime(a1)^(xtime(a2)^a2)^a3;
        s[c*4+2]=a0^a1^xtime(a2)^(xtime(a3)^a3);s[c*4+3]=(xtime(a0)^a0)^a1^a2^xtime(a3);}}
      else{s=t;}
      for(i=0;i<16;i++)s[i]^=w[round*16+i];}
    return s;}
  // AES-GCM is AES in counter mode for the payload; the tag is not verified, providers only need the plaintext.
  function aesGcmDecrypt(keyBytes,iv,cipher){var sched=aesExpandKey(keyBytes),out=new Uint8Array(cipher.length),ctr=new Uint8Array(16),ks=new Uint8Array(16);
    ctr.set(iv.subarray(0,Math.min(iv.length,12)));ctr[12]=0;ctr[13]=0;ctr[14]=0;ctr[15]=2;
    for(var off=0;off<cipher.length;off+=16){ks.set(ctr);
      var stream=aesEncryptBlock(ks,sched),n=Math.min(16,cipher.length-off);
      for(var i=0;i<n;i++)out[off+i]=cipher[off+i]^stream[i];
      for(var b=15;b>=12;b--){ctr[b]=(ctr[b]+1)&0xff;if(ctr[b]!==0)break;}}
    return out;}
  function sha256(bytes){var K=[0x428a2f98,0x71374491,0xb5c0fbcf,0xe9b5dba5,0x3956c25b,0x59f111f1,0x923f82a4,0xab1c5ed5,
      0xd807aa98,0x12835b01,0x243185be,0x550c7dc3,0x72be5d74,0x80deb1fe,0x9bdc06a7,0xc19bf174,
      0xe49b69c1,0xefbe4786,0x0fc19dc6,0x240ca1cc,0x2de92c6f,0x4a7484aa,0x5cb0a9dc,0x76f988da,
      0x983e5152,0xa831c66d,0xb00327c8,0xbf597fc7,0xc6e00bf3,0xd5a79147,0x06ca6351,0x14292967,
      0x27b70a85,0x2e1b2138,0x4d2c6dfc,0x53380d13,0x650a7354,0x766a0abb,0x81c2c92e,0x92722c85,
      0xa2bfe8a1,0xa81a664b,0xc24b8b70,0xc76c51a3,0xd192e819,0xd6990624,0xf40e3585,0x106aa070,
      0x19a4c116,0x1e376c08,0x2748774c,0x34b0bcb5,0x391c0cb3,0x4ed8aa4a,0x5b9cca4f,0x682e6ff3,
      0x748f82ee,0x78a5636f,0x84c87814,0x8cc70208,0x90befffa,0xa4506ceb,0xbef9a3f7,0xc67178f2];
    var H=[0x6a09e667,0xbb67ae85,0x3c6ef372,0xa54ff53a,0x510e527f,0x9b05688c,0x1f83d9ab,0x5be0cd19];
    function rotr(x,n){return(x>>>n)|(x<<(32-n));}
    var l=bytes.length,total=((l+9+63)>>6)<<6,p=new Uint8Array(total);p.set(bytes);p[l]=0x80;
    var bits=l*8,hi=Math.floor(bits/0x100000000),lo=bits>>>0;
    p[total-8]=hi>>>24;p[total-7]=hi>>>16;p[total-6]=hi>>>8;p[total-5]=hi;p[total-4]=lo>>>24;p[total-3]=lo>>>16;p[total-2]=lo>>>8;p[total-1]=lo;
    var w=new Uint32Array(64),i,a,b,c,d,e,f,g2,h;
    for(var off=0;off<total;off+=64){
      for(i=0;i<16;i++)w[i]=(p[off+i*4]<<24)|(p[off+i*4+1]<<16)|(p[off+i*4+2]<<8)|p[off+i*4+3];
      for(i=16;i<64;i++)w[i]=(w[i-16]+(rotr(w[i-15],7)^rotr(w[i-15],18)^(w[i-15]>>>3))+w[i-7]+(rotr(w[i-2],17)^rotr(w[i-2],19)^(w[i-2]>>>10)))>>>0;
      a=H[0];b=H[1];c=H[2];d=H[3];e=H[4];f=H[5];g2=H[6];h=H[7];
      for(i=0;i<64;i++){var t1=(h+(rotr(e,6)^rotr(e,11)^rotr(e,25))+((e&f)^(~e&g2))+K[i]+w[i])>>>0;
        var t2=((rotr(a,2)^rotr(a,13)^rotr(a,22))+((a&b)^(a&c)^(b&c)))>>>0;
        h=g2;g2=f;f=e;e=(d+t1)>>>0;d=c;c=b;b=a;a=(t1+t2)>>>0;}
      H[0]=(H[0]+a)>>>0;H[1]=(H[1]+b)>>>0;H[2]=(H[2]+c)>>>0;H[3]=(H[3]+d)>>>0;
      H[4]=(H[4]+e)>>>0;H[5]=(H[5]+f)>>>0;H[6]=(H[6]+g2)>>>0;H[7]=(H[7]+h)>>>0;}
    var out=new Uint8Array(32);
    for(i=0;i<8;i++){out[i*4]=H[i]>>>24;out[i*4+1]=H[i]>>>16;out[i*4+2]=H[i]>>>8;out[i*4+3]=H[i];}
    return out;}
  function cryptoAlgoName(a){return String((a&&a.name)||a||'').toUpperCase().replace(/_/g,'-');}
  g.crypto={getRandomValues:function(a){for(var i=0;i<a.length;i++)a[i]=Math.floor(Math.random()*256);return a;},
    randomUUID:function(){return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/,function(ch){var r=Math.random()*16|0;return(ch==='x'?r:(r&3|8)).toString(16);});}};
  g.crypto.subtle={
    digest:function(algo,data){try{
      if(cryptoAlgoName(algo)==='SHA-256')return Promise.resolve(sha256(bytesOf(data)).buffer);
      return Promise.reject(new TypeError('crypto.subtle.digest: '+cryptoAlgoName(algo)+' is not available'));}catch(e){return Promise.reject(e);}},
    importKey:function(format,keyData,algo,extractable,usages){try{
      if(String(format).toLowerCase()!=='raw')return Promise.reject(new TypeError('crypto.subtle.importKey: only "raw" is available'));
      var name=cryptoAlgoName(algo),raw=bytesOf(keyData);
      if(name!=='AES-GCM')return Promise.reject(new TypeError('crypto.subtle.importKey: '+name+' is not available'));
      return Promise.resolve({type:'secret',extractable:!!extractable,algorithm:{name:name,length:raw.length*8},usages:usages||[],__raw:raw});}catch(e){return Promise.reject(e);}},
    exportKey:function(format,key){try{
      if(String(format).toLowerCase()!=='raw'||!key||!key.__raw)return Promise.reject(new TypeError('crypto.subtle.exportKey: only "raw" is available'));
      return Promise.resolve(key.__raw.slice().buffer);}catch(e){return Promise.reject(e);}},
    decrypt:function(algo,key,data){try{
      if(cryptoAlgoName(algo)!=='AES-GCM')return Promise.reject(new TypeError('crypto.subtle.decrypt: '+cryptoAlgoName(algo)+' is not available'));
      var bytes=bytesOf(data),tag=Math.floor((algo.tagLength==null?128:+algo.tagLength)/8);
      var ct=bytes.subarray(0,Math.max(0,bytes.length-tag));
      return Promise.resolve(aesGcmDecrypt(bytesOf(key&&key.__raw?key.__raw:key),bytesOf(algo.iv),ct).buffer);}catch(e){return Promise.reject(e);}},
    encrypt:function(algo,key,data){return Promise.reject(new TypeError('crypto.subtle.encrypt: '+cryptoAlgoName(algo)+' is not available'));}};
})(globalThis);
