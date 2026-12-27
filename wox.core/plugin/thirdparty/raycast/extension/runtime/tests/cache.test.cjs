const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { createCache } = require('../src/cache.cjs');

test('cache subscribers share namespace snapshots, unsubscribe and observe persisted mutations', t => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'wox-cache-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  const Cache = createCache(directory);
  const reader = new Cache(), writer = new Cache(), isolated = new Cache({ namespace: 'other' });
  const events = [];
  const subscribe = reader.subscribe;
  const unsubscribe = subscribe((key, value) => events.push([key, value, reader.get(key)]));
  writer.set('ports', 'one');
  isolated.set('ports', 'separate');
  assert.deepEqual(events, [['ports', 'one', 'one']]);
  assert.equal(writer.remove('missing'), false);
  assert.equal(writer.remove('ports'), true);
  assert.deepEqual(events.at(-1), ['ports', undefined, undefined]);
  writer.set('ports', 'two');
  writer.clear({ notifySubscribers: false });
  assert.equal(events.length, 3);
  assert.equal(reader.isEmpty, true);
  writer.clear();
  assert.deepEqual(events.at(-1), [undefined, undefined, undefined]);
  unsubscribe();
  unsubscribe();
  writer.set('ports', 'saved');
  assert.equal(events.length, 4);
  assert.equal(new (createCache(directory))().get('ports'), 'saved');
  assert.equal(isolated.get('ports'), 'separate');
});

test('cache misses and repeated newest hits do not acquire a writer lock', t => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'cache-read-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  const cache = new (createCache(directory))();
  cache.set('first', 'one');
  cache.set('last', 'two');
  const link = t.mock.method(fs, 'linkSync');
  assert.equal(cache.get('missing'), undefined);
  assert.equal(cache.get('last'), 'two');
  assert.equal(link.mock.callCount(), 0);
  assert.equal(cache.get('first'), 'one');
  assert.equal(link.mock.callCount(), 1);
});

test('cache capacity uses UTF-8 bytes and least recently read order',t=>{
  const directory=fs.mkdtempSync(path.join(os.tmpdir(),'wox-cache-'));
  t.after(()=>fs.rmSync(directory,{recursive:true,force:true}));
  const cache=new (createCache(directory))({capacity:5});
  cache.set('multi','中');
  cache.set('b','12');
  assert.equal(cache.get('multi'),'中');
  cache.set('c','34');
  assert.equal(cache.has('b'),false);
  assert.equal(cache.has('multi'),true);
  assert.throws(()=>cache.set('c','中文'),RangeError);
  assert.equal(cache.get('c'),'34');
  cache.set('multi','a');
  assert.equal(cache.get('multi'),'a');
});

test('independent commands read committed keys and observe remote updates once',async t=>{
  const {execFile}=require('node:child_process');
  const run=require('node:util').promisify(execFile);
  const dir=fs.mkdtempSync(path.join(os.tmpdir(),'wox-cache-'));
  t.after(()=>fs.rmSync(dir,{recursive:true,force:true}));
  const reader=new (createCache(dir))();
  const events=[];
  const stop=reader.subscribe((key,value)=>events.push([key,value]));
  t.after(stop);
  const write=async key=>run(process.execPath,['-e',`
    const Cache=require(process.argv[1]).createCache(process.argv[2]);
    const c=new Cache(); for(let i=0;i<15;i++)c.set(process.argv[3]+i,String(i));
  `,require.resolve('../src/cache.cjs'),dir,key]);
  await Promise.all([write('x'),write('y')]);
  for(let i=0;i<15;i++){
    assert.equal(reader.get('x'+i),String(i));
    assert.equal(reader.get('y'+i),String(i));
  }
  await new Promise(resolve=>setTimeout(resolve,250));
  assert.ok(events.length>0);
  const before=events.length;
  reader.set('local','one');
  await new Promise(resolve=>setTimeout(resolve,250));
  assert.equal(events.length,before+1);
  stop();
  reader.clear();
  assert.equal(events.length,before+1);
});

test('a dead writer can be recovered and failed commits never notify', t => {
  const directory=fs.mkdtempSync(path.join(os.tmpdir(),'wox-cache-'));
  t.after(()=>fs.rmSync(directory,{recursive:true,force:true}));
  const cache=new (createCache(directory))();
  const dead=require('node:child_process').spawnSync(process.execPath,['-e','']);
  fs.writeFileSync(path.join(directory,'cache-.json.lock'),String(dead.pid));
  cache.set('row','before');
  const notices=[];
  const stop=cache.subscribe((...args)=>notices.push(args));
  t.after(stop);
  const rename=fs.renameSync;
  try {
    fs.renameSync=()=>{throw new Error('simulated failure')};
    assert.throws(()=>cache.set('row','after'),/simulated failure/);
  } finally { fs.renameSync=rename; }
  assert.equal(cache.get('row'),'before');
  assert.deepEqual(notices,[]);
});
