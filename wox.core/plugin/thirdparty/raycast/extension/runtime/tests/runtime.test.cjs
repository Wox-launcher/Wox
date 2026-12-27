const { test } = require('node:test');
const assert = require('node:assert/strict');
const { spawn } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const readline = require('node:readline');
const esbuild = require('esbuild');
const net = require('node:net');

// Exercise real React effects and the process protocol, including callbacks that await Go-side APIs.
function runtime(t, source, mode = 'view', respond) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'wox-raycast-'));
  fs.writeFileSync(path.join(dir, 'command.js'), source);
  const child = spawn(process.execPath, [path.resolve(__dirname, '../../../../../../resource/hosts/raycast-host.js')], { stdio: ['pipe', 'pipe', 'pipe'], windowsHide: true });
  const pending = new Map();
  const renders = [];
  const calls = [];
  let errors = '';
  let next = 0;
  child.stderr.on('data', data => { errors += data; });
  readline.createInterface({ input: child.stdout }).on('line', line => {
    const message = JSON.parse(line);
    if (message.type === 'reply') { pending.get(message.id)?.(message); pending.delete(message.id); }
    if (message.type === 'render') renders.push(message.response);
    if (message.type === 'api') {
      calls.push(message);
      const result = ['readClipboard', 'selectedText'].includes(message.method) ? 'clipboard value' : message.method === 'storageAll' ? {} : null;
      child.stdin.write(JSON.stringify({ type: 'apiReply', id: message.id, result, ...respond?.(message) }) + '\n');
    }
  });
  child.on('exit', code => { for (const resolve of pending.values()) resolve({ error: `exit ${code}: ${errors}` }); });
  t.after(async () => {
    child.kill();
    if (child.exitCode == null) await new Promise(resolve => child.once('exit', resolve));
    fs.rmSync(dir, { recursive: true, force: true });
  });
  const call = (method, params = {}) => new Promise((resolve, reject) => {
    const id = String(++next);
    const timer = setTimeout(() => reject(new Error(`timeout ${method}: ${errors}`)), 5000);
    pending.set(id, message => { clearTimeout(timer); resolve(message); });
    child.stdin.write(JSON.stringify({ id, method, params }) + '\n');
  });
  return { call, renders, calls, child, dir, launch: (input = {}) => call('launch', {
    entry: path.join(dir, 'command.js'), command: { name: 'command', title: 'Test', mode },
    extensionName: 'test', author: 'wox', assetsPath: dir, supportPath: dir, preferences: {}, arguments: {}, refinements: {}, ...input
  }) };
}

test('List hooks, async updates, refinement, preview and awaited clipboard action', async t => {
  const r = runtime(t, `
    const React = require('react');
    const {List, ActionPanel, Action, Clipboard} = require('@raycast/api');
    const h = React.createElement;
    module.exports.default = function Command() {
      const [query, setQuery] = React.useState('');
      const [category, setCategory] = React.useState('all');
      const [title, setTitle] = React.useState('loading');
      React.useEffect(() => { const timer = setTimeout(() => setTitle('loaded'), 80); return () => clearTimeout(timer); }, []);
      return h(List, {onSearchTextChange: setQuery, searchBarAccessory: h(List.Dropdown, {value: category, onChange: setCategory},
        h(List.Dropdown.Item, {value:'all', title:'All'}), h(List.Dropdown.Item, {value:'one',title:'One'}))},
        h(List.Item, {id:'item', title: title + query + category,
          detail: h(List.Item.Detail, {markdown:'# Detail'}),
          actions: h(ActionPanel, null, h(Action, {title:'Copy', onAction: async () => {await Clipboard.copy(await Clipboard.readText()); setTitle('copied');}}))}));
    };`);
  const first = await r.launch();
  assert.equal(first.error, undefined);
  assert.equal(first.response.Results[0].Id, 'item');
  assert.equal(first.response.Results[0].Preview.PreviewData, '# Detail');
  assert.equal(first.response.Refinements[0].Type, 'singleSelect');
  await new Promise(resolve => setTimeout(resolve, 160));
  assert.ok(r.renders.some(value => value.Results[0].Title === 'loadedall'));
  const next = await r.call('query', { search: 'x', refinements: { 'raycast.dropdown': 'one' } });
  assert.equal(next.response.Results[0].Title, 'loadedxone');
  const clicked = await r.call('action', {id: next.response.Results[0].Actions[0].Id});
  assert.equal(clicked.response.Results[0].Title, 'copiedxone');
  assert.equal(r.calls.at(-1).params.text, 'clipboard value');
});

test('initial search and persisted refinement reach React after mounting', async t => {
  const r = runtime(t, `const R=require('react'); const {List}=require('@raycast/api');const h=R.createElement;
    exports.default=function(){const [text,setText]=R.useState('');const [category,setCategory]=R.useState('all');
      return h(List,{onSearchTextChange:setText,searchBarAccessory:h(List.Dropdown,{value:category,onChange:setCategory},h(List.Dropdown.Item,{value:'one',title:'One'}))},h(List.Item,{title:text+category}));};`);
  const first = await r.launch({ search:'initial-', refinements:{'raycast.dropdown':'one'} });
  assert.equal(first.response.Results[0].Title, 'initial-one');
});

test('loading is protocol state, not a synthetic result or empty view', async t => {
  const r = runtime(t, `const R=require('react');const {List}=require('@raycast/api');const h=R.createElement;
    exports.default=()=>{const [text,setText]=R.useState('');return h(List,{isLoading:text!=='done',onSearchTextChange:setText},
      h(List.EmptyView,{title:'No processes'}));};`);
  const first = await r.launch();
  assert.equal(first.loading, true);
  assert.deepEqual(first.response.Results, []);
  const next = await r.call('query', { search:'done' });
  assert.equal(next.loading, false);
  assert.equal(next.response.Results[0].Title, 'No processes');
});

test('stopping unmounts React and runs effect cleanup', async t => {
  const r = runtime(t, `const R=require('react');const fs=require('node:fs');const path=require('node:path');const {List,environment}=require('@raycast/api');
    exports.default=function(){R.useEffect(()=>()=>fs.writeFileSync(path.join(environment.supportPath,'cleaned'),'yes'),[]);return R.createElement(List,null,R.createElement(List.Item,{title:'Ready'}));};`);
  await r.launch();
  await r.call('stop');
  if (r.child.exitCode == null) await new Promise(resolve => r.child.once('exit', resolve));
  assert.equal(fs.readFileSync(path.join(r.dir, 'cleaned'), 'utf8'), 'yes');
});

test('Raycast CLI classic JSX factory preserves nested children, fragments and actions', async t => {
  // Match the published Raycast CLI's esbuild jsxFactory/jsxFragment configuration.
  const built = esbuild.transformSync(`import {useState} from 'react';import {List,Action,ActionPanel,Clipboard} from '@raycast/api';
    export default function Command(){const [text,setText]=useState('Built');return <List><>
      <List.Item title={text} actions={<ActionPanel><Action title="Copy" onAction={async()=>{await Clipboard.copy(text);setText('Clicked')}}/></ActionPanel>}/>
      <List.Item title="Second"/>
    </></List>}`, { loader:'tsx', format:'cjs', jsxFactory:'_jsx', jsxFragment:'_jsxFragment', target:'node20' }).code;
  const r = runtime(t, built);
  const first = await r.launch();
  assert.equal(first.error, undefined);
  assert.deepEqual(first.response.Results.map(row => row.Title), ['Built', 'Second']);
  const clicked = await r.call('action', {id:first.response.Results[0].Actions[0].Id});
  assert.equal(clicked.response.Results[0].Title, 'Clicked');
  assert.equal(r.calls.at(-1).params.text, 'Built');
});

test('Grid uses Wox layout and local filtering preserves stable item ids', async t => {
  const r = runtime(t, `const React=require('react'); const {Grid}=require('@raycast/api');
    exports.default=React.memo(()=>React.createElement(Grid,{columns:3}, ...['Alpha','Beta'].map(title=>React.createElement(Grid.Item,{key:title,id:title,title,content:'icon.png'}))));`);
  const first = await r.launch();
  assert.equal(first.error, undefined);
  assert.equal(first.response.Layout.GridLayout.Columns, 3);
  const next = await r.call('query', {search:'beta'});
  assert.deepEqual(next.response.Results.map(row => row.Id), ['Beta']);
});

test('file icons and emoji reuse Wox image types without reclassifying asset paths', async t => {
  const file = path.join(os.tmpdir(), 'Application with spaces', 'chrome.exe');
  const values = [
    { fileIcon: file }, { source: { fileIcon: file } },
    '🖥️', '⚙️', '👩🏽‍💻', '🇨🇳', '1️⃣', { source: '🖥️' },
    { source: { light: '☀️', dark: '🌙' } },
    '🖥️.png', 'folder/⚙️.png', '1.png', { fileIcon: '' }
  ];
  const r = runtime(t, `const R=require('react');const {List}=require('@raycast/api');
    exports.default=()=>R.createElement(List,null,...${JSON.stringify(values)}.map((icon,i)=>R.createElement(List.Item,{key:i,id:String(i),title:String(i),icon})));`);
  const first = await r.launch({ dark: true });
  assert.equal(first.error, undefined);
  const images = first.response.Results.map(row => row.Icon);
  assert.deepEqual(images.slice(0, 2), Array(2).fill({ ImageType: 'fileicon', ImageData: file }));
  assert.deepEqual(images.slice(2, 9), ['🖥️', '⚙️', '👩🏽‍💻', '🇨🇳', '1️⃣', '🖥️', '🌙'].map(value => ({ ImageType: 'emoji', ImageData: value })));
  assert.deepEqual(images.slice(9, 12), ['🖥️.png', 'folder/⚙️.png', '1.png'].map(value => ({ ImageType: 'absolute', ImageData: path.join(r.dir, value) })));
  assert.deepEqual(images[12], {});
});

test('accessories preserve icon/value ordering, tooltips and updates as Wox tails', async t => {
  const r = runtime(t, `const R=require('react');const {List,Icon,Action,ActionPanel}=require('@raycast/api');const h=R.createElement;
    exports.default=()=>{const [cpu,setCPU]=R.useState('0%');return h(List,null,h(List.Item,{id:'process',title:'Process',
      accessories:[{icon:{source:'cpu.svg'},text:cpu,tooltip:'CPU usage'},{icon:{source:'memorychip.svg'},text:'2GiB',tooltip:'Memory usage'},
        {icon:Icon.Clipboard,tooltip:'Icon only'},{text:'Text only'},{tag:{value:0}},{icon:'🖥️'},{}],
      actions:h(ActionPanel,null,h(Action,{title:'Update',onAction:()=>setCPU('5%')}))}));};`);
  const first = await r.launch();
  assert.equal(first.error, undefined);
  const tails = first.response.Results[0].Tails;
  assert.deepEqual(tails.map(tail => tail.Type), ['image','text','image','text','image','text','text','image']);
  assert.deepEqual(tails.slice(0, 4).map(tail => tail.Tooltip), ['CPU usage','CPU usage','Memory usage','Memory usage']);
  assert.equal(tails[0].Image.ImageData, path.join(r.dir, 'cpu.svg'));
  assert.equal(tails[2].Image.ImageData, path.join(r.dir, 'memorychip.svg'));
  assert.equal(tails[4].Image.ImageType, 'raycast');
  assert.equal(tails[6].Text, '0');
  assert.equal(tails[7].Image.ImageType, 'emoji');
  const next = await r.call('action', { id: first.response.Results[0].Actions[0].Id });
  assert.equal(next.response.Results[0].Tails[1].Text, '5%');
  assert.deepEqual(next.response.Results[0].Tails.map(tail => tail.Id), tails.map(tail => tail.Id));
});

test('Form submit uses Wox definitions and typed checkbox values', async t => {
  const r = runtime(t, `const React=require('react'); const {Form,ActionPanel,Action,Clipboard}=require('@raycast/api'); const h=React.createElement;
    exports.default=()=>h(Form,{actions:h(ActionPanel,null,h(Action.SubmitForm,{title:'Save',onSubmit:values=>Clipboard.copy(JSON.stringify(values))}))},
      h(Form.TextField,{id:'name',title:'Name'}),h(Form.Checkbox,{id:'checked',title:'Enabled',defaultValue:true}));`);
  const first = await r.launch();
  assert.equal(first.error, undefined);
  const action = first.response.Results[0].Actions[0];
  assert.equal(action.Type, 'form');
  assert.equal(action.Form[1].Type, 'checkbox');
  const submitted = await r.call('action', {id:action.Id, values:{name:'Ada', checked:'true'}});
  assert.equal(submitted.error, undefined);
  assert.deepEqual(JSON.parse(r.calls.at(-1).params.text), {name:'Ada', checked:true});
});

test('no-view completes, unsupported services fail without pretending success', async t => {
  const r = runtime(t, `const {Clipboard}=require('@raycast/api'); exports.default=async()=>{await Clipboard.copy('done')};`, 'no-view');
  assert.equal((await r.launch()).done, true);
  assert.equal(r.calls[0].params.text, 'done');
  const unsupported = runtime(t, `const {OAuth}=require('@raycast/api'); exports.default=async()=>{new OAuth.PKCEClient({})};`, 'no-view');
  assert.match((await unsupported.launch()).error, /OAuth.*not supported/);
});

test('unsupported optional actions preserve usable lists and capability checks exclude AI', async t => {
  const r = runtime(t, `const R=require('react');const {List,ActionPanel,Action,Clipboard,AI,environment}=require('@raycast/api');
    exports.default=()=>R.createElement(List,null,R.createElement(List.Item,{title:String(environment.canAccess(AI))+':'+String(environment.canAccess(Clipboard.copy)),
      actions:R.createElement(ActionPanel,null,R.createElement(Action.CopyToClipboard,{content:'ready'}),R.createElement(Action.CreateQuicklink,{title:'Quicklink'}))}));`);
  const first = await r.launch();
  assert.equal(first.error, undefined);
  assert.equal(first.response.Results[0].Title, 'false:true');
  const actions = first.response.Results[0].Actions;
  assert.equal((await r.call('action', { id: actions[0].Id })).error, undefined);
  assert.match((await r.call('action', { id: actions[1].Id })).error, /Action.CreateQuicklink.*not supported/);
});

test('navigation and unmount replace actions rather than retaining stale handlers', async t => {
  const r = runtime(t, `const React=require('react');const {List,Detail,Action,ActionPanel,useNavigation}=require('@raycast/api');const h=React.createElement;
    exports.default=function(){const {push}=useNavigation();return h(List,null,h(List.Item,{title:'Item',actions:h(ActionPanel,null,h(Action,{title:'Next',onAction:()=>push(h(Detail,{markdown:'next'}))}))}));};`);
  const first = await r.launch();
  const id = first.response.Results[0].Actions[0].Id;
  const next = await r.call('action', {id});
  assert.equal(next.response.Layout.ResultPreviewWidthRatio, 0);
  assert.equal(next.response.Results[0].Preview.PreviewData, 'next');
  assert.match((await r.call('action', {id})).error, /no longer available/);
  const back = await r.call('action', {id:'navigation:back'});
  assert.equal(back.response.Results[0].Title, 'Item');
});

// Opt-in verification uses installed bundles with synthetic host data and never performs OS actions.
test('installed Raycast commands render and invoke Wox APIs', { skip: !process.env.WOX_RAYCAST_VERIFY_EXTENSIONS }, async t => {
  const root = process.env.WOX_RAYCAST_VERIFY_EXTENSIONS;
  const installed = fs.readdirSync(root).flatMap(name => {
    const directory = path.join(root, name);
    try { return [{ directory, manifest: JSON.parse(fs.readFileSync(path.join(directory, 'package.json'), 'utf8')) }]; } catch { return []; }
  });
  for (const example of [
    { name: 'lorem-ipsum', command: 'words', preferences: { action: 'clipboard' }, arguments: { numberOfWords: '3' } },
    { name: 'random', command: 'index', preferences: { defaultAction: 'copy' } },
    { name: 'change-case', command: 'convert-upper-case', preferences: { source: 'clipboard', action: 'copy' } }
  ]) {
    await t.test(example.name, async t => {
      const extension = installed.find(item => item.manifest.name === example.name);
      assert.ok(extension, `missing local extension ${example.name}`);
      const command = extension.manifest.commands.find(item => item.name === example.command);
      assert.ok(command);
      const r = runtime(t, '', command.mode);
      const copy = path.join(r.dir, 'extension');
      fs.cpSync(extension.directory, copy, { recursive: true });
      const defaults = Object.fromEntries([...(extension.manifest.preferences || []), ...(command.preferences || [])].map(pref => [pref.name, pref.default]));
      let reply = await r.launch({
        entry: path.join(copy, `${command.name}.js`), command, extensionName: example.name,
        assetsPath: path.join(copy, 'assets'), preferences: { ...defaults, ...example.preferences }, arguments: example.arguments || {}
      });
      assert.equal(reply.error, undefined);
      if (command.mode === 'no-view') {
        assert.equal(reply.done, true);
        const copied = r.calls.find(call => call.method === 'copy');
        if (example.name === 'lorem-ipsum') assert.equal(copied?.params.text.trim().split(/\s+/).length, 3);
        else assert.equal(copied?.params.text, 'CLIPBOARD VALUE');
      } else {
        for (let attempt = 0; attempt < 20 && !reply.response?.Results?.some(row => row.Actions?.some(action => /copy/i.test(action.Name))); attempt++) {
          await new Promise(resolve => setTimeout(resolve, 100));
          reply = await r.call('query');
          assert.equal(reply.error, undefined);
        }
        const action = reply.response.Results.flatMap(row => row.Actions || []).find(action => /copy/i.test(action.Name));
        assert.ok(action, `expected copy action: ${JSON.stringify(reply.response.Results.map(row => ({title:row.Title,actions:row.Actions})))}`);
        const copied = await r.call('action', { id: action.Id });
        assert.equal(copied.error, undefined);
        assert.ok(r.calls.some(call => call.method === 'copy' && call.params.text), 'expected a text copy through the host');
      }
      assert.equal((await r.call('stop')).error, undefined);
    });
  }
});

// Open Ports enumerates actual listeners; only a test-owned listener is searched and no kill actions run.
test('installed Port Manager subscribes, filters and updates cached view state', { skip: !process.env.WOX_RAYCAST_VERIFY_EXTENSIONS, timeout: 30000 }, async t => {
  const root = process.env.WOX_RAYCAST_VERIFY_EXTENSIONS;
  const source = fs.readdirSync(root).map(name => path.join(root, name)).find(directory => {
    try { return JSON.parse(fs.readFileSync(path.join(directory, 'package.json'), 'utf8')).name === 'port-manager'; } catch { return false; }
  });
  assert.ok(source, 'Port Manager must be installed locally');
  const server = net.createServer();
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise(resolve => server.close(resolve)));
  const port = String(server.address().port);
  const r = runtime(t, '');
  const copy = path.join(r.dir, 'extension');
  fs.cpSync(source, copy, { recursive: true });
  const manifest = JSON.parse(fs.readFileSync(path.join(copy, 'package.json'), 'utf8'));
  let reply = await r.launch({ entry: path.join(copy, 'open-ports.js'), command: manifest.commands.find(command => command.name === 'open-ports'),
    extensionName: manifest.name, author: manifest.author, assetsPath: path.join(copy, 'assets'), search: port,
    preferences: { killSignal: 'ask', primaryPortAction: 'copyInfo' } });
  assert.equal(reply.error, undefined);
  for (let attempt = 0; attempt < 60 && !reply.response?.Results?.some(row => row.Preview?.PreviewData?.includes(port)); attempt++) {
    await new Promise(resolve => setTimeout(resolve, 250));
    reply = await r.call('query', { search: port });
    assert.equal(reply.error, undefined);
  }
  const row = reply.response.Results.find(row => row.Preview?.PreviewData?.includes(port));
  assert.ok(row, `test listener was not listed: ${JSON.stringify(reply.response)}`);
  assert.equal(reply.response.Refinements[0].Type, 'singleSelect');
  const toggle = row.Actions.find(action => action.Name === 'Show Details');
  assert.ok(toggle);
  assert.equal(reply.response.Layout.ResultPreviewWidthRatio, 0.4);
  const toggled = await r.call('action', { id: toggle.Id });
  assert.equal(toggled.error, undefined);
  assert.equal(toggled.response.Layout.ResultPreviewWidthRatio, undefined);
  const filtered = await r.call('query', { search: port, refinements: { 'raycast.dropdown': 'loopback' } });
  assert.equal(filtered.error, undefined);
  assert.ok(filtered.response.Results.some(row => row.Preview?.PreviewData?.includes(port)));
  const stored = JSON.stringify(fs.readdirSync(r.dir).filter(name => /^cache-.*\.json$/.test(name)).map(name => JSON.parse(fs.readFileSync(path.join(r.dir, name), 'utf8'))));
  assert.match(stored, /loopback/);
  assert.equal((await r.call('stop')).error, undefined);
});

test('empty actions, panel precedence and successful system callbacks', async t => {
  const r = runtime(t, `const R=require('react'),h=R.createElement;
    const {List,Action,ActionPanel,Clipboard}=require('@raycast/api');
    const panel=(...items)=>h(ActionPanel,null,...items);
    exports.default=function(){
      const [log,set]=R.useState('');
      const done=value=>set(old=>old+String(value));
      return h(List,{actions:panel(h(Action,{title:'Root'}))},!log?
        h(List.EmptyView,{icon:'📝',actions:panel(h(Action.CopyToClipboard,{content:'A',concealed:true,onCopy:done}))}):
        h(List.Item,{title:log,actions:panel(h(Action.Paste,{content:'B',onPaste:done}),
          h(Action.Open,{target:'C',application:{name:'Example'},onOpen:done}),
          h(Action.OpenWith,{target:'D',onOpen:done}),h(Action.Open,{target:'bad',onOpen:done}))}));
    };`, 'view', m => m.params.target === 'bad' ? {error:'missing application'} : {});
  let row = (await r.launch()).response.Results[0];
  assert.equal(row.Icon.ImageData,'📝');
  assert.equal(row.Actions.length,1);
  const click = async index => r.call('action',{id:row.Actions[index].Id});
  row = (await click(0)).response.Results[0];
  assert.deepEqual(r.calls[0].params,{ text:'A', concealed:true });
  assert.equal(row.Actions.length,4);
  row = (await click(0)).response.Results[0];
  assert.equal(row.Title,'AB');
  row = (await click(1)).response.Results[0];
  assert.deepEqual(r.calls.at(-1).params.application,{name:'Example'});
  assert.equal(row.Title,'ABC');
  assert.equal((await click(2)).response.Results[0].Title,'ABC');
  assert.match((await click(3)).error,/missing application/);
  assert.equal((await r.call('query')).response.Results[0].Title,'ABC');
});

test('selection, pagination, input generations and hidden pages',async t=>{
  const r=runtime(t,`const R=require('react'),h=R.createElement;
    const {List,Detail,Action,ActionPanel}=require('@raycast/api');
    exports.default=function(){
      const [n,set]=R.useState(0);
      const [id,select]=R.useState('a');
      return h(List,{filtering:false,selectedItemId:id,onSelectionChange:select,
        pagination:{hasMore:true,onLoadMore:()=>set(i=>i+1)}},
        h(List.Item,{id:'a',title:id+'-'+n,actions:h(ActionPanel,null,h(Action.Push,{title:'Next',target:h(Detail,{markdown:'detail'}),onPop:()=>set(i=>i+5)}))}),
        h(List.Item,{id:'b',title:'B'}));
    };`);
  const a=await r.launch();
  const event=(kind,id)=>r.call('event',{kind,id,page:a.controls.page,generation:a.controls.generation});
  assert.equal((await event('selection','b')).controls.selected,'b');
  await event('more',a.controls.more);
  const b=await event('more',a.controls.more);
  assert.equal(b.response.Results[0].Title,'b-1');
  const detail=await r.call('action',{id:b.response.Results[0].Actions[0].Id});
  assert.equal(detail.controls.back,true);
  await event('selection','a');
  const back=await r.call('event',{page:detail.controls.page,kind:'back'});
  assert.equal(back.response.Results[0].Title,'b-6');
  const changed=await r.call('query',{search:'new'});
  assert.notEqual(changed.controls.generation,a.controls.generation);
  assert.equal((await event('selection','a')).response.Results[0].Title,'b-6');
});

test('dynamic form retains values, runs blur validation and reports async submission',async t=>{
  const r=runtime(t,`const R=require('react'),h=R.createElement;
    const {Form,ActionPanel,Action}=require('@raycast/api');
    exports.default=function(){
      const [name,set]=R.useState('');
      const [err,fail]=R.useState(''); const ref=R.useRef(null);
      return h(Form,{actions:h(ActionPanel,null,h(Action.SubmitForm,{onSubmit:async values=>{
        await Promise.resolve(); if(values.name==='x'){fail('invalid');ref.current.focus();}
      }}))},h(Form.TextField,{id:'name',ref,value:name,error:err,onChange:v=>{set(v);fail('')}}),
      name?h(Form.Checkbox,{id:'flag'}):null);
    };`);
  const initial=await r.launch();
  const id=initial.response.Results[0].Actions[0].Id;
  const event=(kind,version,name)=>r.call('event',{kind,id,version,page:initial.controls.page,values:{name,flag:'true'}});
  assert.equal((await event('form',1,'x')).response.Results[0].Actions[0].Form.length,2);
  const bad=await event('submit',2,'x');
  assert.equal(bad.controls.form.errors.name,'invalid');
  assert.equal(bad.controls.form.focus,'name');
  assert.ok(bad.controls.form.focusRequest > 0);
  assert.equal(bad.controls.form.submission.error,undefined);
  await event('form',3,'valid');
  const good=await event('submit',4,'valid');
  assert.equal(good.controls.form.submission.ok,true);
  assert.deepEqual(good.controls.form.errors,{});
});

test('legacy aliases, nested async components and public package resolution',async t=>{
  const r=runtime(t,`const R=require('react');const {List,ListItem}=require('@raycast/api');
    const title=require('fixture/');
    let count=0;
    async function Row() {await Promise.resolve();return _jsx(ListItem,{title:title+(++count)});}
    exports.default=async()=>{await new Promise(r=>setTimeout(r,20));return _jsx(List,{children:_jsx(Row,{})},'stable')};`);
  const root=path.join(r.dir,'node_modules','fixture');
  fs.mkdirSync(root,{recursive:true});
  fs.writeFileSync(path.join(root,'package.json'),JSON.stringify({exports:{'.':'./public.js'}}));
  fs.writeFileSync(path.join(root,'public.js'),"module.exports='Async';");
  const first=await r.launch();
  assert.equal(first.error,undefined);
  await new Promise(resolve=>setTimeout(resolve,70));
  assert.equal(r.renders.at(-1).Results[0].Title,'Async1');
});

test('OAuth construction, token round trip and PKCE request',async t=>{
  let token;
  const r=runtime(t,`const {OAuth}=require('@raycast/api');
    const client=new OAuth.PKCEClient({providerName:'Fixture',redirectMethod:OAuth.RedirectMethod.Loopback});
    exports.default=async()=>{
      if(await client.getTokens())throw Error('unexpected login');
      await client.setTokens({access_token:'synthetic',expires_in:0});
      if(!(await client.getTokens()).isExpired())throw Error('missing expiration');
      const request=await client.authorizationRequest({endpoint:'https://example.invalid/auth',clientId:'fixture',scope:'read'});
      if(!request.codeVerifier || !request.authorizationURL.includes('code_challenge_method=S256'))throw Error('missing PKCE');
      await client.removeTokens();
    };`,'no-view',m=>{
      if(m.method==='oauthGet')return {result:token};
      if(m.method==='oauthSet')token=m.params.token;
      if(m.method==='oauthPrepare')return {result:'http://127.0.0.1:9876/callback'};
      if(m.method==='oauthRemove')token=null;
    });
  assert.equal((await r.launch()).done,true);
  assert.equal(token,null);
  assert.equal(r.calls[0].method,'oauthGet');
});

test('late controlled search echoes and menu input stay separate', async t => {
  const r=runtime(t,`const h=require('react').createElement,R=require('react');const {List}=require('@raycast/api');
    exports.default=function(){
      const [text,set]=R.useState('seed');
      const [menu,filter]=R.useState('');
      return h(List,{searchText:text,onSearchTextChange:async s=>{if(s==='older')await new Promise(r=>setTimeout(r,90));set(s)},
        searchBarAccessory:h(List.Dropdown,{onSearchTextChange:filter},h(List.Dropdown.Section,{title:'Group'},
          h(List.Dropdown.Item,{title:'Choice',value:'1'})))},h(List.Item,{title:menu||'row'}));
    };`);
  const start=await r.launch();
  assert.equal(start.controls.search,'seed');
  assert.equal(start.response.Refinements[0].Options[0].Title,'Group · Choice');
  await r.call('query',{search:'older'});
  const next=await r.call('query',{search:'latest'});
  await new Promise(resolve=>setTimeout(resolve,140));
  const menu=await r.call('event',{kind:'menu',page:next.controls.page,id:next.controls.menu,value:'menu'});
  assert.equal(menu.response.Results[0].Title,'menu');
  assert.equal(menu.controls.search,'latest');
});

test('unknown APIs and invalid fields fail locally, query errors recover',async t=>{
  const r=runtime(t,`const h=require('react').createElement,R=require('react');
    const {List,Action,ActionPanel,Unknown}=require('@raycast/api');const nested=Unknown.Nested.method;
    exports.default=function(){
      const [title,set]=R.useState('ok');
      return h(List,{onSearchTextChange:v=>{if(v==='bad')throw new Error('invalid input');set(v)}},
        h(List.Item,{title,actions:h(ActionPanel,null,h(Action.UnsupportedOptional,{title:'Optional'}),h(Action,{title:'Run',onAction:()=>set('done')}))}));
    };`);
  const first=await r.launch();
  assert.equal(first.response.Results[0].Actions[0].Name,'Run');
  assert.equal(first.response.Results[0].Actions[1].Tail,'i18n:plugin_raycast_unsupported_action');
  assert.match((await r.call('action',{id:first.response.Results[0].Actions[1].Id})).error,/UnsupportedOptional/);
  assert.match((await r.call('query',{search:'bad'})).error,/invalid input/);
  const good=await r.call('query',{search:'good'});
  assert.equal(good.response.Results[0].Title,'good');
  const form=runtime(t,`const h=require('react').createElement;const {Form,Action,ActionPanel}=require('@raycast/api');
    exports.default=()=>h(Form,{actions:h(ActionPanel,null,h(Action.SubmitForm,{}))},h(Form.UnsupportedInput,{id:'important'}));`);
  assert.match((await form.launch()).error,/UnsupportedInput/);
});

test('missing supplied dependency and private exports keep distinct diagnostics',async t=>{
  const r=runtime(t,`require('@raycast/utils');exports.default=()=>null;`);
  assert.match((await r.launch()).error,/dependency.*@raycast\/utils/);
  const privatePath=runtime(t,`require('fixture/internal/');exports.default=()=>null;`);
  const root=path.join(privatePath.dir,'node_modules','fixture');
  fs.mkdirSync(root,{recursive:true});
  fs.writeFileSync(path.join(root,'package.json'),JSON.stringify({exports:{'.':'./public.js'}}));
  fs.writeFileSync(path.join(root,'internal.js'),"throw Error('private entry executed');");
  assert.match((await privatePath.launch()).error,/not defined by "exports"/);
});

test('a suspended first commit receives only the latest search and renders grid insets', async t => {
  const r = runtime(t, `
    const R=require('react'),{Grid}=require('@raycast/api'),h=R.createElement;
    const ready=new Promise(resolve=>setTimeout(resolve,400));
    exports.default=()=>{
      R.use(ready);
      const [text,setText]=R.useState('');
      return h(Grid,{onSearchTextChange:setText},
        h(Grid.Section,{columns:5,inset:Grid.Inset.Small},h(Grid.Item,{title:'Result '+text})));
    };`);
  const first = await r.launch({ search: 'old' });
  assert.equal(first.loading, true);
  await r.call('query', { revision: 2, search: 'new', refinements: {} });
  const deadline = Date.now() + 2500;
  while (!r.renders.some(page => page.Results[0]?.Title === 'Result new') && Date.now() < deadline) {
    await new Promise(resolve => setTimeout(resolve, 20));
  }
  assert.equal(r.renders.at(-1).Results[0].Title, 'Result new');
  assert.equal(r.renders.at(-1).Layout.GridLayout.ItemPadding, 2);
  assert.ok(!r.renders.some(page => page.Results[0]?.Title === 'Result old'));
});

test('installed app lookup uses the catalog and never substitutes it for file handlers', async t => {
  const r = runtime(t, `const {getApplications,environment}=require('@raycast/api');
    exports.default=async()=>{
      if(!environment.canAccess(getApplications))throw Error('missing capability');
      const [apps, other]=await Promise.all([getApplications(),getApplications()]);
      other[0].bundleId='mutated';
      await getApplications();
      if(!apps.some(app=>app.bundleId==='invalid.example.fixture'))throw Error('missing identity');
      await getApplications('/example/document.txt').then(()=>{throw Error('unexpected full catalog')},()=>{});
    };`, 'no-view', m => m.method === 'applications' ? {result:[{name:'Fixture',bundleId:'invalid.example.fixture'}]} : {});
  assert.equal((await r.launch()).done,true);
  assert.deepEqual(r.calls.map(c=>c.method),['applications','applications']);
});

test('default application lookup rejects asynchronously and never opens the target', async t => {
  const r = runtime(t, `const {getDefaultApplication}=require('@raycast/api');
    exports.default=async()=>{
      const result=await getDefaultApplication('/example/file.txt');
      if(result.name!=='Fixture')throw Error('missing app');
      await getDefaultApplication('').then(()=>{throw Error('accepted empty input')},()=>{});
    };`, 'no-view', m => ({result:{name:'Fixture'}}));
  assert.equal((await r.launch()).done,true);
  assert.deepEqual(r.calls.map(c=>c.method),['defaultApplication']);
});

test('non-loopback clients offer only manual login without forwarding URLs or client ids', async () => {
  const { createOAuth } = require('../src/oauth.cjs');
  const calls = [];
  const api = createOAuth({command:{mode:'view'}}, async (method, params) => {
    calls.push([method, params]);
    throw new Error('view closed');
  });
  for (const method of ['Web', 'App', 'AppURI', 'ClientIdMetadataDocument']) {
    const client = new api.PKCEClient({providerName:'Fixture', redirectMethod:api.RedirectMethod[method]});
    await assert.rejects(client.authorizationRequest({endpoint:'https://example.invalid',clientId:'fixture'}), /view closed/);
    await assert.rejects(client.authorize({url:'https://example.invalid'}), /view closed/);
  }
  assert.deepEqual(calls, Array(8).fill(['oauthConnect', {provider:'Fixture',name:'Fixture'}]));
});

test('only foreground loopback requests can launch authorization and cannot change the redirect', async () => {
  const { createOAuth } = require('../src/oauth.cjs');
  const redirect = 'http://127.0.0.1:9000/callback';
  const calls = [];
  const api = createOAuth({command:{mode:'view'}}, async (method, params) => {
    calls.push(method);
    if (method === 'oauthPrepare') return redirect;
    assert.equal(method, 'oauthAuthorize');
    const url = new URL(params.url);
    assert.equal(url.searchParams.get('state'), params.state);
    assert.equal(url.searchParams.get('redirect_uri'), redirect);
    assert.equal(url.searchParams.get('client_id'), 'fixture');
    return {authorizationCode:'synthetic'};
  });
  const options = {endpoint:'https://example.invalid/authorize',clientId:'fixture',extraParameters:{redirect_uri:'https://other.invalid'}};
  const client = new api.PKCEClient({providerName:'Fixture',redirectMethod:api.RedirectMethod.Loopback});
  const request = await client.authorizationRequest(options);
  await assert.rejects(client.authorize({url:'https://other.invalid'}), /original loopback/);
  assert.deepEqual(await client.authorize(request), {authorizationCode:'synthetic'});
  await assert.rejects(client.authorize(request), /original loopback/);
  assert.deepEqual(calls, ['oauthPrepare','oauthAuthorize']);
  const background = createOAuth({launchType:'background'}, () => assert.fail('must not prompt'));
  for (const redirectMethod of Object.values(background.RedirectMethod)) {
    await assert.rejects(new background.PKCEClient({providerName:'Fixture',redirectMethod}).authorize(options), /foreground/);
  }
});

test('colored list icons and accessories survive a live query change', async t => {
  const r = runtime(t, `
    const {List, Icon} = require('@raycast/api');
    const {createElement: h, useState} = require('react');
    exports.default = function Command() {
      const [query, setQuery] = useState('');
      const color = {light:'#123', dark: query ? '#f00' : '#0f0', adjustContrast:false};
      const icon = {source: Icon.CircleFilled, tintColor:color};
      return h(List, {onSearchTextChange:setQuery}, h(List.Item, {title:'Sample', icon,
        accessories:[{icon}, {tag:{value:'Status', color}}, {tag:'Plain'}, null,
          {text:{value:'Label', color}}, {date:{value:new Date(2025, 5, 10), color}}]}));
    };`);
  const first = await r.launch({dark:true});
  const next = await r.call('query', {search:'changed'});
  for (const [reply, color] of [[first, '#00ff00'], [next, '#ff0000']]) {
    const row = reply.response.Results[0];
    assert.equal(row.Icon.ImageData, 'symbol.circle-filled' + color);
    assert.deepEqual(row.Tails[0].Image, row.Icon);
    assert.equal(row.Tails[1].TextColor, color);
    assert.equal(row.Tails[2].Text, 'Plain');
    assert.equal(row.Tails[2].TextColor, undefined);
    assert.equal(row.Tails[3].Text, 'Label');
    assert.equal(row.Tails[3].TextColor, color);
    assert.equal(row.Tails[4].Text, new Date(2025, 5, 10).toLocaleDateString());
    assert.equal(row.Tails[4].TextColor, color);
  }
});
