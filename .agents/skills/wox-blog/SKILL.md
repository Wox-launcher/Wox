---
name: wox-blog
description: Create or revise Wox blog articles with practical workflows, paired English and Chinese Markdown, and consistent illustrated covers. Use for Wox blog writing and editorial standards, not release changelogs or general documentation.
---

# Wox Blog

Write for people using Wox: one concrete task, its useful outcome, and enough detail to reproduce it. Support product stories and engineering articles when requested; practical tips and workflows are the default.

## Find related posts before drafting

- Search titles, descriptions, and body text in `www/docs/blog/` and `www/docs/zh/blog/` for the feature, the reader's task, and the problem it solves. Read the closest matches before choosing an angle. Identify what earlier posts explained and what this one adds.
- When a prior post helps, pick up its example, answer a question it left open, or explain how the behavior has changed. Link it where that context helps the reader, using descriptive text and the matching language route (`/blog/<slug>` or `/zh/blog/<slug>`). Give enough context to follow the new article on its own. Skip forced callbacks and generic link lists.

## Establish the facts

- Read relevant feature documentation and implementation before describing commands, setting labels, defaults, or platform support. Distinguish released behavior from development-only changes; do not imply unreleased features are available in the current release.
- Inspect nearby articles and `www/docs/.vitepress/theme/components/blog.data.mts` for the metadata contract. Do not turn a blog request into an app feature change.
- For existing articles, preserve the slug, publication date, and useful media unless the request explicitly changes them.

## Write the article pair

- Read [the writing style guide](references/writing-style.md) before drafting or substantially rewriting. It contains the Mole sample analysis, Wox-specific examples, and an editorial review. Borrow explanatory techniques rather than copying an author's voice.
- Default to English in `www/docs/blog/<slug>.md` and Simplified Chinese in `www/docs/zh/blog/<slug>.md`, using the same slug, date, category, and cover pair. Honor explicit single-language requests.
- Use [the article template](assets/article-template.md) for frontmatter and a starting point, replacing every template token. It is not a mandatory outline.
- Choose a specific title about a task or benefit. Avoid a repeated “Did You Know” / “你知道吗” prefix, exaggerated claims, and generic introductions. The description should add useful context rather than repeat the title.
- Develop the situation, a concrete example, the reason for consequential settings, and the observable result as needed. Use connected prose for the explanation and steps for actions. Add useful context where an article feels thin; do not pad it with adjectives, repeated benefits, or a mandatory FAQ/conclusion. Keep length and structure proportional to the task.
- Use a calm, conversational voice with specific nouns and verbs. Do not fabricate personal experience, measured improvements, user quotations, or test results to make the writing lively. Keep card descriptions compact; put the fuller explanation in the body.
- Translate naturally. Keep commands, setting semantics, platform constraints, and outcomes equivalent across languages. Make frontmatter `title` match the article H1.
- New articles use the actual publication date in `YYYY-MM-DD`. Use a stable descriptive kebab-case slug; omit the legacy `did-you-know-` prefix for new articles.

## Supply card metadata and a cover

Required frontmatter: `title`, `description`, `date`, `category`, `cover`, `coverDark`, and `coverAlt`.

| Category ID | English label | Chinese label |
| --- | --- | --- |
| `workspace` | Windows & apps | 窗口与应用 |
| `preview` | Files & previews | 文件与预览 |
| `automation` | Shortcuts & automation | 快捷键与自动化 |
| `product` | Inside Wox | Wox 动态 |

Choose the closest category. Add a category only when the article genuinely falls outside these themes, updating loader validation and both localized labels in `BlogIndex.vue` together.

- The default cover style is the approved flat illustration family: front-facing 2D shapes, muted blue/sage/peach accents, and generous whitespace. Avoid clay-like 3D materials, bevels, thick keys, perspective, and heavy shadows. Avoid text and logos unless the article calls for them; preserve official logos exactly when used.
- Read [the cover style reference](references/cover-style.md) when creating or replacing a cover. Inspect related posts' actual covers before generating artwork. When useful, echo a recognizable object or composition while giving the new idea the focal point. For example, the plugin privacy cover keeps the earlier privacy post's laptop and plants, with a shield around a puzzle piece to illustrate sandboxing. Use the built-in image generation tool for original illustrations.
- Create matching light and dark covers, save them under `www/docs/public/images/blog/`, and reference them in `cover` and `coverDark`. Do not simulate the dark cover using an image filter. Localize `coverAlt` concisely.
- Covers express the topic, not evidence of product behavior. Preserve real screenshots and videos in the body. Never substitute generated mock UI for factual screenshots.
- When a real Wox product screenshot is needed but unavailable, continue drafting with a descriptive text placeholder at the intended position, such as `> Screenshot needed: Wox workspace settings showing the saved window layout on Windows.` Specify the screen, relevant state or action, and what the image should demonstrate; use the article language. Do not create an image link to a nonexistent file. At delivery, notify the user and list the article locations and screenshots they need to supply. These intentional screenshot placeholders may remain in the draft; they do not block completing the text and local validation.
- If image generation is unavailable, finish text preparation and report the missing cover. Do not leave broken references or silently switch to a different medium.
- The homepage discovers Markdown automatically and sorts by date, then URL. Do not manually add links to the blog indexes or hard-code cards.

## Verify and deliver

- Run the editorial pass in the writing guide: check that the reader can recognize the situation, follow the example, and tell what success looks like; remove unsupported claims and repeated filler.
- Check both languages, links, actual asset paths, metadata, and claims against the source feature. Preserve existing URLs when revising.
- For related posts, verify that links lead to the intended translation, the new contribution is clear to first-time readers, and the covers are distinct at card size.
- From `www`, run `pnpm docs:build`; run `git diff --check` from the repository root.
- Verify the article appears on its language homepage with its cover, complete title, and correct date. Inspect article media and the card at desktop and mobile widths.
- Report article paths and verification limits. Default to local files and local verification; do not commit, push, or deploy unless requested.
