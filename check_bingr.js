const https = require('https');
function get(url, hdrs) {
  return new Promise((res,rej)=>{
    https.get(url,{headers:Object.assign({'User-Agent':'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36'},hdrs||{})},r=>{
      let d=''; r.on('data',c=>d+=c); r.on('end',()=>res({s:r.statusCode,h:r.headers,b:d}));
    }).on('error',rej);
  });
}
(async()=>{
  const r = await get('https://bingr.ac/watch/movie/550',{'Accept':'text/html'});
  console.log('status:', r.s, 'len:', r.b.length);
  
  // Find sealed or v1. pattern
  const m1 = r.b.match(/v1\.[A-Za-z0-9_\-]{20,}/);
  const m2 = r.b.match(/"sealed":"([^"]+)"/);
  const m4 = r.b.match(/sealed.{0,5}:\s*"([^"]{10,})/);
  console.log('v1 pattern:', m1 ? m1[0].slice(0,60) : 'NOT FOUND');
  console.log('sealed:', m2 ? m2[1].slice(0,60) : 'NOT FOUND');
  console.log('sealed2:', m4 ? m4[1].slice(0,60) : 'NOT FOUND');
  
  // Check NEXT_DATA
  const nd = r.b.match(/id="__NEXT_DATA__"[^>]*>(\{[^<]{1,500})/);
  if(nd) console.log('NEXT_DATA:', nd[1].slice(0,300));
  
  // build id
  const bid = r.b.match(/_next\/static\/([a-f0-9]+)\//);
  console.log('build id:', bid ? bid[1] : 'none');
  
  // api endpoints
  const api = r.b.match(/\/api\/[a-zA-Z0-9_\-\/\?=&]{3,80}/g);
  const unique = [...new Set(api||[])];
  console.log('api refs:', unique.slice(0,10));
  
  // Check for different token format
  const token = r.b.match(/"token":"([^"]{10,})"/);
  console.log('token:', token ? token[1].slice(0,60) : 'NOT FOUND');
  
  // Any fetch calls to /api
  const fetchApi = r.b.match(/fetch\([^)]{0,100}api[^)]{0,100}\)/g);
  console.log('fetch api:', fetchApi ? fetchApi.slice(0,5) : 'none');
})().catch(e=>console.error(e));
