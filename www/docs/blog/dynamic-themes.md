---
title: "How a Little Snow Brought Dynamic Themes to Wox"
description: "Why an icicle waits for you to come back, and how we fit a city above the search box."
date: 2026-12-31
category: product
cover: /images/blog/dynamic-themes.webp
coverDark: /images/blog/dynamic-themes-dark.webp
coverAlt: "Snow falling on a cottage and fir trees above a search box, with two icicles hanging from the snowbank"
---

# How a Little Snow Brought Dynamic Themes to Wox

This Christmas, it snowed in Wox.

If you had Winter Snowfall turned on, you might have noticed snow piling up along the top of the search box. Little icicles grew underneath. Every so often, just as you opened Wox, the longest one would wobble, break loose and shatter at the bottom of the window.

<img src="/images/blog/dynamic-themes-winter-snowfall.png" alt="Winter Snowfall in Wox, with falling snow and icicles of different lengths hanging from the snowy top edge of the search box" width="1963" height="1447" style="display: block; width: 100%; max-width: 860px; height: auto; margin: 24px auto; border-radius: 8px;">

We gave that icicle two clocks. While you’re off doing something else, the snow keeps piling up and the icicle keeps growing. The fall, though, waits for you. Hit `Esc` when the icicle is halfway down and it’ll pick up where it left off the next time you open Wox.

Once an icicle breaks, it’s at least four hours before another one can fall. It seemed a shame to let you miss it.

## What happens after Christmas?

When you build a launcher, you spend a lot of time trying to save people a keystroke here, a fraction of a second there. A falling icicle does very little to help you open an app faster.

Still, I’ve always thought a tool you reach for dozens of times a day could use a little warmth. You go make tea, answer a couple of emails, then open Wox again and find that the dusting of snow you saw earlier has somehow sprouted icicles. If that makes you smile for a second, I think it’s worth it.

I wanted to keep some of that fun around after Christmas. We could always add more holiday surprises. But what if you just like rainy days and want to watch raindrops slide down the search box on an ordinary Tuesday? You’d have to put in a feature request and wait for us to ship a new version.

Theme authors could already give the search box a background and decorate its edges. To make anything move, we still had to write code in Wox itself, just as we’d done for the snow. I was curious what people would dream up if they could decide for themselves what moved and when.

That’s how **Dynamic Themes** became the main project for our upcoming **Wox v2.5.5** release. And if someone makes that rainy-day theme, I’ll get to install it and enjoy the rain too.

## Can we fit a city up there?

The ledge that held the snow turned out to be just the right spot for the Hong Kong waterfront.

In [Victoria Harbour](https://github.com/qianlifeng/Wox.Themes/tree/main/themes/victoria-harbour), the Star Ferry passes a boat with red sails beneath the skyline. Wait a moment and fireworks burst above the rooftops. You can see your desktop between the buildings.

<video src="/videos/dynamic-themes-victoria-harbour.mp4" poster="/images/blog/dynamic-themes-victoria-harbour.webp" aria-label="A ferry crosses Victoria Harbour above the search box as fireworks light up the skyline." controls muted loop playsinline preload="metadata" style="display: block; width: 100%; max-width: 860px; margin: 24px auto; border-radius: 8px;"></video>

One of the trickier parts of building that city was getting it to leave when you pressed `Esc`.

On macOS, the search box would disappear and, for a split second, Victoria Harbour would float there on the desktop all by itself. We [dismissed Wox 24 times](https://github.com/Wox-launcher/Wox/blob/master/wox.core/performance/2026-12-28-woxview-fireworks.md#synchronized-hide-on-macos). The city lingered every time, with a median delay of about 43 milliseconds.

To draw above the search box, we’d attached a second, transparent window to the main one. The main window would hide and do some housekeeping before the second window got its turn. We moved the housekeeping to the end and asked macOS to hide both windows together. The city finally left with the search box.

## Where does the turtle go when you type?

Inside the search box, any empty space we give a theme could be yours again on the very next keystroke.

In [Wox Moonwake](https://github.com/qianlifeng/Wox.Themes/tree/main/themes/moonwake), a little sea turtle swims to the right of your text. As we turn “Lotus Pond” into the full name of a PDF, keep an eye on the turtle and the sailboat in the distance.

<video src="/videos/dynamic-themes-moonwake-en.mp4" poster="/images/blog/dynamic-themes-moonwake-en.webp" aria-label="The turtle disappears as a long filename fills the search box and returns when the text gets shorter. The sailboat keeps moving." controls muted loop playsinline preload="metadata" style="display: block; width: 100%; max-width: 860px; margin: 24px auto; border-radius: 8px; aspect-ratio: 1428 / 496; min-height: 180px; object-fit: contain; object-position: center 12%; background-color: #182a40;"></video>

The theme author tells Wox how much room the turtle needs. We reserve space for your text, the cursor and any characters you’re still composing. If there’s too little space left, the turtle slips away. Delete a few words and it swims back into view. The boat keeps bobbing the whole time.

That gives us a nice way to keep your search private. Animations can react when you start typing, clear the search or select another result. They can’t read what you type or the contents of your results.

## A fish halfway through a turn

[Koi & Inkstone](/store/themes/c8e15e4c-592f-40c4-abca-5dbb728baa42) gave us another little puzzle. Say a koi is halfway across the ink wash behind your selected result. You press the down arrow. Where should the fish start swimming on the next row?

If we started the animation over on every row, you could hold down `↓`, scroll halfway through the list and see the same glimpse of the fish’s nose over and over.

<video src="/videos/dynamic-themes-koi-en.mp4" poster="/images/blog/dynamic-themes-koi-en.webp" aria-label="A koi follows the selected result. The search clears, ripples spread, and the koi leaps above the window." controls muted loop playsinline preload="metadata" style="display: block; width: 100%; max-width: 860px; margin: 24px auto; border-radius: 8px;"></video>

So we gave the koi its own clock. Your selection just tells us where to draw it. Watch the fish as we move from “Lotus Pond” to “Lotus in the Rain.jpg”. It finishes the turn it started on the previous row, its wake still trailing behind it.

Clear the search and two ripples spread across the paper. Catching the leap at the end of the clip takes a little luck. The koi only jumps once in a while.

## Letting the fish go unnoticed

If you open Wox, type three letters and hit Enter without ever seeing the fish, I’m happy with that. You’ve got an app to open. The fish can finish its turn another time.

We also had to ask how much work your computer was doing for that fish. In [a test on a Mac](https://github.com/Wox-launcher/Wox/blob/master/wox.core/performance/2026-12-30-macos-visible-results.md#repainting-the-mounted-layout), we found Wox laying out the entire results list on every frame of a background animation, even after the search was over. Now, when only the fish moves, Wox can reuse the positions it already worked out for the icons and text. Once you hide Wox, it stops drawing the animation.

Dynamic themes can still use more memory than standard ones. You can keep your current theme, of course. If Wox detects that you’ve enabled reduced motion on your system, it holds the animation on a still frame.

## Back to the snow

Once we had Dynamic Themes working, we went back and moved the Christmas snow onto the same animation system. The New Year’s fireworks and the Lunar New Year lion dance run on it too.

When v2.5.5 ships, type `theme` in Wox, press `⌘F` on macOS or `Ctrl+F` on Windows and Linux, and choose **Dynamic** under **Theme Type**. In the meantime, you can [browse the Theme Store](/store/themes.html?type=dynamic) or [look inside the themes in this post](https://github.com/qianlifeng/Wox.Themes).

We started with a few snowflakes and ended up building Victoria Harbour. What I’m most looking forward to now is opening the Theme Store one day and finding something that never would have occurred to us.

What would you put on that little ledge above the search box?
