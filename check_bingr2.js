const https = require('https');
function get(url, hdrs) {
  return new Promise((res,rej)=>{
    https.get(url,{headers:Object.assign({'User-Agent':'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36'},hdrs||{})},r=>{
      let d=''; r.on('data',c=>d+=c); r.on('end',()=>res({s:r.statusCode,h:r.headers,b:d}));
    }).on('error',rej);
  });
}
(async()=>{
  const r = await get('https://bingr.ac/watch/movie/550',{'Accept':'text/html,application/xhtml+xml','Referer':'https://bingr.ac/'});
  
  // Extract full sealed payload
  const m1 = r.b.match(/v1\.[A-Za-z0-9_\-]+=*/g);
  const token = r.b.match(/"token":"([^"]{10,})"/);
  
  console.log('sealed count:', m1 ? m1.length : 0);
  if(m1 && m1.length > 0) {
    console.log('sealed[0]:', m1[0].slice(0,80));
    // Try to extract via pattern like old bingr.st
    const ctxMatch = r.b.match(/.{0,30}v1\.[A-Za-z0-9_\-]+=*.{0,100}/);
    if(ctxMatch) console.log('context:', ctxMatch[0].slice(0,200));
  }
  console.log('token:', token ? token[1] : 'NOT FOUND');
  
  // Look for sources URL pattern
  const sources = r.b.match(/\/api\/sources[^\s"'<>]{0,200}/g);
  console.log('sources endpoints:', [...new Set(sources||[])].slice(0,5));
  
  // Inspect the page script refs
  const scripts = r.b.match(/_next\/static\/chunks\/[^"'<>\s]+\.js/g);
  console.log('JS chunks:', scripts ? scripts.slice(0,5) : 'none');
  
  // Check if page redirects to bingr.ac or stays on bingr.st
  console.log('redirect header:', r.h.location || 'none');
  console.log('content-type:', r.h['content-type']);
  
  // Find v1 in context -- look for JSON structure  
  const jsonCtx = r.b.match(/\{[^}]{0,30}"v1\.[^"]+"/);
  console.log('json ctx:', jsonCtx ? jsonCtx[0].slice(0,100) : 'none');
})().catch(e=>console.error(e.message));
