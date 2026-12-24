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

for(const profile of ['666','9909'])test(profile+' must not fall back to 999',async()=>{
 const p={origin:'https://accounts.google.com',browser:'chrome',profile}
 const profiles=['999',profile].map((x,i)=>({id:String(i+3),type:'extension',name:'Chrome',profileName:'Siting'+x}))
 const api={listBrowsers:async()=>profiles,listTabs:async({browser})=>{assert.equal(browser,'4');return [{id:'x',url:p.origin}]}}
 assert.equal((await connect(api,p)).browserId,'4')
 profiles.pop()
 assert.equal((await connect(api,p)).status,'profile-unavailable')
})

test('default reuses embedded session and never falls back to Chrome',async()=>{
 const plan={origin:'https://account.apple.com'}
 const chrome={id:'external',type:'extension',name:'Chrome',profileName:'Siting999'}
 const api={listBrowsers:async()=>[chrome,{id:'embedded',type:'iab'}],listTabs:async()=>[{id:'existing',url:plan.origin}]}
 assert.deepEqual(await connect(api,plan),{status:'verify-session',browserId:'embedded',ids:['existing']})
 assert.equal((await connect(api,{...plan,profile:'666'})).status,'blocked')
 api.listBrowsers=async()=>[chrome]
 assert.equal((await connect(api,plan)).status,'profile-unavailable')
})

test('Apple backup only before submission on an eligible target',async()=>{
 const plan={source:'accounts',fallback:'apple',hint:'V3 feat 001',origin:'https://v3-feature.blacklake.cn',reviewRequired:false}
 const tab={url:async()=>plan.origin+'/login',playwright:{evaluate:async()=>'001',locator:()=>({isVisible:async()=>true})}}
 for(const reason of [undefined,'login-failed','captcha','account-not-matched'])assert.equal(await prepare(tab,plan,'001',reason),'blocked')
 assert.equal(await prepare(tab,plan,'001','script-unsupported'),'apple-autofill-required')
})

import {session,currentFactory} from './browser.mjs'
test('verified routing, conflicts, disconnected and duplicate profiles',async()=>{
 const origin='https://v3-feature.blacklake.cn'
 const request={action:'login',product:'v3',target:'666',tenant:'001',plan:{origin,browser:'chrome',profile:'666',role:'QA',reviewRequired:false,hint:'V3 feat 001',source:'accounts'}}
 let count=0, state={status:'login-page'}
 const tab={url:async()=>origin+'/login',playwright:{locator:()=>({first:()=>({waitFor:async()=>{}})}),evaluate:async()=>state}}
 const client={name:'Chrome',type:'extension',profileName:'Siting666',id:'6'}
 let list=[client]
 const runtime={browsers:{list:async()=>list,get:async()=>({nameSession:async()=>{},user:{openTabs:async()=>[{url:origin}],claimTab:async()=>tab}})}}
 const skill={login:async(t,s)=>{assert.equal(s.tenant,'001');count++;return 'captcha'}}
 const run=()=>session(runtime,request,skill)
 assert.equal((await run()).result,'captcha')
 state={status:'session-visible',account:'fixture',tenant:'001',candidates:[{tenant:'002',role:'QA'}]}
 assert.equal((await run()).status,'identity-conflict')
 state.candidates=[{tenant:'001',role:'QA'}]
 assert.equal((await run()).status,'identity-matched')
 assert.equal((await session(runtime,{action:'status',target:'666'})).pages[0].account,'fixture')
 request.plan.reviewRequired=true
 assert.equal((await run()).status,'production-review-required')
 list=[client,client]
 assert.equal((await run()).status,'profile-unavailable')
 assert.equal((await session(runtime,{action:'browsers'}))[2].connection,'ambiguous')
 list=[]
 assert.equal((await run()).status,'profile-unavailable')
 assert.equal(count,1)
})

test('current factory requires exactly one account and one matching code',()=>{
 const card='黑湖智造\n工厂号： 001\n账号： qa\n集团工厂'
 assert.equal(currentFactory(card,'qa'),'001')
 assert.equal(currentFactory(card,'admin'),undefined)
 assert.equal(currentFactory(card+'\n工厂号：002\n账号：qa','qa'),undefined)
 assert.equal(currentFactory('工厂号：001','qa'),undefined)
 assert.equal(currentFactory('工厂号：001\n账号：qa\n账号：admin','qa'),undefined)
})
