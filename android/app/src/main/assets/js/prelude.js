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
  // ---- axios ----
  // A fetch-backed subset of the Node package. dramafull and the myflixer extractor are written against axios.get/
  // post and used to abort with "Cannot find module 'axios'" before doing any work.
  function __axios(g){
    function qs(params){if(!params)return '';var p=[];for(var k in params){var v=params[k];if(v==null)continue;if(Array.isArray(v)){for(var i=0;i<v.length;i++)p.push(encodeURIComponent(k)+'='+encodeURIComponent(v[i]))}else p.push(encodeURIComponent(k)+'='+encodeURIComponent(v))}return p.length?'?'+p.join('&'):''}
    function headersOf(r){var h={};r.headers.forEach(function(v,k){h[k]=v});h.get=function(k){return h[String(k).toLowerCase()]||null};return h}
    function hasHeader(h,k){for(var x in h)if(String(x).toLowerCase()===k)return true;return false}
    function request(method,url,data,config){
      config=config||{};var headers={};for(var hk in (config.headers||{}))headers[hk]=config.headers[hk];
      var body=null;
      if(data!=null){
        if(typeof data==='string')body=data;
        else if(data instanceof ArrayBuffer||ArrayBuffer.isView(data))body=Buffer.from(data).toString('binary');
        else if(data.constructor&&data.constructor.name==='URLSearchParams'){body=data.toString();if(!hasHeader(headers,'content-type'))headers['Content-Type']='application/x-www-form-urlencoded;charset=UTF-8'}
        else {body=JSON.stringify(data);if(!hasHeader(headers,'content-type'))headers['Content-Type']='application/json'}
      }
      return g.fetch(String(url)+qs(config.params),{method:String(method).toUpperCase(),headers:headers,body:body,redirect:config.maxRedirects===0?'manual':'follow'}).then(function(r){
        var type=config.responseType||'json',p;
        if(type==='arraybuffer')p=r.arrayBuffer();
        else if(type==='text')p=r.text();
        else p=r.text().then(function(t){if(!t)return '';if(/^\s*[\[{]/.test(t)){try{return JSON.parse(t)}catch(e){return t}}return t});
        return p.then(function(d){
          var res={data:d,status:r.status,statusText:r.statusText,headers:headersOf(r),config:config,request:{}};
          var okv=config.validateStatus?config.validateStatus(r.status):(r.status>=200&&r.status<300);
          if(!okv){var e=new Error('Request failed with status code '+r.status);e.response=res;e.isAxiosError=true;e.config=config;throw e}
          return res;
        });
      });
    }
    var axios=function(config){if(typeof config==='string')return request('get',config,null,null);var c={};for(var k in config)c[k]=config[k];var m=(c.method||'get').toLowerCase();delete c.method;delete c.url;return request(m,config.url,c.data,c)};
    axios.request=axios;
    ['get','delete','head','options'].forEach(function(m){axios[m]=function(url,config){return request(m,url,null,config||{})}});
    ['post','put','patch'].forEach(function(m){axios[m]=function(url,data,config){return request(m,url,data,config||{})}});
    axios.create=function(){return axios};axios.default=axios;axios.isAxiosError=function(e){return !!(e&&e.isAxiosError)};
    axios.CancelToken={source:function(){return{token:{promise:new Promise(function(){})},cancel:function(){}}}};
    return axios;
  }
  var __axiosMod=null;
  g.__mods={};
  g.__require=function(n){
    if(n==='cheerio-without-node-native'||n==='cheerio')return __bundle['cheerio-without-node-native'];
    if(n==='crypto-js')return __bundle['crypto-js'];
    if(n==='axios')return __axiosMod||(__axiosMod=__axios(g));
    try{if(typeof require==='function')return require(n)}catch(e){}
    if(n==='url'||n==='node:url')return {URL:g.URL,URLSearchParams:g.URLSearchParams,parse:function(u){return new g.URL(u)},resolve:function(a,b){return new g.URL(b,a).toString()}};
    if(n==='buffer'||n==='node:buffer')return {Buffer:g.Buffer||Buffer,INSPECT_MAX_BYTES:50};
    if(n==='util')return {inherits(){},promisify:f=>f,format:(...a)=>a.join(' ')};
    if(n==='assert'||n==='node:assert'){var a=function(v,m){if(!v)throw new Error(m||'Assertion failed')};a.ok=a.equal=a.strictEqual=a.deepEqual=a.notEqual=function(v,m){if(!v)throw new Error(typeof m==='string'?m:'Assertion failed')};a.fail=function(m){throw new Error(m||'Assertion failed')};return a}
    if(n==='events'||n==='node:events'){return {EventEmitter:class{constructor(){this._e={}}on(n,f){(this._e[n]=this._e[n]||[]).push(f);return this}once(n,f){var s=this;function w(){s.off(n,w);f.apply(null,arguments)}return this.on(n,w)}off(n,f){var l=this._e[n]||[],i=l.indexOf(f);if(i>=0)l.splice(i,1);return this}removeListener(n,f){return this.off(n,f)}emit(n){var l=this._e[n]||[];for(var i=0;i<l.length;i++)l[i].apply(this,[].slice.call(arguments,1));return l.length>0}}}}
    if(n==='ws')return function(){throw new Error('ws unsupported')};
    throw new Error('Cannot find module '+n);
  };
  g.__load=function(key,code){if(g.__mods[key])return;code=String(code||'');if(code.charCodeAt(0)===0xfeff)code=code.slice(1);if(code.charCodeAt(0)===0x23&&code.charCodeAt(1)===0x21){var nl=code.indexOf('\n');code=nl>=0?code.slice(nl+1):''}const module={exports:{}};const fn=new Function('module','exports','require','console',code);fn(module,module.exports,g.__require,g.__quiet);g.__mods[key]=module.exports};
  g.__run=function(key,id,type,s,e,ok,err){try{const m=g.__mods[key];if(typeof m.getStreams!=='function'){err('no getStreams export');return}
    // Nuvio hands providers numeric season/episode. Scripts such as Castle compare them with ===, so a string "1"
    // never matches the API's 1 and the series comes back empty. Pass the same shape Nuvio does.
    var ns=(typeof s==='string'&&/^\d+$/.test(s))?Number(s):s, ne=(typeof e==='string'&&/^\d+$/.test(e))?Number(e):e;
    Promise.resolve(m.getStreams(id,type,ns,ne)).then(r=>ok(JSON.stringify(Array.isArray(r)?r:[])),x=>err(String(x&&x.message||x)))}catch(x){err(String(x&&x.message||x))}};
})(globalThis);

;(function(g){if(typeof Buffer!=='undefined'&&typeof Buffer.isBuffer!=='function'){Buffer.isBuffer=function(b){return b instanceof Buffer||(b&&b.constructor&&b.constructor.name==='Buffer')||false}}})(globalThis);
