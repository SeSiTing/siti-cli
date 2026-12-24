import {test} from 'node:test'
import assert from 'node:assert/strict'
import {connect,prepare} from './browser.mjs'
for(const browser of ['iab','chrome'])test(browser,async()=>{
 const p={browser,origin:'https://v3-feature.blacklake.cn',hint:'V3 feat 001',source:'apple',reviewRequired:false}
 let code='',opens=0
 const tab={id:'test',url:async()=>p.origin+'/login',playwright:{evaluate:async()=>code,locator:s=>{assert.equal(s,'#basic_code');return {isVisible:async()=>true,fill:async v=>{code=v}}}}}
 const api={listBrowsers:async()=>[{id:browser,type:browser==='iab'?'iab':'extension',name:'Chrome',profileName:'Siting999'}],listTabs:async()=>[],createBrowserTab:async b=>{assert.equal(b,browser);opens++;return tab}}
 assert.equal((await connect(api,p)).status,'verify-page')
 assert.equal(await prepare(tab,p,'001'),'apple-autofill-required')
 code='002';assert.equal(await prepare(tab,p,'001'),'factory-mismatch')
 assert.equal((await connect(api,{...p,reviewRequired:true})).status,'production-review-required')
 assert.equal((await connect(api,{...p,origin:p.origin+'.example.com'})).status,'blocked')
 api.listTabs=async()=>[{url:p.origin}];assert.equal((await connect(api,p)).status,'verify-session')
 api.listTabs=async()=>{throw Error()};assert.equal((await connect(api,p)).status,'browser-unavailable')
 assert.equal(opens,1)
})

test('666 must not fall back to 999',async()=>{
 const p={origin:'https://accounts.google.com',browser:'chrome',profile:'666'}
 const profiles=['999','666'].map((x,i)=>({id:String(i+3),type:'extension',name:'Chrome',profileName:'Siting'+x}))
 const api={listBrowsers:async()=>profiles,listTabs:async({browser})=>{assert.equal(browser,'4');return [{id:'x',url:p.origin}]}}
 assert.equal((await connect(api,p)).browserId,'4')
 profiles.pop()
 assert.equal((await connect(api,p)).status,'profile-unavailable')
})
