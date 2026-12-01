// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi
//
// Checks the website in site/ (CI job "Website"): language, canonical and hreflang links, no inline
// script or style (strict CSP), the exact rating labels, the install YAML equal to README.md's,
// unique ids, local links that resolve, and no external resources (only links may leave the site).
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const S=fileURLToPath(new URL('../site/', import.meta.url));
const labels=['Le se menj','Ha nem vagy éhenhalás szélén, hagyd','Ehető, ha nincs más','Amúgy eskü nem olyan szar','Már határozottan ehetőnek nevezhető'];
const readme=fs.readFileSync(S+'../README.md','utf8').split('\n');
// The full compose file is the yaml block that starts with "services:" (the install options show one-line snippets).
const s=readme.findIndex((l,i)=>l.trim()==='```yaml'&&(readme[i+1]||'').trim()==='services:'); let e=s+1; while(readme[e].trim()!=='```')e++;
const yaml=readme.slice(s+1,e).map(l=>l.startsWith('   ')?l.slice(3):l).join('\n');
let fail=0; const bad=m=>{console.log('FAIL',m);fail++};
for(const [f,lang] of [['index.html','hu'],['en/index.html','en']]){
  const html=fs.readFileSync(S+f,'utf8'); const dir=path.dirname(S+f);
  console.log('==',f,html.length,'bytes');
  if(!html.includes(`<html lang="${lang}"`))bad('lang');
  if(!/rel="canonical"/.test(html))bad('canonical');
  for(const h of ['hu','en','x-default'])if(!html.includes(`hreflang="${h}" href=`))bad('hreflang '+h);
  // Case-insensitive: HTML tag and attribute names are.
  if(/<script(?![^>]*\bsrc\s*=)[^>]*>/i.test(html))bad('inline script');
  if(/\sstyle\s*=/i.test(html))bad('inline style attr');
  if(/<style\b/i.test(html))bad('style element');
  if(!html.includes('AGPL-3.0-only'))bad('spdx');
  for(const l of labels){ if(!html.includes('>'+l+'<'))bad('label '+l); }
  const dec=html.split('<code id="compose">')[1].split('</code>')[0].replace(/&lt;/g,'<').replace(/&gt;/g,'>').replace(/&amp;/g,'&');
  // Comments may be translated (the Hungarian page); everything else must equal README's YAML.
  const bare=t=>t.replace(/\r/g,'').split('\n').map(l=>l.replace(/\s*#.*$/,'')).join('\n');
  if(bare(dec)!==bare(yaml+'\n'))bad('yaml differs from README (comments ignored)');
  const ids=[...html.matchAll(/\sid="([^"]+)"/g)].map(m=>m[1]);
  if(new Set(ids).size!==ids.length)bad('duplicate ids');
  let n=0;
  for(const m of html.matchAll(/<(a|link|script|img|meta)\b([^>]*)>/gi)){
    const tag=m[1].toLowerCase(),attrs=m[2];
    const url=(attrs.match(/\b(href|src)="([^"]*)"/)||[])[2];
    if(url===undefined)continue;
    if(/^https?:\/\//.test(url)){
      const ok=tag==='a'||(tag==='link'&&/rel="(canonical|alternate)"/.test(attrs));
      if(!ok)bad(`external ${tag} ${url}`); continue;}
    if(url.startsWith('#')){ if(!ids.includes(url.slice(1)))bad('anchor '+url); continue;}
    const p=path.resolve(dir,url.split('#')[0]);
    n++;
    if(!fs.existsSync(p))bad('missing '+url);
  }
  for(const m of html.matchAll(/<meta property="og:image" content="([^"]+)"/g)){const p=path.resolve(dir,m[1]);if(!fs.existsSync(p))bad('og:image missing '+m[1]);}
  console.log('  local refs checked:',n);
  console.log('  h1 count:',(html.match(/<h1\b/g)||[]).length);
}
const a=fs.readFileSync(S+'index.html','utf8'),b=fs.readFileSync(S+'en/index.html','utf8');
const ia=[...a.matchAll(/<section[^>]*id="([^"]+)"/g)].map(m=>m[1]).length, ib=[...b.matchAll(/<section[^>]*id="([^"]+)"/g)].length;
console.log('sections hu/en',ia,ib);
console.log(fail?`FAILED (${fail})`:'ALL CHECKS PASSED');
process.exitCode=fail?1:0;
