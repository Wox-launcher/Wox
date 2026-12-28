<script setup lang="ts">
import { computed, ref } from "vue";
import { useData, withBase } from "vitepress";
import filePreview from "../../../../../screenshots/readme-file-preview.webp";
import SystemPluginCarousel from "./SystemPluginCarousel.vue";
import HomeInstall from "./HomeInstall.vue";
import ThemeShowcase from "./ThemeShowcase.vue";

const { lang } = useData();
const zh = computed(() => lang.value.toLowerCase().startsWith("zh"));
const local = (path: string) => withBase((zh.value ? "/zh" : "") + path);

const features = computed(() => [
  {
    icon: "screenshot",
    name: zh.value ? "截图标注" : "Screenshots",
    text: zh.value
      ? "截取一块区域，标出操作步骤，再把截图置顶，边看边做。"
      : "Capture an area, number the steps, and pin the image above your work.",
    image: withBase("/images/home/screenshot-editor.webp"),
    href: "/features/screenshot.html",
  },
  {
    icon: "clipboard",
    name: zh.value ? "剪贴板历史" : "Clipboard history",
    text: zh.value
      ? "刚复制的链接被覆盖了？搜几个关键词，找回之前复制的文字和图片。"
      : "Copied over a link? Search your clipboard to bring back earlier text and images.",
    image: withBase("/images/home/clipboard-history.webp"),
    href: "/features/clipboard-history.html",
  },
  {
    icon: "file",
    name: zh.value ? "文件预览" : "File preview",
    text: zh.value
      ? "输入文件名，在搜索结果里直接预览图片，找到想要的那一张。"
      : "Search by filename and preview images right in the results to find the one you need.",
    image: filePreview,
    href: "/guide/plugins/system/file.html",
  },
  {
    icon: "emoji",
    name: zh.value ? "Emoji 搜索" : "Emoji search",
    text: zh.value
      ? "输入 emoji，在表情网格里选一个笑脸，按回车粘贴到对话里。"
      : "Type emoji, pick a face from the grid, and press Enter to paste it into your chat.",
    image: withBase("/images/home/emoji-search.webp"),
    href: "/guide/plugins/system/emoji.html",
  },
]);
const selected = ref(0);
const feature = computed(() => features.value[selected.value]);

const plugins = computed(() => [
  {
    name: "Obsidian",
    icon: "/images/home/obsidian.png",
    id: "47b92e1d-fe3a-455f-a70f-c231a3e4c43e",
    text: zh.value ? "在 Wox 里查找和编辑笔记。" : "Find and edit notes in your vaults.",
  },
  {
    name: "LocalSend",
    icon: "/images/home/localsend.png",
    id: "407fdbba-bdab-4bc1-aa09-b46e811155a6",
    text: zh.value ? "向局域网里的设备发送文件。" : "Send files to devices on your network.",
  },
  {
    name: "VSCode Projects",
    icon: "/images/home/vscode.png",
    id: "c1d2e3f4-a5b6-7c8d-9e0f-1a2b3c4d5e6f",
    text: zh.value ? "查找项目，在 VS Code 中打开。" : "Find a project and open it in VS Code.",
  },
]);
</script>

<template>
  <SystemPluginCarousel />

  <section class="wox-section showcase">
    <div class="heading">
      <h2>{{ zh ? "一个入口，少装几个工具。" : "Do more with fewer apps." }}</h2>
      <a :href="local('/alternatives/')">{{ zh ? "查看替代方案" : "Explore alternatives" }} →</a>
    </div>
    <div class="demo">
      <div class="choices" role="group" :aria-label="zh ? '功能预览' : 'Feature previews'">
        <button
          v-for="(item, index) in features"
          :key="item.href"
          type="button"
          :aria-pressed="selected === index"
          @click="selected = index"
        >
          <img :src="withBase(`/images/home/${item.icon}.svg`)" width="22" height="22" alt="" />
          <span>{{ item.name }}</span>
        </button>
      </div>
      <div class="description" aria-live="polite">
        <p v-for="(item, index) in features" :key="item.href" :class="{ inactive: selected !== index }">{{ item.text }}</p>
        <a :href="local(feature.href)">{{ zh ? feature.name + "指南" : feature.name + " guide" }} →</a>
      </div>
      <a class="preview" :href="local(feature.href)">
        <img :src="feature.image" :alt="zh ? 'Wox ' + feature.name + '界面' : feature.name + ' in Wox'" loading="lazy" />
      </a>
    </div>
  </section>

  <section class="wox-section showcase">
    <div class="heading">
      <h2>{{ zh ? "社区插件" : "Community plugins" }}</h2>
      <a :href="local('/store/plugins.html')">{{ zh ? "浏览插件商店" : "Browse plugins" }} →</a>
    </div>
    <div class="plugins">
      <a v-for="plugin in plugins" :key="plugin.id" :href="local('/store/plugins/' + plugin.id + '.html')">
        <strong
          ><img :src="withBase(plugin.icon)" alt="" width="32" height="32" loading="lazy" />{{ plugin.name }}
          <span aria-hidden="true">→</span></strong
        >
        <p>{{ plugin.text }}</p>
      </a>
    </div>
    <a :href="local('/development/')">{{ zh ? "开发自己的插件" : "Build your own plugin" }} →</a>
  </section>

  <ThemeShowcase />

  <section class="wox-section wox-closing">
    <h2>{{ zh ? "开始使用 Wox。" : "Try Wox on your desktop." }}</h2>
    <p>Windows · macOS · Linux</p>
    <HomeInstall>
      <a class="wox-button" :href="local('/guide/installation.html')">{{ zh ? "安装指南" : "Installation guide" }}</a>
    </HomeInstall>
  </section>

  <nav class="resources" :aria-label="zh ? '相关资源' : 'Resources'">
    <a :href="local('/guide/introduction.html')">{{ zh ? "使用指南" : "Documentation" }}</a>
    <a :href="local('/changelog/')">{{ zh ? "更新日志" : "Changelog" }}</a>
    <a :href="local('/development/')">{{ zh ? "开发者文档" : "Developers" }}</a>
    <a href="https://github.com/Wox-launcher/Wox">GitHub</a>
    <a href="https://discord.gg/xHAjaCdu4d">Discord</a>
    <a href="https://www.reddit.com/r/WoxLauncher/">Reddit</a>
  </nav>
</template>

<style scoped>
.showcase,
.resources {
  border-top: 1px solid var(--wox-home-border);
  padding-top: 48px;
}

.heading,
.resources {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px 24px;
}

.showcase a,
.resources a {
  color: var(--vp-c-text-1);
  font-weight: 500;
  font-size: 15px;
  text-decoration: none;
}

.showcase a:hover,
.resources a:hover {
  text-decoration: underline;
  text-underline-offset: 4px;
}

.demo {
  margin-top: 32px;
  display: grid;
  grid-template-columns: 1fr 2fr;
  gap: 20px 5%;
}

.choices {
  align-self: end;
  display: grid;
  gap: 4px;
}

.choices button {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 16px;
  text-align: left;
  padding: 12px 16px;
  font-weight: 600;
  border-radius: 8px;
  color: var(--wox-home-text-soft);
}

.choices button img {
  flex: none;
}

.choices button:hover {
  background: var(--wox-home-panel-soft);
}

.choices button[aria-pressed="true"] {
  background: var(--wox-home-accent);
  color: var(--wox-home-panel);
}

.description {
  display: grid;
  align-content: start;
}

/* Reserve the tallest translation so wrapping never shifts the controls. */
.description p {
  grid-area: 1 / 1;
}

.description .inactive {
  visibility: hidden;
}

.description p,
.plugins p {
  margin: 0 0 12px;
}

.showcase .preview {
  grid-column: 2;
  grid-row: 1 / 3;
  align-self: center;
  position: relative;
  /* Keep the screenshot toolbar and the launcher edges inside the shared crop. */
  aspect-ratio: 8 / 5;
  width: 100%;
}

.preview img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  border-radius: 14px;
}

.plugins {
  margin: 32px 0 20px;
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 16px;
}

.plugins a {
  border: 1px solid var(--wox-home-border);
  border-radius: 12px;
  padding: 22px;
}

.plugins strong {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 18px;
}

.plugins strong span {
  margin-left: auto;
}

.plugins p {
  font-size: 15px;
  font-weight: 400;
  margin: 12px 0 0;
}

.plugins a:hover {
  background: var(--wox-home-panel-soft);
  text-decoration: none;
}

.resources {
  margin-top: 64px;
  padding-top: 28px;
  justify-content: center;
}

.resources a {
  color: var(--wox-home-text-soft);
  font-size: 14px;
}

@media (max-width: 720px) {
  .showcase {
    padding-top: 32px;
  }

  .demo,
  .plugins {
    grid-template-columns: 1fr;
    margin-top: 20px;
  }

  .choices {
    grid-template-columns: repeat(2, 1fr);
  }

  .choices button {
    justify-content: center;
    gap: 6px;
    padding: 10px 4px;
    text-align: center;
    font-size: 14px;
  }

  .choices button img {
    width: 18px;
    height: 18px;
  }

  .showcase .preview {
    grid-area: 2 / 1;
  }

  .plugins a {
    padding: 16px;
  }
}
</style>
