const React = require('react');
const { Icon, Color } = require('./images.cjs');
const { component } = require('./renderer.cjs');
const { createOAuth } = require('./oauth.cjs');
const { createCache } = require('./cache.cjs');

const unsupported = name => { throw new Error(`Raycast ${name} is not supported by Wox`); };

// Expose only capabilities that have a Wox equivalent; unknown calls fail explicitly.
function createAPI(config, hostCall, navigation) {
  const api = {};
  for (const name of ['List', 'Grid', 'Detail', 'Form', 'ActionPanel', 'Action']) api[name] = component(name);
  for (const parent of ['List', 'Grid']) {
    api[parent].Item = component(`${parent}.Item`);
    api[parent].Section = component(`${parent}.Section`);
    api[parent].EmptyView = component(`${parent}.EmptyView`);
    api[parent].Dropdown = component('Dropdown');
    api[parent].Dropdown.Item = component('Dropdown.Item');
    api[parent].Dropdown.Section = component('Dropdown.Section');
  }
  api.List.Item.Detail = component('Detail');
  api.Detail.Metadata = component('Metadata');
  for (const type of ['Label', 'Link', 'Separator', 'TagList']) api.Detail.Metadata[type] = component(`Metadata.${type}`);
  api.Detail.Metadata.TagList.Item = component('Metadata.Tag');
  api.List.Item.Detail.Metadata = api.Detail.Metadata;
  for (const type of ['TextField', 'PasswordField', 'TextArea', 'Checkbox', 'Dropdown', 'Description', 'Separator']) api.Form[type] = component(`Form.${type}`);
  api.Form.Dropdown.Item = component('Dropdown.Item');
  api.Form.Dropdown.Section = component('Dropdown.Section');
  api.ActionPanel.Section = component('ActionPanel.Section');
  // Wox has a flat action panel; sections and submenus contribute their actions to that panel.
  api.ActionPanel.Submenu = component('ActionPanel.Section');
  api.ActionPanel.Item = api.Action;
  const SubmitForm = component('Action.SubmitForm');
  api.Action.SubmitForm = props => React.createElement(SubmitForm, { ...props, title: props.title || 'i18n:plugin_raycast_submit' });
  // Complete the host operation before callbacks update the extension's own state.
  const action = (title, icon, execute) => props => React.createElement(api.Action, { icon, ...props, title: props.title || title, onAction: () => execute(props) });
  api.Action.CopyToClipboard = action('i18n:plugin_raycast_copy', Icon.CopyClipboard, async p => {
    await api.Clipboard.copy(p.content, p);
    await p.onCopy?.(p.content);
  });
  api.Action.Paste = action('i18n:plugin_raycast_paste', 'wox-action:paste', async p => {
    await api.Clipboard.paste(p.content);
    await p.onPaste?.(p.content);
  });
  api.Action.OpenInBrowser = action('i18n:plugin_raycast_open_browser', Icon.Globe, async p => {
    await api.open(p.url, p.application);
    await p.onOpen?.(p.url);
  });
  api.Action.Open = action('i18n:plugin_raycast_open', Icon.ArrowNe, async p => {
    await api.open(p.target, p.application);
    await p.onOpen?.(p.target);
  });
  api.Action.OpenWith = action('i18n:plugin_raycast_open_with', Icon.AppWindow, async p => {
    const app = await hostCall('chooseApplication', {});
    if (!app) return;
    await api.open(p.target, app);
    await p.onOpen?.(p.target, app);
  });
  api.Action.ShowInFinder = action('i18n:plugin_raycast_reveal', Icon.Folder, async p => {
    await api.showInFinder(p.path);
    await p.onShow?.(p.path);
  });
  api.Action.Push = action('', Icon.ChevronRight, async p => {
    navigation.push(p.target, p.onPop);
    await p.onPush?.();
  });
  api.Action.Style = { Regular: 'regular', Destructive: 'destructive' };
  // Optional action failures stay local to the panel. Label them before invocation.
  const unavailableAction = name => props => React.createElement(api.Action, {
    ...props, title: props.title || 'i18n:plugin_raycast_unsupported_action', unavailable: true,
    onAction: () => unsupported('Action.' + name)
  });
  api.Action.CreateQuicklink = unavailableAction('CreateQuicklink');
  api.useNavigation = () => ({ push: navigation.push, pop: navigation.pop });
  api.environment = {
    commandName: config.command.name, extensionName: config.extensionName, ownerOrAuthorName: config.author,
    assetsPath: config.assetsPath, supportPath: config.supportPath,
    isDevelopment: false, appearance: config.dark ? 'dark' : 'light',
    launchType: config.launchType || 'userInitiated', launchContext: config.launchContext, commandMode: config.command.mode, raycastVersion: '1.0.0'
  };
  api.OAuth = createOAuth(config, hostCall);
  api.launchCommand = options => hostCall('launchCommand', options);
  api.getPreferenceValues = () => ({ ...config.preferences });
  api.openExtensionPreferences = () => hostCall('openPreferences', { scope: 'extension' });
  api.openCommandPreferences = () => hostCall('openPreferences', { scope: 'command' });
  const clipboardText = value => {
    if (typeof value === 'number' || typeof value === 'string') return String(value);
    if (typeof value?.text === 'string') return value.text;
    return unsupported('non-text clipboard content');
  };
  const readText = async ({ offset = 0 } = {}) => {
    if (!Number.isSafeInteger(offset) || offset < 0) throw new Error('Invalid clipboard offset');
    return hostCall('readClipboard', offset ? { offset } : {});
  };
  api.Clipboard = {
    copy: async (value, options = {}) => hostCall('copy', { text: clipboardText(value),
      ...(options.concealed ? { concealed: true } : {}), ...(options.transient ? { transient: true } : {}) }),
    readText,
    read: async options => ({ text: await readText(options) }),
    paste: async value => hostCall('paste', { text: clipboardText(value) })
  };
  api.open = async (target, application) => {
    if (!target) throw new Error('Missing open target');
    if (typeof application === 'string') application = application.includes('/') || application.includes('\\') ? { path: application } : { name: application };
    return hostCall('open', { target: String(target), application });
  };
  // Extensions often resolve every row against the same catalog in parallel.
  // Share only the in-flight request, and give each caller its own app records.
  let applications;
  api.getApplications = async target => {
    if (target != null) return unsupported('getApplications(path)');
    applications ??= hostCall('applications', {}).finally(() => { applications = undefined; });
    return (await applications).map(app => ({ ...app }));
  };
  api.getDefaultApplication = async target => {
    if (typeof target !== 'string' || !target) throw new Error('Missing application target');
    return hostCall('defaultApplication', { target });
  };
  api.getFrontmostApplication = () => hostCall('frontmostApplication', {});
  api.getSelectedFinderItems = () => hostCall('selectedFiles', {});
  api.showInFinder = target => hostCall('reveal', { target });
  api.closeMainWindow = () => hostCall('hide', {});
  api.showHUD = title => hostCall('notify', { title });
  api.showToast = async (options, title, message) => {
    if (typeof options === 'string') options = { style: options, title, message };
    const toast = { ...options, hide: async () => {} };
    await hostCall('notify', { title: [toast.title, toast.message].filter(Boolean).join(': ') });
    return toast;
  };
  api.Toast = { Style: { Animated: 'animated', Success: 'success', Failure: 'failure' } };
  api.Alert = { ActionStyle: { Default: 'default', Cancel: 'cancel', Destructive: 'destructive' } };
  api.confirmAlert = async options => {
    const confirmed = await hostCall('confirmAlert', {
      title: options.title, message: options.message,
      destructive: options.primaryAction?.style === api.Alert.ActionStyle.Destructive,
      primaryTitle: options.primaryAction?.title, dismissTitle: options.dismissAction?.title
    });
    if (confirmed) await options.primaryAction?.onAction?.();
    else await options.dismissAction?.onAction?.();
    return confirmed;
  };
  api.popToRoot = async () => navigation.root();
  api.clearSearchBar = () => hostCall('clearSearch', {});
  api.getSelectedText = () => hostCall('selectedText', {});
  api.LocalStorage = {
    getItem: async key => (await hostCall('storageGet', { key })) ?? undefined,
    setItem: (key, value) => hostCall('storageSet', { key, value }),
    removeItem: key => hostCall('storageRemove', { key }),
    allItems: () => hostCall('storageAll', {}),
    clear: () => hostCall('storageClear', {})
  };
  // Cache is deliberately separate from settings and never participates in Cloud Sync.
  api.Cache = createCache(config.cachePath || config.supportPath, navigation.cacheChanged);
  api.Icon = Icon;
  api.Color = Color;
  api.Image = { Mask: { Circle: 'circle', RoundedRectangle: 'roundedRectangle' } };
  api.Grid.Inset = { Small: 'small', Medium: 'medium', Large: 'large' };
  api.Grid.ItemSize = { Small: 'small', Medium: 'medium', Large: 'large' };
  api.Grid.Fit = { Fill: 'fill', Contain: 'contain' };
  api.LaunchType = { UserInitiated: 'userInitiated', Background: 'background' };
  api.Keyboard = { Shortcut: { Common: {
    Copy: { modifiers: ['cmd'], key: 'c' }, Open: { modifiers: ['cmd'], key: 'o' },
    Refresh: { modifiers: ['cmd'], key: 'r' }, Remove: { modifiers: ['ctrl'], key: 'x' }
  } } };
  // Report only implemented capabilities; bundled utilities use this to hide AI-only controls.
  const accessible = new Set([api.Clipboard, api.Clipboard.copy, api.Clipboard.paste, api.Clipboard.read, api.Clipboard.readText, api.getSelectedFinderItems, api.getApplications, api.getFrontmostApplication, api.LocalStorage, api.Cache, api.OAuth, api.OAuth.PKCEClient, api.launchCommand, api.open, api.getSelectedText]);
  if (config.defaultApplication) accessible.add(api.getDefaultApplication);
  api.environment.canAccess = capability => accessible.has(capability);
  // Missing optional actions stay local to their panel. Missing inputs fail closed.
  const delayed = name => new Proxy(function () { return unsupported(name); }, {
    get(target, key) {
      if (typeof key === 'symbol' || ['then', 'default', '__esModule', '$$typeof', 'prototype', 'name', 'length', 'displayName', 'defaultProps'].includes(key)) return target[key];
      return delayed(name + '.' + key);
    }
  });
  api.Action = new Proxy(api.Action, { get(target, key) {
    if (typeof key !== 'string' || key in target || !/^[A-Z]/.test(key)) return target[key];
    return unavailableAction(key);
  } });
  api.Form = new Proxy(api.Form, { get(target, key) {
    if (typeof key !== 'string' || key in target || !/^[A-Z]/.test(key)) return target[key];
    return component('Form.' + key);
  } });
  Object.assign(api, {
    ListItem: api.List.Item, ListSection: api.List.Section, ListDropdown: api.List.Dropdown,
    ListDropdownItem: api.List.Dropdown.Item, ListItemDetail: api.List.Item.Detail,
    GridItem: api.Grid.Item, GridSection: api.Grid.Section, ActionPanelSection: api.ActionPanel.Section,
    ActionPanelItem: api.Action, ActionPanelSubmenu: api.ActionPanel.Submenu, ActionStyle: api.Action.Style,
    CopyToClipboardAction: api.Action.CopyToClipboard, PasteAction: api.Action.Paste,
    OpenInBrowserAction: api.Action.OpenInBrowser, OpenAction: api.Action.Open, OpenWithAction: api.Action.OpenWith,
    ShowInFinderAction: api.Action.ShowInFinder, PushAction: api.Action.Push, SubmitFormAction: api.Action.SubmitForm,
    FormTextField: api.Form.TextField, FormPasswordField: api.Form.PasswordField, FormTextArea: api.Form.TextArea,
    FormCheckbox: api.Form.Checkbox, FormDropdown: api.Form.Dropdown, FormDropdownItem: api.Form.Dropdown.Item,
    FormDescription: api.Form.Description, FormSeparator: api.Form.Separator, ToastStyle: api.Toast.Style,
    copyTextToClipboard: api.Clipboard.copy, pasteText: api.Clipboard.paste, getClipboardText: api.Clipboard.readText,
    getLocalStorageItem: api.LocalStorage.getItem, setLocalStorageItem: api.LocalStorage.setItem,
    removeLocalStorageItem: api.LocalStorage.removeItem, allLocalStorageItems: api.LocalStorage.allItems
  });
  return new Proxy(api, { get: (target, key) => {
    if (key in target || typeof key === 'symbol' || ['then', '__esModule', 'default'].includes(key)) return target[key];
    return delayed(String(key));
  } });
}

module.exports = { createAPI, unsupported };
