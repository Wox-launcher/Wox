---
title: "How WASM plugins help Wox protect your privacy"
description: "Should a plugin need access to your entire Documents folder to find a meeting note? Here’s how Wox enforces the limits you set."
date: 2026-12-22
category: product
cover: /images/blog/plugin-privacy.webp
coverDark: /images/blog/plugin-privacy-dark.webp
coverAlt: "A shield surrounds a plugin puzzle piece on a laptop screen beside a locked folder"
---

# How WASM plugins help Wox protect your privacy

In [Protect your privacy while using Wox](/blog/wox-privacy-settings), we covered clearing local history, pausing network access, and checking what Wox sends in anonymous usage statistics. Installing a third-party plugin raises another question. Which of your files can it read?

Say you keep a folder called Project Notes inside Documents, alongside your contracts, résumé, and tax returns. You install a Wox plugin to find last week’s meeting notes.

You select Project Notes in the plugin’s settings. What does that choice mean? Does it just tell the plugin where to search, or can it also stop the plugin from reading your contracts?

With Node.js and Python plugins, Wox can only do the first. Those plugins can use the operating system’s file APIs directly. If your account can read a contract, a folder picker in Wox can’t stop the plugin from reading it too.

[The WASM sandbox](/blog/wasm-plugins) lets Wox enforce that boundary. In the upcoming **Wox v2.5.4**, you’ll also be able to review and revoke approvals in one place under Privacy.

## How much access does a search plugin need?

**Read-only access to Project Notes** is enough. The plugin can search your meeting notes, but it can’t edit them or read files in the neighboring Contracts folder.

In this example, the Obsidian plugin can only read its configuration file and one vault. It declares no network access, so Wox blocks all its HTTP requests.

![Obsidian’s Privacy section shows the Wox sandbox, blocked HTTP requests, and two read permissions](/images/blog/plugin-privacy-obsidian-sandbox.webp)

If you want to edit a note directly in Wox, the Obsidian plugin has to ask separately for write access. Check which vault the dialog names, then read the list of operations.

![Obsidian requests read and write access to a vault, with the file types and operations listed in the dialog](/images/blog/plugin-privacy-obsidian-write.webp)

The `.md` restriction covers the types of files the plugin can create and modify. Look further down the list and you’ll see that **deletion can also affect other file types and entire folders**. If you only want to find notes, click **Cancel** to keep your existing read-only access in place.

## Can a plugin send your notes somewhere else?

File access and network access are separate permissions. Before installing a plugin, check **Privacy** in its details to see which domains it declares. When a WASM plugin makes an HTTP request through Wox, Wox checks the destination. If the server redirects the request to another domain, Wox checks again.

What if a later version of that search plugin adds online summaries and requests access to a new service domain? Even with automatic upgrades enabled, Wox skips that automatic update so you can review the new permission and decide whether to upgrade manually.

**The domain list tells you where a request can go. It can’t tell you what the plugin will send.** If you give a plugin access to both your notes and a service, consider whether you’d be comfortable with that service receiving the notes. For local search alone, look for a WASM plugin that works without network access.

## When the project ends, take back access

A few months later, the project is archived. You want to keep the search plugin for your next project, but you’ve forgotten which plugins can still read the old notes.

In v2.5.4, open **Settings → Privacy → Granted plugin permissions** to see the folders and domains you approved while using plugins. Find Project Notes, check whether it says **Read-only** or **Read & Write**, and click **Revoke**. If one plugin has several folder approvals, **Revoke all** in that group removes them together and leaves domain approvals intact.

Below, both Obsidian entries are marked **Read-only**. RSS Reader’s approvals appear above them, one per domain (hidden here for privacy). If you stop following a feed, you can revoke its domain and leave the others in place.

![Privacy settings show domain approvals for RSS Reader and other plugins, read-only paths for Obsidian, and controls to revoke entries individually or by group](/images/blog/plugin-privacy-grants.webp)

This list only covers extra access you approved while using a plugin. Even with an empty list, a plugin may have access to domains it declared at installation. You can check those in the plugin’s details. Revoking access affects future requests. It can’t retrieve data already sent.

The same page lists **Unsandboxed plugins**. Node.js and Python are still good choices for plugins that need to run local command-line tools. At installation, Wox explains that these plugins run outside the sandbox and that Wox can’t restrict or monitor their access to files, the network, or system resources. Only install them from authors you trust.

![The LuxTranslate installation dialog explains that the plugin runs outside the Wox sandbox using Node.js](/images/blog/plugin-privacy-node-install.webp)

## Can you keep searching while offline?

When we first introduced Offline mode, Wox had to pause every third-party plugin. We ran into the same problem as with the folder picker. Plugins could use the operating system’s network APIs directly.

Starting in v2.5.4, turning on **Settings → Privacy → Offline mode** blocks network requests from WASM plugins, even to approved domains, while letting the plugins keep running. You can still search local meeting notes. Online summaries will have to wait. Third-party plugins outside the sandbox still pause.

## What should Wox itself keep?

We’ve spent a lot of time thinking about what plugins should be allowed to read. We owe you the same care with Wox itself. When you copy a password from a password manager to paste it once, does clipboard history need a copy?

In v2.5.4, **Ignore sensitive content** will be on by default under **Privacy** in the **Clipboard History** plugin. When an app or the operating system supplies a confidential or temporary marker that Wox recognizes, the history watcher skips the item before reading its contents. You can still paste as usual.

A password copied from a plain text file may carry no marker at all, so this setting can’t catch every password. On macOS, we’re also adding Passwords and Keychain Access to the default list of ignored apps. Upgrading leaves a nonempty list intact.

![Clipboard History with Ignore sensitive content enabled and Passwords and Keychain Access listed as ignored apps](/images/blog/plugin-privacy-clipboard.webp)

A password copied from a plain text file may have no marker. On macOS, we’re also adding Passwords and Keychain Access to the default list of ignored apps. If you already have apps on that list, upgrading leaves it intact.

An open plugin ecosystem lets you shape Wox around the way you work. We’ll keep that ecosystem open and put your privacy first.

As plugins become more capable, **you should always have the final say over which data they can access.**
