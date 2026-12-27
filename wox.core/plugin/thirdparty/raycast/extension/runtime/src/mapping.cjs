const { resolveImage, resolveColor } = require('./images.cjs');
const { unsupported } = require('./api.cjs');

const slot = (node, name) => node.children.find(child => child.type === 'slot' && child.props.name === name)?.children || [];
const descendants = nodes => nodes.flatMap(node => [node, ...descendants(node.children || [])]);
// Map React host instances to Wox's existing result/layout/form DTOs; never send a React tree to Go.
function createMapper(config, navigation) {
  let handlers = new Map();
  let controls = {};
  let lastSearch = '';
  let deliveredSearch = '';
  let lastRefinements = {};
  let selection, deliveredDropdown, pageRequest, previousControl, generation = 0, disposed = false;
  let throttle, pendingSearch, submission, formVersion = 0;
  let visibleIds = new Set();
  const edits = new Map();
  const recentInput = new Map();
  const typedValue = (field, value) => field.type === 'Form.Checkbox' ? value === 'true' || value === true : value;
  const load = async manual => {
    const { pagination, cursor, loading } = controls;
    if (!pagination?.hasMore || loading || pageRequest?.pending || (!manual && pageRequest?.cursor === cursor)) return;
    const request = pageRequest = { cursor, pending: true };
    try { await pagination.onLoadMore(); }
    finally { request.pending = false; }
  };
  const image = value => resolveImage(value, config);
  const shortcut = value => {
    if (!value) return '';
    const mods = { cmd: process.platform === 'darwin' ? 'Command' : 'Ctrl', ctrl: 'Ctrl', opt: 'Alt', shift: 'Shift' };
    return [...(value.modifiers || []).map(mod => mods[mod] || mod), value.key].join('+');
  };
  const preview = node => {
    if (!node) return {};
    let markdown = node.props.markdown || '';
    const metadata = descendants(slot(node, 'metadata'));
    for (const item of metadata) {
      if (item.type === 'Metadata.Label') markdown += `\n\n**${item.props.title || ''}** ${item.props.text || ''}`;
      if (item.type === 'Metadata.Link') markdown += `\n\n[${item.props.text || item.props.title || ''}](${item.props.target || ''})`;
      if (item.type === 'Metadata.Tag') markdown += ` · ${item.props.text || ''}`;
    }
    return { PreviewType: 'markdown', PreviewData: markdown };
  };
  const formFields = node => descendants(node.children).filter(item => item.type.startsWith('Form.') && !['Form.Description', 'Form.Separator'].includes(item.type));
  const form = node => formFields(node).map(field => {
    const p = field.props;
    if (controls.fields.has(p.id)) unsupported('duplicate form field ' + p.id);
    controls.fields.set(p.id, field);
    if (field.focusRequest > (controls.form.focusRequest || 0)) {
      controls.form.focusRequest = field.focusRequest;
      controls.form.focus = p.id;
    }
    if (p.error) controls.form.errors[p.id] = String(p.error);
    if (p.value != null) controls.form.values[p.id] = String(p.value);
    const types = { 'Form.TextField': 'textbox', 'Form.PasswordField': 'password', 'Form.TextArea': 'textbox', 'Form.Checkbox': 'checkbox', 'Form.Dropdown': 'select' };
    if (!types[field.type] || !p.id) unsupported(field.type);
    return { Type: types[field.type], Value: {
      Key: p.id, Label: p.title || p.label || p.id, Tooltip: p.info || '',
      DefaultValue: String(p.value ?? p.defaultValue ?? (field.type === 'Form.Checkbox' ? false : '')),
      MaxLines: field.type === 'Form.TextArea' ? 5 : 1,
      Options: descendants(field.children).filter(item => item.type === 'Dropdown.Item').map(item => ({ Label: item.props.title, Value: item.props.value, Icon: image(item.props.icon) }))
    } };
  });
  const actions = (nodes, formNode) => {
    const result = [];
    for (const node of descendants(nodes)) {
      if (!['Action', 'Action.SubmitForm'].includes(node.type)) continue;
      const p = node.props;
      const id = `action:${node.id}`;
      let fields;
      if (node.type === 'Action.SubmitForm') {
        if (!formNode) unsupported('SubmitForm outside Form');
        fields = controls.definitions;
        handlers.set(id, values => {
          const typed = { ...values };
          for (const field of formFields(formNode)) if (field.type === 'Form.Checkbox') typed[field.props.id] = values[field.props.id] === 'true';
          return p.onSubmit?.(typed);
        });
      } else handlers.set(id, () => p.onAction?.());
      result.push({ Id: id, Type: fields ? 'form' : 'execute', Name: p.title || '', Icon: image(p.icon), Form: fields,
        Tail: p.unavailable ? 'i18n:plugin_raycast_unsupported_action' : '', Hotkey: p.unavailable ? '' : shortcut(p.shortcut), PreventHideAfterAction: true });
    }
    // Keep an unavailable optional action from taking Enter away from a working action.
    if (result[0]?.Tail) result.sort((a, b) => Number(!!a.Tail) - Number(!!b.Tail));
    if (navigation.depth() > 1) {
      handlers.set('navigation:back', navigation.pop);
      result.push({ Id: 'navigation:back', Type: 'execute', Name: 'i18n:plugin_raycast_back', PreventHideAfterAction: true });
    }
    return result;
  };
  return {
    map(container) {
      handlers = new Map();
      controls = {};
      const root = container.children.find(node => node.type !== '#text');
      if (!root) return { Results: [], Refinements: [], Layout: {} };
      if (!['List', 'Grid', 'Detail', 'Form'].includes(root.type)) unsupported(`root component ${root.type}`);
      const options = { generation };
      const response = { Results: [], Refinements: [], Layout: {}, Loading: !!root.props.isLoading, Controls: options };
      controls.loading = response.Loading;
      controls.throttle = root.props.throttle;
      const controlled = root.props.searchText;
      const staleEcho = controlled && recentInput.has(controlled) && recentInput.get(controlled) < generation;
      if (typeof controlled === 'string' && controlled !== previousControl && !pendingSearch && !staleEcho && (previousControl !== undefined || !lastSearch)) {
        lastSearch = deliveredSearch = controlled;
      }
      previousControl = controlled;
      options.search = lastSearch;
      options.refinements = {};
      controls.selection = root.props.onSelectionChange;
      controls.pagination = root.props.pagination;
      controls.search = root.props.onSearchTextChange;
      const dropdown = slot(root, 'searchBarAccessory').find(node => node.type === 'Dropdown');
      if (dropdown) {
        const props = dropdown.props;
        controls.dropdown = props.onChange;
        controls.menuSearch = props.onSearchTextChange;
        const key = controls.key = navigation.depth() === 1 && !props.id ? 'raycast.dropdown' : 'raycast.dropdown.' + navigation.depth() + '.' + (props.id || 'default');
        const options = [];
        const collect = (nodes, group = '') => {
          for (const child of nodes) {
            if (child.type === 'Dropdown.Section') collect(child.children, child.props.title);
            if (child.type !== 'Dropdown.Item') continue;
            const item = child.props;
            options.push({ Value: item.value, Title: group ? group + ' · ' + item.title : item.title, Icon: image(item.icon), Keywords: item.keywords || [] });
          }
        };
        collect(dropdown.children);
        controls.values = new Set(options.map(o => o.Value));
        const value = [props.value, lastRefinements[key], props.defaultValue, options[0]?.Value].find(v => controls.values.has(v));
        controls.value = value;
        if (deliveredDropdown !== undefined && value !== deliveredDropdown && !controls.values.has(deliveredDropdown)) {
          deliveredDropdown = value;
          lastRefinements = { [key]: value };
          queueMicrotask(() => {
            if (!disposed && controls.value === value) Promise.resolve(controls.dropdown?.(value)).catch(navigation.report);
          });
        }
        if (value !== undefined) response.Controls.refinements[key] = value;
        if (controls.menuSearch) response.Controls.menu = key;
        response.Refinements.push({ Id: key, Title: props.tooltip || '', Type: 'singleSelect',
          DefaultValue: value === undefined ? [] : [value], Persist: !!props.storeValue, Options: options });
      }
      if (root.type === 'Grid') {
        // Wox has one layout per query. Use the first section's defaults when the grid omits them.
        const section = root.children.find(node => node.type === 'Grid.Section')?.props;
        const size = { small: 8, medium: 5, large: 3 }[root.props.itemSize];
        const columns = Math.max(1, Math.min(16, root.props.columns || section?.columns || size || 5));
        const inset = { small: 2, medium: 4, large: 8 }[root.props.inset ?? section?.inset] || 0;
        response.Layout.GridLayout = { Columns: columns, ShowTitle: true, ItemMargin: 6,
          ItemPadding: Math.round(inset * 5 / columns), AspectRatio: root.props.aspectRatio || 1 };
      }
      const rootActions = slot(root, 'actions');
      const panel = node => {
        const local = node && slot(node, 'actions');
        return actions(local?.length ? local : rootActions);
      };
      if (root.type === 'Detail' || root.type === 'Form') {
        if (root.type === 'Form') {
          controls.fields = new Map();
          options.form = controls.form = { errors: {}, values: {}, version: formVersion, submission };
          controls.definitions = form(root);
          for (const key of edits.keys()) if (!controls.fields.has(key)) edits.delete(key);
        }
        response.Results.push({ Id: 'content', Title: root.props.navigationTitle || config.command.title, Preview: root.type === 'Detail' ? preview(root) : {}, Actions: actions(rootActions, root.type === 'Form' ? root : null) });
        if (root.type === 'Detail') response.Layout.ResultPreviewWidthRatio = 0;
      } else {
        let groupIndex = 0;
        visibleIds = new Set();
        const filtering = root.props.filtering ?? !controls.search;
        if (filtering && lastSearch && config.nativeFiltering) {
          options.filter = { search: lastSearch, keepOrder: !!filtering.keepSectionOrder, text: Object.create(null) };
        }
        const collect = (nodes, group = '', groupScore = 0) => {
          for (const node of nodes) {
            if (node.type.endsWith('.Section')) { collect(node.children, node.props.title || '', -groupIndex++); continue; }
            if (node.type !== `${root.type}.Item`) continue;
            const p = node.props;
            const id = String(p.id ?? node.id);
            if (!id || id === 'pagination:more' || visibleIds.has(id)) throw new Error('Duplicate Raycast result id');
            if (filtering && lastSearch) {
              const text = [p.title, p.subtitle, ...(p.keywords || [])].join(' ').toLowerCase();
              if (options.filter) options.filter.text[id] = text;
              else if (!lastSearch.toLowerCase().split(/\s+/).every(word => text.includes(word))) continue;
            }
            visibleIds.add(id);
            response.Results.push({ Id: id, Title: p.title || '', SubTitle: p.subtitle || '', Icon: image(p.content || p.icon),
              Group: group, GroupScore: groupScore, Score: -response.Results.length,
              Preview: preview(slot(node, 'detail')[0]),
              // Wox already supports ordered image and text tails; keep each accessory's icon before its value.
              Tails: (p.accessories || []).flatMap((item, index) => {
                const tails = [];
                if (!item) return tails;
                const icon = image(item.icon);
                const tooltip = item.tooltip || '';
                if (icon.ImageData) tails.push({ Id: `accessory:${index}:icon`, Type: 'image', Image: icon, Tooltip: tooltip });
                const label = item.text ?? item.date ?? item.tag;
                const value = label instanceof Date || typeof label !== 'object' ? label : label?.value;
                if (value != null) {
                  const text = value instanceof Date ? value.toLocaleDateString() : String(value);
                  const color = resolveColor(label?.color, config.dark);
                  tails.push({ Id: `accessory:${index}:text`, Type: 'text', Text: text, TextColor: color || undefined, Tooltip: tooltip });
                }
                return tails;
              }),
              Actions: panel(node) });
          }
        };
        collect(root.children);
        if (root.props.isShowingDetail) response.Layout.ResultPreviewWidthRatio = 0.4;
        options.list = true;
        options.selected = [root.props.selectedItemId, selection].find(id => visibleIds.has(id));
        options.listen = !!controls.selection;
        if ((!response.Results.length || options.filter) && !response.Loading) {
          const empty = root.children.find(node => node.type.endsWith('.EmptyView'));
          const row = { Id: 'empty', Title: empty?.props.title || 'i18n:plugin_raycast_empty', SubTitle: empty?.props.description || '', Icon: image(empty?.props.icon), Actions: panel(empty) };
          if (options.filter) options.filter.empty = row;
          else response.Results.push(row);
        }
        controls.cursor = generation + ':' + visibleIds.size;
        if (controls.pagination?.hasMore && !response.Loading) {
          options.more = controls.cursor;
          handlers.set('pagination:load', () => load(true));
          response.Results.push({ Id: 'pagination:more', Score: -2147483647, GroupScore: -2147483647, Title: 'i18n:plugin_raycast_more',
            Actions: [{ Id: 'pagination:load', Name: 'i18n:plugin_raycast_more', Type: 'execute', PreventHideAfterAction: true }] });
        }
        if (!visibleIds.size && selection != null) {
          selection = undefined;
          if (controls.selection) Promise.resolve(controls.selection(null)).catch(navigation.report);
        }
      }
      return response;
    },
    seed(search, refinements) { lastSearch = search; lastRefinements = refinements; },
    dispose() { disposed = true; clearTimeout(throttle); },
    async input(search, refinements, initial = false) {
      if (initial && !search) search = lastSearch;
      if (lastSearch !== search) generation++;
      lastSearch = search;
      if (controls.search && deliveredSearch !== search) {
        deliveredSearch = search;
        clearTimeout(throttle);
        const revision = generation;
        recentInput.set(search, revision);
        if (recentInput.size > 32) recentInput.delete(recentInput.keys().next().value);
        const deliver = () => {
          if (disposed) return;
          pendingSearch = undefined;
          // The callback may start a remote fetch. Keep the next edit responsive.
          const result = controls.search?.(search);
          Promise.resolve(result).catch(error => {
            if (!disposed && generation === revision) navigation.report(error);
          });
        };
        if (controls.throttle && search) {
          pendingSearch = search;
          throttle = setTimeout(() => { try { deliver(); } catch (error) { navigation.report(error); } }, 200);
        } else deliver();
      }
      const next = controls.values?.has(refinements[controls.key]) ? refinements[controls.key] : controls.value;
      if (next !== undefined && deliveredDropdown !== next) {
        deliveredDropdown = next;
        lastRefinements = { [controls.key]: next };
        generation++;
        await controls.dropdown?.(next);
      }
    },
    async event(event) {
      if (event.generation !== undefined && event.generation !== generation) return;
      switch (event.kind) {
        case 'selection': {
          const id = visibleIds.has(event.id) ? event.id : null;
          if (id === selection || (!id && !selection)) return;
          selection = id;
          await controls.selection?.(id);
          break;
        }
        case 'more': if (event.id === controls.cursor) await load(false); break;
        case 'menu': if (event.id === controls.key) await controls.menuSearch?.(event.value); break;
        case 'back': await navigation.pop(); break;
        case 'form': {
          if (!controls.fields) break;
          formVersion = event.version;
          for (const [id, field] of controls.fields) {
            if (!Object.hasOwn(event.values, id)) continue;
            const value = typedValue(field, event.values[id]);
            const old = edits.has(id) ? edits.get(id) : (field.props.value ?? field.props.defaultValue ?? (field.type === 'Form.Checkbox' ? false : ''));
            edits.set(id, value);
            if (old !== value) await field.props.onChange?.(value);
            if (event.blur === id) await field.props.onBlur?.({ target: { id, value }, type: 'blur' });
            if (event.focus === id) await field.props.onFocus?.({ target: { id, value }, type: 'focus' });
          }
          break;
        }
        case 'submit': {
          const reply = { version: event.version, ok: false };
          try {
            if (Object.keys(controls.form.errors).length === 0) {
              const handler = handlers.get(event.id);
              if (!handler) throw new Error('This form is no longer available');
              reply.ok = await handler(event.values) !== false;
            }
          } catch (error) { reply.error = error.message || String(error); }
          formVersion = event.version;
          submission = reply;
          break;
        }
      }
    },
    async dispatch(id, values) {
      recentInput.clear();
      const handler = handlers.get(id);
      if (!handler) throw new Error('This Raycast action is no longer available');
      await handler(values);
    }
  };
}
module.exports = { createMapper };
