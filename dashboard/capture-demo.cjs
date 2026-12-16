// Capture genuine Phase 6 screens against the local observer only.
const {chromium}=require('playwright')
const fs=require('node:fs')
const base='http://127.0.0.1:8765'
const root='experiments/results/phase6'
const stage=process.argv[2]
const views={
 growth:['monitoring','predictions'],
 eligible:['predictions','recovery'],
 verified:['history','monitoring','recovery'],
 restart:['history','predictions']
}
async function run(){
 const b=await chromium.launch({channel:'chrome'})
 try{
 const p=await b.newPage({viewport:{width:1440,height:960}})
 p.setDefaultTimeout(9000)
 const feed=(await (await p.request.get(base+'/api/v1/overview')).json()).demo
 if(!/^[0-9a-f]{32}$/.test(feed?.run))throw Error('No demonstration loaded')
 const out=root+'/'+feed.run+'/screenshots'
 fs.mkdirSync(out,{recursive:true})
 for(const route of views[stage]){
 await p.goto(base+'/#'+route)
 await p.getByText('API Connected',{exact:true}).waitFor()
 if(stage==='eligible')await p.getByText(/Controller forecast at/).waitFor()
 if(stage==='growth')await p.getByRole('heading',{name:/Scoped CLI/}).waitFor()
 if(route==='history'){
 await p.getByRole('heading',{name:/Recorded CLI/}).waitFor()
 if(stage==='verified')await p.locator('section').filter({hasText:'Recorded CLI'}).getByRole('heading',{name:'Recovery verified'}).waitFor()
 }
 if(route==='monitoring'&&stage==='growth'){
 const d=await (await p.request.get(base+'/api/v1/overview')).json()
 await p.getByRole('button',{name:d.demo.pod}).click()
 }
 const r=await (await p.request.get(base+'/api/v1/overview')).json()
 if(r.demo.run!==feed.run)throw Error('Run changed')
 if(stage==='restart'&&(r.demo.live||r.demo.forecast||r.session.length||r.predictions.length))throw Error('unexpected live state after restart')
 fs.writeFileSync(out+'/'+stage+'-'+route+'.json',JSON.stringify(r,null,2))
 await p.screenshot({path:out+'/'+stage+'-'+route+'.png',fullPage:true})
 console.log(stage,route,r.demo.outcome,r.demo.forecast?.eta_seconds,r.demo.decisions?.map(d=>d.event))
 }
 }finally{await b.close()}
}
run().catch(e=>{console.error(e);process.exitCode=1})
