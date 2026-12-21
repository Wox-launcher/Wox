import DefaultTheme from "vitepress/theme";
import PluginDetailPage from "./components/PluginDetailPage.vue";
import PluginGallery from "./components/PluginGallery.vue";
import ThemeDetailPage from "./components/ThemeDetailPage.vue";
import HomeOverview from "./components/HomeOverview.vue";
import ThemeGallery from "./components/ThemeGallery.vue";
import HomeHeroNote from "./components/HomeHeroNote.vue";
import HomeInstall from "./components/HomeInstall.vue";
import ReleaseStamp from "./components/ReleaseStamp.vue";
import WoxCreatePluginQuery from "./components/WoxCreatePluginQuery.vue";
import WoxRunQuery from "./components/WoxRunQuery.vue";
import "./style.css";

export default {
  extends: DefaultTheme,
  enhanceApp({ app }) {
    app.component("PluginDetailPage", PluginDetailPage);
    app.component("PluginGallery", PluginGallery);
    app.component("ThemeDetailPage", ThemeDetailPage);
    app.component("HomeOverview", HomeOverview);
    app.component("ThemeGallery", ThemeGallery);
    app.component("HomeHeroNote", HomeHeroNote);
    app.component("HomeInstall", HomeInstall);
    app.component("ReleaseStamp", ReleaseStamp);
    app.component("WoxCreatePluginQuery", WoxCreatePluginQuery);
    app.component("WoxRunQuery", WoxRunQuery);
  },
};
