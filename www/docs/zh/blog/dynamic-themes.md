---
title: "从一场雪说起，聊聊 Wox 的动态主题"
description: "冰柱为什么要等你回来才掉？圣诞节过后，我们又给搜索框搬来了一座城。"
date: 2026-12-31
category: product
cover: /images/blog/dynamic-themes.webp
coverDark: /images/blog/dynamic-themes-dark.webp
coverAlt: "雪花落在搜索框上方的小屋和松树间，积雪下挂着两根冰柱"
---

# 从一场雪说起，聊聊 Wox 的动态主题

今年圣诞节，Wox 里下了一场雪。

如果你用过「冬日飘雪」，可能注意到搜索框上沿的雪会越积越厚，底下还会慢慢长出几根冰柱。偶尔，你刚唤起 Wox，最长的那根就会晃两下，掉下来，啪地摔碎在窗口底部。

<img src="/images/blog/dynamic-themes-winter-snowfall.png" alt="Wox 开启「冬日飘雪」后，雪花飘落，搜索框上沿积了一层雪，下面挂着长短不一的冰柱" width="1963" height="1447" style="display: block; width: 100%; max-width: 860px; height: auto; margin: 24px auto; border-radius: 8px;">

写这段代码的时候，我们给冰柱用了两套计时方式。你收起 Wox 去忙别的事，雪照样积，冰柱照样长。可一到该往下掉的时候，它就得等你回来。哪怕它掉到一半你按了 `Esc`，下次打开 Wox，它还会接着往下掉。

毕竟，摔碎一根，至少得再等四个小时才有机会看到下一根掉下来。趁你不在的时候掉了，多可惜。

## 圣诞节过完了呢？

做启动器，大部分时候我们都在琢磨怎么让你少按一次键，少等一会儿。冰柱掉下来，显然帮不了你更快地打开一个应用。

但我一直觉得，每天要用上很多次的效率工具，也可以有点温度。去泡杯茶，回两封邮件，再唤起 Wox，发现刚才还只有薄薄一层雪的搜索框，居然挂上了冰柱。哪怕只让你乐了一秒钟，我也觉得值。

圣诞节过了，我还挺想把这点乐趣留下来。那就再做几个节日彩蛋？可要是有人就喜欢下雨天，想让雨滴顺着搜索框滑下来呢？总不能让他提个需求，再等我们发一个新版本吧。

那时候，主题作者已经可以给搜索框换背景、加装饰了。可要让雪花飘起来，还得我们在 Wox 里专门写代码。我很好奇，如果连画面怎么动、什么时候动都能由主题作者决定，大家会把这个搜索框变成什么样？

于是，在即将发布的 **Wox v2.5.5** 里，我们把大部分精力花在了**动态主题**（Dynamic Themes）上。以后真有人做出了那个下雨的主题，我也能装一份，跟着他一起淋雨了。

## 搜索框上面，能放下一座城吗？

雪能积在窗口上沿，那同一条边也可以是维多利亚港的海岸线。

在[「维港烟花」](https://github.com/qianlifeng/Wox.Themes/tree/main/themes/victoria-harbour)里，楼群从搜索框上方探出来，天星小轮和红帆船在海面上交错驶过。再等一会儿，烟花会在楼顶绽开。你甚至能从楼宇之间看到自己的桌面。

<video src="/videos/dynamic-themes-victoria-harbour.mp4" poster="/images/blog/dynamic-themes-victoria-harbour.webp" aria-label="维港的楼群延伸到搜索框上方，渡轮驶过，烟花在夜空中绽放" controls muted loop playsinline preload="metadata" style="display: block; width: 100%; max-width: 860px; margin: 24px auto; border-radius: 8px;"></video>

做这座城的时候，有个麻烦出在按下 `Esc` 之后。

在 macOS 上，搜索框已经收起来了，维港还独自在桌面上飘了一瞬。我们[连续测了 24 次](https://github.com/Wox-launcher/Wox/blob/master/wox.core/performance/2026-12-28-woxview-fireworks.md#synchronized-hide-on-macos)，每次都是维港晚走，时间差的中位数大约是 43 毫秒。

原来，为了让城市能画到搜索框外面，我们在主窗口上方挂了一个单独的透明窗口。收起 Wox 时，主窗口先隐去了，等它忙完清理工作，才轮到上面的窗口。后来我们让系统把两个窗口放在一起隐藏，再做清理。那座城总算肯跟着搜索框一起走了。

## 开始打字，海龟往哪儿游？

窗口外的地方可以尽情发挥，搜索框里就得精打细算了。这里的每一点空白，下一秒都可能要拿来打字。

[「月汐」](https://github.com/qianlifeng/Wox.Themes/tree/main/themes/moonwake)在搜索框右边养了一只海龟。试着把「荷塘月色」补成一个很长的 PDF 文件名，留意海龟和远处的帆船。

<video src="/videos/dynamic-themes-moonwake-zh.mp4" poster="/images/blog/dynamic-themes-moonwake-zh.webp" aria-label="文件名变长时海龟给文字让位，删短后重新出现，窗顶的帆船始终在海面上起伏" controls muted loop playsinline preload="metadata" style="display: block; width: 100%; max-width: 860px; margin: 24px auto; border-radius: 8px; aspect-ratio: 1428 / 496; min-height: 180px; object-fit: contain; object-position: center 12%; background-color: #182a40;"></video>

主题作者可以告诉 Wox，海龟游一圈至少需要多宽。我们先给文字、光标和输入法里还没确认的字留好位置。剩下的地方放不下海龟，它就暂时躲起来。删掉几个字，地方够了，它又游了回来。至于窗顶的帆船，照旧在海面上起伏。

这样一来，主题也无需知道你在搜什么。动画能响应你开始输入、清空搜索、切换选中项这些动作，读不到搜索词和结果里的文字。

## 一条游到半路的锦鲤

做[「锦鲤绕砚」](/zh/store/themes/c8e15e4c-592f-40c4-abca-5dbb728baa42)时，我们又遇到一个小问题。锦鲤在墨色的选中行里游到一半，你按了一下方向键，下一行的鱼该从哪儿开始游？

如果每换一行就从头播放，手指按着 `↓` 不放，你可能翻过了半页结果，鱼还在原地探头。

<video src="/videos/dynamic-themes-koi-zh.mp4" poster="/images/blog/dynamic-themes-koi-zh.webp" aria-label="锦鲤换到下一条结果时继续转弯，清空搜索后水纹散开，锦鲤偶尔跃出水面" controls muted loop playsinline preload="metadata" style="display: block; width: 100%; max-width: 860px; margin: 24px auto; border-radius: 8px;"></video>

于是，我们让锦鲤按自己的节奏游。你选中哪一行，只决定我们把鱼画在哪儿。看它从「荷塘月色」跟到「雨中荷叶.jpg」的那几秒，上一行没转完的弯，到了下一行接着转，尾巴后面的水纹也跟了过去。

清空搜索，宣纸上会漾开两圈水纹。至于短片最后那一跃，得碰点运气，锦鲤只会偶尔跳出水面。

## 有趣，也要有分寸

如果你唤起 Wox，输入几个字母就按了回车，完全没注意到那条鱼，我觉得也挺好。总不能为了让你看完一个转弯，耽误你打开应用。

那电脑得为这条鱼干多少活呢？我们在 Mac 上[做测试](https://github.com/Wox-launcher/Wox/blob/master/wox.core/performance/2026-12-30-macos-visible-results.md#repainting-the-mounted-layout)时发现，搜索结果明明没变，背景动画每播一帧，Wox 都要给整张列表重新排一次版。现在，如果只有鱼在动，图标和文字就可以沿用上一次排好的位置。收起 Wox，动画也就不用再一帧帧地画了。

动态主题仍然可能比普通主题占用更多内存。喜欢清爽界面的朋友可以继续用原来的主题。Wox 检测到系统开启了「减少动态效果」时，也会把画面停在静态的一帧。

## 说回那场雪

有意思的是，等动态主题做完，我们又回过头，把最初那场雪也搬到了同一套动画机制上。元旦的烟花和春节的舞狮，现在也用上了它。

等 v2.5.5 发布后，在 Wox 里输入 `theme`，按 `⌘F`（Windows 和 Linux 上按 `Ctrl+F`），在 **主题类型** 里选 **动态**，就能看到可用的动态主题。也可以先逛逛[主题商店](/zh/store/themes.html?type=dynamic)，或者翻翻[这些主题的源文件](https://github.com/qianlifeng/Wox.Themes)。

我们从几片雪花开始，一路做到了维多利亚港。我现在最期待的，是在主题商店里看到一个我们自己压根没想过的点子。

如果把搜索框上方那一小块地方交给你，你会在那里放点什么？
