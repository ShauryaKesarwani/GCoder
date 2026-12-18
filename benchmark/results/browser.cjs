const { chromium } = require('playwright-core');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

(async () => {
  const browser = await chromium.launch({executablePath:process.env.CHROME,headless:true});
  try {
    console.log('Chromium',browser.version());
    const page = await browser.newPage({viewport:{width:1200,height:880}});
    page.setDefaultTimeout(6500);
    const errors = [];
    page.on('pageerror', e => errors.push(e.message));
    page.on('console', m => { if(m.type()==='error') errors.push(m.text()) });
    page.on('dialog', dialog => dialog.accept());
    page.on('response', r => {
      if (r.url().includes('/api/notes')) console.log(r.request().method(),new URL(r.url()).pathname,r.status());
    });
    const base='http://127.0.0.1:5150';
    await page.goto(base, {waitUntil:'networkidle'});
    const title=page.locator('input:not([type=hidden]):visible').first();
    const body=page.locator('textarea:visible').first();
    const button=pattern=>page.getByRole('button',{name:pattern}).first();
    const list=async()=>{
      const r=await page.request.get(base+'/api/notes');
      assert.equal(r.status(),200);
      return await r.json();
    }
    const click=async(method,pattern)=>{
      const wait=page.waitForResponse(r=>r.url().includes('/api/notes')&&r.request().method()===method);
      await button(pattern).click();
      const r=await wait;
      assert(r.ok(),method+' '+r.status());
      await page.waitForLoadState('networkidle');
    };
    const reload=async text=>{
      await page.reload({waitUntil:'networkidle'});
      await page.getByText(text,{exact:false}).first().waitFor();
    }
    const first='Field notes '+Date.now().toString().slice(-6);
    const next=first+' revised';
    await title.fill(first);
    await body.fill('Created in Chromium.');
    await click('POST',/create|save|add/i);
    await reload(first);
    const note=(await list()).find(n=>n.title===first);
    assert.equal(note.body,'Created in Chromium.');
    console.log('PASS: created note',note.id,'and found it again after reload.');
    await button(/edit/i).click();
    assert.equal(await title.inputValue(),first);
    await title.fill(next);
    await body.fill('Edited in Chromium. The update survived a page reload.');
    await click('PUT',/save|update/i);
    await reload(next);
    const changed=(await list()).find(n=>n.id===note.id);
    assert.equal(changed.title,next);
    assert.equal(changed.created_at,note.created_at);
    assert.equal(changed.body,'Edited in Chromium. The update survived a page reload.');
    console.log('PASS: edited the same record and reloaded with creation time intact.');
    await page.screenshot({path:path.join(process.env.EVIDENCE,'frontend.png'),fullPage:true});
    await click('DELETE',/delete|remove/i);
    await page.reload({waitUntil:'networkidle'});
    assert.equal(await page.getByText(next,{exact:false}).count(),0);
    assert(!(await list()).some(n=>n.id===note.id));
    console.log('PASS: deleted note, absent from page and API after reload.');
    assert.deepEqual(errors,[]);
    console.log('PASS: no page or console errors.');
  } finally { await browser.close(); }
})().catch(e=>{ console.error(e);process.exitCode=1 });
