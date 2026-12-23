<script setup lang="ts">
import { computed } from "vue";
import { useData, withBase } from "vitepress";
import green from "../../../../../screenshots/readme-theme-green.webp";
import knit from "../../../../../screenshots/readme-theme-knit.webp";
import dark from "../../../../../screenshots/readme-theme-dark.webp";

const { lang } = useData();
const isZh = computed(() => lang.value.toLowerCase().startsWith("zh"));
</script>

<template>
  <section class="wox-section theme-showcase">
    <div class="theme-heading">
      <h2>{{ isZh ? "选一个喜欢的主题。" : "Find your theme." }}</h2>
      <a :href="withBase(isZh ? '/zh/store/themes.html' : '/store/themes.html')">{{ isZh ? "浏览主题商店" : "Browse themes" }} →</a>
    </div>
    <p>
      {{
        isZh
          ? "跟随系统明暗模式，或用社区主题换一套配色、背景和边框。"
          : "Follow your system appearance or pick a community theme to change the colors, background, and borders."
      }}
    </p>
    <div class="themes">
      <img
        :src="green"
        width="820"
        height="602"
        loading="lazy"
        :alt="isZh ? '薄荷色边框的深绿主题' : 'Dark green theme with mint borders'"
      />
      <img
        :src="knit"
        width="820"
        height="614"
        loading="lazy"
        :alt="isZh ? '带编织纹理边框的浅色 Knit 主题' : 'Light Knit theme with a patterned border'"
      />
      <img
        :src="dark"
        width="820"
        height="567"
        loading="lazy"
        :alt="isZh ? '青色高亮的深灰主题' : 'Dark slate theme with a teal selection'"
      />
    </div>
  </section>
</template>

<style scoped>
.theme-showcase {
  padding-top: 48px;
  border-top: 1px solid var(--wox-home-border);
}

.theme-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px 24px;
}

.theme-heading a {
  color: var(--vp-c-text-1);
  font-size: 15px;
  font-weight: 500;
  text-decoration: none;
}

.theme-heading a:hover {
  text-decoration: underline;
  text-underline-offset: 4px;
}

.themes {
  display: grid;
  grid-template-columns: 31.5fr 30.88fr 33.44fr;
  align-items: center;
  gap: 16px;
  margin-top: 32px;
}

.themes img {
  width: 100%;
  height: auto;
}

@media (max-width: 720px) {
  .theme-showcase {
    padding-top: 32px;
  }

  .themes {
    grid-template-columns: 1fr;
    margin-top: 20px;
  }
}
</style>
